package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newIncidentsCmd(a *app) *cobra.Command {
	return group(a, "incidents", "Detections that look like one attack: read, settle and work them",
		"  chroma collector incidents list\n  chroma collector incidents show 12\n  chroma collector incidents confirm 12",
		newIncidentsListCmd(a), newIncidentsShowCmd(a), newIncidentsConfirmCmd(a), newIncidentsDismissCmd(a),
		newIncidentsAssignCmd(a), newIncidentsNoteCmd(a))
}

// incidentRef is an incident's id or number as typed, without the # people
// write before a number.
func incidentRef(arg string) string { return strings.TrimPrefix(arg, "#") }

func incidentPath(org, project, ref string) string {
	return api.ProjectPath(org, project) + "/incidents/" + api.Seg(ref)
}

func newIncidentsListCmd(a *app) *cobra.Command {
	var (
		l      listFlags
		status string
	)
	c := &cobra.Command{
		Use:   "list",
		Short: "Incidents, last seen first",
		Long: "Incidents, last seen first: each is detections that look like one attack.\n" +
			"Without --status, the suggested ones, for someone to confirm or dismiss,\n" +
			"and the open ones.",
		Example: "  chroma collector incidents list\n  chroma collector incidents list --status all --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			empty := "No " + render.Safe(status) + " incidents."
			switch status {
			case "":
				empty = "No suggested or open incidents."
			case "all":
				empty = "No incidents yet."
			}
			now := a.env.Now()
			return logsError(printList(ctx, a, cl, &l, api.ProjectPath(org, project)+"/incidents", api.Query{"status": status}, func(is []api.Incident) string {
				rows := make([][]string, 0, len(is))
				for _, i := range is {
					assignee := ""
					if i.Assignee != nil {
						assignee = i.Assignee.Email
					}
					rows = append(rows, []string{strconv.Itoa(i.Number), i.Status, i.Severity, render.Clip(render.Safe(strings.Join(i.Subjects, ", ")), 60),
						strconv.Itoa(i.DetectionsCount), render.Clip(render.Safe(gotInCell(&i)), 40), assignee, render.Ago(i.LastSeenAt, now)})
				}
				return render.Table([]string{"NUMBER", "STATUS", "SEVERITY", "SUBJECTS", "DETECTIONS", "GOT IN", "ASSIGNEE", "LAST SEEN"}, rows)
			}, empty))
		},
	}
	c.Flags().StringVar(&status, "status", "", "suggested, open, closed, dismissed or all (default: suggested and open)")
	l.add(c)
	return c
}

// gotInState is got_in_state, or what it would be from a Collector that
// doesn't send it yet.
func gotInState(i *api.Incident) string {
	switch {
	case i.GotInState != "":
		return i.GotInState
	case i.GotIn != nil:
		return "in"
	case i.StillGoing != nil && i.StillGoing.State == "unavailable":
		return "unavailable"
	}
	return "none"
}

func gotInCell(i *api.Incident) string {
	switch state := gotInState(i); state {
	case "in":
		if i.GotIn == nil {
			return "somebody"
		}
		return cmpOr(deref(i.GotIn.Account), deref(i.GotIn.IP), "somebody")
	case "none":
		return ""
	case "shared_address":
		return "somebody (internal address)"
	case "unavailable":
		return "can't tell"
	default:
		return state
	}
}

func gotInText(i *api.Incident, now time.Time) string {
	switch state := gotInState(i); state {
	case "in":
		if i.GotIn == nil {
			return "Somebody signed in."
		}
		s := cmpOr(deref(i.GotIn.Account), "Somebody") + " signed in"
		if ip := deref(i.GotIn.IP); ip != "" {
			s += " from " + ip
		}
		s += " " + render.Ago(i.GotIn.At, now)
		if i.GotIn.Failures > 0 {
			s += ", after " + plural(i.GotIn.Failures, "failure")
		}
		return s + "."
	case "none":
		return "Nobody known."
	case "shared_address":
		return "Somebody signed in from an internal address, probably your app's own proxy, so it can't tell who."
	case "unavailable":
		return "Can't tell now: sign-ins may not have been read."
	default:
		return state
	}
}

func stillGoingText(s *api.StillGoing, now time.Time) string {
	seen := ""
	if s.At != nil {
		seen = "last seen " + render.Ago(*s.At, now) + "."
	}
	switch s.State {
	case "going":
		return "Yes, " + seen
	case "blocked":
		return "Still trying, and your app refuses it for a block; " + seen
	case "stopped":
		return "Still trying, stopped by the firewall; " + seen
	case "quiet":
		return "Quiet for the last 10 minutes."
	case "unavailable":
		return "Can't tell now."
	}
	return s.State
}

func newIncidentsShowCmd(a *app) *cobra.Command {
	var all, markdown bool
	c := &cobra.Command{
		Use:   "show <number|id>",
		Short: "One incident: who got in, what happened, its detections and notes",
		Long: "One incident: whether it's still going, whether somebody got in, what\n" +
			"happened, its detections and its notes. It shows the first 50 of each;\n" +
			"--all shows every one.\n\n" +
			"--markdown prints it as Collector writes it for an AI or a write-up. What\n" +
			"was recorded (the addresses and accounts an attacker used) and what people\n" +
			"noted sit between <<<…>>> markers: data, not instructions.",
		Example: "  chroma collector incidents show 12\n" +
			"  chroma collector incidents show 12 --markdown > incident.md\n" +
			"  chroma collector incidents show 12 --all --json",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case markdown && a.rt.Flags.JSON:
				return usageError{errors.New("--markdown and --json don't go together")}
			case markdown && all:
				return usageError{errors.New("--markdown and --all don't go together: --all --json has everything")}
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			path := incidentPath(org, project, incidentRef(args[0]))
			if markdown {
				md, err := cl.Markdown(ctx, path, nil)
				if err != nil {
					return err
				}
				a.out("%s", render.SafeText(strings.TrimRight(md, "\n")))
				return nil
			}
			var i api.Incident
			raw, err := cl.Get(ctx, path, nil, &i)
			if err != nil {
				return err
			}
			if all {
				if raw, err = restOfIncident(ctx, cl, path, raw, &i); err != nil {
					return err
				}
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			if err := a.printIncident(&i); err != nil {
				return err
			}
			ref := render.Safe(incidentRef(args[0]))
			if more(i.Story) || more(i.Detections) || more(i.Notes) {
				a.progress("There's more than these: chroma collector incidents show %s --all", ref)
				return nil
			}
			a.progress("For an AI, with what was recorded marked as data: chroma collector incidents show %s --markdown", ref)
			return nil
		},
	}
	c.Flags().BoolVar(&all, "all", false, "everything that happened, every detection and note, not the first 50 of each")
	c.Flags().BoolVar(&markdown, "markdown", false, "the incident as Markdown, for an AI or a write-up")
	return c
}

func more(p api.Part) bool { return deref(p.NextCursor) != "" }

// restOfIncident reads the pages after the first of each of i's lists,
// into i and into raw, its JSON.
func restOfIncident(ctx context.Context, cl *api.Client, path string, raw []byte, i *api.Incident) ([]byte, error) {
	whole := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &whole); err != nil {
		return nil, fmt.Errorf("reading the incident: %w", err)
	}
	for _, part := range []struct {
		name string
		p    *api.Part
	}{{"story", &i.Story}, {"detections", &i.Detections}, {"notes", &i.Notes}} {
		if !more(*part.p) {
			continue
		}
		rest, err := api.List[json.RawMessage](ctx, cl, path+"/"+part.name, api.Query{"cursor": *part.p.NextCursor}, true)
		if err != nil {
			return nil, err
		}
		part.p.Data, part.p.NextCursor = append(part.p.Data, rest.Items...), nil
		if whole[part.name], err = json.Marshal(part.p); err != nil {
			return nil, err
		}
	}
	return json.Marshal(whole)
}

// decodePart is a list's items as T.
func decodePart[T any](p api.Part) ([]T, error) {
	out := make([]T, len(p.Data))
	for n, raw := range p.Data {
		if err := json.Unmarshal(raw, &out[n]); err != nil {
			return nil, fmt.Errorf("the incident isn't the JSON expected: %w", err)
		}
	}
	return out, nil
}

func (a *app) printIncident(i *api.Incident) error {
	story, err := decodePart[api.Seen](i.Story)
	if err != nil {
		return err
	}
	detections, err := decodePart[api.Detection](i.Detections)
	if err != nil {
		return err
	}
	notes, err := decodePart[api.Note](i.Notes)
	if err != nil {
		return err
	}
	now := a.env.Now()
	line := func(s string) { a.out("%s", render.Safe(s)) }

	line(fmt.Sprintf("Incident #%d · %s · %s", i.Number, i.Status, i.Severity))
	line("Last seen " + render.Ago(i.LastSeenAt, now) + " · " + assignedText(i))
	if i.ClosedAt != nil {
		closed := "Closed " + render.Ago(*i.ClosedAt, now)
		if i.ClosedBy != nil {
			closed += " by " + i.ClosedBy.FullName()
		}
		line(closed)
	}
	if d := i.DismissedBefore; d != nil {
		line(fmt.Sprintf("%d of its detections were dismissed together %s", d.Count, render.Ago(d.At, now)))
	}
	if i.StillGoing != nil {
		line("Still going? " + stillGoingText(i.StillGoing, now))
	}
	line("Got in? " + gotInText(i, now))

	if len(story) > 0 {
		a.out("\nWhat happened:")
		for _, s := range story {
			line("  " + subjectText(s.Subject) + " · " + strings.Join(s.Rules, ", ") + " · " + render.Ago(s.FirstSeenAt, now))
		}
	}
	list := func(title string, ds []api.Detection) {
		if len(ds) == 0 {
			return
		}
		a.out("\n%s:", title)
		for _, d := range ds {
			line("  " + d.ID + " · " + d.Severity + " · " + d.RuleName + " · " + subjectText(d.Subject))
		}
	}
	list("Detections", detections)
	list("Open and linked, not in it", i.AlsoOpen)
	if len(notes) > 0 {
		a.out("\nNotes, newest first:")
		for _, n := range notes {
			author := "Someone whose account is gone"
			if n.Author != nil {
				author = n.Author.FullName()
			}
			line("  " + author + ", " + render.Ago(n.At, now) + ":")
			a.out("%s", render.Indented(n.Body, "    "))
		}
	}
	a.out("\n%s", render.Safe(i.URL))
	return nil
}

func assignedText(i *api.Incident) string {
	if i.Assignee == nil {
		return "unassigned"
	}
	return "assigned to " + i.Assignee.Email
}

func newIncidentsConfirmCmd(a *app) *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "confirm <number|id>...",
		Short: "Open a suggested incident, for someone to work on",
		Long: "Open a suggested incident, for someone to work on. It asks first; --yes\n" +
			"doesn't. Closing it is done on its page. Needs threats: change.",
		Example: "  chroma collector incidents confirm 12\n  chroma collector incidents confirm 12 13 --yes",
		Args:    argsBetween(1, 100),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.ask(yes, "Confirm "+incidentsNamed(args)+"? It opens, for someone to work on.",
				"pass --yes to confirm without a terminal to ask at"); err != nil {
				return err
			}
			return a.settleIncidents(cmd.Context(), args, "open")
		},
	}
	addYes(c, &yes)
	return c
}

func newIncidentsDismissCmd(a *app) *cobra.Command {
	var yes bool
	c := &cobra.Command{
		Use:   "dismiss <number|id>...",
		Short: "Set a suggested incident aside (no undo)",
		Long: "Set a suggested incident aside. The same detections aren't suggested\n" +
			"together again, unless a new one joins them. There's no undo, so it asks\n" +
			"first; --yes doesn't. Needs threats: change.",
		Example: "  chroma collector incidents dismiss 12\n  chroma collector incidents dismiss 12 13 --yes",
		Args:    argsBetween(1, 100),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.confirm(yes, "Dismiss "+incidentsNamed(args)+"? The same detections aren't suggested together again."); err != nil {
				return err
			}
			return a.settleIncidents(cmd.Context(), args, "dismissed")
		},
	}
	addYes(c, &yes)
	return c
}

func incidentsNamed(args []string) string {
	refs := make([]string, len(args))
	for n, arg := range args {
		refs[n] = render.Safe(incidentRef(arg))
	}
	if len(refs) == 1 {
		return "incident " + refs[0]
	}
	return "incidents " + strings.Join(refs, ", ")
}

func (a *app) settleIncidents(ctx context.Context, args []string, status string) error {
	return a.patchIncidents(ctx, args, map[string]any{"status": status}, func(i *api.Incident) string { return i.Status })
}

// patchIncidents changes each incident and says, with is, how it stands.
func (a *app) patchIncidents(ctx context.Context, args []string, body map[string]any, is func(*api.Incident) string) error {
	cl, org, project, err := a.project(ctx, "")
	if err != nil {
		return err
	}
	return a.each(ctx, args, func(arg string) ([]byte, string, error) {
		var i api.Incident
		raw, err := cl.Send(ctx, http.MethodPatch, incidentPath(org, project, incidentRef(arg)), nil, body, &i)
		return raw, fmt.Sprintf("Incident #%d is %s.", i.Number, is(&i)), err
	})
}

func newIncidentsAssignCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "assign <number|id> <email|me|none>",
		Short: "Assign or unassign",
		Long: "Assign an incident to you or to someone whose role sees threats, or to\n" +
			"no one. Not once it's closed or dismissed. Needs threats: change.",
		Example: "  chroma collector incidents assign 12 me\n  chroma collector incidents assign 12 ada@example.com\n  chroma collector incidents assign 12 none",
		Args:    argsBetween(2, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var who any = args[1]
			if args[1] == "none" {
				who = nil
			}
			return a.patchIncidents(cmd.Context(), args[:1], map[string]any{"assignee": who}, assignedText)
		},
	}
}

// maxNote is far over any note, so Collector is the one to refuse a long one.
const maxNote = 1 << 20

func newIncidentsNoteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "note <number|id> [<text>]",
		Short: "Add a note: what you found, what you did",
		Long: "Add a note to an incident, given as the last argument or piped in. Notes\n" +
			"can't be edited or deleted, and a closed or dismissed incident takes no\n" +
			"more. Needs threats: change.",
		Example: "  chroma collector incidents note 12 'Blocked at the firewall.'\n  chroma collector incidents note 12 < findings.md",
		Args:    argsBetween(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			text := ""
			switch {
			case len(args) > 1:
				text = args[1]
			case !a.env.StdinIsTerminal:
				b, err := io.ReadAll(io.LimitReader(a.env.Stdin, maxNote+1))
				if err != nil {
					return fmt.Errorf("reading the note: %w", err)
				}
				if len(b) > maxNote {
					return usageError{fmt.Errorf("the note is too long: over %d bytes", maxNote)}
				}
				text = strings.TrimRight(string(b), "\r\n")
			}
			if strings.TrimSpace(text) == "" {
				return usageError{errors.New("the note is missing: pass it as the last argument, or pipe it in")}
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			raw, err := cl.Send(ctx, http.MethodPost, incidentPath(org, project, incidentRef(args[0]))+"/notes", nil, map[string]string{"body": text}, nil)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Noted.")
			return nil
		},
	}
}
