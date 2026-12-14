package main

import (
	"bytes"
	"context"
	"runtime"
	"strings"
	"testing"
	"time"
)

// When chroma update gives up, the command is interrupted, not killed:
// sudo passes that on, so apt or dpkg stop and let go of their lock.
func TestRunCommandInterruptsOnCancel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no interrupt signal on Windows")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	var stdout bytes.Buffer
	start := time.Now()
	_ = runCommand(ctx, []string{"sh", "-c", "trap 'echo interrupted; exit 1' INT; sleep 5 >/dev/null 2>&1 & wait"}, &stdout, &bytes.Buffer{})
	if !strings.Contains(stdout.String(), "interrupted") {
		t.Errorf("stdout = %q, want the command interrupted", stdout.String())
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}
