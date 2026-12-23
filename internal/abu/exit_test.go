package abu

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// Only an owner accepts the terms, at auth: the page is named, and
// nothing offers to do it.
func TestTermsPending(t *testing.T) {
	a := newTestApp(Env{})
	a.org = "beta"
	var e *exit.Err
	err := a.toExit(&api.Error{Status: http.StatusForbidden, Code: "terms_pending", Message: "Terms first.", URL: "https://auth.test/o/beta/terms"})
	if !errors.As(err, &e) || e.Code != ExitAuth || e.Kind != "terms_pending" || !strings.Contains(e.Hint, "an owner of beta accepts them at https://auth.test/o/beta/terms") {
		t.Errorf("got %+v", e)
	}
}

func TestPayloadText(t *testing.T) {
	for in, want := range map[string]string{"": "", "null": "", "[]": "", "{ }": "", `{"a":1}`: "{\n  \"a\": 1\n}"} {
		if got := payloadText(json.RawMessage(in)); got != want {
			t.Errorf("payloadText(%q) = %q, want %q", in, got, want)
		}
	}
}
