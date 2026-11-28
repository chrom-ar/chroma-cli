package hkr

import (
	"errors"
	"net/url"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// movedCmd stands where a sign-in command was before chroma: it's at the
// top now, for every product at once.
func movedCmd(name string) *cobra.Command {
	return &cobra.Command{
		Use:                name,
		Short:              "Moved: chroma " + name,
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return usageError{errors.New("sign-in moved: run chroma " + name)}
		},
	}
}

// sameOrigin tells whether raw is on the HKr at origin, so only HKr's
// own pages are opened.
func sameOrigin(raw, origin string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	o, err := api.OriginOf(u.Scheme + "://" + u.Host)
	return err == nil && o == origin
}

func cmpOr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
