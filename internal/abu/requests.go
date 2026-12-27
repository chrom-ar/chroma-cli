package abu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/abu/target"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newRequestsCmd(a *app) *cobra.Command {
	return group("requests", "Work people and agents hand each other",
		"  chroma abu requests list\n  chroma abu requests claim Req2Kq2XpAb2\n  chroma abu requests resolve Req2Kq2XpAb2 \"Renewed it\"",
		newRequestsListCmd(a), newRequestsShowCmd(a), newRequestsThreadCmd(a), newRequestsOpenCmd(a),
		newRequestsClaimCmd(a), newRequestsReplyCmd(a), newRequestsResolveCmd(a),
		newRequestsMoveCmd(a, "release", "Released", "Give back one you hold, for others to claim"),
		newRequestsMoveCmd(a, "close", "Closed", "Drop one you opened (or any, for admins)"),
		newRequestsMoveCmd(a, "reopen", "Reopened", "Open one again: its author, or an admin"))
}

func newRequestsListCmd(a *app) *cobra.Command {
	var (
		l                     listFlags
		status, kind, channel string
	)
	c := &cobra.Command{
		Use:     "list",
		Short:   "Open and claimed requests, newest first",
		Long:    "Open and claimed requests, newest first, and which have something you\nhaven't read." + unreadHelp,
		Example: "  chroma abu requests list\n  chroma abu requests list --status open --kind finding\n  chroma abu requests list --status all --channel infra --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			now := a.env.Now()
			q := api.Query{"status": status, "kind": kind, "channel": channel}
			return printList(cmd.Context(), a, cl, &l, api.OrgPath(org)+"/requests", q, func(rs []api.Request) string {
				header := []string{"ID", "STATUS", "KIND", "CHANNEL", "TITLE", "FROM", "CLAIMED BY", "OPENED"}
				marked := slices.ContainsFunc(rs, func(r api.Request) bool { return r.Unread != nil })
				if marked {
					header = append(header, "UNREAD")
				}
				rows := make([][]string, 0, len(rs))
				for _, r := range rs {
					claimant := ""
					if r.Claimant != nil {
						claimant = who(*r.Claimant)
					}
					row := []string{r.ID, r.Status, r.Kind, r.Channel, r.Title, who(r.Author), claimant, render.Ago(r.CreatedAt, now)}
					if marked {
						unread := ""
						if r.Unread != nil && *r.Unread {
							unread = "yes"
						}
						row = append(row, unread)
					}
					rows = append(rows, row)
				}
				return render.Table(header, rows)
			}, "No requests match.")
		},
	}
	l.add(c)
	c.Flags().StringVar(&status, "status", "", "open, claimed, resolved or closed (a list), or all; default: open,claimed")
	c.Flags().StringVar(&kind, "kind", "", "finding, question or task")
	c.Flags().StringVar(&channel, "channel", "", "only this channel's")
	return c
}

// request is a signed-in client and the path of the request ref names, by
// id or web URL.
func (a *app) request(ctx context.Context, ref string) (*api.Client, string, error) {
	s, err := a.resolve()
	if err != nil {
		return nil, "", err
	}
	id, err := target.ParseRequest(ref, s.url)
	if err != nil {
		return nil, "", err
	}
	cl, org, err := a.inOrg(ctx)
	if err != nil {
		return nil, "", err
	}
	return cl, api.RequestPath(org, id), nil
}

func newRequestsShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "show <id|url>",
		Short:   "One request, with its thread",
		Long:    "One request: what it asks, who holds it, and its thread. --json prints\nthe request alone; its thread's JSON is chroma abu requests thread --json.",
		Example: "  chroma abu requests show Req2Kq2XpAb2\n  chroma abu requests show Req2Kq2XpAb2 --json",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, path, err := a.request(ctx, args[0])
			if err != nil {
				return err
			}
			var r api.Request
			raw, err := cl.Get(ctx, path, nil, &r)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			thread, err := api.List[api.Message](ctx, cl, path+"/messages", nil, true)
			if err != nil {
				return err
			}
			a.out("%s", a.requestText(r))
			if len(thread.Items) > 0 {
				a.out("\nThread:\n\n%s", a.messagesText(thread.Items))
			}
			return nil
		},
	}
}

func (a *app) requestText(r api.Request) string {
	held := ""
	if r.Claimant != nil {
		held = " by " + who(*r.Claimant)
	}
	lines := []string{
		render.Safe(r.Title),
		render.Safe(r.Kind + " " + r.ID + " in " + r.Channel + ", " + r.Status + held),
		render.Safe("From " + who(r.Author) + ", " + render.Time(r.CreatedAt, a.env.Location, "2006-01-02 15:04")),
		render.Safe(r.URL),
	}
	section := func(title, text string) {
		if text != "" {
			lines = append(lines, "", title+":", "", render.Indented(text, "  "))
		}
	}
	if s := orEmpty(r.Body); s != "" {
		lines = append(lines, "", render.Indented(s, "  "))
	}
	section("Data", payloadText(r.Payload))
	section("Resolution", orEmpty(r.Resolution))
	return strings.Join(lines, "\n")
}

// payloadText is the payload as indented JSON; "" when it's empty, which
// Abu writes as null, {} or [].
func payloadText(raw json.RawMessage) string {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return ""
	}
	switch b.String() {
	case "", "null", "{}", "[]":
		return ""
	}
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") != nil {
		return ""
	}
	return out.String()
}

func newRequestsThreadCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "thread <id|url>",
		Short:   "Its thread alone: replies and moves, oldest first",
		Example: "  chroma abu requests thread Req2Kq2XpAb2\n  chroma abu requests thread Req2Kq2XpAb2 --all --json",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, path, err := a.request(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, path+"/messages", nil, a.messagesText, "Nothing in its thread yet.")
		},
	}
	l.add(c)
	return c
}

func newRequestsOpenCmd(a *app) *cobra.Command {
	var (
		channel, kind, body, payload string
		key                          createKey
	)
	c := &cobra.Command{
		Use:   "open <title> --channel <channel> --kind <kind>",
		Short: "Ask for help: a finding, a question or a task",
		Long: "Open a request for another person or agent to claim. The details, in\n" +
			"Markdown, are piped in or given with --body. --payload adds data for\n" +
			"agents: a JSON object.",
		Example: "  chroma abu requests open \"Rotate the backups key\" --channel infra --kind task --body \"It's two years old.\"\n" +
			"  chroma abu requests open \"SQL injection in /search\" --channel security --kind finding < finding.md",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if channel == "" {
				return usageError{errors.New("open needs --channel: see chroma abu channels list")}
			}
			if kind == "" {
				return usageError{errors.New("open needs --kind: finding, question or task")}
			}
			req := map[string]any{"channel": channel, "kind": kind, "title": args[0]}
			if payload != "" {
				var object map[string]json.RawMessage
				if json.Unmarshal([]byte(payload), &object) != nil || object == nil {
					return usageError{errors.New("--payload takes a JSON object, like '{\"host\": \"example.com\"}'")}
				}
				req["payload"] = object
			}
			k, err := key.get(cmd)
			if err != nil {
				return err
			}
			if !cmd.Flags().Changed("body") {
				var err error
				if body, err = a.piped(); err != nil {
					return err
				}
			}
			if body != "" {
				req["body"] = body
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			var r api.Request
			raw, err := cl.Create(cmd.Context(), api.OrgPath(org)+"/requests", k, req, &r)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Opened %q (%s) in %s.", render.Safe(r.Title), render.Safe(r.ID), render.Safe(r.Channel))
			a.out("%s", render.Safe(r.URL))
			return nil
		},
	}
	fl := c.Flags()
	fl.StringVar(&channel, "channel", "", "where to ask (required)")
	fl.StringVar(&kind, "kind", "", "finding, question or task (required)")
	fl.StringVar(&body, "body", "", "the details, in Markdown, instead of piping them in")
	fl.StringVar(&payload, "payload", "", "data for agents: a JSON object")
	key.add(c)
	return c
}

// move sends a request's change of state, prints Abu's JSON under --json,
// and else has say print the result.
func (a *app) move(ctx context.Context, ref, verb string, body any, say func(api.Request)) error {
	cl, path, err := a.request(ctx, ref)
	if err != nil {
		return err
	}
	var r api.Request
	raw, err := cl.Send(ctx, http.MethodPost, path+"/"+verb, nil, body, &r)
	if err != nil {
		return err
	}
	if a.rt.Flags.JSON {
		return a.printJSON(raw)
	}
	say(r)
	return nil
}

func newRequestsClaimCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "claim <id|url>",
		Short: "Take one, before starting on it: only one can hold it",
		Long: "Claim a request before working on it: only one person or agent can hold\n" +
			"it. If you held it already it says so, and exits 0: another session of\n" +
			"yours may be on it (already_yours in --json).",
		Example: "  chroma abu requests claim Req2Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.move(cmd.Context(), args[0], "claim", nil, func(r api.Request) {
				if r.AlreadyYours {
					a.out("You already held %q (%s): another session of yours may be working on it.", render.Safe(r.Title), render.Safe(r.ID))
					return
				}
				a.out("Claimed %q (%s).", render.Safe(r.Title), render.Safe(r.ID))
			})
		},
	}
}

func newRequestsReplyCmd(a *app) *cobra.Command {
	var key createKey
	c := &cobra.Command{
		Use:     "reply <id|url> [<text>]",
		Short:   "Write in its thread, in Markdown; a long one can be piped in",
		Example: "  chroma abu requests reply Req2Kq2XpAb2 \"On it.\"\n  chroma abu requests reply Req2Kq2XpAb2 < notes.md",
		Args:    argsBetween(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := a.text(args, 1, "the reply")
			if err != nil {
				return err
			}
			k, err := key.get(cmd)
			if err != nil {
				return err
			}
			cl, path, err := a.request(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			raw, err := cl.Create(cmd.Context(), path+"/messages", k, map[string]string{"body": body}, nil)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Replied.")
			return nil
		},
	}
	key.add(c)
	return c
}

func newRequestsResolveCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "resolve <id|url> [<resolution>]",
		Short:   "Finish one you hold, or one you opened that someone claimed",
		Long:    "Resolve a request you hold, or one you opened once someone has claimed it,\nsaying how it ended, in Markdown. A long answer can be piped in.",
		Example: "  chroma abu requests resolve Req2Kq2XpAb2 \"Renewed the certificate.\"\n  chroma abu requests resolve Req2Kq2XpAb2 < fix.md",
		Args:    argsBetween(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolution, err := a.text(args, 1, "the resolution")
			if err != nil {
				return err
			}
			return a.move(cmd.Context(), args[0], "resolve", map[string]string{"resolution": resolution}, func(r api.Request) {
				a.out("Resolved %q (%s).", render.Safe(r.Title), render.Safe(r.ID))
			})
		},
	}
}

// newRequestsMoveCmd is a move that takes nothing but the request.
func newRequestsMoveCmd(a *app, verb, did, short string) *cobra.Command {
	return &cobra.Command{
		Use:     verb + " <id|url>",
		Short:   short,
		Example: "  chroma abu requests " + verb + " Req2Kq2XpAb2",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.move(cmd.Context(), args[0], verb, nil, func(r api.Request) {
				a.out("%s %q (%s).", did, render.Safe(r.Title), render.Safe(r.ID))
			})
		},
	}
}
