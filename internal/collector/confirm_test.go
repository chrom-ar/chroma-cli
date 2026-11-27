package collector

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/exit"
)

func TestConfirm(t *testing.T) {
	tests := []struct {
		name     string
		yes, tty bool
		answer   string
		want     int // exit code; 0 means go ahead
	}{
		{"--yes", true, false, "", exit.OK},
		{"no terminal", false, false, "y\n", exit.Usage},
		{"yes at a terminal", false, true, "y\n", exit.OK},
		{"YES at a terminal", false, true, " Yes \n", exit.OK},
		{"no at a terminal", false, true, "n\n", exit.Error},
		{"just enter", false, true, "\n", exit.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			a := newTestApp(Env{Stderr: &stderr, Stdin: strings.NewReader(tt.answer), StdinIsTerminal: tt.tty})
			err := a.confirm(tt.yes, "Remove bob?")
			if got := exitCode(err); got != tt.want {
				t.Errorf("exit = %d, want %d (err %v)", got, tt.want, err)
			}
			if tt.tty && !tt.yes && !strings.Contains(stderr.String(), "Remove bob? [y/N] ") {
				t.Errorf("stderr = %q", stderr.String())
			}
			var ue usageError
			if tt.want == exit.Usage && !errors.As(err, &ue) {
				t.Errorf("err = %v, want a usage error", err)
			}
		})
	}
}
