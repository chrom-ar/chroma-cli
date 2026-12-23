package collector

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/collector/target"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// usageError marks an error caused by how the command was invoked.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// authError marks an error that means the token can't be used: exit 3.
type authError struct{ err error }

func (e authError) Error() string { return e.err.Error() }
func (e authError) Unwrap() error { return e.err }

// classify picks the exit code and the JSON error code for err.
func classify(err error) (int, string) {
	var ee *exit.Err
	if errors.As(err, &ee) {
		return ee.Code, ee.Kind
	}
	if code, kind := exit.Classify(err); kind == "" {
		return code, kind // Nothing, or reported already.
	}
	var (
		ue      usageError
		ae      authError
		fe      failure
		ns      notSignedIn
		apiErr  *api.Error
		refused *core.Refused
	)
	switch {
	case errors.As(err, &refused):
		// A narrowed token's 404 is the token's doing, like a read-only one's 403.
		_, kind := classify(refused.Err)
		return exit.Auth, kind
	case errors.As(err, &fe):
		_, kind := classify(fe.err)
		if kind == "usage" {
			kind = "error"
		}
		return exit.Error, kind
	case errors.As(err, &ue), errors.Is(err, target.ErrAmbiguous), errors.Is(err, target.ErrBadIssue):
		return exit.Usage, "usage"
	case errors.As(err, &ns):
		return exit.Auth, "unauthorized"
	case errors.As(err, &ae):
		return exit.Auth, "unauthorized"
	case errors.Is(err, auth.ErrDenied):
		return exit.Auth, "access_denied"
	case errors.Is(err, auth.ErrExpired):
		return exit.Auth, "expired_token"
	case errors.As(err, &apiErr):
		switch {
		case apiErr.Status == http.StatusUnauthorized,
			apiErr.Code == "read_only", apiErr.Code == "access_denied", apiErr.Code == "expired_token":
			return exit.Auth, apiErr.Code
		case apiErr.Status == http.StatusBadRequest:
			return exit.Usage, apiErr.Code
		}
		return exit.Error, apiErr.Code
	case errors.Is(err, context.Canceled):
		return exit.Error, "interrupted"
	}
	return exit.Error, "error"
}

// hint is what to do next, when there's something to say.
func (a *app) hint(err error) string {
	var (
		ns     notSignedIn
		apiErr *api.Error
	)
	switch {
	case errors.As(err, &ns):
		return "run: chroma login (or set COLLECTOR_TOKEN)"
	case errors.Is(err, api.ErrUnauthorized), errors.As(err, new(authError)):
		return "run: chroma login"
	case errors.Is(err, target.ErrAmbiguous):
		return "or set a default for this Collector: chroma collector use <org>[/<project>]"
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusTooManyRequests:
		// The client already waited as told, several times.
		return "Collector still asked to wait after several tries: run fewer commands against this organization at once, then try again"
	case errors.As(err, &apiErr) && apiErr.Code == "forbidden":
		ask := "ask an owner of " + cmp.Or(a.org, "the organization")
		if apiErr.Area != "" && apiErr.Level != "" {
			return fmt.Sprintf("it needs %s: %s; %s for a role with it", render.Safe(apiErr.Area), render.Safe(apiErr.Level), ask)
		}
		return ask
	}
	return ""
}

// toExit turns a Collector failure into what chroma reports: its exit
// code, its JSON error code, the fields a validation error names, and
// what to do next.
func (a *app) toExit(err error) error {
	if errors.As(err, new(*exit.Err)) {
		return err // Reported as chroma's core put it, hint and all.
	}
	code, kind := classify(err)
	if kind == "" {
		return err
	}
	e := &exit.Err{Code: code, Kind: kind, Hint: a.hint(err), Err: err}
	var (
		apiErr  *api.Error
		refused *core.Refused
	)
	if errors.As(err, &apiErr) {
		e.Fields, e.Accepted = apiErr.Fields, apiErr.Accepted
	}
	switch {
	case errors.As(err, &refused):
		e.Hint, e.Fixes = refused.Hint(), refused.Fixes()
		e.Agent = refused.Agent
	case kind == "forbidden" && e.Hint != "":
		e.Fixes, e.Hint = []exit.Fix{{Do: e.Hint, By: exit.ByPerson}}, ""
	}
	return e
}

// wrapErrors makes every command under c report through toExit.
func wrapErrors(c *cobra.Command, a *app) {
	if run := c.RunE; run != nil {
		c.RunE = func(cmd *cobra.Command, args []string) error {
			err := run(cmd, args)
			if a.renewed(cmd.Context(), err) {
				err = run(cmd, args)
			}
			return a.toExit(a.limits(cmd.Context(), err))
		}
	}
	if check := c.Args; check != nil {
		c.Args = func(cmd *cobra.Command, args []string) error { return a.toExit(check(cmd, args)) }
	}
	for _, sub := range c.Commands() {
		wrapErrors(sub, a)
	}
}

// reportError reports err now, for commands that go on after one fails.
func (a *app) reportError(ctx context.Context, err error) {
	exit.Report(a.env.Stderr, a.rt.Flags.JSON, a.toExit(a.limits(ctx, err)), "chroma collector --help")
}

func exitCode(err error) int {
	code, _ := classify(err)
	return code
}

// renewed replaces a kept token Collector refused (revoked in its
// settings) with one from the sign-in, so the command can run again.
// Collector refuses a token before changing anything, so running again
// doesn't repeat a change.
func (a *app) renewed(ctx context.Context, err error) bool {
	if !errors.Is(err, api.ErrUnauthorized) || a.session == nil || a.session.fromEnv || a.renewing || a.writes.Done() {
		return false
	}
	a.renewing = true
	url := a.session.url
	renewed, renewErr := a.rt.Renew(ctx, Product{}, url)
	if renewErr != nil || !renewed {
		return false
	}
	a.session = nil
	return true
}
