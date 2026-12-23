package core

import (
	"slices"

	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// Limit is what a product's token lacked when the product refused it.
type Limit int

// The limits a product checks a token against.
const (
	ReadOnly Limit = iota + 1 // It can't change anything.
	NoSetup                   // Made without setup changes (HKr).
	OtherOrg                  // Narrowed to another organization: the one asked for answers 404.
)

// Refused is a command a token's limits stopped, with what can fix it:
// a token is chosen when the person approves it, so most fixes are the
// person's, and an agent is told which one it can take alone.
type Refused struct {
	Err      error
	Limit    Limit
	Env      string // The product's token variable (HKR_TOKEN).
	FromEnv  bool   // The refused token came from Env, not from chroma login.
	KeptCan  bool   // With FromEnv: the token chroma login keeps would be let through.
	Agent    bool   // The refused token was made for an agent: the person's fixes are for it to ask.
	Settings string // The product's page where the person makes tokens; "" when it has none.
	Org      string // OtherOrg: the one organization the token sees.
}

func (r *Refused) Error() string { return r.Err.Error() }
func (r *Refused) Unwrap() error { return r.Err }

// Hint says which token it was, when the product's message can't.
func (r *Refused) Hint() string {
	switch {
	case r.Limit == OtherOrg && r.FromEnv:
		return "The token in " + r.Env + " only sees " + r.Org + "."
	case r.Limit == OtherOrg:
		return "This token only sees " + r.Org + "."
	case r.FromEnv:
		return "It's the token in " + r.Env + "."
	}
	return ""
}

// Fixes is every way past the limit: unsetting Env first, when that
// alone would do, then a token from the settings page, then a new
// approval.
func (r *Refused) Fixes() []exit.Fix {
	var token, approve string
	switch r.Limit {
	case ReadOnly:
		token, approve = "a token with write access", `with "Read only" off`
	case NoSetup:
		token, approve = "a token made with Setup changes on", `with "Read only" off and "Setup changes" on`
	case OtherOrg:
		token, approve = "a token for every organization, or for this one", `with "Only `+r.Org+`" off`
	}
	// An agent's new approval asks for an agent's token again, or the new
	// tokens would lose the mark unless the person thought of it.
	run := "chroma login"
	if r.Agent {
		run += " --agent"
	}
	set := exit.Fix{Do: "set " + r.Env + " to " + token + ", made at " + r.Settings, URL: r.Settings, By: exit.ByPerson}
	login := exit.Fix{Do: "run " + run + ", which the person approves " + approve, Run: run, By: exit.ByPerson}
	var fixes []exit.Fix
	switch {
	case !r.FromEnv:
		fixes = []exit.Fix{login, set}
	case r.KeptCan:
		login.Do += "; then unset " + r.Env
		fixes = []exit.Fix{{Do: "unset " + r.Env + ": the token chroma login keeps can do this", By: exit.ByAgent}, set, login}
	default:
		login.Do += "; then unset " + r.Env
		fixes = []exit.Fix{set, login}
	}
	if r.Settings == "" {
		fixes = slices.DeleteFunc(fixes, func(f exit.Fix) bool { return f == set })
	}
	if r.Agent {
		for i := range fixes {
			if fixes[i].By == exit.ByPerson {
				fixes[i].Do = "ask the person to: " + fixes[i].Do
			}
		}
	}
	return fixes
}
