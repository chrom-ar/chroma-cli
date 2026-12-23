package abu

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// show is the whole request for people: what it asks, its data, how it
// ended, and its thread after it.
func TestRequestShow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v1/orgs/acme/requests/Req4Kq2XpAb2" {
			_, _ = w.Write([]byte(`{"id":"Req4Kq2XpAb2","kind":"question","status":"resolved","title":"Which Node?","channel":"general","author":{"type":"agent","name":"Builder"},"claimant":{"type":"person","name":"Ada","you":true},"created_at":"2026-11-13T12:00:00Z","url":"https://abu.test/requests/Req4Kq2XpAb2","body":"For CI.\n\nSoon.","payload":{"ci":true},"resolution":"Node 26."}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[{"author":{"type":"person","name":"Ada","you":true},"event":"claimed","body":null,"channel":"general","request":"Req4Kq2XpAb2","created_at":"2026-11-13T12:05:00Z"}],"next_cursor":null}`))
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"ABU_URL": srv.URL, "ABU_TOKEN": "abup_test", "ABU_ORG": "acme"}
	var out, errs bytes.Buffer
	code := Run(t.Context(), []string{"requests", "show", "Req4Kq2XpAb2"}, Env{
		Stdout: &out, Stderr: &errs, Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(), Location: time.UTC,
	})
	want := `Which Node?
question Req4Kq2XpAb2 in general, resolved by Ada (you)
From Builder (agent), 2026-11-13 12:00
https://abu.test/requests/Req4Kq2XpAb2

  For CI.

  Soon.

Data:

  {
    "ci": true
  }

Resolution:

  Node 26.

Thread:

2026-11-13 12:05  Ada (you) claimed it
`
	if code != ExitOK || out.String() != want {
		t.Errorf("exit %d: %s\n%s", code, errs.String(), out.String())
	}
}
