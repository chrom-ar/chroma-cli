package collector

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newActionsCmd(a *app) *cobra.Command {
	return group(a, "actions", "Block IPs and cut sessions in your app",
		"  chroma collector actions list --active\n  chroma collector actions block 203.0.113.9 --for 7d\n  chroma collector actions unblock 203.0.113.9",
		newActionsListCmd(a), newActionsBlockCmd(a), newActionsUnblockCmd(a), newActionsCutCmd(a))
}

func newActionsListCmd(a *app) *cobra.Command {
	var (
		l      listFlags
		active bool
	)
	c := &cobra.Command{
		Use:     "list",
		Short:   "What Collector asked your app to do, newest first",
		Example: "  chroma collector actions list\n  chroma collector actions list --active --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			q, empty := api.Query{}, "No actions yet."
			if active {
				q["filter"], empty = "active_blocks", "No IP is blocked."
			}
			now := a.env.Now()
			return printList(ctx, a, cl, &l, api.ProjectPath(org, project)+"/actions", q, func(as []api.Action) string {
				rows := make([][]string, 0, len(as))
				for _, ac := range as {
					refused, by := "", ""
					if ac.Kind == "block_ip" {
						refused = strconv.Itoa(ac.Refused)
					}
					if ac.TakenBy != nil {
						by = ac.TakenBy.FullName()
					}
					rows = append(rows, []string{ac.ID, actionKind(ac.Kind), a.actionTarget(ac), a.actionStatus(ac), refused, by, render.Ago(ac.CreatedAt, now)})
				}
				return render.Table([]string{"ID", "KIND", "TARGET", "STATUS", "REFUSED", "BY", "WHEN"}, rows)
			}, empty)
		},
	}
	l.add(c)
	c.Flags().BoolVar(&active, "active", false, "only the blocks standing now")
	return c
}

func actionKind(kind string) string {
	switch kind {
	case "block_ip":
		return "block"
	case "cut_sessions":
		return "cut"
	}
	return kind
}

func (a *app) actionTarget(ac api.Action) string {
	if ac.Kind == "block_ip" && ac.IP != nil {
		return *ac.IP
	}
	var parts []string
	if ac.User != nil {
		parts = append(parts, "user "+*ac.User)
	}
	if ac.Account != nil {
		parts = append(parts, "account "+*ac.Account)
	}
	return strings.Join(parts, " and ")
}

func (a *app) actionStatus(ac api.Action) string {
	var s string
	switch {
	case ac.Kind != "block_ip":
		s = "final"
	case ac.Active:
		s = "blocked " + a.blockedFor(ac)
	case ac.UndoneAt != nil:
		s = "undone " + render.Time(*ac.UndoneAt, a.env.Location, "2006-01-02 15:04")
	default:
		s = "ended"
	}
	if ac.Webhook.State == "failing" {
		s += ", webhook failing"
	}
	return s
}

// blockedFor is how long a standing block lasts, in words.
func (a *app) blockedFor(ac api.Action) string {
	if ac.ExpiresAt == nil {
		return "until undone"
	}
	return "until " + render.Time(*ac.ExpiresAt, a.env.Location, "2006-01-02 15:04")
}

// blockFor is what --for takes, and what Collector's expires_in is for it.
var blockFor = map[string]any{"1h": 3600, "24h": 86400, "7d": 604800, "forever": "forever"}

func newActionsBlockCmd(a *app) *cobra.Command {
	var span string
	c := &cobra.Command{
		Use:   "block <ip>",
		Short: "Have your app refuse an IP's requests (blocking it again extends the block)",
		Long: "Have your app refuse an IP's requests, for a day unless --for says otherwise.\n" +
			"Blocking an IP that's blocked already extends that block. Collector refuses\n" +
			"private and reserved addresses, and those on the never-block list.",
		Example: "  chroma collector actions block 203.0.113.9\n  chroma collector actions block 203.0.113.9 --for forever",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]any{"ip": args[0]}
			if cmd.Flags().Changed("for") {
				in, ok := blockFor[span]
				if !ok {
					return usageError{fmt.Errorf("--for must be 1h, 24h, 7d or forever, not %q", span)}
				}
				body["expires_in"] = in
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			var ac api.Action
			raw, err := cl.Send(ctx, http.MethodPost, api.ProjectPath(org, project)+"/actions/block", nil, body, &ac)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s is blocked %s (%s).", render.Safe(a.actionTarget(ac)), a.blockedFor(ac), render.Safe(ac.ID))
			return nil
		},
	}
	c.Flags().StringVar(&span, "for", "24h", "how long: 1h, 24h, 7d or forever (until undone)")
	return c
}

func newActionsUnblockCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "unblock <id or ip>",
		Short:   "End a standing block",
		Example: "  chroma collector actions unblock Act7Kq2XpAb2\n  chroma collector actions unblock 203.0.113.9",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			path := api.ProjectPath(org, project) + "/actions"
			id := args[0]
			if ip, err := netip.ParseAddr(id); err == nil {
				if id, err = standingBlock(ctx, cl, path, ip); err != nil {
					return err
				}
			}
			var ac api.Action
			raw, err := cl.Send(ctx, http.MethodPost, path+"/"+api.Seg(id)+"/unblock", nil, nil, &ac)
			var apiErr *api.Error
			if errors.As(err, &apiErr) && apiErr.Status == http.StatusUnprocessableEntity && apiErr.Code == "invalid" {
				// Collector's words are about the request's values; the only
				// value here is the id, and what's wrong with it is the block.
				ended := *apiErr
				ended.Message = "that block already ended"
				return &ended
			}
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s is no longer blocked.", render.Safe(a.actionTarget(ac)))
			return nil
		},
	}
}

// standingBlock is the id of the block standing on ip.
func standingBlock(ctx context.Context, cl *api.Client, path string, ip netip.Addr) (string, error) {
	page, err := api.List[api.Action](ctx, cl, path, api.Query{"filter": "active_blocks"}, true)
	if err != nil {
		return "", err
	}
	for _, ac := range page.Items {
		if ac.IP == nil {
			continue
		}
		if got, err := netip.ParseAddr(*ac.IP); err == nil && got == ip {
			return ac.ID, nil
		}
	}
	return "", failure{fmt.Errorf("%s isn't blocked", ip)}
}

func newActionsCutCmd(a *app) *cobra.Command {
	var (
		user, account string
		yes           bool
	)
	c := &cobra.Command{
		Use:   "cut",
		Short: "End a user's or an account's sessions (final, no undo)",
		Long: "Have your app end every session of a user, an account or both that started\n" +
			"before now. It's final: there's nothing to undo.",
		Example: "  chroma collector actions cut --user u-81\n  chroma collector actions cut --account ana@example.com --yes",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			body := map[string]string{}
			if user != "" {
				body["user"] = user
			}
			if account != "" {
				body["account"] = account
			}
			if len(body) == 0 {
				return usageError{errors.New("give --user, --account or both")}
			}
			target := a.actionTarget(api.Action{User: optional(user), Account: optional(account)})
			if err := a.confirm(yes, fmt.Sprintf("End every session of %s started before now?", render.Safe(target))); err != nil {
				return err
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			var ac api.Action
			raw, err := cl.Send(ctx, http.MethodPost, api.ProjectPath(org, project)+"/actions/cut", nil, body, &ac)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Cut the sessions of %s: the app ends every one started before now (%s).", render.Safe(a.actionTarget(ac)), render.Safe(ac.ID))
			return nil
		},
	}
	c.Flags().StringVar(&user, "user", "", "the user's id, as your app gives it to Collector")
	c.Flags().StringVar(&account, "account", "", "the account, as your app gives it to Collector (an email, say)")
	addYes(c, &yes)
	return c
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func newNeverBlockCmd(a *app) *cobra.Command {
	return group(a, "never-block", "Addresses and ranges Collector never blocks",
		"  chroma collector never-block list\n  chroma collector never-block add 203.0.113.0/24 --label Office",
		newNeverBlockListCmd(a), newNeverBlockAddCmd(a), newNeverBlockRemoveCmd(a))
}

func newNeverBlockListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "The never-block list, oldest first (needs blocks: change)",
		Example: "  chroma collector never-block list\n  chroma collector never-block list --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			now := a.env.Now()
			return printList(ctx, a, cl, &l, api.ProjectPath(org, project)+"/never-block", nil, func(ns []api.NeverBlock) string {
				rows := make([][]string, 0, len(ns))
				for _, n := range ns {
					rows = append(rows, []string{n.ID, n.CIDR, deref(n.Label), render.Ago(n.CreatedAt, now)})
				}
				return render.Table([]string{"ID", "CIDR", "LABEL", "ADDED"}, rows)
			}, "Nothing is on the never-block list. Add with: chroma collector never-block add <ip or range>")
		},
	}
	l.add(c)
	return c
}

func newNeverBlockAddCmd(a *app) *cobra.Command {
	var label string
	c := &cobra.Command{
		Use:     "add <ip or range>",
		Short:   "Never block an address or a range",
		Example: "  chroma collector never-block add 203.0.113.0/24 --label Office\n  chroma collector never-block add 198.51.100.7",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			body := map[string]string{"cidr": args[0]}
			if label != "" {
				body["label"] = label
			}
			var n api.NeverBlock
			raw, err := cl.Send(ctx, http.MethodPost, api.ProjectPath(org, project)+"/never-block", nil, body, &n)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				err = a.printJSON(raw)
			} else {
				what := n.CIDR
				if n.Label != nil && *n.Label != "" {
					what += " (" + *n.Label + ")"
				}
				a.out("%s is never blocked now (%s).", render.Safe(what), render.Safe(n.ID))
			}
			fmt.Fprintln(a.env.Stderr, "Blocks already standing in it stay; see them with: chroma collector actions list --active")
			return err
		},
	}
	c.Flags().StringVar(&label, "label", "", "what it is, for whoever reads the list")
	return c
}

func newNeverBlockRemoveCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "remove <id>",
		Short:   "Take an entry off the never-block list",
		Example: "  chroma collector never-block remove Nbk7Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			if _, err := cl.Send(ctx, http.MethodDelete, api.ProjectPath(org, project)+"/never-block/"+api.Seg(args[0]), nil, nil, nil); err != nil {
				return err
			}
			a.out("Removed %s from the never-block list.", render.Safe(args[0]))
			return nil
		},
	}
}
