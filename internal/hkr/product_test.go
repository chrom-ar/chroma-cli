package hkr

import (
	"slices"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// An agent's token says so wherever its access is shown.
func TestAccessTextForAnAgent(t *testing.T) {
	for _, tt := range []struct {
		t    api.TokenInfo
		want string
	}{
		{api.TokenInfo{Access: "write", Agent: true}, "write access, for an agent"},
		{api.TokenInfo{Access: "read", Agent: true}, "read-only access, for an agent"},
		{api.TokenInfo{Access: "write", Setup: true, Agent: true}, "write access, setup changes, for an agent"},
		{api.TokenInfo{Access: "write"}, "write access"},
	} {
		if got := accessText(tt.t); got != tt.want {
			t.Errorf("accessText(%+v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}

// An agent signing in is sent to the guide first.
func TestNextStepsForAnAgent(t *testing.T) {
	acme := []api.Organization{{Slug: "acme", Name: "Acme", Role: "admin"}}
	got := nextSteps(&api.Me{Token: api.TokenInfo{Agent: true}, Organizations: acme})
	want := []string{"Next: chroma hkr guide", "You're in Acme (admin). Next: chroma hkr findings list"}
	if !slices.Equal(got, want) {
		t.Errorf("agent: %q, want %q", got, want)
	}
	if got := nextSteps(&api.Me{Organizations: acme}); !slices.Equal(got, want[1:]) {
		t.Errorf("person: %q, want %q", got, want[1:])
	}
}
