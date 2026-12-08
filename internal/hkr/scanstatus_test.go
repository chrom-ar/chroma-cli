package hkr

import (
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// A stop or wind-down asked of a scan stays recorded after it ends:
// an ended scan is only what it ended as.
func TestScanStatusStopRequests(t *testing.T) {
	a := newTestApp(Env{})
	for _, c := range []struct {
		scan api.Scan
		want string
	}{
		{api.Scan{Status: "running", Stopping: true}, "running, stopping"},
		{api.Scan{Status: "running", WindingDown: true}, "running, winding down"},
		{api.Scan{Status: "cancelled", Stopping: true}, "cancelled"},
		{api.Scan{Status: "completed", WindingDown: true}, "completed"},
		{api.Scan{Status: "failed", Stopping: true, WindingDown: true}, "failed"},
	} {
		if got := a.scanStatus(&c.scan); got != c.want {
			t.Errorf("%+v: scanStatus = %q, want %q", c.scan, got, c.want)
		}
	}
}
