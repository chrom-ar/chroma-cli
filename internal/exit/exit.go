// Package exit holds chroma's exit codes and how a failed command is
// reported, for every product alike.
package exit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/render"
)

// Exit codes are a public contract: scripts and agents branch on them.
const (
	OK    = 0 // Done.
	Error = 1 // Refused or failed: not found, not allowed, validation, network, server error.
	Usage = 2 // Wrong usage (unknown flag, missing argument).
	Auth  = 3 // Not signed in, a rejected or revoked token, or a read-only token asked to change something.
)

// Err is a failure with what reporting it needs.
type Err struct {
	Code   int
	Kind   string              // The JSON error code: "usage", "unauthorized", an API code...
	Fields map[string][]string // Validation errors, by field.
	Hint   string              // What to do next, printed after the error.
	URL    string              // A page the server named (where to accept terms); JSON only.
	Err    error
}

func (e *Err) Error() string { return e.Err.Error() }
func (e *Err) Unwrap() error { return e.Err }

// UsageErr marks err as caused by how the command was invoked.
func UsageErr(err error) error { return &Err{Code: Usage, Kind: "usage", Err: err} }

type silent struct{ code int }

func (e silent) Error() string { return fmt.Sprintf("exit %d", e.code) }

// Silent is a failure that has been reported already.
func Silent(code int) error { return silent{code} }

// Classify picks the exit code and the JSON error code for err.
func Classify(err error) (code int, kind string) {
	var (
		s silent
		e *Err
	)
	switch {
	case err == nil:
		return OK, ""
	case errors.As(err, &s):
		return s.code, ""
	case errors.As(err, &e):
		return e.Code, e.Kind
	case errors.Is(err, context.Canceled):
		return Error, "interrupted"
	}
	return Error, "error"
}

// Report writes err to w: "error:" lines, or one JSON object when
// asJSON. A usage mistake (kind "usage") ends pointing to usageHelp
// ("chroma --help"); a server's 400 is not one.
// An interruption is the person's own doing, so it says nothing.
func Report(w io.Writer, asJSON bool, err error, usageHelp string) {
	_, kind := Classify(err)
	if kind == "" || errors.Is(err, context.Canceled) {
		return
	}
	var e *Err
	var fields map[string][]string
	hint, page := "", ""
	if errors.As(err, &e) {
		fields, hint, page = e.Fields, e.Hint, e.URL
	}
	msg := render.Safe(err.Error())
	if asJSON {
		out := map[string]any{"code": kind, "message": msg}
		if len(fields) > 0 {
			out["fields"] = fields
		}
		if page != "" {
			out["url"] = render.Safe(page)
		}
		b, _ := json.Marshal(map[string]any{"error": out})
		fmt.Fprintf(w, "%s\n", b)
		return
	}
	fmt.Fprintf(w, "error: %s\n", msg)
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		fmt.Fprintf(w, "  %s: %s\n", render.Safe(name), render.Safe(strings.Join(fields[name], ", ")))
	}
	if hint != "" {
		fmt.Fprintln(w, hint)
	}
	if kind == "usage" {
		fmt.Fprintf(w, "Run %s for usage.\n", usageHelp)
	}
}
