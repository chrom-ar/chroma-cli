package core_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/core"
)

// Only a request that could change something and went through counts:
// a read, or a write the server refused, leaves the command safe to run
// again.
func TestWritesNotesOnlyChangesThatWentThrough(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/refused") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	var w core.Writes
	c := w.Client(&http.Client{})
	send := func(method, path string) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), method, srv.URL+path, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
	}
	send(http.MethodGet, "/scans")
	send(http.MethodPost, "/refused")
	if w.Done() {
		t.Fatal("a read or a refused write counted as a change")
	}
	send(http.MethodPost, "/scans")
	if !w.Done() {
		t.Error("a write that went through wasn't noted")
	}
}
