package collector

import (
	"slices"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
)

// An agent's token says so wherever its access is shown.
func TestAccessTextForAnAgent(t *testing.T) {
	for _, tt := range []struct {
		t    api.TokenInfo
		want string
	}{
		{api.TokenInfo{Access: "write", Agent: true}, "write access, for an agent"},
		{api.TokenInfo{Access: "read", Agent: true}, "read-only access, for an agent"},
		{api.TokenInfo{Access: "read"}, "read-only access"},
	} {
		if got := accessText(tt.t); got != tt.want {
			t.Errorf("accessText(%+v) = %q, want %q", tt.t, got, tt.want)
		}
	}
}

// An agent signing in is sent to the guide first, without the line that
// points an agent to it.
func TestNextStepsForAnAgent(t *testing.T) {
	acme := []api.Organization{{Slug: "acme", Name: "Acme", Role: "owner"}}
	in := "You're in Acme (owner). Next: chroma collector issues list"
	got := nextSteps(&api.Me{Token: api.TokenInfo{Agent: true}, Organizations: acme})
	if want := []string{"Next: chroma collector guide", in}; !slices.Equal(got, want) {
		t.Errorf("agent: %q, want %q", got, want)
	}
	got = nextSteps(&api.Me{Organizations: acme})
	if want := []string{in, "For an AI coding agent: chroma collector guide"}; !slices.Equal(got, want) {
		t.Errorf("person: %q, want %q", got, want)
	}
}
