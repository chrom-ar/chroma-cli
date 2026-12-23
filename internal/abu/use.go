package abu

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/spf13/cobra"
)

func newUseCmd(a *app) *cobra.Command {
	var clear bool
	c := &cobra.Command{
		Use:   "use [<org>]",
		Short: "Set the organization commands use by default",
		Long: "Set the organization that commands use on this Abu when --org and\n" +
			"ABU_ORG don't say. Without an argument, show it.",
		Example: "  chroma abu use acme\n  chroma abu use\n  chroma abu use --clear",
		Args:    argsBetween(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := a.resolve()
			if err != nil {
				return err
			}
			cfg, err := a.settings()
			if err != nil {
				return err
			}
			if clear {
				if len(args) > 0 {
					return usageError{errors.New("--clear takes no argument")}
				}
				delete(cfg.Defaults, s.url)
				if err := a.saveSettings(); err != nil {
					return err
				}
				a.out("No default on %s.", s.url)
				return nil
			}
			if len(args) == 0 {
				d, ok := cfg.Defaults[s.url]
				if !ok {
					a.out("No default on %s.", s.url)
					a.progress("Set one with: chroma abu use <org>")
					return nil
				}
				a.out("%s", render.Safe(defaultText(d)))
				return nil
			}
			org := strings.TrimSpace(args[0])
			if org == "" || strings.Contains(org, "/") {
				return usageError{fmt.Errorf("%q: expected an organization's slug", args[0])}
			}
			// Check this sign-in reaches it; an agent's gets a token there.
			a.flags.org = org
			c, err := a.client(cmd.Context())
			if err != nil {
				return err
			}
			me, _, err := c.Me(cmd.Context())
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(me.Organizations, func(o api.Organization) bool { return o.Slug == org }) {
				a.org = org
				return &api.Error{Status: http.StatusNotFound, Code: "not_found",
					Message: fmt.Sprintf("you're in no organization %q with Abu", org)}
			}
			if cfg.Defaults == nil {
				cfg.Defaults = map[string]Default{}
			}
			d := Default{Org: org}
			cfg.Defaults[s.url] = d
			if err := a.saveSettings(); err != nil {
				return err
			}
			a.out("Commands on %s now use %s.", s.url, render.Safe(defaultText(d)))
			a.progress("--org and ABU_ORG still win.")
			return nil
		},
	}
	c.Flags().BoolVar(&clear, "clear", false, "forget the default")
	return c
}

func defaultText(d Default) string { return d.Org }
