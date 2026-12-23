package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

func newDestinationsCmd(a *app) *cobra.Command {
	return group(a, "destinations", "Slack, Discord, Teams, Google Chat or webhooks that get Collector's news",
		"  chroma collector destinations list\n"+
			"  chroma collector destinations create '#alerts' --kind slack --kinds issues,threats < slack-url.txt",
		newDestinationsListCmd(a), newDestinationsCreateCmd(a), newDestinationsUpdateCmd(a),
		newDestinationsRotateCmd(a), newDestinationsTestCmd(a), newDestinationsTurnOnCmd(a), newDestinationsDeleteCmd(a))
}

// The values Collector takes, as the flags spell them.
var (
	destinationKinds = []string{"slack", "discord", "teams", "google-chat", "webhook"}
	newsKinds        = []string{"issues", "threats", "environments", "origins", "actions"}
	threatFloors     = []string{"low", "medium", "high"}
	issueFloors      = []string{"fatal", "error", "warning", "info"}
	locales          = []string{"en", "es"}
)

func oneOf(flag, v string, allowed []string) error {
	if v == "" || slices.Contains(allowed, v) {
		return nil
	}
	last := len(allowed) - 1
	return usageError{fmt.Errorf("unknown %s %q: use %s or %s", flag, v, strings.Join(allowed[:last], ", "), allowed[last])}
}

// level is where the destinations commands work: the implied project's
// own, or with --org-wide the organization's.
type level struct{ orgWide bool }

func (l *level) add(c *cobra.Command) {
	c.Flags().BoolVar(&l.orgWide, "org-wide", false, "the organization's destinations, not the project's own")
}

// path is the client and the destinations' address at the level.
func (l level) path(ctx context.Context, a *app) (*api.Client, string, error) {
	if !l.orgWide {
		cl, org, project, err := a.project(ctx, "")
		if err != nil {
			return nil, "", err
		}
		return cl, api.ProjectPath(org, project) + "/destinations", nil
	}
	cl, err := a.client(ctx)
	if err != nil {
		return nil, "", err
	}
	r, err := a.resolver(cl)
	if err != nil {
		return nil, "", err
	}
	org, err := r.Org(ctx)
	if err != nil {
		return nil, "", err
	}
	a.org = org
	return cl, api.OrgPath(org) + "/destinations", nil
}

// suffix repeats --org-wide in the commands chroma suggests.
func (l level) suffix() string {
	if l.orgWide {
		return " --org-wide"
	}
	return ""
}

func newDestinationsListCmd(a *app) *cobra.Command {
	var (
		l   listFlags
		lvl level
	)
	c := &cobra.Command{
		Use:   "list",
		Short: "The project's destinations, or the organization's (needs destinations: read)",
		Long: "The project's own destinations, or with --org-wide the organization's,\n" +
			"which reach all its projects or the ones picked. A chat app's URL is\n" +
			"masked: anyone with it can post to the channel.",
		Example: "  chroma collector destinations list\n  chroma collector destinations list --org-wide --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			now := a.env.Now()
			return printList(ctx, a, cl, &l, path, nil, func(ds []api.Destination) string {
				rows := make([][]string, 0, len(ds))
				for _, d := range ds {
					last := "never"
					if d.LastSuccessAt != nil {
						last = render.Ago(*d.LastSuccessAt, now)
					}
					row := []string{d.ID, d.Name, kindName(d.Kind), d.URL, strings.Join(d.Kinds, ","), destinationStatus(d.Status, now), last}
					if lvl.orgWide {
						row = append(row, destinationProjects(d))
					}
					rows = append(rows, row)
				}
				headers := []string{"ID", "NAME", "KIND", "URL", "SENDS", "STATUS", "LAST DELIVERED"}
				if lvl.orgWide {
					headers = append(headers, "PROJECTS")
				}
				return render.Table(headers, rows)
			}, "No destinations. Add one with: chroma collector destinations create <name> --kind <kind> --kinds <news>"+lvl.suffix())
		},
	}
	lvl.add(c)
	l.add(c)
	return c
}

// destinationStatus is ok, failing since when and why, or off and why.
func destinationStatus(s api.DestinationStatus, now time.Time) string {
	why := ""
	if s.Error != nil {
		why = *s.Error
	}
	switch s.State {
	case "failing":
		if s.Since != nil {
			return "failing since " + render.Ago(*s.Since, now) + ": " + why
		}
		return "failing: " + why
	case "off":
		return "off: " + why + " (turn-on to retry)"
	}
	return s.State
}

// destinationProjects is an organization's destination's reach: all, or
// the projects picked.
func destinationProjects(d api.Destination) string {
	var slugs []string
	if err := json.Unmarshal(d.Projects, &slugs); err == nil {
		return strings.Join(slugs, ",")
	}
	return "all"
}

func kindName(kind string) string {
	switch kind {
	case "slack":
		return "Slack"
	case "discord":
		return "Discord"
	case "teams":
		return "Teams"
	case "google_chat":
		return "Google Chat"
	case "webhook":
		return "Webhook"
	}
	return kind
}

// urlName is what the prompt asks for.
func urlName(kind string) string {
	if kind == "webhook" {
		return "The webhook's URL"
	}
	return kindName(kind) + "'s incoming webhook URL"
}

// readURL is a destination's address, piped in or pasted at a prompt
// that doesn't echo it: a chat app's lets anyone post to the channel, so
// it never goes on the command line, where shell history and other
// processes would see it.
func (a *app) readURL(verb, kind string) (secret.Token, error) {
	var line string
	if a.env.StdinIsTerminal && a.env.ReadHidden != nil {
		fmt.Fprintf(a.env.Stderr, "%s (it won't show as you paste it): ", urlName(kind))
		var err error
		line, err = a.env.ReadHidden()
		fmt.Fprintln(a.env.Stderr)
		if err != nil {
			return "", fmt.Errorf("reading the URL: %w", err)
		}
	} else {
		line, _ = bufio.NewReader(a.env.Stdin).ReadString('\n')
	}
	u := strings.TrimSpace(line)
	if u == "" {
		return "", usageError{fmt.Errorf("%s needs the URL: pipe it in, or run it in a terminal to paste it", verb)}
	}
	return secret.Token(u), nil
}

// destinationFlags are what create and update set.
type destinationFlags struct {
	name, kinds, threatFloor, issueFloor, issueEnvs, locale, projects string
	newURL                                                            bool
}

func (f *destinationFlags) add(c *cobra.Command, update bool) {
	fl := c.Flags()
	if update {
		fl.StringVar(&f.name, "name", "", "a new name")
		fl.BoolVar(&f.newURL, "new-url", false, "a new URL, piped in or pasted at a prompt")
	}
	fl.StringVar(&f.kinds, "kinds", "", "what it gets: issues, threats, environments, origins, actions (a list)")
	fl.StringVar(&f.threatFloor, "threat-floor", "", "the smallest threat it gets: low, medium or high")
	fl.StringVar(&f.issueFloor, "issue-floor", "", "the smallest issue it gets: fatal, error, warning or info")
	fl.StringVar(&f.issueEnvs, "issue-envs", "", "the environments issues may come from (a list), or default: all but the quiet ones")
	fl.StringVar(&f.locale, "locale", "", "the messages' language: en or es")
	fl.StringVar(&f.projects, "projects", "", "with --org-wide: the projects it reaches (a list), or all")
}

// body is the fields the flags set, for Collector; changed says which
// flags were given, so update sends only those.
func (f destinationFlags) body(changed func(string) bool, orgWide bool) (map[string]any, error) {
	b := map[string]any{}
	if changed("kinds") {
		kinds := list(f.kinds)
		for _, k := range kinds {
			if err := oneOf("--kinds", k, newsKinds); err != nil {
				return nil, err
			}
		}
		b["kinds"] = kinds
	}
	for _, v := range []struct {
		flag, field, value string
		allowed            []string
	}{
		{"threat-floor", "threat_floor", f.threatFloor, threatFloors},
		{"issue-floor", "issue_floor", f.issueFloor, issueFloors},
		{"locale", "locale", f.locale, locales},
	} {
		if !changed(v.flag) {
			continue
		}
		if err := oneOf("--"+v.flag, v.value, v.allowed); err != nil {
			return nil, err
		}
		b[v.field] = v.value
	}
	if changed("issue-envs") {
		if f.issueEnvs == "default" {
			b["issue_environments"] = nil
		} else {
			b["issue_environments"] = list(f.issueEnvs)
		}
	}
	if changed("projects") {
		if !orgWide {
			return nil, usageError{errors.New("--projects goes with --org-wide: a project's own destination reaches that project alone")}
		}
		if f.projects == "all" {
			b["projects"] = "all"
		} else {
			b["projects"] = list(f.projects)
		}
	}
	if changed("name") {
		b["name"] = f.name
	}
	return b, nil
}

// list is a comma-separated flag's values, blanks left out; never nil,
// so an empty one is sent as [].
func list(v string) []string {
	out := []string{}
	for p := range strings.SplitSeq(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func newDestinationsCreateCmd(a *app) *cobra.Command {
	var (
		kind string
		f    destinationFlags
		lvl  level
	)
	c := &cobra.Command{
		Use:   "create <name> --kind <kind> --kinds <news> < url.txt",
		Short: "Add one; the URL is piped in or pasted, and a webhook's secret prints once",
		Long: "Add a destination: a Slack, Discord, Teams or Google Chat channel's\n" +
			"incoming webhook, or a webhook of yours that gets signed JSON. The URL\n" +
			"is piped in, or pasted at a prompt that doesn't show it: a chat app's\n" +
			"lets anyone post to the channel. --kinds is what it gets. A webhook's\n" +
			"signing secret (Standard Webhooks) prints once. With --org-wide it's\n" +
			"the organization's, for all its projects or those --projects picks.",
		Example: "  chroma collector destinations create '#alerts' --kind slack --kinds issues,threats < slack-url.txt\n" +
			"  chroma collector destinations create Ops --kind webhook --kinds issues,actions --issue-floor warning\n" +
			"  chroma collector destinations create '#security' --kind teams --kinds threats --org-wide --projects shop,web",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if kind == "" {
				return usageError{errors.New("create needs --kind: " + strings.Join(destinationKinds[:4], ", ") + " or webhook")}
			}
			if err := oneOf("--kind", kind, destinationKinds); err != nil {
				return err
			}
			kind = strings.ReplaceAll(kind, "-", "_")
			changed := func(n string) bool { return n == "kinds" || cmd.Flags().Changed(n) }
			body, err := f.body(changed, lvl.orgWide)
			if err != nil {
				return err
			}
			u, err := a.readURL("create", kind)
			if err != nil {
				return err
			}
			body["kind"], body["name"], body["url"] = kind, args[0], u.Reveal()
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			var d api.Destination
			raw, err := cl.Send(ctx, http.MethodPost, path, nil, body, &d)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				if err := a.printJSON(raw); err != nil {
					return err
				}
			} else if d.Secret != "" {
				a.progress("%s destination %q (%s). Its signing secret (Standard Webhooks), shown only this once:",
					kindName(d.Kind), render.Safe(d.Name), render.Safe(d.ID))
				a.out("%s", render.Safe(d.Secret.Reveal()))
			} else {
				a.out("Created %s destination %q (%s).", kindName(d.Kind), render.Safe(d.Name), render.Safe(d.ID))
			}
			a.progress("Try it: chroma collector destinations test %s%s", render.Safe(d.ID), lvl.suffix())
			return nil
		},
	}
	c.Flags().StringVar(&kind, "kind", "", "slack, discord, teams, google-chat or webhook (required)")
	f.add(c, false)
	lvl.add(c)
	return c
}

func newDestinationsUpdateCmd(a *app) *cobra.Command {
	var (
		f   destinationFlags
		lvl level
	)
	c := &cobra.Command{
		Use:   "update <id>",
		Short: "Change what it gets, its name or its URL (--new-url)",
		Long: "Change a destination: only the flags given change. --new-url takes a\n" +
			"new URL the way create does, piped in or pasted. Its kind stays.",
		Example: "  chroma collector destinations update Dst7Kq2XpAb2 --issue-floor warning --issue-envs prod\n" +
			"  chroma collector destinations update Dst7Kq2XpAb2 --new-url < new-url.txt",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := f.body(cmd.Flags().Changed, lvl.orgWide)
			if err != nil {
				return err
			}
			if len(body) == 0 && !f.newURL {
				return usageError{errors.New("update needs something to change: --name, --new-url, --kinds, --threat-floor, --issue-floor, --issue-envs, --locale or --projects")}
			}
			if f.newURL {
				u, err := a.readURL("--new-url", "")
				if err != nil {
					return err
				}
				body["url"] = u.Reveal()
			}
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			var d api.Destination
			raw, err := cl.Send(ctx, http.MethodPatch, path+"/"+api.Seg(args[0]), nil, body, &d)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Updated %q (%s).", render.Safe(d.Name), render.Safe(d.ID))
			return nil
		},
	}
	f.add(c, true)
	lvl.add(c)
	return c
}

func newDestinationsRotateCmd(a *app) *cobra.Command {
	var lvl level
	c := &cobra.Command{
		Use:   "rotate <id>",
		Short: "A webhook's new signing secret, printed once",
		Long: "Make a webhook's new signing secret and print it once. The previous one\n" +
			"keeps signing beside it until the next rotation, so the receiver can\n" +
			"switch without missing a message. Chat apps have no secret.",
		Example: "  chroma collector destinations rotate Dst7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			var d api.Destination
			raw, err := cl.Send(ctx, http.MethodPost, path+"/"+api.Seg(args[0])+"/rotate", nil, nil, &d)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.progress("New signing secret for %q (%s), shown only this once:", render.Safe(d.Name), render.Safe(d.ID))
			a.out("%s", render.Safe(d.Secret.Reveal()))
			a.progress("The previous one keeps signing beside it until the next rotation, so switch the receiver over at your pace.")
			return nil
		},
	}
	lvl.add(c)
	return c
}

func newDestinationsTestCmd(a *app) *cobra.Command {
	var lvl level
	c := &cobra.Command{
		Use:   "test <id>",
		Short: "Post a test message now; exits 1 if it didn't arrive",
		Long: "Post a test now: a webhook gets {\"type\": \"test\"}, signed, and a chat\n" +
			"a line saying Collector reaches it. Exits 1, with why, if it wasn't\n" +
			"delivered.",
		Example: "  chroma collector destinations test Dst7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			var t api.DestinationTest
			raw, err := cl.Send(ctx, http.MethodPost, path+"/"+api.Seg(args[0])+"/test", nil, nil, &t)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				if err := a.printJSON(raw); err != nil {
					return err
				}
				if !t.Delivered {
					return exit.Silent(exit.Error)
				}
				return nil
			}
			if !t.Delivered {
				why := "no reason given"
				if t.Error != nil {
					why = render.Safe(*t.Error)
				}
				return &exit.Err{Code: exit.Error, Kind: "not_delivered", Err: errors.New("not delivered: " + why)}
			}
			a.out("Delivered.")
			return nil
		},
	}
	lvl.add(c)
	return c
}

func newDestinationsTurnOnCmd(a *app) *cobra.Command {
	var lvl level
	c := &cobra.Command{
		Use:     "turn-on <id>",
		Short:   "Turn a destination Collector switched off back on",
		Long:    "Turn back on a destination Collector switched off after three days of\nfailures. Test it first: chroma collector destinations test <id>.",
		Example: "  chroma collector destinations turn-on Dst7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			var d api.Destination
			raw, err := cl.Send(ctx, http.MethodPost, path+"/"+api.Seg(args[0])+"/turn-on", nil, nil, &d)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%q (%s) is on.", render.Safe(d.Name), render.Safe(d.ID))
			return nil
		},
	}
	lvl.add(c)
	return c
}

func newDestinationsDeleteCmd(a *app) *cobra.Command {
	var lvl level
	c := &cobra.Command{
		Use:     "delete <id>",
		Short:   "Delete it: nothing more is posted to it",
		Example: "  chroma collector destinations delete Dst7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, path, err := lvl.path(ctx, a)
			if err != nil {
				return err
			}
			if _, err := cl.Send(ctx, http.MethodDelete, path+"/"+api.Seg(args[0]), nil, nil, nil); err != nil {
				return err
			}
			a.out("Deleted.")
			return nil
		},
	}
	lvl.add(c)
	return c
}
