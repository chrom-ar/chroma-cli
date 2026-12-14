package main

import (
	"runtime/debug"
	"testing"
)

// go install stamps no ldflags, only the module's version: chroma
// reads it there, so chroma update knows what it is.
func TestReleaseVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	for _, tt := range []struct {
		name, stamped string
		info          func() (*debug.BuildInfo, bool)
		want          string
	}{
		{"stamped", "0.8.10", info("v0.8.9"), "0.8.10"},
		{"go install", "dev", info("v0.8.10"), "0.8.10"},
		{"built from a checkout", "dev", info("(devel)"), "dev"},
		{"pseudo-version", "dev", info("v0.8.11-0.20261214120000-abcdef123456"), "dev"},
		{"no build info", "dev", none, "dev"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := releaseVersion(tt.stamped, tt.info); got != tt.want {
				t.Errorf("releaseVersion = %q, want %q", got, tt.want)
			}
		})
	}
}
