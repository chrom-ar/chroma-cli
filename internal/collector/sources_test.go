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
	heard := api.SourceRegion{Region: "us-east-1", LastSeenAt: &last}
	quiet := func(name string) api.SourceRegion {
		return api.SourceRegion{Region: name, LastSeenAt: &last, Quiet: true}
	}
	for _, tt := range []struct {
		s    api.Source
		want string
	}{
		{api.Source{}, "waiting"},
		{api.Source{LastEventAt: &last}, "receiving · 5m ago"},
		{api.Source{LastEventAt: &last, Refused: &api.Refusal{Count: 3, Reason: "over_budget", At: last}}, "refusing: over budget (3, 5m ago)"},
		// AWS: its regions report by themselves, before any event comes.
		{api.Source{Regions: []api.SourceRegion{heard}}, "1 region, no events yet (is CloudTrail on?)"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{heard, heard}}, "receiving · 5m ago · 2 regions"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{quiet("eu-west-1"), heard}},
			"receiving · 5m ago · 2 regions, eu-west-1 quiet since 5m ago"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{quiet("a"), quiet("b"), quiet("c"), quiet("d"), quiet("e")}},
			"receiving · 5m ago · 5 regions, a quiet since 5m ago, b quiet since 5m ago, c quiet since 5m ago and 2 more quiet"},
		{api.Source{Regions: []api.SourceRegion{{Region: "a", Quiet: true}}}, "1 region, no events yet (is CloudTrail on?), a quiet"},
	} {
		if got := sourceStatus(tt.s, now); got != tt.want {
			t.Errorf("sourceStatus(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}
