package apitest

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Every fixture parses, names a request under /api, and never holds
// anything that looks like a real token.
func TestFixturesAreWellFormed(t *testing.T) {
	names := Names()
	if len(names) == 0 {
		t.Fatal("no fixtures")
	}
	for _, n := range names {
		f := Load(t, n)
		served := strings.HasPrefix(f.Request.Path, "/api/") || strings.HasPrefix(f.Request.Path, "/.well-known/")
		if f.Request.Method == "" || !served {
			t.Errorf("%s: bad request %s %s", n, f.Request.Method, f.Request.Path)
		}
		if f.Response.Status == 0 {
			t.Errorf("%s: no status", n)
		}
		b, _ := json.Marshal(f)
		for _, prefix := range []string{"cltp_", "cltu_", "clts_"} {
			for _, part := range strings.Split(string(b), prefix)[1:] {
				if !strings.HasPrefix(part, "test") {
					t.Errorf("%s: a %s value that isn't an obvious fake", n, prefix)
				}
			}
		}
	}
}

func TestServerAnswersInOrderAndRepeatsTheLast(t *testing.T) {
	s := NewServer(t, "login.exchange.replayed", "login.exchange.ok")
	body := `{"grant_type":"urn:ietf:params:oauth:grant-type:token-exchange","subject_token":"auth_access_token_test",` +
		`"subject_token_type":"urn:ietf:params:oauth:token-type:access_token"}`
	for _, want := range []int{400, 200, 200} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.URL+"/api/v1/login/exchange", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("status = %d, want %d", resp.StatusCode, want)
		}
	}
}

func TestServerRewritesTheRecordedOrigin(t *testing.T) {
	s := NewServer(t, "project.get.ok")
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+"/api/v1/orgs/acme/projects/shop", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(b), recordedOrigin) || !strings.Contains(string(b), s.URL+"/o/acme/p/shop") {
		t.Errorf("body = %s", b)
	}
}

func TestServerRewritesAnswers(t *testing.T) {
	s := NewServer(t, "chroma_auth.discovery.ok")
	s.Rewrite("http://auth.test", "http://127.0.0.1:4000")
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+"/.well-known/chroma-auth", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(b), `"issuer": "http://127.0.0.1:4000"`) {
		t.Errorf("body = %s", b)
	}
}
