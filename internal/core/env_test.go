package core

import (
	"context"
	"errors"
	"testing"
	"time"
)

// main leaves Sleep out: the default must wait for real, and stop with ctx.
func TestWithDefaultsSleeps(t *testing.T) {
	env := WithDefaults(Env{})
	if env.Sleep == nil {
		t.Fatal("no Sleep")
	}
	start := time.Now()
	if err := env.Sleep(t.Context(), 20*time.Millisecond); err != nil || time.Since(start) < 20*time.Millisecond {
		t.Errorf("Sleep = %v after %v", err, time.Since(start))
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := env.Sleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled Sleep = %v", err)
	}
}
