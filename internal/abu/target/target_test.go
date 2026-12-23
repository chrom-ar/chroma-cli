package target

import (
	"context"
	"errors"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
)

type orgs []string

func (o orgs) Me(context.Context) (*api.Me, []byte, error) {
	me := &api.Me{}
	for _, s := range o {
		me.Organizations = append(me.Organizations, api.Organization{Slug: s})
	}
	return me, nil, nil
}

func TestOrg(t *testing.T) {
	for _, tt := range []struct {
		named string
		in    orgs
		want  string
	}{{"beta", nil, "beta"}, {"", orgs{"acme"}, "acme"}, {"", orgs{"acme", "beta"}, ""}, {"", nil, ""}} {
		got, err := Org(t.Context(), tt.in, tt.named)
		if got != tt.want || (tt.want == "") != errors.Is(err, ErrAmbiguous) {
			t.Errorf("Org(%q, %v) = %q, %v", tt.named, tt.in, got, err)
		}
	}
}

func TestParseRequest(t *testing.T) {
	const origin = "https://abu.test"
	for ref, want := range map[string]string{
		"Req2Kq2XpAb2": "Req2Kq2XpAb2",
		origin + "/requests/Req2Kq2XpAb2?org=org_acme_test": "Req2Kq2XpAb2",
		"https://other.test/requests/Req2Kq2XpAb2":          "",
		origin + "/c/infra":                                 "",
		"../channels":                                       "",
		"":                                                  "",
	} {
		got, err := ParseRequest(ref, origin)
		if got != want || (want == "") != errors.Is(err, ErrBadRef) {
			t.Errorf("ParseRequest(%q) = %q, %v", ref, got, err)
		}
	}
}
