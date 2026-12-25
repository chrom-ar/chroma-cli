package collector

import "testing"

// Collector stops counting at 1,000; no count is a role that can't read
// issues, not zero of them.
func TestUnresolvedText(t *testing.T) {
	n := func(i int) *int { return &i }
	for _, tt := range []struct {
		count *int
		want  string
	}{{nil, ""}, {n(0), "0"}, {n(999), "999"}, {n(1000), "1,000+"}} {
		if got := unresolvedText(tt.count); got != tt.want {
			t.Errorf("unresolvedText = %q, want %q", got, tt.want)
		}
	}
}
