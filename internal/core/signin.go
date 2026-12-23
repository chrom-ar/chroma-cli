package core

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// ErrNotSignedIn means there's no sign-in to get a product token from.
var ErrNotSignedIn = errors.New("not signed in")

// ErrUnknownURL is a product URL chroma never signed in to, so it gets
// no token unasked.
var ErrUnknownURL = errors.New("a URL never signed in to")

// Issuer is the auth in use: --auth-url, CHROMA_AUTH_URL, the one last
// signed in to, or auth.chrom.ar.
func (rt *Runtime) Issuer() (string, error) {
	cfg, _, err := rt.Config()
	if err != nil {
		return "", err
	}
	issuer := cmp.Or(strings.TrimSpace(rt.Flags.AuthURL), strings.TrimSpace(rt.Env.Getenv("CHROMA_AUTH_URL")), cfg.Issuer, auth.DefaultIssuer)
	return strings.TrimRight(issuer, "/"), nil
}

func (rt *Runtime) endpoints(ctx context.Context) (auth.Endpoints, error) {
	issuer, err := rt.Issuer()
	if err != nil {
		return auth.Endpoints{}, err
	}
	return auth.Metadata(ctx, rt.authHTTP(), issuer)
}

// authHTTP is the HTTP client for auth and discovery, logging each
// request under --verbose: method, URL and status, never a body.
func (rt *Runtime) authHTTP() *http.Client {
	c := *rt.Env.HTTPClient
	c.Transport = logged{next: cmp.Or[http.RoundTripper](c.Transport, http.DefaultTransport), log: rt.Logger}
	return &c
}

type logged struct {
	next http.RoundTripper
	log  *slog.Logger
}

func (l logged) RoundTrip(r *http.Request) (*http.Response, error) {
	start := time.Now()
	resp, err := l.next.RoundTrip(r)
	if err != nil {
		l.log.Debug("request failed", "method", r.Method, "url", r.URL.Redacted(), "took", time.Since(start), "error", err)
		return nil, err
	}
	l.log.Debug("request", "method", r.Method, "url", r.URL.Redacted(), "status", resp.StatusCode, "took", time.Since(start))
	return resp, nil
}

// SignedIn says whether there's a sign-in at the issuer in use.
func (rt *Runtime) SignedIn() (bool, error) {
	issuer, err := rt.Issuer()
	if err != nil {
		return false, err
	}
	_, store, err := rt.Config()
	if err != nil {
		return false, err
	}
	_, err = store.Get(auth.SignInKey(issuer))
	switch {
	case errors.Is(err, auth.ErrNoToken):
		return false, nil
	case err != nil:
		return false, err
	}
	return true, nil
}

// SignIn signs this machine in at auth with the device grant, and keeps
// the sign-in; one already kept is replaced and ended. agent pre-selects
// "Is this for an agent?" at the approval.
func (rt *Runtime) SignIn(ctx context.Context, agent bool, show func(*auth.DeviceCode)) (issuer string, err error) {
	e, err := rt.endpoints(ctx)
	if err != nil {
		return "", err
	}
	host, err := rt.Env.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	refresh, err := auth.DeviceLogin(ctx, rt.authHTTP(), e, "chroma on "+host, agent, show, rt.Env.Sleep)
	if err != nil {
		return "", asExit(err)
	}
	cfg, store, err := rt.Config()
	if err != nil {
		return "", err
	}
	key := auth.SignInKey(e.Issuer)
	err = rt.locked(ctx, func() error {
		previous, _ := store.Get(key)
		if err := store.Set(key, refresh); err != nil {
			_ = auth.Revoke(context.WithoutCancel(ctx), rt.authHTTP(), e, refresh)
			return err
		}
		if previous != "" {
			_ = auth.Revoke(ctx, rt.authHTTP(), e, previous) // Best effort: it's no longer kept here.
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if e.Issuer == auth.DefaultIssuer {
		cfg.Issuer = ""
	} else {
		cfg.Issuer = e.Issuer
	}
	return e.Issuer, rt.SaveConfig()
}

// SignOut ends the sign-in at auth and forgets it; false if there was none.
func (rt *Runtime) SignOut(ctx context.Context) (bool, error) {
	issuer, err := rt.Issuer()
	if err != nil {
		return false, err
	}
	_, store, err := rt.Config()
	if err != nil {
		return false, err
	}
	key := auth.SignInKey(issuer)
	ended := false
	err = rt.locked(ctx, func() error {
		refresh, err := store.Get(key)
		if errors.Is(err, auth.ErrNoToken) {
			return nil
		}
		if err != nil {
			return err
		}
		e, err := rt.endpoints(ctx)
		if err == nil {
			err = auth.Revoke(ctx, rt.authHTTP(), e, refresh)
		}
		if err != nil {
			rt.Warn("couldn't end the sign-in at %s (%s); it ends by itself after 30 days unused.", issuer, render.Safe(err.Error()))
		}
		ended = true
		return store.Delete(key)
	})
	return ended, err
}

// ProductToken is the token to use with p at url: its TokenEnv, the one
// stored, or a new one from the sign-in. ErrNotSignedIn when none can be.
func (rt *Runtime) ProductToken(ctx context.Context, p Product, url string) (secret.Token, error) {
	tok, _, err := rt.productToken(ctx, p, url)
	return tok, err
}

// ProductAccount is whose ProductToken is, as p says.
func (rt *Runtime) ProductAccount(ctx context.Context, p Product, url string) (Account, error) {
	tok, issued, err := rt.productToken(ctx, p, url)
	if err != nil {
		return Account{}, err
	}
	if issued != nil {
		return *issued, nil
	}
	return p.Me(ctx, rt, url, tok)
}

// productToken is ProductToken, with the account when it was issued now.
func (rt *Runtime) productToken(ctx context.Context, p Product, url string) (secret.Token, *Account, error) {
	if t := strings.TrimSpace(rt.Env.Getenv(p.TokenEnv())); t != "" {
		return secret.Token(t), nil, nil
	}
	return rt.kept(ctx, p, url)
}

// KeptToken is the token chroma login keeps for p at url, or a new one
// from the sign-in, whatever p's TokenEnv says: what the command would
// use with that variable unset.
func (rt *Runtime) KeptToken(ctx context.Context, p Product, url string) (secret.Token, error) {
	tok, _, err := rt.kept(ctx, p, url)
	return tok, err
}

// kept is productToken without p's TokenEnv.
func (rt *Runtime) kept(ctx context.Context, p Product, url string) (secret.Token, *Account, error) {
	cfg, store, err := rt.Config()
	if err != nil {
		return "", nil, err
	}
	tok, _, err := rt.stored(store, p, url)
	if err == nil {
		return tok, nil, nil
	}
	if !errors.Is(err, auth.ErrNoToken) {
		return "", nil, err
	}
	signedIn, err := rt.SignedIn()
	if err != nil {
		return "", nil, err
	}
	if !signedIn {
		return "", nil, ErrNotSignedIn
	}
	if err := auth.CheckHTTPS(url); err != nil {
		return "", nil, err
	}
	// Any server can claim to trust the issuer, and the access token it
	// would be sent can be traded at the real product: only a product
	// signed in to before, or the default one, gets one unasked.
	if url != p.DefaultURL() && !cfg.KnowsProductURL(p.Name(), url) {
		return "", nil, &exit.Err{Code: exit.Auth, Kind: "unauthorized",
			Err:  unknownURL{p.Title(), url},
			Hint: fmt.Sprintf("run: chroma login %s --url %s", p.Name(), url)}
	}
	tok, account, err := rt.issue(ctx, p, url, true)
	if err != nil {
		return "", nil, err
	}
	if account.Raw == nil {
		return tok, nil, nil // Another chroma kept it meanwhile.
	}
	return tok, &account, nil
}

// Renew drops p's kept token at url, which p refused, and gets a new one
// from the sign-in; false when there's no sign-in to get it from, or the
// token came from p's TokenEnv, so the refusal stands.
func (rt *Runtime) Renew(ctx context.Context, p Product, url string) (bool, error) {
	if rt.Env.Getenv(p.TokenEnv()) != "" {
		return false, nil
	}
	signedIn, err := rt.SignedIn()
	if err != nil || !signedIn {
		return false, err
	}
	_, store, err := rt.Config()
	if err != nil {
		return false, err
	}
	_, key, err := rt.stored(store, p, url)
	if err != nil && !errors.Is(err, auth.ErrNoToken) {
		return false, err
	}
	if err := store.Delete(key); err != nil {
		return false, err
	}
	_, err = rt.ProductToken(ctx, p, url)
	return err == nil, err
}

// Unauthorized says whether err is a product refusing its token.
func Unauthorized(err error) bool {
	code, kind := exit.Classify(err)
	return code == exit.Auth && kind == "unauthorized"
}

// Issue gets p a token at url from the sign-in and keeps it, replacing
// (and revoking) the one kept before.
func (rt *Runtime) Issue(ctx context.Context, p Product, url string) (secret.Token, Account, error) {
	return rt.issue(ctx, p, url, false)
}

// issue is Issue; with reuse, a token another chroma kept meanwhile is
// used instead of getting one more.
func (rt *Runtime) issue(ctx context.Context, p Product, url string, reuse bool) (secret.Token, Account, error) {
	if err := auth.CheckHTTPS(url); err != nil {
		return "", Account{}, err
	}
	e, err := rt.endpoints(ctx)
	if err != nil {
		return "", Account{}, err
	}
	_, store, err := rt.Config()
	if err != nil {
		return "", Account{}, err
	}
	var (
		tok     secret.Token
		account Account
	)
	// Held from the refresh until the token is kept: otherwise two
	// commands would each get a token, and the second would revoke the
	// first's while it's in use.
	err = rt.locked(ctx, func() error {
		if reuse {
			if kept, _, err := rt.stored(store, p, url); err == nil {
				tok = kept
				return nil
			}
		}
		access, err := rt.refresh(ctx, e, p.Name())
		if err != nil {
			return notOn(p, err)
		}
		// Only now: a product the organization doesn't have is told apart
		// by auth, without a word to the product.
		if err := rt.trusts(ctx, e, p, url); err != nil {
			return err
		}
		var org string
		if tok, org, err = rt.exchange(ctx, p, url, access); err != nil {
			if errors.As(err, new(*PickOrgError)) {
				// What's kept is from an earlier sign-in: using it would act
				// as whoever that was.
				_ = rt.forget(ctx, p, auth.Key{Product: p.Name(), URL: url})
				cfg, _, cfgErr := rt.Config()
				if cfgErr != nil {
					return cfgErr
				}
				cfg.AddProductURL(p.Name(), url)
				if saveErr := rt.SaveConfig(); saveErr != nil {
					return saveErr
				}
			}
			return err
		}
		account, err = p.Me(ctx, rt, url, tok)
		if err == nil {
			err = rt.keep(ctx, p, url, org, tok)
		}
		if err != nil {
			_ = p.Revoke(ctx, rt, url, tok) // Not kept, so it mustn't stay valid.
		}
		return err
	})
	if err != nil {
		return "", Account{}, err
	}
	return tok, account, nil
}

// exchange trades access for p's token, and names the organization it's
// for when the sign-in covers several and p takes one at a time.
func (rt *Runtime) exchange(ctx context.Context, p Product, url string, access secret.Token) (secret.Token, string, error) {
	tok, err := p.Exchange(ctx, rt, url, access)
	var pick *PickOrgError
	per, ok := p.(PerOrg)
	if !ok || !errors.As(err, &pick) {
		return tok, "", notOn(p, err)
	}
	org, orgErr := per.Org(rt, url)
	if orgErr != nil {
		return "", "", orgErr
	}
	if org == "" || !slices.Contains(pick.Orgs, org) {
		pick.Asked = org
		return "", "", &exit.Err{Code: exit.Usage, Kind: "organization_required", Err: pick, Hint: pick.Hint()}
	}
	tok, err = per.ExchangeFor(ctx, rt, url, access, org)
	return tok, org, notOn(p, err)
}

// stored is the token kept for p at url and its key: the organization in
// use's own, else the one for all. With neither, the key is the latter's.
func (rt *Runtime) stored(store auth.TokenStore, p Product, url string) (secret.Token, auth.Key, error) {
	key := auth.Key{Product: p.Name(), URL: url}
	if per, ok := p.(PerOrg); ok {
		org, err := per.Org(rt, url)
		if err != nil {
			return "", key, err
		}
		if org != "" {
			own := auth.Key{Product: p.Name(), URL: url, Org: org}
			tok, err := store.Get(own)
			if !errors.Is(err, auth.ErrNoToken) {
				return tok, own, err
			}
		}
	}
	tok, err := store.Get(key)
	return tok, key, err
}

func (rt *Runtime) locked(ctx context.Context, f func() error) error {
	return asExit(auth.WithLock(ctx, filepath.Join(rt.Dir(), "auth.lock"), f))
}

// refresh trades the kept refresh token for an access token for
// resource. Refresh tokens rotate and a reused one ends the sign-in, so
// it runs under the lock, reads the refresh token there, and keeps the
// next one before anything else. Once sent, it isn't cancelled: auth may
// have rotated the token already, and dropping the answer would leave
// only the old one.
func (rt *Runtime) refresh(ctx context.Context, e auth.Endpoints, resource string) (secret.Token, error) {
	_, store, err := rt.Config()
	if err != nil {
		return "", err
	}
	key := auth.SignInKey(e.Issuer)
	refresh, err := store.Get(key)
	if errors.Is(err, auth.ErrNoToken) {
		return "", ErrNotSignedIn
	}
	if err != nil {
		return "", err
	}
	sent := context.WithoutCancel(ctx)
	tokens, err := auth.Refresh(sent, rt.authHTTP(), e, refresh, resource)
	if errors.Is(err, auth.ErrSignInEnded) {
		_ = store.Delete(key)
	}
	if err != nil {
		return "", err
	}
	if err := store.Set(key, tokens.Refresh); err != nil {
		// The old one is spent: end the sign-in cleanly rather than leave
		// it to end by reuse.
		_ = auth.Revoke(sent, rt.authHTTP(), e, tokens.Refresh)
		_ = store.Delete(key)
		return "", fmt.Errorf("couldn't keep the sign-in (%w); run chroma login", err)
	}
	return tokens.Access, ctx.Err()
}

// keep stores tok, for org alone when it's set. One sign-in has either a
// token for all of p or one for each organization, so the other kind is an
// earlier sign-in's and goes.
func (rt *Runtime) keep(ctx context.Context, p Product, url, org string, tok secret.Token) error {
	cfg, store, err := rt.Config()
	if err != nil {
		return err
	}
	key := auth.Key{Product: p.Name(), URL: url, Org: org}
	previous, _ := store.Get(key)
	if err := store.Set(key, tok); err != nil {
		return err
	}
	cfg.AddProductURL(p.Name(), url)
	orgs := cfg.ProductOrgs(p.Name(), url)
	if org == "" {
		for _, o := range orgs {
			_ = rt.forget(ctx, p, auth.Key{Product: p.Name(), URL: url, Org: o})
		}
		orgs = nil
	} else {
		_ = rt.forget(ctx, p, auth.Key{Product: p.Name(), URL: url})
		if !slices.Contains(orgs, org) {
			orgs = append(orgs, org)
		}
	}
	cfg.SetProductOrgs(p.Name(), url, orgs)
	if err := rt.SaveConfig(); err != nil {
		return err
	}
	if previous != "" && previous != tok {
		_ = p.Revoke(ctx, rt, url, previous) // Best effort: no longer kept here.
	}
	return nil
}

// ForgetProduct revokes and forgets p's tokens at url; false if none was
// kept.
func (rt *Runtime) ForgetProduct(ctx context.Context, p Product, url string) (bool, error) {
	_, store, err := rt.Config()
	if err != nil {
		return false, err
	}
	key := auth.Key{Product: p.Name(), URL: url}
	_, err = store.Get(key)
	if err != nil && !errors.Is(err, auth.ErrNoToken) {
		return false, err
	}
	kept := err == nil
	if kept {
		if err := rt.forget(ctx, p, key); err != nil {
			return true, err
		}
	}
	orgs, err := rt.ForgetOrgs(ctx, p, url)
	return kept || orgs, err
}

// ForgetOrgs revokes and forgets the tokens p has at url for single
// organizations; false if there were none. A new sign-in starts with it:
// they're the last one's.
func (rt *Runtime) ForgetOrgs(ctx context.Context, p Product, url string) (bool, error) {
	cfg, _, err := rt.Config()
	if err != nil {
		return false, err
	}
	orgs := cfg.ProductOrgs(p.Name(), url)
	if len(orgs) == 0 {
		return false, nil
	}
	for _, org := range orgs {
		if err := rt.forget(ctx, p, auth.Key{Product: p.Name(), URL: url, Org: org}); err != nil {
			return true, err
		}
	}
	cfg.SetProductOrgs(p.Name(), url, nil)
	return true, rt.SaveConfig()
}

// forget revokes and forgets the token kept under key, if there's one.
func (rt *Runtime) forget(ctx context.Context, p Product, key auth.Key) error {
	_, store, err := rt.Config()
	if err != nil {
		return err
	}
	tok, err := store.Get(key)
	if errors.Is(err, auth.ErrNoToken) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := p.Revoke(ctx, rt, key.URL, tok); err != nil {
		rt.Warn("couldn't revoke the token on %s (%s); it may still be valid: revoke it in %s's settings.",
			key.URL, render.Safe(err.Error()), p.Title())
	}
	return store.Delete(key)
}

// asExit gives sign-in failures their exit codes.
func asExit(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, auth.ErrDenied):
		return &exit.Err{Code: exit.Auth, Kind: "access_denied", Err: err}
	case errors.Is(err, auth.ErrExpired):
		return &exit.Err{Code: exit.Auth, Kind: "expired_token", Err: err}
	case errors.Is(err, auth.ErrSignInEnded):
		return &exit.Err{Code: exit.Auth, Kind: "sign_in_ended", Err: err}
	}
	return err
}

// trusts checks that the product at url signs in through this issuer,
// before an access token is sent to it.
func (rt *Runtime) trusts(ctx context.Context, e auth.Endpoints, p Product, url string) error {
	trusted, err := auth.Discover(ctx, rt.authHTTP(), url)
	if errors.Is(err, auth.ErrNoAuth) {
		return &exit.Err{Code: exit.Error, Kind: "no_auth", Err: noAuth{url, e.Issuer},
			Hint: fmt.Sprintf("until it does, set %s to a token from %s's settings", p.TokenEnv(), p.Title())}
	}
	if err != nil {
		return err
	}
	if trusted != e.Issuer {
		return fmt.Errorf("%s signs in through %s, not %s; refusing to send it a sign-in",
			url, render.Safe(trusted), e.Issuer)
	}
	return nil
}

// unknownURL is a product never signed in to at url.
type unknownURL struct{ title, url string }

func (e unknownURL) Error() string {
	return fmt.Sprintf("chroma hasn't signed in to %s at %s", e.title, e.url)
}

func (unknownURL) Is(target error) bool { return target == ErrUnknownURL }

// noAuth is a product that doesn't sign in through this issuer yet: not
// switched to auth, rather than too old for chroma.
type noAuth struct{ url, issuer string }

func (e noAuth) Error() string {
	return fmt.Sprintf("%s doesn't sign in through %s yet", e.url, e.issuer)
}

func (noAuth) Is(target error) bool { return target == auth.ErrNoAuth }

// notOn names p when the organization approved doesn't have it on, and
// says how to get it; other errors pass as they are.
func notOn(p Product, err error) error {
	if !errors.Is(err, auth.ErrNotForProduct) {
		return err
	}
	return &exit.Err{Code: exit.Error, Kind: "invalid_target",
		Err:  fmt.Errorf("%s %w", p.Title(), auth.ErrNotForProduct),
		Hint: fmt.Sprintf("run chroma login and approve an organization that has %s on", p.Title())}
}
