package collector

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// limitsServer answers GET /api/v1/me with the token block each token
// gets: what Collector says of the token the refused command used, and of the
// one chroma login keeps.
func limitsServer(t *testing.T, tokens map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		block, ok := tokens[r.Header.Get("Authorization")]
		if r.URL.Path != "/api/v1/me" || !ok {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":"UsrAda7Kq2Xp","email":"ada@example.com","name":"Ada","last_name":"Lovelace"},"organizations":[],"token":` + block + `}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

const (
	writeAll = `{"name":"laptop","access":"write","organization":null}`
	readAll  = `{"name":"ci","access":"read","organization":null}`
	readAcme = `{"name":"ci","access":"read","organization":"acme"}`
)

// limitsApp is an app whose command used COLLECTOR_TOKEN, with kept as
// the token chroma login keeps ("" for none).
func limitsApp(t *testing.T, url, kept string) *app {
	t.Helper()
	a := newTestApp(Env{ConfigDir: t.TempDir()})
	if kept != "" {
		_, store, err := a.rt.Config()
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Set(auth.Key{Product: "collector", URL: url}, "cltp_kept"); err != nil {
			t.Fatal(err)
		}
	}
	a.session = &session{url: url}
	a.session.token, a.session.fromEnv = "cltp_env", true
	return a
}

func refusal(t *testing.T, err error) *core.Refused {
	t.Helper()
	var r *core.Refused
	if !errors.As(err, &r) {
		t.Fatalf("got %v, want a refusal", err)
	}
	return r
}

// COLLECTOR_TOKEN is read-only, and the kept token can write: unsetting it is
// a fix an agent can take alone.
func TestLimitsReadOnlyKeptCan(t *testing.T) {
	srv := limitsServer(t, map[string]string{"Bearer cltp_env": readAll, "Bearer cltp_kept": writeAll})
	a := limitsApp(t, srv.URL, "kept")
	r := refusal(t, a.limits(t.Context(), &api.Error{Status: http.StatusForbidden, Code: "read_only"}))
	want := core.Refused{Limit: core.ReadOnly, Env: "COLLECTOR_TOKEN", FromEnv: true, KeptCan: true, Settings: srv.URL + "/users/settings"}
	if r.Limit != want.Limit || r.Env != want.Env || !r.FromEnv || !r.KeptCan || r.Settings != want.Settings {
		t.Errorf("got %+v, want %+v", *r, want)
	}
}

// The kept token is read-only too: unsetting COLLECTOR_TOKEN wouldn't help.
func TestLimitsReadOnlyKeptCant(t *testing.T) {
	srv := limitsServer(t, map[string]string{"Bearer cltp_env": readAll, "Bearer cltp_kept": readAll})
	a := limitsApp(t, srv.URL, "kept")
	if r := refusal(t, a.limits(t.Context(), &api.Error{Status: http.StatusForbidden, Code: "read_only"})); r.KeptCan {
		t.Error("KeptCan with a read-only kept token")
	}
}

// A 404 for an organization the token isn't narrowed to says so; one for
// the organization it is narrowed to is a plain not found.
func TestLimitsOtherOrg(t *testing.T) {
	srv := limitsServer(t, map[string]string{"Bearer cltp_env": readAcme, "Bearer cltp_kept": writeAll})
	a := limitsApp(t, srv.URL, "kept")
	a.org = "globex"
	notFound := &api.Error{Status: http.StatusNotFound, Code: "not_found"}
	r := refusal(t, a.limits(t.Context(), notFound))
	if r.Limit != core.OtherOrg || r.Org != "acme" || !r.KeptCan {
		t.Errorf("got %+v", *r)
	}
	if code, _ := classify(a.limits(t.Context(), notFound)); code != exit.Auth {
		t.Errorf("exit = %d, want %d", code, exit.Auth)
	}

	a = limitsApp(t, srv.URL, "")
	a.org = "acme"
	if err := a.limits(t.Context(), notFound); errors.As(err, new(*core.Refused)) {
		t.Errorf("got %v, want the 404 as is", err)
	}
}

// Without an organization, or Collector unreachable for the check, a 404
// stays as it was.
func TestLimitsNotFoundUnchecked(t *testing.T) {
	a := limitsApp(t, "http://127.0.0.1:1", "")
	notFound := &api.Error{Status: http.StatusNotFound, Code: "not_found"}
	if err := a.limits(t.Context(), notFound); errors.As(err, new(*core.Refused)) {
		t.Errorf("no org: got %v", err)
	}
	a.org = "globex"
	if err := a.limits(t.Context(), notFound); errors.As(err, new(*core.Refused)) {
		t.Errorf("unreachable: got %v", err)
	}
}

const readAgent = `{"name":"claude","access":"read","organization":null,"agent":true}`

// An agent's token gets the person's fixes worded for an agent to ask.
func TestLimitsAgentToken(t *testing.T) {
	srv := limitsServer(t, map[string]string{"Bearer cltp_env": readAgent})
	a := limitsApp(t, srv.URL, "")
	r := refusal(t, a.limits(t.Context(), &api.Error{Status: http.StatusForbidden, Code: "read_only"}))
	if !r.Agent {
		t.Error("Agent false for an agent's token")
	}
	var e *exit.Err
	if !errors.As(a.toExit(r), &e) || !e.Agent {
		t.Errorf("toExit = %+v, want Agent", e)
	}
}

// Collector unreachable for the check: the fixes still come, for a person.
func TestLimitsAgentTokenUnreachable(t *testing.T) {
	a := limitsApp(t, "http://127.0.0.1:1", "")
	if r := refusal(t, a.limits(t.Context(), &api.Error{Status: http.StatusForbidden, Code: "read_only"})); r.Agent {
		t.Error("Agent true without an answer")
	}
}

// The organization check and the agent check share one GET /me.
func TestLimitsAsksMeOnce(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":"UsrAda7Kq2Xp","email":"ada@example.com"},"organizations":[],"token":{"name":"claude","access":"read","organization":"acme","agent":true}}`))
	}))
	t.Cleanup(srv.Close)
	a := limitsApp(t, srv.URL, "")
	a.org = "globex"
	r := refusal(t, a.limits(t.Context(), &api.Error{Status: http.StatusNotFound, Code: "not_found"}))
	if r.Limit != core.OtherOrg || !r.Agent {
		t.Errorf("got %+v", *r)
	}
	if got := n.Load(); got != 1 {
		t.Errorf("%d requests to Collector, want 1", got)
	}
}

// The answer is the token's: once a renewal swaps the token mid-run, the
// next check asks again rather than reuse the old token's answer.
func TestSessionMeFollowsTheToken(t *testing.T) {
	srv := limitsServer(t, map[string]string{"Bearer cltp_old": readAll, "Bearer cltp_new": readAgent})
	a := newTestApp(Env{})
	a.session = &session{url: srv.URL}
	a.session.token = "cltp_old"
	if me, ok := a.sessionMe(t.Context()); !ok || me.Token.Agent {
		t.Fatalf("old token: %+v, %v", me, ok)
	}
	a.session = &session{url: srv.URL}
	a.session.token = "cltp_new"
	if me, ok := a.sessionMe(t.Context()); !ok || !me.Token.Agent {
		t.Errorf("new token: %+v, %v; want the new token's answer", me, ok)
	}
}
