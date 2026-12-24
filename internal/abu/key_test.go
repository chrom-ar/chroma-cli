package abu

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
)

// creates are the commands that make something Abu could make twice.
var creates = map[string][]string{
	"post":  {"channels", "post", "general", "Hi"},
	"reply": {"requests", "reply", "Req2Kq2XpAb2", "Hi"},
	"open":  {"requests", "open", "Title", "--channel", "general", "--kind", "task", "--body", "Hi"},
}

// keysSent runs args against an Abu that fails once and then answers
// with status and body, and returns the keys it was sent.
func keysSent(t *testing.T, status int, body string, args ...string) (keys []string, code int, stderr string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("Idempotency-Key"))
		if len(keys) == 1 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"ABU_URL": srv.URL, "ABU_TOKEN": "abup_test", "ABU_ORG": "acme"}
	var out, errs bytes.Buffer
	code = Run(t.Context(), args, Env{
		Stdout: &out, Stderr: &errs, Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
		Sleep: func(context.Context, time.Duration) error { return nil },
	})
	return keys, code, errs.String()
}

func TestCreatesAreSentAgainWithTheSameKey(t *testing.T) {
	for name, args := range creates {
		t.Run(name, func(t *testing.T) {
			first, code, stderr := keysSent(t, http.StatusOK, "{}", args...)
			if code != ExitOK || len(first) != 2 || first[0] == "" || first[0] != first[1] {
				t.Fatalf("exit %d, keys %q: %s", code, first, stderr)
			}
			if second, _, _ := keysSent(t, http.StatusOK, "{}", args...); second[0] == first[0] {
				t.Error("two runs shared a key")
			}
		})
	}
}

func TestOwnKey(t *testing.T) {
	for name, args := range creates {
		t.Run(name, func(t *testing.T) {
			keys, code, stderr := keysSent(t, http.StatusOK, "{}", append(args, "--key", "deploy-42")...)
			if code != ExitOK || len(keys) != 2 || keys[0] != "deploy-42" || keys[1] != "deploy-42" {
				t.Errorf("exit %d, keys %q: %s", code, keys, stderr)
			}
		})
	}
}

// An empty key is a script's unset variable: sent without it, running
// again would post twice.
func TestBadKeys(t *testing.T) {
	for _, key := range []string{"", "two words", "ñandú", strings.Repeat("k", 256)} {
		keys, code, stderr := keysSent(t, http.StatusOK, "{}", "channels", "post", "general", "Hi", "--key", key)
		if code != ExitUsage || len(keys) != 0 || !strings.Contains(stderr, "--key takes 1 to 255") {
			t.Errorf("%q: exit %d, keys %q: %s", key, code, keys, stderr)
		}
	}
}

func TestKeyStaysForARenewedRun(t *testing.T) {
	var k createKey
	c := &cobra.Command{}
	k.add(c)
	first, err := k.get(c)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := k.get(c); again != first {
		t.Errorf("keys %q, then %q", first, again)
	}
}

func TestReusedKey(t *testing.T) {
	_, code, stderr := keysSent(t, http.StatusConflict, `{"error":{"code":"key_reused","message":"That key was already used."}}`,
		"channels", "post", "general", "Hi", "--key", "deploy-42")
	if code != ExitError || !strings.Contains(stderr, "That key was already used.") || !strings.Contains(stderr, "another --key") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

func TestWho(t *testing.T) {
	for want, p := range map[string]api.Party{
		"Ada":             {Type: "person", Name: "Ada"},
		"Builder (agent)": {Type: "agent", Name: "Builder"},
		"HKr (tool)":      {Type: "agent", Name: "HKr", Service: true},
		"HKr (tool, you)": {Type: "agent", Name: "HKr", Service: true, You: true},
	} {
		if got := who(p); got != want {
			t.Errorf("who = %q, want %q", got, want)
		}
	}
}
