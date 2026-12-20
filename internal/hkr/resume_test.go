package hkr

import "testing"

// A scan paused at its limit can't be resumed: the hint stops it and
// starts a new one with more of what ran out, or names both limits when
// HKr didn't say which.
func TestLimitHint(t *testing.T) {
	r := scanRef{arg: "shop.example.com", number: 3}
	stop := "stop it: chroma hkr scans stop shop.example.com 3; then raise the limit: chroma hkr scans start shop.example.com "
	for reason, want := range map[string]string{
		"spend_exceeded":    stop + "--max-spend <USD>",
		"cost_exceeded":     stop + "--max-spend <USD>",
		"duration_exceeded": stop + "--max-duration <time>",
		"":                  stop + "--max-spend <USD> or --max-duration <time>",
	} {
		if got := limitHint(r, reason); got != want {
			t.Errorf("limitHint(%q) = %q\nwant %q", reason, got, want)
		}
	}
}
