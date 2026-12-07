package hkr

import (
	"context"
	"errors"
	"net/http"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// limits turns a refusal the token's own limits caused into one that
// lists every way past them. A narrowed token gets a 404 for any other
// organization, as if it didn't exist, so a 404 in an organization is
// checked against what HKr says the token sees. Anything else, or a
// check that fails, leaves err as it was.
func (a *app) limits(ctx context.Context, err error) error {
	var apiErr *api.Error
	if !errors.As(err, &apiErr) || a.session == nil {
		return err
	}
	s := a.session
	r := &core.Refused{Err: err, Env: "HKR_TOKEN", FromEnv: s.fromEnv, Settings: s.url + "/users/settings"}
	switch {
	case apiErr.Code == "read_only":
		r.Limit = core.ReadOnly
	case apiErr.Code == "setup_scope":
		r.Limit = core.NoSetup
	// A network without a connector, or a leftover its connector no longer
	// has, is never another organization.
	case apiErr.Status == http.StatusNotFound && a.org != "" && apiErr.Code != "no_connector" && apiErr.Code != "unknown_leftover":
		me, ok := a.sessionMe(ctx)
		if !ok || me.Token.Organization == "" || me.Token.Organization == a.org {
			return err
		}
		r.Limit, r.Org = core.OtherOrg, me.Token.Organization
	default:
		return err
	}
	if me, ok := a.sessionMe(ctx); ok {
		r.Agent = me.Token.Agent
	}
	if r.FromEnv {
		r.KeptCan = a.keptCan(ctx, r.Limit)
	}
	return r
}

// keptCan says whether the token chroma login keeps would get past
// limit, so unsetting HKR_TOKEN is offered only when it would work.
func (a *app) keptCan(ctx context.Context, limit core.Limit) bool {
	kept, err := a.rt.KeptToken(ctx, Product{}, a.session.url)
	if err != nil {
		return false
	}
	me, ok := a.me(ctx, kept)
	if !ok {
		return false
	}
	t := me.Token
	if t.Organization != "" && t.Organization != a.org {
		return false
	}
	switch limit {
	case core.ReadOnly:
		return t.Access == "write"
	case core.NoSetup:
		return t.Access == "write" && t.Setup
	}
	return true
}

// me is what HKr says of tok, or false when it can't be asked.
func (a *app) me(ctx context.Context, tok secret.Token) (*api.Me, bool) {
	c, err := a.newClient(a.session.url, tok, a.session.lang)
	if err != nil {
		return nil, false
	}
	me, _, err := c.Me(ctx)
	return me, err == nil
}
