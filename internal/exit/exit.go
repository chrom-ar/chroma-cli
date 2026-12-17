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
	// The values the server accepts, by field, when it named them; JSON
	// only, since the field's message already lists them for people.
	Accepted map[string][]string
	Hint     string            // What to do next, printed after the error.
	URL      string            // A page the server named (where to accept terms); JSON only.
	Fixes    []Fix             // Every way to get past it, printed after the hint.
	Agent    bool              // The token was made for an agent; JSON only.
	Extra    map[string]string // More the server said, under its own names; JSON only.
	Err      error
}

// Fix is one way past a failure. By says who can take it, so an agent
// takes its own and stops to ask the person for the rest.
type Fix struct {
	Do  string `json:"do"`            // What to do, as a person reads it.
	Run string `json:"run,omitempty"` // The command it runs, when it's one.
	URL string `json:"url,omitempty"` // The page it happens on, when it's one.
	By  string `json:"by"`            // ByAgent or ByPerson.
}

// Who can take a Fix.
const (
	ByAgent  = "agent"  // Anyone running chroma, an agent too.
	ByPerson = "person" // Only the person: an approval, a page signed in to, a choice that's theirs.
)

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
	var (
		fields   map[string][]string
		accepted map[string][]string
		fixes    []Fix
		agent    bool
		extra    map[string]string
	)
	hint, page := "", ""
	if errors.As(err, &e) {
		fields, accepted, hint, page, fixes, agent, extra = e.Fields, e.Accepted, e.Hint, e.URL, e.Fixes, e.Agent, e.Extra
	}
	msg := render.Safe(err.Error())
	if asJSON {
		out := map[string]any{}
		for k, v := range extra {
			out[k] = render.Safe(v)
		}
		out["code"], out["message"] = kind, msg
		if len(fields) > 0 {
			out["fields"] = fields
		}
		if len(accepted) > 0 {
			out["accepted"] = accepted
		}
		if page != "" {
			out["url"] = render.Safe(page)
		}
		if hint != "" {
			out["hint"] = hint
		}
		if len(fixes) > 0 {
			out["fixes"] = fixes
		}
		if agent {
			out["agent"] = true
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
	switch {
	case len(fixes) == 1:
		fmt.Fprintln(w, render.Safe(fixes[0].Do))
	case len(fixes) > 1:
		fmt.Fprintln(w, "To fix it, any of:")
		for _, f := range fixes {
			fmt.Fprintf(w, "  - %s\n", render.Safe(f.Do))
		}
	}
	if kind == "usage" {
		fmt.Fprintf(w, "Run %s for usage.\n", usageHelp)
	}
}
