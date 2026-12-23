package abu

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// DefaultURL is the Abu used when nothing says which.
const DefaultURL = "https://app.abu.chrom.ar"

// name is Abu's among chroma's products.
const name = "abu"

// Product is Abu, as chroma's root knows it.
type Product struct{ org string } // org is --org, when given.

var _ core.PerOrg = Product{}

// Name implements core.Product.
func (Product) Name() string { return name }

// Title implements core.Product.
func (Product) Title() string { return "Abu" }

// DefaultURL implements core.Product.
func (Product) DefaultURL() string { return DefaultURL }

// TokenEnv implements core.Product.
func (Product) TokenEnv() string { return "ABU_TOKEN" }

// Command implements core.Product.
func (Product) Command(rt *core.Runtime) *cobra.Command { return New(rt) }

// URL implements core.Product.
func (Product) URL(rt *core.Runtime, flag string) (string, error) {
	cfg, _, err := rt.Config()
	if err != nil {
		return "", err
	}
	raw := cmp.Or(strings.TrimSpace(flag), strings.TrimSpace(rt.Env.Getenv("ABU_URL")))
	if raw == "" {
		return cmp.Or(cfg.ProductURL(name), DefaultURL), nil
	}
	u, err := api.OriginOf(raw)
	if err != nil {
		return "", exit.UsageErr(err)
	}
	return u, nil
}

// Org implements core.PerOrg: --org, ABU_ORG, or what abu use chose.
func (p Product) Org(rt *core.Runtime, url string) (string, error) {
	if org := cmp.Or(strings.TrimSpace(p.org), strings.TrimSpace(rt.Env.Getenv("ABU_ORG"))); org != "" {
		return org, nil
	}
	s, err := (&app{rt: rt, env: rt.Env}).settings()
	if err != nil {
		return "", err
	}
	return s.Defaults[url].Org, nil
}

// Exchange implements core.Product.
func (p Product) Exchange(ctx context.Context, rt *core.Runtime, url string, access secret.Token) (secret.Token, error) {
	return p.ExchangeFor(ctx, rt, url, access, "")
}

// ExchangeFor implements core.PerOrg.
func (p Product) ExchangeFor(ctx context.Context, rt *core.Runtime, url string, access secret.Token, org string) (secret.Token, error) {
	a := &app{rt: rt, env: rt.Env}
	lang, err := rt.Lang()
	if err != nil {
		return "", err
	}
	c, err := api.New(api.Options{
		URL: url, Lang: lang, UserAgent: rt.UserAgent(), HTTPClient: rt.Env.HTTPClient,
		Logger: rt.Logger, NoRetry: true,
	})
	if err != nil {
		return "", exit.UsageErr(err)
	}
	g, err := c.Exchange(ctx, access, org)
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "organization_required":
			pick := &core.PickOrgError{Product: p}
			for _, o := range apiErr.Organizations {
				pick.Orgs = append(pick.Orgs, o.Slug)
			}
			return "", pick
		case "invalid_target":
			// auth issues a token for Abu to a sign-in that covers every
			// organization, even when none has it on.
			return "", auth.ErrNotForProduct
		case "invalid_grant":
			return "", &exit.Err{Code: exit.Auth, Kind: "invalid_grant",
				Err: errors.New("the sign-in expired, or was revoked in Abu; run chroma login again")}
		case "access_denied":
			return "", &exit.Err{Code: exit.Auth, Kind: "access_denied", Err: errors.New("your account is deactivated in Abu")}
		}
	}
	if err != nil {
		return "", a.toExit(err)
	}
	return g.Token, nil
}

// Me implements core.Product.
func (Product) Me(ctx context.Context, rt *core.Runtime, url string, tok secret.Token) (core.Account, error) {
	a := &app{rt: rt, env: rt.Env}
	lang, err := rt.Lang()
	if err != nil {
		return core.Account{}, err
	}
	c, err := a.newClient(url, tok, lang)
	if err != nil {
		return core.Account{}, err
	}
	me, raw, err := c.Me(ctx)
	if err != nil {
		return core.Account{}, a.toExit(err)
	}
	fromEnv := strings.TrimSpace(rt.Env.Getenv("ABU_TOKEN")) == tok.Reveal()
	return core.Account{
		Email:     me.User.Email,
		TokenName: me.Token.Name,
		Access:    accessText(me.Token),
		Raw:       raw,
		Show:      func(w io.Writer) error { return a.showMe(w, me, url, fromEnv) },
		Next:      nextSteps(me),
	}, nil
}

// Revoke implements core.Product.
func (Product) Revoke(ctx context.Context, rt *core.Runtime, url string, tok secret.Token) error {
	a := &app{rt: rt, env: rt.Env}
	lang, err := rt.Lang()
	if err != nil {
		return err
	}
	c, err := a.newClient(url, tok, lang)
	if err != nil {
		return err
	}
	if err := c.RevokeToken(ctx); err != nil && !errors.Is(err, api.ErrUnauthorized) {
		return err
	}
	return nil
}

// showMe is whoami's text for Abu.
func (a *app) showMe(w io.Writer, me *api.Me, url string, fromEnv bool) error {
	who := ""
	if n := me.User.FullName(); n != "" {
		who = " (" + n + ")"
	}
	fmt.Fprintln(w, render.Safe(fmt.Sprintf("%s%s on Abu at %s", me.User.Email, who, url)))
	if me.Actor.Type == "agent" {
		fmt.Fprintln(w, render.Safe(fmt.Sprintf("Acts as %s, an agent of theirs", me.Actor.Name)))
	}
	only := ""
	if me.Token.Organization != "" {
		only = ", only " + me.Token.Organization
	}
	from := ""
	if fromEnv {
		from = " from ABU_TOKEN"
	}
	fmt.Fprintln(w, render.Safe(fmt.Sprintf("Token %q%s: %s%s", me.Token.Name, from, accessText(me.Token), only)))
	if d, ok := a.defaultFor(url); ok {
		fmt.Fprintln(w, render.Safe("Default: "+defaultText(d)))
	}
	if len(me.Organizations) > 0 {
		rows := make([][]string, 0, len(me.Organizations))
		for _, o := range me.Organizations {
			rows = append(rows, []string{o.Slug, o.Name, o.Role})
		}
		fmt.Fprintf(w, "\n%s\n", render.Table([]string{"ORGANIZATION", "NAME", "ROLE"}, rows))
	}
	return nil
}

// nextSteps tells someone who just signed in where to go from here.
func nextSteps(me *api.Me) []string {
	switch orgs := me.Organizations; len(orgs) {
	case 0:
		return []string{"You're in no organization with Abu yet."}
	case 1:
		return []string{fmt.Sprintf("You're in %s (%s). Next: chroma abu requests list", render.Safe(orgs[0].Name), render.Safe(orgs[0].Role))}
	default:
		return []string{fmt.Sprintf("You're in %d organizations. Pick one: chroma abu use <org>", len(orgs))}
	}
}

// accessText is "write access", "read-only access, for an agent" ….
func accessText(t api.TokenInfo) string {
	text := "write access"
	if t.Access == "read" {
		text = "read-only access"
	}
	if t.Agent {
		text += ", for an agent"
	}
	return text
}
