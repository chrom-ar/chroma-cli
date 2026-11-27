package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/collector"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// products are the products chroma knows, in the order it signs in.
func products() []core.Product { return []core.Product{collector.Product{}} }

// chosen are the products named in args, or all of them. With url set,
// exactly one must be named.
func chosen(cmd string, args []string, url string) ([]core.Product, error) {
	if len(args) == 0 {
		if url != "" {
			return nil, exit.UsageErr(fmt.Errorf("--url needs a product: chroma %s collector --url <url>", cmd))
		}
		return products(), nil
	}
	for _, p := range products() {
		if p.Name() == args[0] {
			return []core.Product{p}, nil
		}
	}
	all := products()
	names := make([]string, len(all))
	for i, p := range all {
		names[i] = p.Name()
	}
	return nil, exit.UsageErr(fmt.Errorf("unknown product %q: use %s", args[0], strings.Join(names, ", ")))
}

func productArgs(cmd *cobra.Command, args []string) error {
	if len(args) > 1 {
		return exit.UsageErr(fmt.Errorf("unexpected arguments: %s", strings.Join(args[1:], " ")))
	}
	return nil
}

func (r *root) loginCmd() *cobra.Command {
	var (
		productURL string
		noBrowser  bool
	)
	c := &cobra.Command{
		Use:   "login [product]",
		Short: "Sign in through the browser, then get each product's token",
		Long: "Sign in once at auth.chrom.ar by approving a code in the browser, on this\n" +
			"machine or any other (over SSH, in a container), then get a token for\n" +
			"each product, or only the one named. Tokens are kept in the keychain,\n" +
			"or in a file only you can read where there's none.",
		Example: "  chroma login\n" +
			"  chroma login collector --url http://localhost:4020 --no-browser",
		Args: productArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			rt := r.rt
			chosen, err := chosen("login", args, productURL)
			if err != nil {
				return err
			}
			signedIn, err := rt.SignedIn()
			if err != nil {
				return err
			}
			issuer, err := rt.Issuer()
			if err != nil {
				return err
			}
			for _, p := range chosen {
				if v := p.TokenEnv(); rt.Env.Getenv(v) != "" {
					rt.Warn("%s overrides the stored token for every command.", v)
				}
			}
			if !signedIn || len(args) == 0 {
				open := rt.Env.StdoutIsTerminal && !noBrowser
				if issuer, err = rt.SignIn(ctx, func(d *auth.DeviceCode) { r.showCode(d, issuer, open) }); err != nil {
					return err
				}
				rt.Out("Signed in to Chroma at %s.", issuer)
			}
			for _, p := range chosen {
				u, err := p.URL(rt, productURL)
				if err != nil {
					return err
				}
				_, account, err := rt.Issue(ctx, p, u)
				if errors.Is(err, auth.ErrNotForProduct) && len(args) == 0 {
					rt.Progress("%s isn't on for the organization you approved; skipped.", p.Title())
					continue
				}
				if err != nil {
					return err
				}
				rt.Out("Signed in to %s at %s as %s (token %q, %s).", p.Title(), u,
					render.Safe(account.Email), render.Safe(account.TokenName), account.Access)
				for _, step := range account.Next {
					rt.Progress("%s", step)
				}
			}
			return nil
		},
	}
	c.Flags().StringVar(&productURL, "url", "", "the product's URL (with a product; default: its environment, the last sign-in)")
	c.Flags().BoolVar(&noBrowser, "no-browser", false, "print the URL without opening a browser")
	c.Flags().StringVar(&r.rt.Flags.AuthURL, "auth-url", "", "where to sign in (or $CHROMA_AUTH_URL; default: "+auth.DefaultIssuer+")")
	return c
}

// showCode tells the person what to approve. The device code itself is a
// secret and is never printed. Only a page at the issuer is opened.
func (r *root) showCode(d *auth.DeviceCode, issuer string, open bool) {
	w := r.rt.Env.Stderr
	fmt.Fprintf(w, "First copy your one-time code: %s\n", render.Safe(d.UserCode))
	uri := render.Safe(d.VerificationURI)
	if open && d.VerificationURIComplete != "" && sameOrigin(d.VerificationURIComplete, issuer) {
		fmt.Fprintf(w, "Then open %s (opening it for you…)\n", uri)
		_ = r.rt.Env.OpenBrowser(d.VerificationURIComplete)
	} else {
		fmt.Fprintf(w, "Then open %s and enter it.\n", uri)
	}
	fmt.Fprintln(w, "Waiting for you to approve…")
}

func sameOrigin(raw, issuer string) bool {
	a, err := url.Parse(raw)
	if err != nil {
		return false
	}
	b, err := url.Parse(issuer)
	return err == nil && a.Scheme == b.Scheme && a.Host == b.Host
}

func (r *root) logoutCmd() *cobra.Command {
	var productURL string
	c := &cobra.Command{
		Use:   "logout [product]",
		Short: "Revoke and forget this machine's tokens, and end the sign-in",
		Long: "Revokes and forgets each product's token, then ends the sign-in at\n" +
			"auth.chrom.ar. Naming a product only drops that product's token.",
		Example: "  chroma logout\n  chroma logout collector",
		Args:    productArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			rt := r.rt
			chosen, err := chosen("logout", args, productURL)
			if err != nil {
				return err
			}
			for _, p := range chosen {
				urls, err := r.signedInURLs(p, productURL)
				if err != nil {
					return err
				}
				for _, u := range urls {
					forgot, err := rt.ForgetProduct(ctx, p, u)
					if err != nil {
						return err
					}
					if forgot {
						rt.Out("Signed out of %s at %s.", p.Title(), u)
					}
				}
				if v := p.TokenEnv(); rt.Env.Getenv(v) != "" {
					rt.Warn("%s is still set: unset it to stop using that token.", v)
				}
			}
			if len(args) > 0 {
				return nil
			}
			issuer, err := rt.Issuer()
			if err != nil {
				return err
			}
			ended, err := rt.SignOut(ctx)
			if err != nil {
				return err
			}
			if ended {
				rt.Out("Signed out of Chroma at %s.", issuer)
			} else {
				rt.Out("Not signed in to Chroma at %s.", issuer)
			}
			return nil
		},
	}
	c.Flags().StringVar(&productURL, "url", "", "the product's URL (with a product)")
	c.Flags().StringVar(&r.rt.Flags.AuthURL, "auth-url", "", "where the sign-in is (or $CHROMA_AUTH_URL)")
	return c
}

func (r *root) whoamiCmd() *cobra.Command {
	var productURL string
	c := &cobra.Command{
		Use:     "whoami [product]",
		Short:   "Who each product's token is, its access, organizations",
		Example: "  chroma whoami\n  chroma whoami collector --json",
		Args:    productArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			rt := r.rt
			chosen, err := chosen("whoami", args, productURL)
			if err != nil {
				return err
			}
			raw := map[string]json.RawMessage{}
			var text bytes.Buffer
			var signedOut error
			for _, p := range chosen {
				u, err := p.URL(rt, productURL)
				if err != nil {
					return err
				}
				account, err := r.account(ctx, p, u)
				if errors.Is(err, core.ErrNotSignedIn) {
					raw[p.Name()] = json.RawMessage("null")
					signedOut = &exit.Err{Code: exit.Auth, Kind: "unauthorized", Err: notSignedIn{u},
						Hint: fmt.Sprintf("run: chroma login (or set %s)", p.TokenEnv())}
					continue
				}
				if err != nil {
					return err
				}
				raw[p.Name()] = account.Raw
				if err := account.Show(&text); err != nil {
					return err
				}
			}
			if signedOut != nil && text.Len() == 0 {
				return signedOut
			}
			if rt.Flags.JSON {
				b, err := json.Marshal(raw)
				if err != nil {
					return err
				}
				return render.JSON(rt.Env.Stdout, b)
			}
			_, err = rt.Env.Stdout.Write(text.Bytes())
			return err
		},
	}
	c.Flags().StringVar(&productURL, "url", "", "the product's URL (with a product)")
	c.Flags().StringVar(&r.rt.Flags.AuthURL, "auth-url", "", "where the sign-in is (or $CHROMA_AUTH_URL)")
	return c
}

func (r *root) account(ctx context.Context, p core.Product, url string) (core.Account, error) {
	account, err := r.rt.ProductAccount(ctx, p, url)
	if core.Unauthorized(err) {
		if renewed, renewErr := r.rt.Renew(ctx, p, url); renewErr == nil && renewed {
			return r.rt.ProductAccount(ctx, p, url)
		}
	}
	return account, err
}

// signedInURLs are where logout drops p's token: the URL given, or the
// one in use and every other p was signed in to.
func (r *root) signedInURLs(p core.Product, given string) ([]string, error) {
	current, err := p.URL(r.rt, given)
	if err != nil || given != "" {
		return []string{current}, err
	}
	cfg, _, err := r.rt.Config()
	if err != nil {
		return nil, err
	}
	urls := []string{current}
	for _, u := range cfg.Products[p.Name()].URLs {
		if u != current {
			urls = append(urls, u)
		}
	}
	return urls, nil
}

// notSignedIn is the error for a product without a token.
type notSignedIn struct{ url string }

func (e notSignedIn) Error() string { return fmt.Sprintf("not signed in to %s.", e.url) }
