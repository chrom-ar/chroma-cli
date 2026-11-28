package hkr

import (
	"strconv"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/spf13/cobra"
)

func newOrgsCmd(a *app) *cobra.Command {
	return group("orgs", "Your organizations", "  chroma hkr orgs list", newOrgsListCmd(a))
}

func newOrgsListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "Your organizations, your role, open critical and high findings",
		Example: "  chroma hkr orgs list\n  chroma hkr orgs list --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, "/orgs", nil, func(os []api.Organization) string {
				rows := make([][]string, 0, len(os))
				for _, o := range os {
					rows = append(rows, []string{o.Slug, o.Name, o.Role, strconv.Itoa(o.OpenFindings), o.Locale})
				}
				return render.Table([]string{"SLUG", "NAME", "ROLE", "OPEN CRITICAL/HIGH", "LANGUAGE"}, rows)
			}, "You're in no organizations.")
		},
	}
	l.add(c)
	return c
}
