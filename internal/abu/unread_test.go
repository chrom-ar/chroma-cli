package abu

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func listed(t *testing.T, answer, what string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"ABU_URL": srv.URL, "ABU_TOKEN": "abup_test", "ABU_ORG": "acme"}
	var out, errs bytes.Buffer
	code := Run(t.Context(), []string{what, "list"}, Env{
		Stdout: &out, Stderr: &errs, Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
		Now: func() time.Time { return time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC) },
	})
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errs.String())
	}
	return out.String()
}

func TestChannelsUnread(t *testing.T) {
	got := listed(t, `{"data":[{"slug":"general","name":"General","topic":null,"unread":0},{"slug":"infra","name":"Infra","topic":"Servers","unread":2}],"next_cursor":null}`, "channels")
	want := "SLUG     NAME     UNREAD  TOPIC\n" +
		"general  General\n" +
		"infra    Infra    2       Servers\n"
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}

func TestRequestsUnread(t *testing.T) {
	request := `{"id":"R","status":"open","kind":"task","channel":"infra","title":"T","author":{"name":"Ada"},"created_at":"2026-11-13T12:00:00Z","unread":`
	got := listed(t, `{"data":[`+request+`true},`+request+`false}],"next_cursor":null}`, "requests")
	want := "ID  STATUS  KIND  CHANNEL  TITLE  FROM  CLAIMED BY  OPENED  UNREAD\n" +
		"R   open    task  infra    T      Ada               5m ago  yes\n" +
		"R   open    task  infra    T      Ada               5m ago\n"
	if diff := cmp.Diff(want, got); diff != "" {
		t.Error(diff)
	}
}

// An Abu from before unread doesn't send it: no column, rather than one
// that says nothing is.
func TestNoUnreadFromAbu(t *testing.T) {
	if got, want := listed(t, `{"data":[{"slug":"infra","name":"Infra","topic":"Servers"}],"next_cursor":null}`, "channels"),
		"SLUG   NAME   TOPIC\ninfra  Infra  Servers\n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
