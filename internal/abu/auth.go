package abu

import (
	"errors"

	"github.com/spf13/cobra"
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
