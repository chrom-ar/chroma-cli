package collector

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/collector/target"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// app is one run of chroma collector: chroma's runtime, Collector's
// flags, and what it worked out along the way.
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
	tokenMe  *tokenMe    // What Collector said of the session's token, once asked.

	fileRead bool // The project file, once looked for.
	file     target.Given
	filePath string
	fileErr  error
}

type globalFlags struct {
	url, org, project string
}

// config is chroma's settings and where tokens are kept.
func (a *app) config() (*auth.Config, error) {
	cfg, _, err := a.rt.Config()
	return cfg, err
}

// session is the Collector in use, the token for it and where it came
// from, and the language asked for.
type session struct {
	url     string
	token   secret.Token
	fromEnv bool
	lang    string
}

// resolve works out the session: URL from --url, COLLECTOR_URL, the last
// sign-in, the default; token from COLLECTOR_TOKEN (may be empty: see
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

	if s.url, err = (Product{}).URL(a.rt, a.flags.url); err != nil {
		return nil, err
	}

	if t := strings.TrimSpace(a.env.Getenv("COLLECTOR_TOKEN")); t != "" {
		s.token, s.fromEnv = secret.Token(t), true
	}
	a.session = s
	return s, nil
}

// notSignedIn is the error for a Collector without a token.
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

// signedIn is the session with its token: COLLECTOR_TOKEN, the one
// kept, or one got now from chroma's sign-in.
func (a *app) signedIn(ctx context.Context) (*session, error) {
	s, err := a.resolve()
	if err != nil {
		return nil, err
	}
	if s.token != "" {
		return s, nil
	}
	tok, err := a.rt.ProductToken(ctx, Product{}, s.url)
	if errors.Is(err, core.ErrNotSignedIn) {
		return nil, notSignedIn{s.url}
	}
	if err != nil {
		return nil, err
	}
	s.token = tok
	return s, nil
}

// resolver chooses the organization and project for c.
func (a *app) resolver(c *api.Client) (*target.Resolver, error) {
	return a.resolverFor(c, c.Origin())
}

// resolverFor is resolver without a client, to say what's named: api may
// be nil then, as long as nothing is asked.
func (a *app) resolverFor(c target.API, url string) (*target.Resolver, error) {
	file, _, err := a.projectFile()
	if err != nil {
		return nil, err
	}
	r := &target.Resolver{
		API:  c,
		Flag: target.Given{Org: a.flags.org, Project: a.flags.project},
		Env:  target.Given{Org: a.env.Getenv("COLLECTOR_ORG"), Project: a.env.Getenv("COLLECTOR_PROJECT")},
		File: file,
	}
	if d, ok := a.defaultFor(url); ok {
		r.Default = target.Given{Org: d.Org, Project: d.Project}
	}
	return r, nil
}

// projectFile is the nearest project file above the working directory,
// read once; path is "" with none.
func (a *app) projectFile() (target.Given, string, error) {
	if !a.fileRead {
		a.file, a.filePath, a.fileErr = target.FindFile(a.env.Dir)
		if a.fileErr != nil {
			a.fileErr = usageError{a.fileErr}
		}
		a.fileRead = true
	}
	return a.file, a.filePath, a.fileErr
}

// defaultFor is what chroma collector use chose for the Collector at url.
func (a *app) defaultFor(url string) (Default, bool) {
	s, err := a.settings()
	if err != nil {
		return Default{}, false
	}
	d, ok := s.Defaults[url]
	return d, ok
}

// project is a signed-in client and the organization and project to work
// on; slug, when given, names the project.
func (a *app) project(ctx context.Context, slug string) (*api.Client, string, string, error) {
	c, err := a.client(ctx)
	if err != nil {
		return nil, "", "", err
	}
	r, err := a.resolver(c)
	if err != nil {
		return nil, "", "", err
	}
	org, err := r.Org(ctx)
	if err != nil {
		return nil, "", "", err
	}
	a.org = org
	if slug == "" {
		if slug, err = r.Project(ctx, org); err != nil {
			return nil, "", "", err
		}
	}
	return c, org, slug, nil
}

// printJSON writes Collector's JSON as is.
func (a *app) printJSON(raw []byte) error { return render.JSON(a.env.Stdout, raw) }

// out writes a result line to stdout.
func (a *app) out(format string, args ...any) { fmt.Fprintf(a.env.Stdout, format+"\n", args...) }

// progress writes to stderr unless --quiet.
func (a *app) progress(format string, args ...any) {
	if !a.rt.Flags.Quiet {
		fmt.Fprintf(a.env.Stderr, format+"\n", args...)
	}
}

// warn writes a warning to stderr, even with --quiet.
func (a *app) warn(format string, args ...any) {
	fmt.Fprintf(a.env.Stderr, "warning: "+format+"\n", args...)
}

// tokenMe is GET /me for token, asked once; me is nil when Collector
// couldn't answer. The token is kept with it because a renewal swaps the
// session's token mid-run.
type tokenMe struct {
	token secret.Token
	me    *api.Me
}

// sessionMe is what Collector says of the session's token, or false when
// it can't be asked: several error checks need it, and one request
// serves them all.
func (a *app) sessionMe(ctx context.Context) (*api.Me, bool) {
	if a.tokenMe == nil || a.tokenMe.token != a.session.token {
		me, _ := a.me(ctx, a.session.token)
		a.tokenMe = &tokenMe{a.session.token, me}
	}
	return a.tokenMe.me, a.tokenMe.me != nil
}
