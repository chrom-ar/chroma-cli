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
		for _, prefix := range []string{"abup_"} {
			for _, part := range strings.Split(string(b), prefix)[1:] {
				if !strings.HasPrefix(part, "test") {
					t.Errorf("%s: a %s value that isn't an obvious fake", n, prefix)
				}
			}
		}
	}
}

func get(t *testing.T, s *Server, path string) (int, string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, s.URL+path, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestServerAnswersInOrderAndRepeatsTheLast(t *testing.T) {
	s := NewServer(t, "me.unauthorized", "me.ok")
	for _, want := range []int{401, 200, 200} {
		if status, _ := get(t, s, "/api/v1/me"); status != want {
			t.Errorf("status = %d, want %d", status, want)
		}
	}
}

func TestServerRewritesTheRecordedOrigin(t *testing.T) {
	s := NewServer(t, "channels.get.ok")
	if _, body := get(t, s, "/api/v1/orgs/acme/channels/infra"); strings.Contains(body, recordedOrigin) || !strings.Contains(body, s.URL+"/c/infra") {
		t.Errorf("body = %s", body)
	}
}
