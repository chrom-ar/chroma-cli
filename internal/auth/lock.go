package auth

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const lockRetry = 50 * time.Millisecond

// WithLock runs f holding an exclusive lock on path, shared by every
// chroma process on this machine. The operating system holds the lock,
// so one left by a process that died is released with it.
func WithLock(ctx context.Context, path string, f func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // chroma's own lock file.
	if err != nil {
		return fmt.Errorf("locking %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	for {
		locked, err := tryLock(file)
		if err != nil {
			return fmt.Errorf("locking %s: %w", path, err)
		}
		if locked {
			defer func() { _ = unlock(file) }()
			return f()
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for another chroma to finish signing in: %w", ctx.Err())
		case <-time.After(lockRetry):
		}
	}
}
