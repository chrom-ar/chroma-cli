package collector

import (
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
)

// Still refused after waiting as Collector asked: the organization is
// reading too much at once, often from several commands.
func TestRateLimitedHint(t *testing.T) {
	a := newTestApp(Env{})
	want := "Collector still asked to wait after several tries: run fewer commands against this organization at once, then try again"
	if got := a.hint(&api.Error{Status: 429, Code: "rate_limited"}); got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}
