package abu

import (
	"cmp"
	"context"
	"errors"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/abu/target"
	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// Exit codes. They are a public contract: scripts and agents branch on
// them.
const (
	ExitOK    = exit.OK
	ExitError = exit.Error
	ExitUsage = exit.Usage
	ExitAuth  = exit.Auth
)

// usageError marks an error caused by how the command was invoked.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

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
		ns      notSignedIn
		apiErr  *api.Error
		refused *core.Refused
	)
	switch {
	case errors.As(err, &ue), errors.Is(err, target.ErrAmbiguous), errors.Is(err, target.ErrBadRef):
		return ExitUsage, "usage"
	case termsPending(err):
		return ExitAuth, "terms_pending"
	case errors.As(err, &refused):
		// A narrowed token's 404 is the token's doing, like a read-only one's 403.
		_, kind := classify(refused.Err)
		return ExitAuth, kind
	case errors.As(err, &ns):
		return ExitAuth, "unauthorized"
	case errors.Is(err, auth.ErrDenied):
		return ExitAuth, "access_denied"
	case errors.Is(err, auth.ErrExpired):
		return ExitAuth, "expired_token"
	case errors.As(err, &apiErr):
		switch {
		case apiErr.Status == http.StatusUnauthorized,
			apiErr.Code == "read_only", apiErr.Code == "access_denied", apiErr.Code == "expired_token":
			return ExitAuth, apiErr.Code
		case apiErr.Status == http.StatusBadRequest:
			return ExitUsage, apiErr.Code
		}
		return ExitError, apiErr.Code
	case errors.Is(err, context.Canceled):
		return ExitError, "interrupted"
	}
	return ExitError, "error"
}

func exitCode(err error) int {
	code, _ := classify(err)
	return code
}

// termsPending is Abu refusing until the organization accepts its terms,
// which an owner does at auth: chroma never accepts for anyone.
func termsPending(err error) bool {
	var apiErr *api.Error
	return errors.As(err, &apiErr) && apiErr.Code == "terms_pending"
}

// hint is what to do next, when there's something to say.
func (a *app) hint(err error) string {
	var (
		ns     notSignedIn
		apiErr *api.Error
	)
	org := cmp.Or(a.org, "the organization")
	switch {
	case termsPending(err) && errors.As(err, &apiErr) && apiErr.URL != "":
		return "an owner of " + org + " accepts them at " + render.Safe(apiErr.URL) + "; then run this again"
	case errors.As(err, &ns), errors.Is(err, api.ErrUnauthorized):
		return "run: chroma login"
	case errors.Is(err, target.ErrAmbiguous):
		return "or set a default for this Abu: chroma abu use <org>"
	case errors.As(err, &apiErr) && apiErr.Code == "key_reused":
		return "to send something new, pass another --key, or none"
	case errors.As(err, &apiErr) && apiErr.Code == "forbidden":
		return "ask an admin of " + org
	}
	return ""
}

// toExit turns an Abu failure into what chroma reports: its exit code,
// its JSON error code, the fields a validation error names, the page
// Abu named, and what to do next.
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
		e.Fields, e.URL = apiErr.Fields, apiErr.URL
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

// renewed replaces a kept token Abu refused (revoked in its settings)
// with one from the sign-in, so the command can run again: only while
// nothing it sent went through, so nothing is posted twice.
func (a *app) renewed(ctx context.Context, err error) bool {
	if !errors.Is(err, api.ErrUnauthorized) || a.session == nil || a.session.fromEnv || a.renewing || a.writes.Done() {
		return false
	}
	a.renewing = true
	renewed, renewErr := a.rt.Renew(ctx, a.product(), a.session.url)
	if renewErr != nil || !renewed {
		return false
	}
	a.session = nil
	return true
}
