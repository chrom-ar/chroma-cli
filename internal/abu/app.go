package abu

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/abu/target"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// app is one run of chroma abu: chroma's runtime, Abu's flags, and what
// it worked out along the way.
type app struct {
	rt    *core.Runtime
	env   core.Env
	flags globalFlags

	session *session
	saved   *settings
	// renewing: a refused token was replaced once already in this run.
	renewing bool
	writes   core.Writes // What this run changed, so it isn't run again after.
	org      string      // Once known, for error hints.
	tokenMe  *tokenMe    // What Abu said of the session's token, once asked.
}

type globalFlags struct {
	url, org string
	yes      bool
}

// session is the Abu in use, the token for it and where it came from,
// and the language asked for.
type session struct {
	url     string
	token   secret.Token
	fromEnv bool
	lang    string
}

// resolve works out the session: URL from --url, ABU_URL, the last
// sign-in, the default; token from ABU_TOKEN (may be empty: see
// signedIn).
func (a *app) resolve() (*session, error) {
	if a.session != nil {
		return a.session, nil
	}
	s := &session{}
	lang, err := a.rt.Lang()
	if err != nil {
		return nil, err
	}
	s.lang = lang
	if s.url, err = a.product().URL(a.rt, a.flags.url); err != nil {
		return nil, err
	}
	if t := strings.TrimSpace(a.env.Getenv("ABU_TOKEN")); t != "" {
		s.token, s.fromEnv = secret.Token(t), true
	}
	a.session = s
	return s, nil
}

// notSignedIn is the error for an Abu without a token.
type notSignedIn struct{ url string }

func (e notSignedIn) Error() string { return fmt.Sprintf("not signed in to %s.", e.url) }

func (a *app) userAgent() string { return a.rt.UserAgent() }

// newClient returns an API client for url with tok (which may be empty).
func (a *app) newClient(url string, tok secret.Token, lang string) (*api.Client, error) {
	c, err := api.New(api.Options{
		URL:        url,
		Token:      tok,
		Lang:       lang,
		UserAgent:  a.userAgent(),
		HTTPClient: a.writes.Client(a.env.HTTPClient),
		Logger:     a.rt.Logger,
		Sleep:      a.env.Sleep,
	})
	if err != nil {
		return nil, usageError{err}
	}
	return c, nil
}

// client is a signed-in client for the session.
func (a *app) client(ctx context.Context) (*api.Client, error) {
	s, err := a.signedIn(ctx)
	if err != nil {
		return nil, err
	}
	return a.newClient(s.url, s.token, s.lang)
}

// signedIn is the session with its token: ABU_TOKEN, the one kept, or
// one got now from chroma's sign-in.
func (a *app) signedIn(ctx context.Context) (*session, error) {
	s, err := a.resolve()
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		return s, nil
	}
	tok, err := a.rt.ProductToken(ctx, a.product(), s.url)
	if errors.Is(err, core.ErrNotSignedIn) {
		return nil, notSignedIn{s.url}
	}
	if err != nil {
		return nil, err
	}
	s.token = tok
	return s, nil
}

// product is Abu with the organization --org names, which decides whose
// token an agent uses.
func (a *app) product() Product { return Product{org: a.flags.org} }

// inOrg is a signed-in client and the organization to work on.
func (a *app) inOrg(ctx context.Context) (*api.Client, string, error) {
	c, err := a.client(ctx)
	if err != nil {
		return nil, "", err
	}
	named, err := a.product().Org(a.rt, c.Origin())
	if err != nil {
		return nil, "", err
	}
	org, err := target.Org(ctx, c, named)
	if err != nil {
		return nil, "", err
	}
	a.org = org
	return c, org, nil
}

// defaultFor is what chroma abu use chose for the Abu at url.
func (a *app) defaultFor(url string) (Default, bool) {
	s, err := a.settings()
	if err != nil {
		return Default{}, false
	}
	d, ok := s.Defaults[url]
	return d, ok
}

// printJSON writes Abu's JSON as is.
func (a *app) printJSON(raw []byte) error { return render.JSON(a.env.Stdout, raw) }

func (a *app) out(format string, args ...any)      { a.rt.Out(format, args...) }
func (a *app) progress(format string, args ...any) { a.rt.Progress(format, args...) }

// tokenMe is GET /me for token, asked once; me is nil when Abu
// couldn't answer. The token is kept with it because a renewal swaps the
// session's token mid-run.
type tokenMe struct {
	token secret.Token
	me    *api.Me
}

// sessionMe is what Abu says of the session's token, or false when it
// can't be asked: several error checks need it, and one request serves
// them all.
func (a *app) sessionMe(ctx context.Context) (*api.Me, bool) {
	if a.tokenMe == nil || a.tokenMe.token != a.session.token {
		me, _ := a.me(ctx, a.session.token)
		a.tokenMe = &tokenMe{a.session.token, me}
	}
	return a.tokenMe.me, a.tokenMe.me != nil
}
