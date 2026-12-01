package hkr

import (
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// Billing lives on auth, and only HKr knows the organization's page
// there: without its url, no page is made up.
func TestHintAddCredit(t *testing.T) {
	a := newTestApp(Env{})
	a.session = &session{url: "http://hkr.test"}
	for _, tt := range []struct {
		url, want string
	}{
		{"https://auth.example/o/acme/billing?app=hkr", "add credit: https://auth.example/o/acme/billing?app=hkr"},
		{"", ""},
	} {
		err := &api.Error{Status: 402, Code: "insufficient_balance", URL: tt.url}
		if got := a.hint(err); got != tt.want {
			t.Errorf("hint(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}
