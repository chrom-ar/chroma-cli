package cli

import (
	"encoding/json"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/update"
)

func (r *root) versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "This chroma's version, and whether a newer one is out",
		Long: "Prints this chroma's version and asks GitHub for the latest release, in a\n" +
			"pipe or CI too, then says how to upgrade (chroma update does it). When\n" +
			"the check fails it warns and still exits 0. --json: {version, commit,\n" +
			"date, latest, update_available, upgrade}; latest and upgrade are null\n" +
			"when unknown.",
		Example: "  chroma version\n  chroma version --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			r.noNotice = true
			b := r.rt.Env.Build
			latest, err := r.updateChecker().Latest(cmd.Context())
			newer := err == nil && update.Newer(latest, b.Version)
			if r.rt.Flags.JSON {
				out := map[string]any{
					"version": b.Version, "commit": b.Commit, "date": b.Date,
					"latest": nil, "update_available": newer, "upgrade": nil,
				}
				if err == nil {
					out["latest"] = latest
				}
				if newer {
					out["upgrade"] = r.upgradeHint()
				}
				data, _ := json.Marshal(out)
				return render.JSON(r.rt.Env.Stdout, data)
			}
			r.rt.Out("chroma %s (commit %s, built %s)", b.Version, b.Commit, b.Date)
			switch {
			case err != nil:
				r.rt.Warn("couldn't check for a newer version: %v", err)
			case newer:
				r.rt.Out("A new version of chroma is available: %s.", latest)
				r.rt.Out("Update with: %s", r.updateWith())
			case latest == b.Version:
				r.rt.Out("This is the latest version.")
			default:
				r.rt.Out("The latest release is %s.", latest)
			}
			return nil
		},
	}
}
