package atomicfile

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Another chroma reading the file (Go opens it without FILE_SHARE_DELETE)
// makes the rename fail for a moment; the write waits it out.
func TestWriteWhileAnotherReads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = f.Close()
	}()
	if err := Write(path, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "new" {
		t.Errorf("file = %q", b)
	}
}
