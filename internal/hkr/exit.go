package hkr

import (
	"context"
	"errors"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/channel"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/hkr/follow"
	"github.com/chrom-ar/chroma-cli/internal/hkr/target"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// Exit codes. They are a public contract: scripts and agents branch on
// them. HKr adds one to chroma's.
const (
	ExitOK    = exit.OK
	ExitError = exit.Error
	ExitUsage = exit.Usage
	ExitAuth  = exit.Auth
	ExitScan  = 4 // scans follow: the scan failed or was cancelled, or --fail-on matched.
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
		ns      notSignedIn
		apiErr  *api.Error
		refused *core.Refused
	)
	switch {
	case errors.As(err, &ue), errors.Is(err, target.ErrAmbiguous), errors.Is(err, target.ErrBadRef):
		return ExitUsage, "usage"
	case termsNotAccepted(err):
		return ExitAuth, "terms_not_accepted"
	case errors.As(err, &refused):
		// A narrowed token's 404 is the token's doing, like a read-only one's 403.
		_, kind := classify(refused.Err)
		return ExitAuth, kind
	case errors.As(err, &ns), errors.Is(err, channel.ErrRevoked):
		return ExitAuth, "unauthorized"
	case errors.As(err, &ae):
		return ExitAuth, "unauthorized"
	case errors.Is(err, auth.ErrDenied):
		return ExitAuth, "access_denied"
	case errors.Is(err, auth.ErrExpired):
		return ExitAuth, "expired_token"
	case errors.As(err, &apiErr):
		switch {
		case apiErr.Status == http.StatusUnauthorized,
			apiErr.Code == "read_only", apiErr.Code == "setup_scope", apiErr.Code == "access_denied", apiErr.Code == "expired_token":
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

// termsNotAccepted is HKr refusing until its terms are accepted, which
// happens in the web app: chroma never accepts for anyone.
func termsNotAccepted(err error) bool {
	var (
		apiErr *api.Error
		je     *channel.JoinError
		lost   *follow.AccessLostError
	)
	const code = "terms_not_accepted"
	return errors.As(err, &apiErr) && apiErr.Code == code ||
		errors.As(err, &je) && je.Code == code ||
		errors.As(err, &lost) && lost.Code == code
}

// hinted is an error with the next step the command worked out itself,
// from more than the error says.
type hinted struct {
	err  error
	hint string
}

func (h hinted) Error() string { return h.err.Error() }
func (h hinted) Unwrap() error { return h.err }

// hint is what to do next, when there's something to say.
func (a *app) hint(err error) string {
	var (
		ns     notSignedIn
		apiErr *api.Error
		h      hinted
	)
	switch {
	case errors.As(err, &h):
		return h.hint
	case termsNotAccepted(err):
		// From terms 2.0 the organization accepts, once, through an admin.
		if a.org != "" {
			return "an admin of " + a.org + " accepts them in the web app; then run this again"
		}
		return "an admin of the organization accepts them in the web app; then run this again"
	case errors.As(err, &ns):
		return "run: chroma login (or set HKR_TOKEN)"
	case errors.Is(err, api.ErrUnauthorized), errors.As(err, new(authError)):
		return "run: chroma login"
	case errors.Is(err, target.ErrAmbiguous):
		return "or set a default for this HKr: chroma hkr use <org>"
	case errors.As(err, &apiErr) && apiErr.Code == "insufficient_balance":
		// Billing lives on auth, and only HKr knows the organization's page
		// there; without it, HKr's message says where.
		if apiErr.URL != "" {
			return "add credit: " + render.Safe(apiErr.URL)
		}
		return ""
	case errors.As(err, &apiErr) && apiErr.Code == "not_verified" && a.domainArg != "":
		return "run: chroma hkr domains verify " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "not_attested" && a.domainArg != "":
		return "run: chroma hkr domains attest " + a.domainArg + " --name '<your full name>'"
	case errors.As(err, &apiErr) && apiErr.Code == "no_report":
		return "HKr writes a report only for a scan that confirmed something, and only where its report pass is on"
	case errors.As(err, &apiErr) && apiErr.Code == "report_writing":
		return "HKr is still writing it: run this again in a minute"
	case errors.As(err, &apiErr) && apiErr.Code == "no_connector" && a.domainArg != "":
		return "run: chroma hkr connector enroll " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "connector_offline" && a.domainArg != "":
		return "start the connector on its machine; see it: chroma hkr connector status " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "unsupported_arch" && a.domainArg != "":
		// Enrolling again replaces the connector, so a new machine is all it takes.
		return "enroll it on a 64-bit Intel, AMD or ARM machine: chroma hkr connector enroll " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "unknown_leftover" && a.domainArg != "":
		return "see them: chroma hkr connector status " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "connector_timeout":
		return "the connector didn't answer in time: run this again"
	case errors.As(err, &apiErr) && apiErr.Code == "boundary_mismatch" && a.domainArg != "":
		return "the connector takes the network's exclusions when it reconnects; see it: chroma hkr connector status " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "boundary_not_reported" && a.domainArg != "":
		return "the connector reports it when it first connects; see it: chroma hkr connector status " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "run_already_active" && a.domainArg != "":
		return "see it: chroma hkr scans show " + a.domainArg
	case errors.As(err, &apiErr) && apiErr.Code == "forbidden":
		who := "ask an admin of the organization"
		if a.org != "" {
			who = "ask an admin of " + a.org
		}
		if apiErr.Area != "" && apiErr.Right != "" {
			who += " for the right to " + render.Safe(apiErr.Right) + " " + render.Safe(apiErr.Area)
		}
		return who
	}
	return ""
}

// toExit turns an HKr failure into what chroma reports: its exit code,
// its JSON error code, the fields a validation error names, the page
// HKr named, and what to do next.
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
		if apiErr.Area != "" {
			e.Extra = map[string]string{"area": apiErr.Area, "right": apiErr.Right}
		}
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
func (a *app) reportError(err error) {
	exit.Report(a.env.Stderr, a.rt.Flags.JSON, a.toExit(err), "chroma hkr --help")
}

// renewed replaces a kept token HKr refused (revoked in its settings)
// with one from the sign-in, so the command can run again: only while
// nothing it sent went through, since a command of several requests
// (scans start --follow) would otherwise start a second scan.
func (a *app) renewed(ctx context.Context, err error) bool {
	if !errors.Is(err, api.ErrUnauthorized) || a.session == nil || a.session.fromEnv || a.renewing || a.writes.Done() {
		return false
	}
	a.renewing = true
	renewed, renewErr := a.rt.Renew(ctx, Product{}, a.session.url)
	if renewErr != nil || !renewed {
		return false
	}
	a.session = nil
	return true
}
