package collector

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// logFilters are the flags sent under the endpoint's own names.
var logFilterNames = []string{"env", "server", "service", "request", "user", "ip", "account", "status", "path", "level", "type", "action", "provider", "outcome", "actor", "cloud_service", "rule", "host"}

type logsFlags struct {
	l                listFlags
	filters          map[string]*string
	since, until     string
	follow, markdown bool
}

// query is the endpoint's params from the flags and the words (q).
func (f *logsFlags) query(a *app, words []string) (api.Query, error) {
	q := api.Query{}
	if w := strings.TrimSpace(strings.Join(words, " ")); w != "" {
		q["q"] = w
	}
	now := a.env.Now()
	if f.since != "" {
		from, err := parseWhen(f.since, now, a.env.Location, "--since")
		if err != nil {
			return nil, err
		}
		q["from"] = from
	}
	if f.until != "" {
		to, err := parseWhen(f.until, now, a.env.Location, "--until")
		if err != nil {
			return nil, err
		}
		q["to"] = to
	}
	for _, name := range logFilterNames {
		if v := *f.filters[name]; v != "" {
			q[name] = v
		}
	}
	return q, nil
}

func newLogsCmd(a *app) *cobra.Command {
	f := &logsFlags{filters: map[string]*string{}}
	c := &cobra.Command{
		Use:   "logs [words...]",
		Short: "Log lines, requests, sign-ins, changes and firewall events, oldest at the top",
		Long: "What a project's servers and sources sent: log lines, requests, sign-ins,\n" +
			"account changes, cloud changes (AWS) and firewall events (AWS WAF), in one\n" +
			"timeline, oldest at the top. Words search messages, paths and accounts.\n\n" +
			"A firewall event is a request a rule acted on: blocked and challenged ones\n" +
			"never reached the application; counted ones went through.\n\n" +
			"One page at a time (Older: --cursor … for the next), or --all. --follow\n" +
			"streams new records live until Ctrl-C; with --json, one record per line.",
		Example: "  chroma collector logs --since 15m\n" +
			"  chroma collector logs --request F3xAbCdEfGh --markdown\n" +
			"  chroma collector logs --status 5xx --env prod\n" +
			"  chroma collector logs --type cloud_change --cloud-service iam --since 1d\n" +
			"  chroma collector logs --type firewall_event --host shop.example.com\n" +
			"  chroma collector logs -f --level warning",
		Args: argsBetween(0, 100),
		RunE: func(cmd *cobra.Command, args []string) error {
			if f.follow {
				switch {
				case f.markdown:
					return usageError{errors.New("--markdown can't be combined with --follow")}
				case f.until != "":
					return usageError{errors.New("--until can't be combined with --follow")}
				case f.l.cursor != "":
					return usageError{errors.New("--cursor can't be combined with --follow")}
				case f.l.all:
					return usageError{errors.New("--all can't be combined with --follow")}
				}
			}
			if f.markdown && a.rt.Flags.JSON {
				return usageError{errors.New("--markdown and --json don't go together")}
			}
			q, err := f.query(a, args)
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			cl, org, project, err := a.project(ctx, "")
			if err != nil {
				return err
			}
			path := api.ProjectPath(org, project) + "/logs"
			if f.follow {
				return a.followLogs(ctx, cl, org, project, q, f)
			}
			pq, err := f.l.query(clone(q))
			if err != nil {
				return err
			}
			if f.markdown {
				md, err := cl.Markdown(ctx, path, pq)
				if err != nil {
					return logsError(err)
				}
				a.out("%s", render.SafeText(strings.TrimRight(md, "\n")))
				return nil
			}
			page, err := api.List[json.RawMessage](ctx, cl, path, pq, f.l.all)
			if err != nil {
				return logsError(err)
			}
			if a.rt.Flags.JSON {
				return a.printJSON(page.JSON(f.l.all))
			}
			if len(page.Items) == 0 {
				a.out("%s", emptyLogs(q))
				return nil
			}
			records := decodeRecords(page.Items)
			slices.Reverse(records)
			p := a.recordPrinter(*f.filters["server"] == "" && servers(records) > 1)
			for _, r := range records {
				a.out("%s", p.line(r))
			}
			if page.NextCursor != "" {
				fmt.Fprintf(a.env.Stderr, "Older: --cursor %s\n", page.NextCursor)
			}
			return nil
		},
	}
	fl := c.Flags()
	help := map[string]string{
		"env":           "only this environment",
		"server":        "only this server",
		"service":       "only this OpenTelemetry service.name",
		"request":       "only this request (the id on its error)",
		"user":          "only this user",
		"ip":            "requests, sign-ins, changes and firewall events from this address, and their lines",
		"account":       "sign-ins and changes of this account, or cloud changes it made",
		"status":        "requests with this status: 404, 5xx…",
		"path":          "requests to this path",
		"level":         "this level or worse: warning, error…",
		"type":          "log, request, sign_in, account_change, cloud_change, firewall_event (comma separated)",
		"action":        "changes of this kind: mfa_removed, admin_granted, protection_removed…; or firewall events: blocked, challenged, counted",
		"provider":      "what this source sent: auth0, okta, aws, aws_waf",
		"outcome":       "sign-ins and changes that ended like this: succeeded, failed",
		"actor":         "cloud changes made by this person or program",
		"cloud_service": "cloud changes in this AWS service: iam, s3, ec2…",
		"rule":          "firewall events this rule stopped or counted, by its whole name",
		"host":          "firewall events for this site, by its whole name",
	}
	for _, name := range logFilterNames {
		f.filters[name] = fl.String(strings.ReplaceAll(name, "_", "-"), "", help[name])
	}
	fl.StringVar(&f.since, "since", "", "from this long ago (15m, 2h, 1d) or an ISO time")
	fl.StringVar(&f.until, "until", "", "up to this long ago, or an ISO time")
	fl.BoolVarP(&f.follow, "follow", "f", false, "stream new records live until Ctrl-C")
	fl.BoolVar(&f.markdown, "markdown", false, "Collector's text for an AI")
	f.l.add(c)
	return c
}

// logsError says "this Collector doesn't keep logs" for the 404 a
// Collector without them answers.
func logsError(err error) error {
	var e *api.Error
	if errors.As(err, &e) && e.Status == 404 {
		e.Message = "this Collector doesn't keep logs, or the project doesn't exist (" + e.Message + ")"
	}
	return err
}

func clone(q api.Query) api.Query {
	out := api.Query{}
	for k, v := range q {
		out[k] = v
	}
	return out
}

func emptyLogs(q api.Query) string {
	var named []string
	for _, k := range append([]string{"q"}, logFilterNames...) {
		if v := q[k]; v != "" {
			named = append(named, k+" "+v)
		}
	}
	if len(named) == 0 {
		return "No logs match."
	}
	return render.Safe("No logs match (" + strings.Join(named, ", ") + ").")
}

// record is one log record; only what a line shows is typed.
type record struct {
	Kind        string `json:"kind"`
	ID          string `json:"id"`
	At          string `json:"at"`
	Server      string `json:"server"`
	RequestID   string `json:"request_id"`
	Level       string `json:"level"`
	Message     string `json:"message"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	Status      any    `json:"status"`
	DurationMS  any    `json:"duration_ms"`
	IP          string `json:"ip"`
	Outcome     string `json:"outcome"`
	Account     string `json:"account"`
	SignIn      string `json:"sign_in_method"`
	Blocked     bool   `json:"blocked"` // The app refused the request for a block.
	Action      string `json:"action"`
	Actor       string `json:"actor"`
	Description string `json:"description"`
	// For a cloud change.
	Event        string `json:"event"`
	CloudService string `json:"cloud_service"`
	Region       string `json:"region"`
	Resource     string `json:"resource"`
	Error        any    `json:"error"`
	// For a firewall event.
	Host     string `json:"host"`
	Rule     string `json:"rule"`
	Firewall string `json:"firewall"`
	Country  string `json:"country"`
}

func decodeRecords(raw []json.RawMessage) []record {
	out := make([]record, 0, len(raw))
	for _, r := range raw {
		var rec record
		if json.Unmarshal(r, &rec) == nil {
			out = append(out, rec)
		}
	}
	return out
}

func servers(rs []record) int {
	seen := map[string]bool{}
	for _, r := range rs {
		if r.Server != "" {
			seen[r.Server] = true
		}
	}
	return len(seen)
}

// recordPrinter formats records one per line, oldest first: the local
// time, the date only when it differs from the line above (or, for the
// first, from today), the server when more than one shows.
type recordPrinter struct {
	loc        *time.Location
	showServer bool
	lastDate   string
}

func (a *app) recordPrinter(showServer bool) *recordPrinter {
	return &recordPrinter{loc: a.env.Location, showServer: showServer, lastDate: a.env.Now().In(a.env.Location).Format("2006-01-02")}
}

func (p *recordPrinter) line(r record) string {
	var parts []string
	if at, err := time.Parse(time.RFC3339Nano, r.At); err == nil {
		at = at.In(p.loc)
		if d := at.Format("2006-01-02"); d != p.lastDate {
			parts = append(parts, d)
			p.lastDate = d
		}
		parts = append(parts, at.Format("15:04:05.000"))
	} else if r.At != "" {
		parts = append(parts, r.At)
	}
	if p.showServer && r.Server != "" {
		parts = append(parts, r.Server)
	}
	switch r.Kind {
	case "request":
		dur := ""
		if s := num(r.DurationMS); s != "" {
			dur = s + "ms"
		}
		blocked := ""
		if r.Blocked {
			blocked = "blocked"
		}
		parts = append(parts, r.Method, r.Path, num(r.Status), blocked, dur, r.IP, r.RequestID)
	case "sign_in":
		parts = append(parts, "sign_in", r.Outcome, r.Account, r.SignIn, r.IP)
	case "account_change":
		by := ""
		if r.Actor != "" {
			by = "by " + r.Actor
		}
		parts = append(parts, "account_change", r.Action, r.Outcome, r.Account, by, r.IP, render.Clip(r.Description, 200))
	case "cloud_change":
		by, action := "", r.Action
		if r.Actor != "" {
			by = "by " + r.Actor
		}
		if action == "other" { // The call says it better.
			action = ""
		}
		failure, _ := r.Error.(string)
		parts = append(parts, "cloud_change", action, r.Outcome, failure, r.CloudService, r.Event, r.Region,
			r.Resource, r.Account, by, r.IP, render.Clip(r.Description, 200))
	case "firewall_event":
		parts = append(parts, "firewall_event", r.Action, r.Method, render.Clip(r.Host+r.Path, 200),
			render.Clip(r.Rule, 200), r.Firewall, r.Country, r.IP)
	default:
		parts = append(parts, r.Level, render.Clip(r.Message, 200), r.RequestID)
	}
	nonEmpty := parts[:0]
	for _, s := range parts {
		if s != "" {
			nonEmpty = append(nonEmpty, s)
		}
	}
	return render.Safe(strings.Join(nonEmpty, " "))
}

func num(v any) string {
	switch n := v.(type) {
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case string:
		return n
	}
	return ""
}
