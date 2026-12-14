// Package update tells people, at most once a day, when a newer chroma has
// been released, and how to upgrade it. It runs nothing itself.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// LatestURL is where the latest release is asked for.
const LatestURL = "https://github.com/chrom-ar/chroma-cli/releases/latest"

const (
	interval = 24 * time.Hour
	retry    = time.Hour // After a failed check.
	timeout  = 2 * time.Second
)

// Checker checks for a newer release than Current.
type Checker struct {
	Current   string // This binary's version, e.g. 1.2.0.
	StatePath string // Where the last check is remembered.
	URL       string
	HTTP      *http.Client
	Now       func() time.Time
}

type state struct {
	CheckedAt  time.Time `json:"checked_at"`
	FailedAt   time.Time `json:"failed_at"` // The last check, when it failed.
	Latest     string    `json:"latest"`
	NotifiedAt time.Time `json:"notified_at"`
	Notified   string    `json:"notified"` // The release NotifiedAt announced.
}

// due says whether it's time to ask again: a day after an answer, an
// hour after a failure, so one bad moment doesn't hide a release a day.
func (st state) due(now time.Time) bool {
	if st.FailedAt.After(st.CheckedAt) {
		return now.Sub(st.FailedAt) >= retry
	}
	return now.Sub(st.CheckedAt) >= interval
}

// Notice returns a line to show when a newer release exists, or "". It
// asks the network at most once a day (an hour after a failure), says so
// once for each new release and then at most once a day, and is silent
// on any failure.
func (c *Checker) Notice(ctx context.Context) string {
	if _, ok := parse(c.Current); !ok {
		return "" // A development build.
	}
	now := c.Now()
	st := c.load()
	if st.due(now) {
		if latest, err := c.fetch(ctx); err == nil {
			st.CheckedAt, st.Latest = now, latest
		} else {
			st.FailedAt = now
		}
	}
	notice := ""
	if newer(st.Latest, c.Current) && (st.Latest != st.Notified || now.Sub(st.NotifiedAt) >= interval) {
		st.NotifiedAt, st.Notified = now, st.Latest
		notice = fmt.Sprintf("A new version of chroma is available: %s (you have %s).",
			strings.TrimPrefix(st.Latest, "v"), c.Current)
	}
	c.save(st)
	return notice
}

// Latest asks for the latest release now, whatever the last check was,
// remembers it for Notice, and returns its version without the "v".
func (c *Checker) Latest(ctx context.Context) (string, error) {
	tag, err := c.fetch(ctx)
	if err != nil {
		return "", err
	}
	st := c.load()
	st.CheckedAt, st.Latest = c.Now(), tag
	c.save(st)
	return strings.TrimPrefix(tag, "v"), nil
}

// IsRelease reports whether v is a release's version, not a development
// build's.
func IsRelease(v string) bool {
	_, ok := parse(v)
	return ok
}

// Newer reports whether version a is a release newer than b.
func Newer(a, b string) bool { return newer(a, b) }

// fetch reads the latest release's tag from where GitHub's latest
// release page redirects (…/releases/tag/v1.2.3). That page isn't under
// GitHub's API limit of 60 requests an hour for clients not signed in,
// which a shared office address runs out of.
func (c *Checker) fetch(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, c.URL, nil)
	if err != nil {
		return "", err
	}
	h := *c.HTTP
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := h.Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	loc, err := resp.Location()
	if err != nil {
		return "", err
	}
	dir, tag := path.Split(loc.Path)
	if !strings.HasSuffix(dir, "/releases/tag/") || tag == "" {
		return "", fmt.Errorf("unexpected redirect to %s", loc.Redacted())
	}
	return tag, nil
}

func (c *Checker) load() state {
	var st state
	if b, err := os.ReadFile(c.StatePath); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (c *Checker) save(st state) {
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(c.StatePath), 0o700) == nil {
		_ = os.WriteFile(c.StatePath, b, 0o600)
	}
}

// newer reports whether version a is a release newer than b. Anything
// that is not a plain x.y.z release (a pre-release, garbage) is never
// newer.
func newer(a, b string) bool {
	va, ok1 := parse(a)
	vb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range va {
		if va[i] != vb[i] {
			return va[i] > vb[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
