package auth

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

func TestWithLockSerializes(t *testing.T) {
	dir := t.TempDir()
	lock, counter := filepath.Join(dir, "auth.lock"), filepath.Join(dir, "n")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			err := WithLock(t.Context(), lock, func() error {
				b, _ := os.ReadFile(counter)
				n, _ := strconv.Atoi(string(b))
				time.Sleep(time.Millisecond) // Widen the window a race would need.
				return os.WriteFile(counter, []byte(strconv.Itoa(n+1)), 0o600)
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(counter); string(b) != "10" {
		t.Errorf("counter = %s, want 10", b)
	}
}

// A lock file left by a process that died holding it doesn't block:
// the operating system let go of the lock with the process.
func TestWithLockIgnoresALeftoverFile(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "auth.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	ran := false
	if err := WithLock(ctx, lock, func() error { ran = true; return nil }); err != nil || !ran {
		t.Errorf("WithLock = %v, ran %v", err, ran)
	}
}

func TestWithLockGivesUpWithTheContext(t *testing.T) {
	lock := filepath.Join(t.TempDir(), "auth.lock")
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = WithLock(t.Context(), lock, func() error { close(held); <-release; return nil })
	}()
	<-held
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := WithLock(ctx, lock, func() error { t.Error("ran without the lock"); return nil })
	if err == nil {
		t.Error("WithLock = nil, want the context's error")
	}
}
