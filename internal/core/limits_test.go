package core_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

const settings = "http://hkr.test/users/settings"

func login(approve string) exit.Fix {
	return exit.Fix{Do: "run chroma login, which the person approves " + approve, Run: "chroma login", By: exit.ByPerson}
}

// Every way past a token's limit is listed, the one an agent can take
// alone first, and only when it would work.
func TestRefusedFixes(t *testing.T) {
	refused := errors.New("This token is read-only.")
	tests := []struct {
		name  string
		r     core.Refused
		hint  string
		fixes []exit.Fix
	}{
		{
			name: "read-only, chroma login's",
			r:    core.Refused{Err: refused, Limit: core.ReadOnly, Env: "HKR_TOKEN", Settings: settings},
			fixes: []exit.Fix{
				login(`with "Read only" off`),
				{Do: "set HKR_TOKEN to a token with write access, made at " + settings, URL: settings, By: exit.ByPerson},
			},
		},
		{
			name: "read-only, HKR_TOKEN's, the kept one can",
			r:    core.Refused{Err: refused, Limit: core.ReadOnly, Env: "HKR_TOKEN", FromEnv: true, KeptCan: true, Settings: settings},
			hint: "It's the token in HKR_TOKEN.",
			fixes: []exit.Fix{
				{Do: "unset HKR_TOKEN: the token chroma login keeps can do this", By: exit.ByAgent},
				{Do: "set HKR_TOKEN to a token with write access, made at " + settings, URL: settings, By: exit.ByPerson},
				{Do: `run chroma login, which the person approves with "Read only" off; then unset HKR_TOKEN`, Run: "chroma login", By: exit.ByPerson},
			},
		},
		{
			name: "no setup changes, chroma login's",
			r:    core.Refused{Err: refused, Limit: core.NoSetup, Env: "HKR_TOKEN", Settings: settings},
			fixes: []exit.Fix{
				login(`with "Read only" off and "Setup changes" on`),
				{Do: "set HKR_TOKEN to a token made with Setup changes on, made at " + settings, URL: settings, By: exit.ByPerson},
			},
		},
		{
			name: "another organization, HKR_TOKEN's, the kept one can't",
			r:    core.Refused{Err: refused, Limit: core.OtherOrg, Org: "acme", Env: "HKR_TOKEN", FromEnv: true, Settings: settings},
			hint: "The token in HKR_TOKEN only sees acme.",
			fixes: []exit.Fix{
				{Do: "set HKR_TOKEN to a token for every organization, or for this one, made at " + settings, URL: settings, By: exit.ByPerson},
				{Do: `run chroma login, which the person approves with "Only acme" off; then unset HKR_TOKEN`, Run: "chroma login", By: exit.ByPerson},
			},
		},
		{
			name: "another organization, chroma login's",
			r:    core.Refused{Err: refused, Limit: core.OtherOrg, Org: "acme", Env: "HKR_TOKEN", Settings: settings},
			hint: "This token only sees acme.",
			fixes: []exit.Fix{
				login(`with "Only acme" off`),
				{Do: "set HKR_TOKEN to a token for every organization, or for this one, made at " + settings, URL: settings, By: exit.ByPerson},
			},
		},
		{
			name: "read-only, an agent's HKR_TOKEN, the kept one can",
			r:    core.Refused{Err: refused, Limit: core.ReadOnly, Env: "HKR_TOKEN", FromEnv: true, KeptCan: true, Agent: true, Settings: settings},
			hint: "It's the token in HKR_TOKEN.",
			fixes: []exit.Fix{
				{Do: "unset HKR_TOKEN: the token chroma login keeps can do this", By: exit.ByAgent},
				{Do: "ask the person to: set HKR_TOKEN to a token with write access, made at " + settings, URL: settings, By: exit.ByPerson},
				{Do: `ask the person to: run chroma login --agent, which the person approves with "Read only" off; then unset HKR_TOKEN`, Run: "chroma login --agent", By: exit.ByPerson},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Hint(); got != tt.hint {
				t.Errorf("Hint() = %q, want %q", got, tt.hint)
			}
			if got := tt.r.Fixes(); !reflect.DeepEqual(got, tt.fixes) {
				t.Errorf("Fixes() =\n%#v\nwant\n%#v", got, tt.fixes)
			}
			if !errors.Is(&tt.r, refused) {
				t.Error("the refusal doesn't unwrap to the product's error")
			}
		})
	}
}
