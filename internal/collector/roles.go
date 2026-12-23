package collector

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newRolesCmd(a *app) *cobra.Command {
	return group(a, "roles", "What each person may do, and roles of your own",
		"  chroma collector roles list\n  chroma collector roles create Support --allow issues=change,logs=read",
		newRolesListCmd(a), newRolesShowCmd(a), newRolesCreateCmd(a), newRolesUpdateCmd(a), newRolesDeleteCmd(a))
}

// areaOrder is the web app's. It only sorts: Collector decides which
// areas and levels there are.
var areaOrder = []string{"issues", "logs", "threats", "blocks", "projects", "keys", "destinations", "audit", "members", "roles", "organization"}

// areasOf is p's areas in the web app's order, then any chroma doesn't
// know, by name.
func areasOf(p api.Permissions) []string {
	rank := func(area string) int {
		if i := slices.Index(areaOrder, area); i >= 0 {
			return i
		}
		return len(areaOrder)
	}
	return slices.SortedFunc(maps.Keys(p), func(x, y string) int {
		return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(x, y))
	})
}

func newRolesListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "list",
		Short: "The organization's roles, the starting ones first",
		Long: "The organization's roles and how many people have each. KEY is what a\n" +
			"starting role is called in members and invitations, whatever its name\n" +
			"is now. Needs roles: read.",
		Example: "  chroma collector roles list\n  chroma collector roles list --org acme --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, err := a.orgClient(ctx)
			if err != nil {
				return err
			}
			return printList(ctx, a, cl, &l, api.OrgPath(org)+"/roles", nil, func(rs []api.Role) string {
				rows := make([][]string, 0, len(rs))
				for _, r := range rs {
					rows = append(rows, []string{r.Name, orEmpty(r.Key), strconv.Itoa(r.Holders), orEmpty(r.Description)})
				}
				return render.Table([]string{"NAME", "KEY", "PEOPLE", "DESCRIPTION"}, rows)
			}, "No roles in "+render.Safe(org)+".")
		},
	}
	l.add(c)
	return c
}

func orEmpty(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func newRolesShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "show <role>",
		Short:   "One role, with its level in each area",
		Long:    "One role, by name, id or a starting role's key (owner, admin or\nmember), with its level in each area. Needs roles: read.",
		Example: "  chroma collector roles show member\n  chroma collector roles show \"Front desk\" --json",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, err := a.orgClient(ctx)
			if err != nil {
				return err
			}
			var r api.Role
			raw, err := cl.Get(ctx, rolePath(org, args[0]), nil, &r)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s (%s)", render.Safe(r.Name), render.Safe(r.ID))
			if d := orEmpty(r.Description); d != "" {
				a.out("%s", render.Safe(d))
			}
			a.out("People: %d", r.Holders)
			rows := make([][]string, 0, len(r.Permissions))
			for _, area := range areasOf(r.Permissions) {
				rows = append(rows, []string{area, r.Permissions[area]})
			}
			a.out("\n%s", render.Table([]string{"AREA", "LEVEL"}, rows))
			return nil
		},
	}
}

func rolePath(org, role string) string {
	return api.OrgPath(org) + "/roles/" + api.Seg(role)
}

const allowUsage = "a level in an area, like issues=change (a list, or repeated)"

const levelsHelp = "Areas and their levels, each including the ones before it:\n\n" +
	"  issues        none, read, change, delete\n" +
	"  logs          none, read\n" +
	"  threats       none, read, change, manage\n" +
	"  blocks        none, read, change\n" +
	"  projects      read, change, delete\n" +
	"  keys          none, read, change, delete\n" +
	"  destinations  none, read, change, delete\n" +
	"  audit         none, read\n" +
	"  members       none, read, change, manage\n" +
	"  roles         none, read, change, manage\n" +
	"  organization  read, change"

// allowed is --allow's levels by area; the last one given for an area
// wins.
func allowed(values []string) (api.Permissions, error) {
	p := api.Permissions{}
	for _, v := range values {
		for _, pair := range list(v) {
			area, level, ok := strings.Cut(pair, "=")
			area, level = strings.TrimSpace(area), strings.TrimSpace(level)
			if !ok || area == "" || level == "" {
				return nil, usageError{fmt.Errorf("--allow takes area=level, like issues=change; got %q", pair)}
			}
			p[area] = level
		}
	}
	return p, nil
}

func newRolesCreateCmd(a *app) *cobra.Command {
	var (
		description, from string
		allow             []string
	)
	c := &cobra.Command{
		Use:   "create <name>",
		Short: "Make a role, with a level in each area",
		Long: "Make a role. An area left out gets its lowest level; with --from, the\n" +
			"level that role has, and --allow goes on top. Nobody gives more than\n" +
			"their own role allows. Needs roles: manage.\n\n" + levelsHelp,
		Example: "  chroma collector roles create Support --allow issues=change,logs=read\n" +
			"  chroma collector roles create \"Front desk\" --from member --allow threats=none --description \"Answers customers\"",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			levels, err := allowed(allow)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("from") && from == "" {
				return usageError{errors.New("--from needs a role: its name, id or key")}
			}
			ctx := cmd.Context()
			cl, org, err := a.orgClient(ctx)
			if err != nil {
				return err
			}
			if from != "" {
				var base api.Role
				if _, err := cl.Get(ctx, rolePath(org, from), nil, &base); err != nil {
					return fmt.Errorf("--from %s: %w", render.Safe(from), err)
				}
				copied := api.Permissions{}
				maps.Copy(copied, base.Permissions)
				maps.Copy(copied, levels)
				levels = copied
			}
			body := map[string]any{"name": args[0]}
			if cmd.Flags().Changed("description") {
				body["description"] = description
			}
			if len(levels) > 0 {
				body["permissions"] = levels
			}
			var r api.Role
			raw, err := cl.Send(ctx, http.MethodPost, api.OrgPath(org)+"/roles", nil, body, &r)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Created role %q (%s).", render.Safe(r.Name), render.Safe(r.ID))
			a.progress("Give it to someone: chroma collector members role <email> %s", render.Safe(r.ID))
			return nil
		},
	}
	fl := c.Flags()
	fl.StringArrayVar(&allow, "allow", nil, allowUsage)
	fl.StringVar(&from, "from", "", "start from this role's levels (its name, id or key)")
	fl.StringVar(&description, "description", "", "who it's for")
	return c
}

func newRolesUpdateCmd(a *app) *cobra.Command {
	var (
		name, description string
		allow             []string
	)
	c := &cobra.Command{
		Use:   "update <role>",
		Short: "Change its name, its description or what it allows",
		Long: "Change a role, by name, id or a starting role's key: only what's given\n" +
			"changes, for everyone who has it, at once. Owner always allows\n" +
			"everything. Needs roles: change.\n\n" + levelsHelp,
		Example: "  chroma collector roles update Support --allow threats=read\n" +
			"  chroma collector roles update member --allow issues=read --name Viewer",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			levels, err := allowed(allow)
			if err != nil {
				return err
			}
			body := map[string]any{}
			if cmd.Flags().Changed("name") {
				body["name"] = name
			}
			if cmd.Flags().Changed("description") {
				body["description"] = description
			}
			if len(levels) > 0 {
				body["permissions"] = levels
			}
			if len(body) == 0 {
				return usageError{errors.New("update needs something to change: --name, --description or --allow")}
			}
			ctx := cmd.Context()
			cl, org, err := a.orgClient(ctx)
			if err != nil {
				return err
			}
			var r api.Role
			raw, err := cl.Send(ctx, http.MethodPatch, rolePath(org, args[0]), nil, body, &r)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Updated %q (%s).", render.Safe(r.Name), render.Safe(r.ID))
			return nil
		},
	}
	fl := c.Flags()
	fl.StringArrayVar(&allow, "allow", nil, allowUsage)
	fl.StringVar(&name, "name", "", "a new name")
	fl.StringVar(&description, "description", "", "who it's for")
	return c
}

func newRolesDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "delete <role>",
		Short: "Delete a role nobody has",
		Long: "Delete a role, by name or id. Collector refuses while someone has it or\n" +
			"a pending invitation gives it, and never deletes a starting one. Needs\n" +
			"roles: manage.",
		Example: "  chroma collector roles delete Support",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, err := a.orgClient(ctx)
			if err != nil {
				return err
			}
			if _, err := cl.Send(ctx, http.MethodDelete, rolePath(org, args[0]), nil, nil, nil); err != nil {
				return err
			}
			a.out("Deleted.")
			return nil
		},
	}
}
