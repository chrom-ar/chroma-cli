package collector

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
)

// At a terminal the URL is pasted at a prompt that doesn't echo it.
func TestReadURLAtATerminal(t *testing.T) {
	var stderr bytes.Buffer
	a := newTestApp(Env{
		Stderr: &stderr, StdinIsTerminal: true,
		ReadHidden: func() (string, error) { return "  https://hooks.slack.com/services/T0/B0/x \n", nil },
	})
	u, err := a.readURL("create", "slack")
	if err != nil {
		t.Fatal(err)
	}
	if u.Reveal() != "https://hooks.slack.com/services/T0/B0/x" {
		t.Errorf("url = %q", u.Reveal())
	}
	if got := stderr.String(); got != "Slack's incoming webhook URL (it won't show as you paste it): \n" {
		t.Errorf("prompt = %q", got)
	}
}

// Piped in, it's the first line; nothing at all is a usage mistake.
func TestReadURLFromStdin(t *testing.T) {
	a := newTestApp(Env{Stdin: strings.NewReader("https://hooks.example.com/collector\nignored\n")})
	u, err := a.readURL("create", "webhook")
	if err != nil || u.Reveal() != "https://hooks.example.com/collector" {
		t.Errorf("url = %q, %v", u.Reveal(), err)
	}
	a = newTestApp(Env{Stdin: strings.NewReader("\n")})
	var usage usageError
	if _, err := a.readURL("create", "webhook"); !errors.As(err, &usage) {
		t.Errorf("err = %v, want a usage error", err)
	}
}

// A destination is ok, failing since when and why, or off and why.
func TestDestinationStatus(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC)
	since, why := "2026-11-13T12:00:00Z", "HTTP 404"
	for _, tt := range []struct {
		s    api.DestinationStatus
		want string
	}{
		{api.DestinationStatus{State: "ok"}, "ok"},
		{api.DestinationStatus{State: "failing", Error: &why, Since: &since}, "failing since 5m ago: HTTP 404"},
		{api.DestinationStatus{State: "off", Error: &why, Since: &since}, "off: HTTP 404 (turn-on to retry)"},
	} {
		if got := destinationStatus(tt.s, now); got != tt.want {
			t.Errorf("destinationStatus(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}
