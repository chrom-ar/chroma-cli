package collector

import (
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newOriginsCmd(a *app) *cobra.Command {
	return group(a, "origins", "Allowed domains of browser events",
		"  chroma collector origins list\n  chroma collector origins allow shop.example.com",
		newOriginsListCmd(a), newOriginsPutCmd(a, "allowed"), newOriginsPutCmd(a, "blocked"), newOriginsForgetCmd(a))
}

// originArg is what the person typed as an origin: a bare host means
// https://, since Collector is strict and never guesses.
func originArg(s string) string {
	if strings.Contains(s, "://") {
		return s
	}
	return "https://" + s
}

func newOriginsListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "Allowed domains and their status",
		Example: "  chroma collector origins list\n  chroma collector origins list --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			now := a.env.Now()
			return printList(ctx, a, cl, &l, api.ProjectPath(org, project)+"/origins", nil, func(os []api.Origin) string {
				rows := make([][]string, 0, len(os))
				for _, o := range os {
					rows = append(rows, []string{o.Origin, o.Status, render.Ago(o.CreatedAt, now)})
				}
				return render.Table([]string{"ORIGIN", "STATUS", "ADDED"}, rows)
			}, "No allowed domains yet. Browser events ask for theirs; or add one with: chroma collector origins allow <domain>")
		},
	}
	l.add(c)
	return c
}

func newOriginsPutCmd(a *app, status string) *cobra.Command {
	use, short := "allow", "Accept browser events from it (a bare host gets https://)"
	if status == "blocked" {
		use, short = "block", "Drop browser events from it"
	}
	return &cobra.Command{
		Use:     use + " <origin>",
		Short:   short,
		Example: "  chroma collector origins " + use + " shop.example.com\n  chroma collector origins " + use + " http://localhost:5173",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			var o api.Origin
			raw, err := cl.Send(ctx, http.MethodPut, api.ProjectPath(org, project)+"/origins", nil,
				map[string]string{"origin": originArg(args[0]), "status": status}, &o)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s: %s", render.Safe(o.Origin), render.Safe(o.Status))
			return nil
		},
	}
}

func newOriginsForgetCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "forget <origin>",
		Short:   "Forget it: its next event asks again",
		Example: "  chroma collector origins forget shop.example.com",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			origin := originArg(args[0])
			if _, err := cl.Send(ctx, http.MethodDelete, api.ProjectPath(org, project)+"/origins", api.Query{"origin": origin}, nil, nil); err != nil {
				return err
			}
			a.out("Forgot %s; its next event will ask again.", render.Safe(origin))
			return nil
		},
	}
}
