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
	return group(a, "sources", "Auth0, Okta, AWS accounts and firewalls that send what happens in them",
		"  chroma collector sources list\n  chroma collector sources create Okta --provider okta --env prod",
		newSourcesListCmd(a), newSourcesCreateCmd(a), newSourcesRotateCmd(a), newSourcesDeleteCmd(a))
}

func newSourcesListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "list",
		Short: "The project's sources and whether events arrive (needs keys: read)",
		Long: "The project's sources and whether events arrive. Needs keys: read.\n\n" +
			"left out today: firewall events that were too many to keep, which don't\n" +
			"arrive later. It counts from midnight UTC and for the whole project, so\n" +
			"two firewalls show the same number.",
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
			}, "No sources. Connect one with: chroma collector sources create <name> --provider auth0|okta|aws|aws_waf --env <environment>")
		},
	}
	l.add(c)
	return c
}

// sourceStatus is waiting (nothing yet), receiving (with the last
// event), or refusing (why, how many, since when). An AWS one adds its
// regions, which report before any event comes, and a firewall what was
// left out today.
func sourceStatus(s api.Source, now time.Time) string {
	status := arrivals(s, now)
	if s.LeftOutToday != nil && *s.LeftOutToday > 0 {
		status += fmt.Sprintf(" · %d left out today (too many at once)", *s.LeftOutToday)
	}
	return status
}

func arrivals(s api.Source, now time.Time) string {
	switch {
	case s.Refused != nil:
		return fmt.Sprintf("refusing: %s (%d, %s)", strings.ReplaceAll(s.Refused.Reason, "_", " "), s.Refused.Count, render.Ago(s.Refused.At, now))
	case s.LastEventAt != nil && len(s.Regions) > 0:
		return "receiving · " + render.Ago(*s.LastEventAt, now) + " · " + plural(len(s.Regions), "region") + quietRegions(s.Regions, now)
	case s.LastEventAt != nil:
		return "receiving · " + render.Ago(*s.LastEventAt, now)
	case len(s.Regions) > 0:
		return plural(len(s.Regions), "region") + ", no events yet (is CloudTrail on?)" + quietRegions(s.Regions, now)
	}
	return "waiting"
}

// quietShown is how many quiet regions a source's status names.
const quietShown = 3

func quietRegions(rs []api.SourceRegion, now time.Time) string {
	var b strings.Builder
	quiet := 0
	for _, r := range rs {
		if !r.Quiet {
			continue
		}
		quiet++
		if quiet > quietShown {
			continue
		}
		b.WriteString(", " + r.Region + " quiet")
		if r.LastSeenAt != nil {
			b.WriteString(" since " + render.Ago(*r.LastSeenAt, now))
		}
	}
	if quiet > quietShown {
		fmt.Fprintf(&b, " and %d more quiet", quiet-quietShown)
	}
	return b.String()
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
	case "aws":
		return "AWS"
	case "aws_waf":
		return "AWS WAF"
	}
	return provider
}

// templated is whether a provider is set up with a template from the
// source's page, which has the URL and asks only for the secret.
func templated(provider string) bool { return provider == "aws" || provider == "aws_waf" }

func newSourcesCreateCmd(a *app) *cobra.Command {
	var provider, env string
	c := &cobra.Command{
		Use:   "create <name> --provider auth0|okta|aws|aws_waf --env <environment>",
		Short: "Connect one; prints its secret once",
		Long: "Connect an identity provider, an AWS account or its firewalls (AWS WAF):\n" +
			"Collector stores what it sends under the environment given. For Auth0 and\n" +
			"Okta it prints the URL and the Authorization header to paste into the\n" +
			"provider (a log stream or an event hook). For AWS and AWS WAF it prints\n" +
			"the secret their template asks for: the template (CloudFormation or\n" +
			"OpenTofu) and its steps are on the project's Sources page. The secret is\n" +
			"shown only this once.",
		Example: "  chroma collector sources create Okta --provider okta --env prod\n" +
			"  chroma collector sources create 'Auth0 staging' --provider auth0 --env staging\n" +
			"  chroma collector sources create AWS --provider aws --env prod\n" +
			"  chroma collector sources create Firewall --provider aws_waf --env prod",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case provider == "":
				return usageError{errors.New("create needs --provider: auth0, okta, aws or aws_waf")}
			case strings.TrimSpace(env) == "":
				return usageError{errors.New("create needs --env: the environment its events belong to (prod, staging…)")}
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
			switch {
			case a.rt.Flags.JSON:
				if err := a.printJSON(raw); err != nil {
					return err
				}
			case templated(s.Provider):
				a.progress("%s source %q (%s), for %s. The template (CloudFormation or OpenTofu) and its steps are on the project's Sources page; it asks for this secret:",
					providerName(s.Provider), render.Safe(s.Name), render.Safe(s.ID), render.Safe(s.Environment))
				a.out("Secret  %s", render.Safe(s.Secret.Reveal()))
			default:
				a.progress("%s source %q (%s), for %s. Paste both into %s:", render.Safe(providerName(s.Provider)),
					render.Safe(s.Name), render.Safe(s.ID), render.Safe(s.Environment), providerPlace(s.Provider))
				a.out("URL            %s", render.Safe(s.URL))
				a.out("Authorization  Bearer %s", render.Safe(s.Secret.Reveal()))
			}
			fmt.Fprintln(a.env.Stderr, "This is the only time the secret is shown.")
			return nil
		},
	}
	c.Flags().StringVar(&provider, "provider", "", "auth0, okta, aws or aws_waf (required)")
	c.Flags().StringVar(&env, "env", "", "the environment its events belong to (required)")
	return c
}

func newSourcesRotateCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "rotate <id>",
		Short: "Make a new secret; prints it once, and the previous one works for a day",
		Long: "Make a new secret for a source and print it once, for Auth0 and Okta as\n" +
			"the Authorization header, for AWS and AWS WAF alone, to update the template with.\n" +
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
			switch {
			case a.rt.Flags.JSON:
				if err := a.printJSON(raw); err != nil {
					return err
				}
			case templated(s.Provider):
				where := "Update its template in AWS with it:"
				if s.Provider == "aws_waf" {
					where = "Update its template with it, in every region where you applied it:"
				}
				a.progress("New secret for %q (%s). %s", render.Safe(s.Name), render.Safe(s.ID), where)
				a.out("Secret  %s", render.Safe(s.Secret.Reveal()))
			default:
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
