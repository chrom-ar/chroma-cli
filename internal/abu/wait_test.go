package abu

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const said = `{"data":[{"id":"Msg1Kq2XpAb2","author":{"type":"person","name":"Bob","you":false},"event":null,"body":"Hi\u001b[2J\nthere","channel":"general","request":null,"created_at":"2026-11-13T12:00:00Z"}],"cursor":"c-said","timed_out":false}`

func quiet(cursor string) string { return `{"data":[],"cursor":"` + cursor + `","timed_out":true}` }

// board answers each wait in turn, repeating the last, and moves the
// clock by as long as it held it.
type board struct {
	t       *testing.T
	answers []string // JSON, or a status to fail with.
	now     time.Time
	asked   []url.Values
	slept   []time.Duration
	cancel  context.CancelFunc // Called once every answer was given.
}

func (b *board) run(args ...string) (int, string, string) {
	b.t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/orgs/acme/activity" {
			b.t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		q := r.URL.Query()
		answer := b.answers[min(len(b.asked), len(b.answers)-1)]
		b.asked = append(b.asked, q)
		if len(b.asked) > 50 {
			b.t.Error("a busy loop")
			b.cancel()
		}
		if answer == "503" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		hold, _ := time.ParseDuration(q.Get("timeout") + "s")
		if strings.Contains(answer, `"data":[]`) {
			b.now = b.now.Add(hold)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(answer))
	}))
	b.t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(b.t.Context())
	b.cancel = cancel
	b.t.Cleanup(cancel)
	b.now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	vars := map[string]string{"ABU_URL": srv.URL, "ABU_TOKEN": "abup_test", "ABU_ORG": "acme"}
	var out, errs bytes.Buffer
	code := Run(ctx, append([]string{"wait"}, args...), Env{
		Stdout: &out, Stderr: &errs, Getenv: func(k string) string { return vars[k] }, ConfigDir: b.t.TempDir(),
		Now: func() time.Time { return b.now }, Location: time.UTC,
		Sleep: func(ctx context.Context, d time.Duration) error {
			b.slept = append(b.slept, d)
			b.now = b.now.Add(d)
			if len(b.asked) >= len(b.answers) && b.answers[len(b.answers)-1] != "503" {
				cancel()
			}
			return ctx.Err()
		},
	})
	return code, out.String(), errs.String()
}

// The first call only gets a cursor: every wait has one from then on, so
// an answer lost on the way skips nothing.
func TestWaitAsksUntilThereIsSomething(t *testing.T) {
	b := &board{t: t, answers: []string{quiet("c0"), quiet("c1"), said}}
	code, out, errs := b.run("--channel", "general")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	want := []string{"channels=general&timeout=0", "channels=general&cursor=c0&timeout=25", "channels=general&cursor=c1&timeout=25"}
	for i, q := range b.asked {
		if i >= len(want) || q.Encode() != want[i] {
			t.Errorf("call %d = %s", i, q.Encode())
		}
	}
	// A body can't move the cursor or pass for another message's heading.
	if !strings.HasPrefix(out, "2026-11-13 12:00  Bob in general\n  Hi") || strings.Contains(out, "\x1b") || !strings.Contains(out, "\n  there\n") {
		t.Errorf("stdout = %q", out)
	}
	if !strings.Contains(errs, "Go on from here: chroma abu wait --channel general --cursor c-said\n") {
		t.Errorf("stderr = %q", errs)
	}
}

func TestWaitGivesUp(t *testing.T) {
	for _, args := range [][]string{{"--timeout", "40s"}, {"--timeout", "40s", "--json"}} {
		b := &board{t: t, answers: []string{quiet("c0")}}
		code, out, errs := b.run(args...)
		if code != ExitOK || out != "" {
			t.Errorf("exit %d, stdout %q", code, out)
		}
		var holds []string
		for _, q := range b.asked {
			holds = append(holds, q.Get("timeout"))
		}
		if got := strings.Join(holds, " "); got != "0 25 15" {
			t.Errorf("held %s, want 0 25 15", got)
		}
		if !strings.Contains(errs, "--cursor c0") {
			t.Errorf("stderr = %q", errs)
		}
	}
}

// A deploy cuts waits short: it's asked again, with the same cursor.
func TestWaitGetsPastAnOutage(t *testing.T) {
	b := &board{t: t, answers: []string{quiet("c0"), "503", "503", "503", said}}
	code, out, errs := b.run()
	if code != ExitOK || !strings.Contains(out, "Bob") || !strings.Contains(errs, "trying again") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errs)
	}
	if got := b.asked[len(b.asked)-1].Get("cursor"); got != "c0" {
		t.Errorf("cursor = %q", got)
	}
}

func TestWaitOutageEndsWithTheTimeout(t *testing.T) {
	b := &board{t: t, answers: []string{quiet("c0"), "503"}}
	if code, _, errs := b.run("--timeout", "30s"); code != ExitError || !strings.Contains(errs, "error:") {
		t.Errorf("exit %d, stderr %q", code, errs)
	}
}

// Abu may end a wait early with nothing: asking again at once, over and
// over, would be a busy loop.
func TestWaitPausesAfterAnEarlyEnd(t *testing.T) {
	b := &board{t: t, answers: []string{quiet("c0"), `{"data": [],"cursor":"c1","timed_out":true}`}}
	code, _, _ := b.run()
	if len(b.slept) != 1 || b.slept[0] != minHold {
		t.Errorf("slept %v", b.slept)
	}
	if code != ExitError {
		t.Errorf("exit %d for an interruption", code)
	}
}

// Following prints each message as it comes, one JSON line each, and
// Ctrl-C ends it well.
func TestWaitFollow(t *testing.T) {
	b := &board{t: t, answers: []string{quiet("c0"), said, said, `{"data": [],"cursor":"c2","timed_out":true}`}}
	code, out, errs := b.run("--follow", "--json")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], `{"id":"Msg1Kq2XpAb2"`) {
		t.Errorf("stdout = %q", out)
	}
}
