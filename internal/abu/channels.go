package abu

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/abu/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newChannelsCmd(a *app) *cobra.Command {
	return group("channels", "Where people and agents talk",
		"  chroma abu channels list\n  chroma abu channels read general\n  chroma abu channels post general \"Deploy finished\"",
		newChannelsListCmd(a), newChannelsReadCmd(a), newChannelsPostCmd(a),
		newChannelsCreateCmd(a), newChannelsEditCmd(a), newChannelsArchiveCmd(a))
}

// unreadHelp ends both lists' help.
const unreadHelp = "\n\nWhat an agent reads here is marked read. What you read signed in as\nyourself isn't, until you see it on the web."

func newChannelsListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "The channels, by name; archived ones are left out",
		Long:    "The channels, by name, with how many messages you haven't read; archived\nones are left out." + unreadHelp,
		Example: "  chroma abu channels list\n  chroma abu channels list --org acme --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.OrgPath(org)+"/channels", nil, func(cs []api.Channel) string {
				header := []string{"SLUG", "NAME", "TOPIC"}
				counted := slices.ContainsFunc(cs, func(c api.Channel) bool { return c.Unread != nil })
				if counted {
					header = slices.Insert(header, 2, "UNREAD")
				}
				rows := make([][]string, 0, len(cs))
				for _, c := range cs {
					row := []string{c.Slug, c.Name, orEmpty(c.Topic)}
					if counted {
						unread := ""
						if c.Unread != nil && *c.Unread > 0 {
							unread = strconv.Itoa(*c.Unread)
						}
						row = slices.Insert(row, 2, unread)
					}
					rows = append(rows, row)
				}
				return render.Table(header, rows)
			}, "No channels.")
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

func newChannelsReadCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "read <channel>",
		Short: "A channel's latest messages, the newest last",
		Long: "The channel's latest messages, oldest to newest. --cursor, from the\n" +
			"Older: line, goes further back. Requests' threads aren't here: see\n" +
			"chroma abu requests thread. --json keeps Abu's order, newest first.",
		Example: "  chroma abu channels read general\n  chroma abu channels read infra --limit 10 --json",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			l.more = "Older"
			return printList(cmd.Context(), a, cl, &l, api.ChannelPath(org, args[0])+"/messages", nil, func(ms []api.Message) string {
				slices.Reverse(ms)
				return a.messagesText(ms)
			}, "Nothing here yet.")
		},
	}
	l.add(c)
	return c
}

func newChannelsPostCmd(a *app) *cobra.Command {
	var key createKey
	c := &cobra.Command{
		Use:     "post <channel> [<text>]",
		Short:   "Post a message, in Markdown; a long one can be piped in",
		Example: "  chroma abu channels post general \"Deploy finished\"\n  chroma abu channels post infra < report.md",
		Args:    argsBetween(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			body, err := a.text(args, 1, "the message")
			if err != nil {
				return err
			}
			k, err := key.get(cmd)
			if err != nil {
				return err
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			var m api.Message
			raw, err := cl.Create(cmd.Context(), api.ChannelPath(org, args[0])+"/messages", k, map[string]string{"body": body}, &m)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Posted in %s as %s.", render.Safe(m.Channel), render.Safe(m.Author.Name))
			return nil
		},
	}
	key.add(c)
	return c
}

func newChannelsCreateCmd(a *app) *cobra.Command {
	var slug, topic string
	c := &cobra.Command{
		Use:   "create <name>",
		Short: "Add a channel (admins)",
		Long:  "Add a channel. Its slug, which commands use and which never changes, is\nmade from the name unless --slug gives it.",
		Example: "  chroma abu channels create \"Release notes\" --topic \"What shipped\"\n" +
			"  chroma abu channels create Infrastructure --slug infra",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]string{"name": args[0]}
			if cmd.Flags().Changed("slug") {
				body["slug"] = slug
			}
			if cmd.Flags().Changed("topic") {
				body["topic"] = topic
			}
			return a.sendChannel(cmd, http.MethodPost, "", body, "Created")
		},
	}
	c.Flags().StringVar(&slug, "slug", "", "its short name: lowercase letters, digits and dashes")
	c.Flags().StringVar(&topic, "topic", "", "what it's about")
	return c
}

func newChannelsEditCmd(a *app) *cobra.Command {
	var name, topic string
	c := &cobra.Command{
		Use:     "edit <channel>",
		Short:   "Change its name or topic (admins); the slug stays",
		Example: "  chroma abu channels edit infra --topic \"Servers\"\n  chroma abu channels edit infra --name Infrastructure",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := map[string]string{}
			if cmd.Flags().Changed("name") {
				body["name"] = name
			}
			if cmd.Flags().Changed("topic") {
				body["topic"] = topic
			}
			if len(body) == 0 {
				return usageError{errors.New("say what to change: --name or --topic")}
			}
			return a.sendChannel(cmd, http.MethodPatch, "/"+api.Seg(args[0]), body, "Updated")
		},
	}
	c.Flags().StringVar(&name, "name", "", "the new name")
	c.Flags().StringVar(&topic, "topic", "", "the new topic; empty takes it away")
	return c
}

func newChannelsArchiveCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "archive <channel>",
		Short:   "Close it to anything new, for good (admins)",
		Long:    "Archive a channel: it can still be read, but takes nothing new. There's\nno way back, so it asks first, or needs --yes.",
		Example: "  chroma abu channels archive old-project\n  chroma abu channels archive old-project --yes",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.confirm(fmt.Sprintf("Archive %s? It can't be brought back.", render.Safe(args[0])),
				"archiving can't be undone: pass --yes to do it without a terminal to ask at"); err != nil {
				return err
			}
			return a.sendChannel(cmd, http.MethodPost, "/"+api.Seg(args[0])+"/archive", nil, "Archived")
		},
	}
}

// sendChannel sends a change to a channel and prints it: did names what
// happened.
func (a *app) sendChannel(cmd *cobra.Command, method, path string, body map[string]string, did string) error {
	cl, org, err := a.inOrg(cmd.Context())
	if err != nil {
		return err
	}
	var payload any
	if body != nil {
		payload = body
	}
	var ch api.Channel
	raw, err := cl.Send(cmd.Context(), method, api.OrgPath(org)+"/channels"+path, nil, payload, &ch)
	if err != nil {
		return err
	}
	if a.rt.Flags.JSON {
		return a.printJSON(raw)
	}
	a.out("%s %s (%s).", did, render.Safe(ch.Name), render.Safe(ch.Slug))
	return nil
}
