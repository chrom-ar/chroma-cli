package collector

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
)

// Once a request changed something, a refused token isn't renewed to run
// the command again: it would repeat the change.
func TestNoRenewalAfterAWrite(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(srv.Close)
	a := newTestApp(Env{})
	a.session = &session{url: srv.URL, token: "test_kept"}
	c, err := a.newClient(srv.URL, a.session.token, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Send(t.Context(), http.MethodPost, "/anything", nil, map[string]string{}, nil); err != nil {
		t.Fatal(err)
	}
	if a.renewed(t.Context(), &api.Error{Status: http.StatusUnauthorized, Code: "unauthorized"}) || a.renewing {
		t.Error("renewed after a write went through")
	}
}
