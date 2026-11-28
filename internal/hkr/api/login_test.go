package api_test

import (
	"errors"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/hkr/api/apitest"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

const authAccess secret.Token = "eyJ_auth_access_token" //nolint:gosec // G101: the fixture's fake.

func TestExchangeTradesAccessToken(t *testing.T) {
	srv := apitest.NewServer(t, "login.exchange.ok")
	c, err := api.New(api.Options{URL: srv.URL, NoRetry: true})
	if err != nil {
		t.Fatal(err)
	}
	g, err := c.Exchange(t.Context(), authAccess)
	if err != nil {
		t.Fatal(err)
	}
	if g.Token.Reveal() != "hkrp_test_token_exchange" || g.User.Email != "ada@example.com" {
		t.Errorf("grant = %+v", g)
	}
}

func TestExchangeInvalidGrant(t *testing.T) {
	srv := apitest.NewServer(t, "login.exchange.invalid_grant")
	c, err := api.New(api.Options{URL: srv.URL, NoRetry: true})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Exchange(t.Context(), authAccess)
	var e *api.Error
	if !errors.As(err, &e) || e.Status != 400 || e.Code != "invalid_grant" {
		t.Errorf("err = %v, want a 400 invalid_grant", err)
	}
}
