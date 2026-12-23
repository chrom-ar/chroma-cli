package api_test

import (
	"errors"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/abu/api/apitest"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

const authAccess secret.Token = "auth_access_token_test" //nolint:gosec // G101: the fixture's fake.

func exchange(t *testing.T, fixture, org string, access secret.Token) (*api.Grant, error) {
	t.Helper()
	srv := apitest.NewServer(t, fixture)
	c, err := api.New(api.Options{URL: srv.URL, NoRetry: true})
	if err != nil {
		t.Fatal(err)
	}
	return c.Exchange(t.Context(), access, org)
}

func TestExchangeTradesAccessToken(t *testing.T) {
	for _, tt := range []struct{ fixture, org string }{{"login.exchange.ok", ""}, {"login.exchange.agent", "beta"}} {
		g, err := exchange(t, tt.fixture, tt.org, authAccess)
		if err != nil {
			t.Fatal(err)
		}
		if g.Token.Reveal() != "abup_test_token_new" || g.User.Email != "ada@example.com" {
			t.Errorf("%s: grant = %+v", tt.fixture, g)
		}
	}
}

// The exchange's errors have OAuth's shape, not the API's.
func TestExchangeRefused(t *testing.T) {
	_, err := exchange(t, "login.exchange.invalid_grant", "", "not-a-token")
	var e *api.Error
	if !errors.As(err, &e) || e.Status != 400 || e.Code != "invalid_grant" ||
		e.Message != "This sign-in expired, was already used or was revoked. Sign in again." {
		t.Errorf("err = %#v", err)
	}
}

func TestExchangeNamesTheOrganizationsToPick(t *testing.T) {
	_, err := exchange(t, "login.exchange.organization_required", "", authAccess)
	var e *api.Error
	if !errors.As(err, &e) || e.Code != "organization_required" || len(e.Organizations) != 2 || e.Organizations[1].Slug != "beta" {
		t.Errorf("err = %#v", err)
	}
}
