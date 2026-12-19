package collector

import (
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
)

// A source says whether events arrive: none yet, the last one, or why
// Collector refuses them.
func TestSourceStatus(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC)
	last := "2026-11-13T12:00:00Z"
	for _, tt := range []struct {
		s    api.Source
		want string
	}{
		{api.Source{}, "waiting"},
		{api.Source{LastEventAt: &last}, "receiving · 5m ago"},
		{api.Source{LastEventAt: &last, Refused: &api.Refusal{Count: 3, Reason: "over_budget", At: last}}, "refusing: over budget (3, 5m ago)"},
	} {
		if got := sourceStatus(tt.s, now); got != tt.want {
			t.Errorf("sourceStatus(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}
