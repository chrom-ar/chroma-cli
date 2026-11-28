package collector

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// DefaultURL is the Collector used when nothing says which.
const DefaultURL = "https://app.clt.chrom.ar"

// product is Collector's name among chroma's products.
const product = "collector"

// Product is Collector, as chroma's root knows it.
type Product struct{}

var _ core.Product = Product{}

// Name implements core.Product.
func (Product) Name() string { return product }

// Title implements core.Product.
func (Product) Title() string { return "Collector" }

// DefaultURL implements core.Product.
func (Product) DefaultURL() string { return DefaultURL }

// TokenEnv implements core.Product.
func (Product) TokenEnv() string { return "COLLECTOR_TOKEN" }

// Command implements core.Product.
func (Product) Command(rt *core.Runtime) *cobra.Command { return New(rt) }

// URL implements core.Product.
func (Product) URL(rt *core.Runtime, flag string) (string, error) {
	cfg, _, err := rt.Config()
	if err != nil {
		return "", err
	}
	raw := cmp.Or(strings.TrimSpace(flag), strings.TrimSpace(rt.Env.Getenv("COLLECTOR_URL")))
	if raw == "" {
		return cmp.Or(cfg.ProductURL(product), DefaultURL), nil
	}
	u, err := api.OriginOf(raw)
	if err != nil {
		return "", exit.UsageErr(err)
	}
	return u, nil
}

// Exchange implements core.Product.
func (Product) Exchange(ctx context.Context, rt *core.Runtime, url string, access secret.Token) (secret.Token, error) {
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
	g, err := c.Exchange(ctx, access)
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		switch apiErr.Code {
		case "invalid_grant":
			return "", &exit.Err{Code: exit.Auth, Kind: "invalid_grant",
				Err: errors.New("the sign-in expired or was already used; run chroma login again")}
		case "access_denied":
			return "", &exit.Err{Code: exit.Auth, Kind: "access_denied", Err: errors.New("your account is deactivated in Collector")}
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
	fromEnv := strings.TrimSpace(rt.Env.Getenv("COLLECTOR_TOKEN")) == tok.Reveal()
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

// showMe is whoami's text for Collector.
func (a *app) showMe(w io.Writer, me *api.Me, url string, fromEnv bool) error {
	name := ""
	if n := me.User.FullName(); n != "" {
		name = " (" + n + ")"
	}
	fmt.Fprintln(w, render.Safe(fmt.Sprintf("%s%s on Collector at %s", me.User.Email, name, url)))
	only := ""
	if me.Token.Organization != "" {
		only = ", only " + me.Token.Organization
	}
	from := ""
	if fromEnv {
		from = " from COLLECTOR_TOKEN"
	}
	fmt.Fprintln(w, render.Safe(fmt.Sprintf("Token %q%s: %s%s", me.Token.Name, from, accessText(me.Token), only)))
	text, err := a.namedText(url)
	if err != nil {
		return err
	}
	if text != "" {
		fmt.Fprintf(w, "Using: %s\n", text)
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
	steps := []string{}
	if me.Token.Agent {
		steps = append(steps, "Next: chroma collector guide")
	}
	switch orgs := me.Organizations; len(orgs) {
	case 0:
		steps = append(steps, "You aren't in any organization yet: ask for an invitation, or create one in Collector.")
	case 1:
		steps = append(steps, fmt.Sprintf("You're in %s (%s). Next: chroma collector issues list", render.Safe(orgs[0].Name), render.Safe(orgs[0].Role)))
	default:
		steps = append(steps, fmt.Sprintf("You're in %d organizations. Pick one: chroma collector use <org>[/<project>]", len(orgs)))
	}
	if me.Token.Agent {
		return steps
	}
	return append(steps, "For an AI coding agent: chroma collector guide")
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
