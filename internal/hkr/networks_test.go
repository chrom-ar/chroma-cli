package hkr

import (
	"errors"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// A network shows as one in the domains list.
func TestRootDomainCell(t *testing.T) {
	if got := rootDomainCell(api.Domain{RootDomain: "corp.internal", Deployment: "on_prem"}); got != "corp.internal (network)" {
		t.Errorf("on_prem = %q", got)
	}
	if got := rootDomainCell(api.Domain{RootDomain: "shop.example.com", Deployment: "cloud"}); got != "shop.example.com" {
		t.Errorf("cloud = %q", got)
	}
}

// A network's setup is its connector, not proving and attesting.
func TestDomainSetupText(t *testing.T) {
	if got := setupText(api.Domain{Deployment: "on_prem", LANExclusions: []string{"10.0.5.0/24"}}); got != nil {
		t.Errorf("network setup = %v", got)
	}
	if got := setupText(api.Domain{Deployment: "cloud"}); strings.Join(got, ", ") != "not verified, not attested" {
		t.Errorf("domain setup = %v", got)
	}
}

// A scan refused over the connector says what to do next.
func TestConnectorHints(t *testing.T) {
	a := newTestApp(Env{})
	a.domainArg = "DomNet7Kq2Xp"
	for code, want := range map[string]string{
		"no_connector":          "run: chroma hkr connector enroll DomNet7Kq2Xp",
		"connector_offline":     "start the connector on its machine; see it: chroma hkr connector status DomNet7Kq2Xp",
		"boundary_not_reported": "the connector reports it when it first connects; see it: chroma hkr connector status DomNet7Kq2Xp",
	} {
		if got := a.hint(&api.Error{Status: 409, Code: code}); got != want {
			t.Errorf("%s: hint = %q, want %q", code, got, want)
		}
	}
}

// A network's missing connector is a real 404, not a token narrowed to
// another organization: no GET /me is made to tell them apart.
func TestLimitsNoConnectorIsNotOtherOrg(t *testing.T) {
	srv := limitsServer(t, map[string]string{})
	a := limitsApp(t, srv.URL, "", "")
	a.org = "acme"
	err := &api.Error{Status: 404, Code: "no_connector"}
	if got := a.limits(t.Context(), err); !errors.Is(got, err) {
		t.Errorf("limits = %v", got)
	}
}

func TestRequestDuration(t *testing.T) {
	for ms, want := range map[int64]string{12: "12ms", 1534: "1.5s", 62_400: "1m2s"} {
		if got := requestDuration(ms); got != want {
			t.Errorf("requestDuration(%d) = %q, want %q", ms, got, want)
		}
	}
}
