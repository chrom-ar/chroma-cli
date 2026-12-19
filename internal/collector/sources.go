package collector

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newSourcesCmd(a *app) *cobra.Command {
	return group(a, "sources", "Identity providers (Auth0, Okta) that send sign-ins",
		"  chroma collector sources list\n  chroma collector sources create Okta --provider okta --env prod",
		newSourcesListCmd(a), newSourcesCreateCmd(a), newSourcesRotateCmd(a), newSourcesDeleteCmd(a))
}

func newSourcesListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "The project's identity sources and whether events arrive (owners and admins)",
		Example: "  chroma collector sources list\n  chroma collector sources list --project shop --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			now := a.env.Now()
			return printList(ctx, a, cl, &l, api.ProjectPath(org, project)+"/sources", nil, func(ss []api.Source) string {
				rows := make([][]string, 0, len(ss))
				for _, s := range ss {
					by := ""
					if s.CreatedBy != nil {
						by = s.CreatedBy.FullName()
					}
					rows = append(rows, []string{s.ID, s.Name, s.Provider, s.Environment, "clti_…" + s.Hint,
						sourceStatus(s, now), by, render.Ago(s.CreatedAt, now)})
				}
				return render.Table([]string{"ID", "NAME", "PROVIDER", "ENV", "SECRET", "STATUS", "CREATED BY", "CREATED"}, rows)
			}, "No identity sources. Connect one with: chroma collector sources create <name> --provider auth0|okta --env <environment>")
		},
	}
	l.add(c)
	return c
}

// sourceStatus is waiting (nothing yet), receiving (with the last
// event), or refusing (why, how many, since when).
func sourceStatus(s api.Source, now time.Time) string {
	switch {
	case s.Refused != nil:
		return fmt.Sprintf("refusing: %s (%d, %s)", strings.ReplaceAll(s.Refused.Reason, "_", " "), s.Refused.Count, render.Ago(s.Refused.At, now))
	case s.LastEventAt != nil:
		return "receiving · " + render.Ago(*s.LastEventAt, now)
	}
	return "waiting"
}

// providerPlace is where the URL and the header go in the provider's settings.
func providerPlace(provider string) string {
	switch provider {
	case "okta":
		return "Okta's event hook"
	case "auth0":
		return "Auth0's log stream"
	}
	return "the provider's settings"
}

func providerName(provider string) string {
	switch provider {
	case "okta":
		return "Okta"
	case "auth0":
		return "Auth0"
	}
	return provider
}

func newSourcesCreateCmd(a *app) *cobra.Command {
	var provider, env string
	c := &cobra.Command{
		Use:   "create <name> --provider auth0|okta --env <environment>",
		Short: "Connect one; prints its URL and secret once",
		Long: "Connect an identity provider: Collector stores its sign-ins and account\n" +
			"changes under the environment given. Prints the URL and the\n" +
			"Authorization header to paste into the provider (an Auth0 log stream\n" +
			"or an Okta event hook); the secret is shown only this once.",
		Example: "  chroma collector sources create Okta --provider okta --env prod\n" +
			"  chroma collector sources create 'Auth0 staging' --provider auth0 --env staging",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case provider == "":
				return usageError{errors.New("create needs --provider: auth0 or okta")}
			case strings.TrimSpace(env) == "":
				return usageError{errors.New("create needs --env: the environment its sign-ins belong to (prod, staging…)")}
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			var s api.Source
			body := map[string]string{"provider": provider, "name": args[0], "environment": env}
			raw, err := cl.Send(ctx, http.MethodPost, api.ProjectPath(org, project)+"/sources", nil, body, &s)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				if err := a.printJSON(raw); err != nil {
					return err
				}
			} else {
				a.progress("%s source %q (%s), for %s. Paste both into %s:", render.Safe(providerName(s.Provider)),
					render.Safe(s.Name), render.Safe(s.ID), render.Safe(s.Environment), providerPlace(s.Provider))
				a.out("URL            %s", render.Safe(s.URL))
				a.out("Authorization  Bearer %s", render.Safe(s.Secret.Reveal()))
			}
			fmt.Fprintln(a.env.Stderr, "This is the only time the secret is shown.")
			return nil
		},
	}
	c.Flags().StringVar(&provider, "provider", "", "auth0 or okta (required)")
	c.Flags().StringVar(&env, "env", "", "the environment its sign-ins belong to (required)")
	return c
}

func newSourcesRotateCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "rotate <id>",
		Short: "Make a new secret; prints it once, and the previous one works for a day",
		Long: "Make a new secret for a source and print its Authorization header once.\n" +
			"The previous secret keeps working for 24 hours, so events the provider\n" +
			"sends before you paste the new one still arrive.",
		Example: "  chroma collector sources rotate Src7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			var s api.Source
			raw, err := cl.Send(ctx, http.MethodPost, api.ProjectPath(org, project)+"/sources/"+api.Seg(args[0])+"/rotate", nil, nil, &s)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				if err := a.printJSON(raw); err != nil {
					return err
				}
			} else {
				a.progress("New secret for %q (%s). Paste it into %s:", render.Safe(s.Name), render.Safe(s.ID), providerPlace(s.Provider))
				a.out("Authorization  Bearer %s", render.Safe(s.Secret.Reveal()))
			}
			fmt.Fprintln(a.env.Stderr, "This is the only time it's shown. The previous secret works for 24 hours.")
			return nil
		},
	}
}

func newSourcesDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "delete <id>",
		Short:   "Delete it: Collector stops taking its events at once",
		Example: "  chroma collector sources delete Src7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			if _, err := cl.Send(ctx, http.MethodDelete, api.ProjectPath(org, project)+"/sources/"+api.Seg(args[0]), nil, nil, nil); err != nil {
				return err
			}
			a.out("Deleted.")
			return nil
		},
	}
}
