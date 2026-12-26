package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/collector/api/apitest"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// A rule turns on only once the person says yes at the prompt.
func TestThreatRulesAddAsksFirst(t *testing.T) {
	for _, tt := range []struct {
		answer string
		code   int
		posted bool
	}{
		{"y\n", exit.OK, true},
		{"\n", exit.Error, false},
	} {
		t.Run(strings.TrimSpace(tt.answer), func(t *testing.T) {
			srv := apitest.NewServer(t, "threat-rules.check.ok", "threat-rules.create.ok")
			vars := map[string]string{ //nolint:gosec // A fixture's fake token.
				"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test_token_laptop",
				"COLLECTOR_ORG": "acme", "COLLECTOR_PROJECT": "shop",
			}
			var stdout, stderr bytes.Buffer
			env := Env{
				Stdout:          &stdout,
				Stderr:          &stderr,
				Stdin:           strings.NewReader(tt.answer),
				StdinIsTerminal: true,
				Getenv:          func(k string) string { return vars[k] },
				ConfigDir:       t.TempDir(),
			}
			code := Run(context.Background(), []string{"threat-rules", "add", "Two or more failed sign-ins for one account in 5 minutes"}, env)
			if code != tt.code {
				t.Fatalf("exit code = %d, want %d; stderr: %s", code, tt.code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "Turn it on? [y/N, or type a change] ") {
				t.Errorf("stderr = %q, want the question", stderr.String())
			}
			posted := false
			for _, r := range srv.Requests() {
				if r.Method == http.MethodPost && strings.HasSuffix(r.Path, "/threat-rules") {
					posted = true
				}
			}
			if posted != tt.posted {
				t.Errorf("turned on = %v, want %v", posted, tt.posted)
			}
			if tt.posted && !strings.Contains(stdout.String(), "On: r-Rgx7Kq2XpAb2") {
				t.Errorf("stdout = %q", stdout.String())
			}
		})
	}
}

// Words typed at the prompt go back to Collector with the last check's
// token, and what turns on is the newest version.
func TestThreatRulesAddTakesChangesAtThePrompt(t *testing.T) {
	var bodies []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/threat-rules/check") && body["token"] == "":
			_, _ = io.WriteString(w, `{"status":"ok","text":"2 or more.","sentence":"At 2 or more.","preview":null,"messages":1,"token":"t1"}`)
		case strings.HasSuffix(r.URL.Path, "/threat-rules/check"):
			_, _ = io.WriteString(w, `{"status":"ok","text":"30 or more.","sentence":"At 30 or more.","preview":null,"messages":2,"token":"t2"}`)
		default:
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"ref":"r-1","name":"Thirty"}`)
		}
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{ //nolint:gosec // A fake token.
		"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test_token_laptop",
		"COLLECTOR_ORG": "acme", "COLLECTOR_PROJECT": "shop",
	}
	var stdout, stderr bytes.Buffer
	env := Env{
		Stdout: &stdout, Stderr: &stderr,
		Stdin:           strings.NewReader("Make it 30\ny\n"),
		StdinIsTerminal: true,
		Getenv:          func(k string) string { return vars[k] },
		ConfigDir:       t.TempDir(),
	}
	if code := Run(context.Background(), []string{"threat-rules", "add", "Two or more"}, env); code != exit.OK {
		t.Fatalf("exit code = %d; stderr: %s", code, stderr.String())
	}
	want := []map[string]string{{"text": "Two or more"}, {"text": "Make it 30", "token": "t1"}, {"token": "t2"}}
	if len(bodies) != len(want) {
		t.Fatalf("requests = %v, want %v", bodies, want)
	}
	for i := range want {
		if !maps.Equal(bodies[i], want[i]) {
			t.Errorf("request %d = %v, want %v", i, bodies[i], want[i])
		}
	}
	if !strings.Contains(stdout.String(), "30 or more.") || !strings.HasSuffix(stdout.String(), "On: r-1 Thirty\n") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

// A flood gives hundreds of detections of what the firewall already
// stopped: the table folds them into a line, unless they're what was
// asked for. --json keeps every one.
func TestThreatsListFoldsTheFirewall(t *testing.T) {
	const probing = `{"id":"DetProbing","rule_key":"d:probing","rule_name":"Probing known paths","status":"open","severity":"medium","subject":{"ip":"203.0.113.9"},"fired_count":1,"last_seen_at":"2026-11-13T12:00:00Z"}`
	const stopped = `{"id":"DetStopped","rule_key":"d:firewall-stopped","rule_name":"Stopped by the firewall","status":"open","severity":"low","subject":{"ip":"203.0.113.10"},"fired_count":1,"last_seen_at":"2026-11-13T12:00:00Z"}`
	for name, tt := range map[string]struct {
		data     []string
		args     []string
		has, not []string
	}{
		"among others": {
			[]string{stopped, probing, stopped}, nil,
			[]string{"DetProbing", "\nThe firewall stopped 2 IPs, left out here: chroma collector threats list --rule d-firewall-stopped\n"},
			[]string{"DetStopped"},
		},
		"alone": {
			[]string{stopped}, []string{"--status", "resolved"},
			[]string{"The firewall stopped 1 IP, left out here: chroma collector threats list --rule d-firewall-stopped --status resolved\n"},
			[]string{"DetStopped", "SEVERITY", "No resolved"},
		},
		"none":       {[]string{probing}, nil, []string{"DetProbing"}, []string{"firewall"}},
		"by rule":    {[]string{stopped}, []string{"--rule", "d-firewall-stopped"}, []string{"DetStopped"}, []string{"left out"}},
		"by pentest": {[]string{stopped}, []string{"--pentest", "Pnt7Kq2XpAb2"}, []string{"DetStopped"}, []string{"left out"}},
		"json":       {[]string{stopped}, []string{"--json"}, []string{"DetStopped"}, []string{"left out"}},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"data":[`+strings.Join(tt.data, ",")+`],"next_cursor":null}`)
			}))
			t.Cleanup(srv.Close)
			vars := map[string]string{"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test", "COLLECTOR_ORG": "acme", "COLLECTOR_PROJECT": "shop"}
			var stdout, stderr bytes.Buffer
			code := Run(t.Context(), append([]string{"threats", "list"}, tt.args...), Env{
				Stdout: &stdout, Stderr: &stderr, Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
			})
			if code != exit.OK {
				t.Fatalf("exit %d: %s", code, stderr.String())
			}
			for _, s := range tt.has {
				if !strings.Contains(stdout.String(), s) {
					t.Errorf("no %q in %q", s, stdout.String())
				}
			}
			for _, s := range tt.not {
				if strings.Contains(stdout.String(), s) {
					t.Errorf("%q in %q", s, stdout.String())
				}
			}
		})
	}
}
