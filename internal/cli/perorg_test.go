package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/abu"
	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/auth/authtest"
	"github.com/chrom-ar/chroma-cli/internal/core"
)

// abuAt is Abu at a test's URL.
type abuAt struct {
	abu.Product
	url string
}

func (p abuAt) URL(*core.Runtime, string) (string, error) { return p.url, nil }

// agentsAbu is an Abu whose sign-in is an agent's in orgs: with several,
// the exchange wants one named, and each gets its own token.
type agentsAbu struct {
	url     string
	mu      sync.Mutex
	orgs    []string
	revoked []string
}

func newAgentsAbu(t *testing.T, issuer string, orgs ...string) *agentsAbu {
	t.Helper()
	b := &agentsAbu{orgs: orgs}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		defer b.mu.Unlock()
		answer := func(status int, v any) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(v)
		}
		org := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer abup_test_")
		switch r.Method + " " + r.URL.Path {
		case "GET /.well-known/chroma-auth":
			answer(200, map[string]string{"issuer": issuer, "client_id": "chroma"})
		case "POST /api/v1/login/exchange":
			var body struct {
				Organization string `json:"organization"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if len(b.orgs) == 1 {
				body.Organization = b.orgs[0]
			}
			switch {
			case body.Organization == "":
				var list []map[string]string
				for _, o := range b.orgs {
					list = append(list, map[string]string{"slug": o, "name": o})
				}
				answer(400, map[string]any{"error": "organization_required", "error_description": "Pick one.", "organizations": list})
			case !slices.Contains(b.orgs, body.Organization):
				answer(400, map[string]string{"error": "invalid_target"})
			default:
				answer(200, map[string]any{"access_token": "abup_test_" + body.Organization, "user": map[string]string{"email": "ada@example.com"}})
			}
		case "GET /api/v1/me":
			answer(200, map[string]any{
				"actor": map[string]string{"type": "agent", "name": "Builder"}, "user": map[string]string{"email": "ada@example.com"},
				"token":         map[string]any{"name": "Builder", "access": "write", "agent": true, "organization": org},
				"organizations": []map[string]string{{"slug": org, "name": org, "role": "agent"}},
			})
		case "DELETE /api/v1/me/token":
			b.revoked = append(b.revoked, org)
			w.WriteHeader(http.StatusNoContent)
		case "GET /api/v1/orgs/" + org + "/channels":
			answer(200, map[string]any{"data": []any{}, "next_cursor": nil})
		default:
			t.Errorf("unexpected %s %s as %q", r.Method, r.URL.Path, org)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	b.url = srv.URL
	return b
}

func agentMachine(t *testing.T, orgs ...string) (*machine, *agentsAbu) {
	t.Helper()
	m := newMachine(t, authtest.Options{Polls: []string{"ok"}, Resources: []string{"abu"}})
	b := newAgentsAbu(t, m.issuer.URL(), orgs...)
	m.products = []core.Product{abuAt{url: b.url}}
	m.abuURL = b.url
	return m, b
}

func (m *machine) mustRun(args ...string) (stdout, stderr string) {
	m.t.Helper()
	code, stdout, stderr := m.runOut(m.t.Context(), args...)
	if code != 0 {
		m.t.Fatalf("chroma %s: exit %d: %s", strings.Join(args, " "), code, stderr)
	}
	return stdout, stderr
}

func (m *machine) has(url, org string) bool {
	_, err := m.tokens().Get(auth.Key{Product: "abu", URL: url, Org: org})
	return err == nil
}

// An agent's sign-in to several organizations keeps a token for each one
// it's used in, all from one approval.
func TestAgentPicksAnOrganization(t *testing.T) {
	m, b := agentMachine(t, "acme", "beta")
	out, errs := m.mustRun("login", "--agent", "--no-browser")
	if !strings.Contains(out, "Signed in to Abu at "+b.url) || !strings.Contains(errs, "acme, beta") || !strings.Contains(errs, "Pick one with --org") {
		t.Errorf("login: %q, %q", out, errs)
	}
	if _, errs = m.mustRun("whoami"); !strings.Contains(errs, "acme, beta") {
		t.Errorf("whoami: %q", errs)
	}
	code, _, errs := m.runOut(t.Context(), "abu", "channels", "list")
	if code != 2 || !strings.Contains(errs, "acme, beta") || !strings.Contains(errs, "pick one with --org") {
		t.Errorf("no organization: exit %d, %q", code, errs)
	}
	if code, _, errs = m.runOut(t.Context(), "abu", "channels", "list", "--org", "gamma"); code != 2 || !strings.Contains(errs, "doesn't reach gamma") {
		t.Errorf("another organization: exit %d, %q", code, errs)
	}
	m.mustRun("abu", "channels", "list", "--org", "acme")
	m.mustRun("abu", "use", "beta")
	m.mustRun("abu", "channels", "list")
	if !m.has(b.url, "acme") || !m.has(b.url, "beta") || m.has(b.url, "") {
		t.Error("want a token for acme and one for beta")
	}
	if out, _ = m.mustRun("whoami"); !strings.Contains(out, "Acts as Builder") || !strings.Contains(out, "only beta") {
		t.Errorf("whoami: %q", out)
	}
	m.mustRun("logout")
	if slices.Sort(b.revoked); !slices.Equal(b.revoked, []string{"acme", "beta"}) || m.has(b.url, "acme") || m.has(b.url, "beta") {
		t.Errorf("logout revoked %v", b.revoked)
	}
}

// A new sign-in never goes on with the last one's tokens.
func TestNewSignInDropsTheLastOnesTokens(t *testing.T) {
	m, b := agentMachine(t, "acme", "beta")
	m.mustRun("login", "--no-browser")
	m.mustRun("abu", "channels", "list", "--org", "acme")

	b.orgs = []string{"gamma"}
	m.mustRun("login", "--no-browser")
	if m.has(b.url, "acme") || !m.has(b.url, "") {
		t.Error("want the token for gamma alone")
	}

	b.orgs = []string{"acme", "beta"}
	m.mustRun("login", "--no-browser")
	if m.has(b.url, "") {
		t.Error("the last sign-in's token was kept")
	}
	if !slices.Equal(b.revoked, []string{"acme", "gamma"}) {
		t.Errorf("revoked %v", b.revoked)
	}
}
