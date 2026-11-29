package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// server is GitHub's latest release page: a redirect to the tag's page.
func server(t *testing.T, tag string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Location", "https://github.com/chrom-ar/chroma-cli/releases/tag/"+tag)
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

func checker(t *testing.T, srv *httptest.Server, current string, now *time.Time) *Checker {
	t.Helper()
	return &Checker{
		Current:   current,
		StatePath: filepath.Join(t.TempDir(), "chroma", "update.json"),
		URL:       srv.URL,
		HTTP:      srv.Client(),
		Now:       func() time.Time { return *now },
	}
}

func TestNoticeAtMostOnceADay(t *testing.T) {
	srv, calls := server(t, "v1.3.0")
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	c := checker(t, srv, "1.2.0", &now)

	n := c.Notice(context.Background())
	if !strings.Contains(n, "1.3.0") || !strings.Contains(n, "1.2.0") {
		t.Errorf("notice = %q, want both versions", n)
	}
	now = now.Add(time.Hour)
	if n := c.Notice(context.Background()); n != "" {
		t.Errorf("second notice the same day = %q", n)
	}
	if calls.Load() != 1 {
		t.Errorf("asked %d times in a day, want 1", calls.Load())
	}
	now = now.Add(24 * time.Hour)
	if n := c.Notice(context.Background()); n == "" {
		t.Error("no notice the next day")
	}
	if calls.Load() != 2 {
		t.Errorf("asked %d times over two days, want 2", calls.Load())
	}
}

func TestNoNoticeWhenCurrentOrNewer(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct{ current, latest string }{
		{"1.3.0", "v1.3.0"}, {"1.4.0", "v1.3.0"}, {"1.10.0", "v1.9.9"},
		{"dev", "v1.3.0"}, {"0.0.0-SNAPSHOT-8ab6322", "v1.3.0"}, {"1.2.0", "v2.0.0-rc.1"}, {"1.2.0", "garbage"},
	} {
		srv, _ := server(t, tc.latest)
		if n := checker(t, srv, tc.current, &now).Notice(context.Background()); n != "" {
			t.Errorf("current %s, latest %s: notice %q", tc.current, tc.latest, n)
		}
	}
}

func TestUnreachableIsSilent(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	c := &Checker{
		Current:   "1.2.0",
		StatePath: filepath.Join(t.TempDir(), "update.json"),
		URL:       "http://127.0.0.1:1",
		HTTP:      &http.Client{},
		Now:       func() time.Time { return now },
	}
	if n := c.Notice(context.Background()); n != "" {
		t.Errorf("notice = %q", n)
	}
}

func TestNewer(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"v1.3.0", "1.2.9", true},
		{"1.2.10", "1.2.9", true},
		{"2.0.0", "1.99.99", true},
		{"1.2.0", "1.2.0", false},
		{"1.2", "1.1.0", false}, // Not semver: never newer.
		{"v1.3.0-rc.1", "1.2.0", false},
	}
	for _, tt := range tests {
		if got := newer(tt.a, tt.b); got != tt.want {
			t.Errorf("newer(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

// A failed check (GitHub limiting, the network down) is tried again
// within the hour, not the next day.
func TestFailedCheckRetriesSoon(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Location", "https://github.com/chrom-ar/chroma-cli/releases/tag/v1.3.0")
		w.WriteHeader(http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	c := checker(t, srv, "1.2.0", &now)
	if n := c.Notice(t.Context()); n != "" {
		t.Errorf("notice after a failure = %q", n)
	}
	now = now.Add(59 * time.Minute)
	c.Notice(t.Context())
	if calls.Load() != 1 {
		t.Errorf("asked again after %d calls within the hour", calls.Load())
	}
	now = now.Add(time.Minute)
	if n := c.Notice(t.Context()); !strings.Contains(n, "1.3.0") {
		t.Errorf("an hour on: notice %q", n)
	}
}

// A release newer than the one announced is announced on the next run,
// even the same day.
func TestNewReleaseAnnouncedAtOnce(t *testing.T) {
	srv, _ := server(t, "v1.3.0")
	now := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	c := checker(t, srv, "1.2.0", &now)
	if n := c.Notice(t.Context()); !strings.Contains(n, "1.3.0") {
		t.Fatalf("notice = %q", n)
	}
	srv2, _ := server(t, "v1.4.0")
	c.URL, c.HTTP = srv2.URL, srv2.Client()
	now = now.Add(time.Hour)
	if _, err := c.Latest(t.Context()); err != nil { // chroma version asks now.
		t.Fatal(err)
	}
	if n := c.Notice(t.Context()); !strings.Contains(n, "1.4.0") {
		t.Errorf("after 1.4.0 came out: notice %q", n)
	}
}

// Only a redirect to a release's tag counts as an answer.
func TestFetchReadsTheRedirect(t *testing.T) {
	for name, tc := range map[string]struct {
		status   int
		location string
		want     string
	}{
		"tag":         {http.StatusFound, "https://github.com/chrom-ar/chroma-cli/releases/tag/v1.3.0", "v1.3.0"},
		"no redirect": {http.StatusOK, "", ""},
		"elsewhere":   {http.StatusFound, "https://github.com/login", ""},
		"limited":     {http.StatusTooManyRequests, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.location != "" {
					w.Header().Set("Location", tc.location)
				}
				w.WriteHeader(tc.status)
			}))
			t.Cleanup(srv.Close)
			now := time.Now()
			got, err := checker(t, srv, "1.2.0", &now).fetch(t.Context())
			if got != tc.want || (tc.want == "") != (err != nil) {
				t.Errorf("fetch = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
