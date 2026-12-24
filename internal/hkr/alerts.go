package hkr

import (
	"bufio"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

func newAlertsCmd(a *app) *cobra.Command {
	return group("alerts", "Where HKr sends alerts when a scan confirms a finding (admins)",
		"  chroma hkr alerts list\n"+
			"  chroma hkr alerts create --kind slack --name Security --url https://hooks.slack.com/services/… --min-severity critical",
		newAlertsListCmd(a), newAlertsShowCmd(a), newAlertsCreateCmd(a), newAlertsUpdateCmd(a),
		newAlertsDeleteCmd(a), newAlertsDeliveriesCmd(a))
}

func newAlertsListCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "list",
		Short:   "The organization's alerts",
		Example: "  chroma hkr alerts list",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.AlertsPath(org), nil, func(as []api.Alert) string {
				rows := make([][]string, 0, len(as))
				for _, al := range as {
					rows = append(rows, []string{al.ID, render.Safe(al.Name), al.Kind, destinationText(al),
						cmpOr(al.MinSeverity, "every"), domainsText(al.DomainIDs), alertStatus(al)})
				}
				return render.Table([]string{"ID", "NAME", "KIND", "DESTINATION", "MIN SEVERITY", "DOMAINS", "STATUS"}, rows)
			}, "No alerts. Add one: chroma hkr alerts create --kind email --name Admins --min-severity critical")
		},
	}
	l.add(c)
	return c
}

func newAlertsShowCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "show <alert>",
		Short:   "One alert",
		Example: "  chroma hkr alerts show AwhSoc7Kq2Xp",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			var al api.Alert
			raw, err := cl.Get(cmd.Context(), api.AlertsPath(org)+"/"+api.Seg(args[0]), nil, &al)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s", alertText(al))
			return nil
		},
	}
}

// alertFlags are what create and update take.
type alertFlags struct {
	kind, name, url, minSeverity string
	domains                      []string

	// For abu.
	channel       string
	liveScans     bool
	newCredential bool
	credential    secret.Token
}

// readCredential is HKr's credential for Abu, piped in or pasted at a
// prompt that doesn't echo it, never a flag: shell history and other
// processes would see it. It's read once, also when a renewed token runs
// the command again.
func (f *alertFlags) readCredential(a *app, verb string) error {
	if f.credential != "" {
		return nil
	}
	var line string
	if a.env.StdinIsTerminal && a.env.ReadHidden != nil {
		fmt.Fprint(a.env.Stderr, "The credential from Abu's Agents page (it won't show as you paste it): ")
		var err error
		line, err = a.env.ReadHidden()
		fmt.Fprintln(a.env.Stderr)
		if err != nil {
			return fmt.Errorf("reading the credential: %w", err)
		}
	} else {
		line, _ = bufio.NewReader(a.env.Stdin).ReadString('\n')
	}
	f.credential = secret.Token(strings.TrimSpace(line))
	if f.credential == "" {
		return usageError{fmt.Errorf("%s needs the credential: pipe it in, or run it in a terminal to paste it", verb)}
	}
	return nil
}

func (f *alertFlags) add(c *cobra.Command, create bool) {
	if create {
		c.Flags().StringVar(&f.kind, "kind", "", "email (to every admin), webhook, slack or abu (required)")
	} else {
		c.Flags().BoolVar(&f.newCredential, "new-credential", false, "for abu: a new credential, piped in or pasted at a prompt")
	}
	c.Flags().StringVar(&f.channel, "channel", "", "for abu: the channel HKr posts in")
	c.Flags().BoolVar(&f.liveScans, "live-scans", false, "for abu: a thread for each scan")
	c.Flags().StringVar(&f.name, "name", "", "what to call it")
	c.Flags().StringVar(&f.url, "url", "", "where to send it: an https:// webhook, or a Slack incoming webhook")
	c.Flags().StringVar(&f.minSeverity, "min-severity", "", "the least severe finding it alerts on: informational, low, medium, high or critical (default: every one)")
	c.Flags().StringArrayVar(&f.domains, "domain", nil, "only findings on this domain (repeat for more; default: every domain)")
}

// body is the flags as HKr takes them, the domains resolved to their ids.
func (f *alertFlags) body(cmd *cobra.Command, a *app, cl *api.Client, org string) (map[string]any, error) {
	body := map[string]any{}
	if f.minSeverity != "" {
		if !slices.Contains(severities, f.minSeverity) {
			return nil, usageError{fmt.Errorf("invalid --min-severity %q: informational, low, medium, high or critical", f.minSeverity)}
		}
		body["min_severity"] = f.minSeverity
	}
	for _, flag := range []struct{ name, key, v string }{{"name", "name", f.name}, {"url", "url", f.url}, {"channel", "channel", f.channel}} {
		if cmd.Flags().Changed(flag.name) {
			body[flag.key] = flag.v
		}
	}
	if cmd.Flags().Changed("live-scans") {
		body["live_scans"] = f.liveScans
	}
	if len(f.domains) > 0 {
		ids := make([]string, 0, len(f.domains))
		for _, d := range f.domains {
			id, err := a.domainID(cmd.Context(), cl, org, d)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
		body["domain_ids"] = ids
	}
	return body, nil
}

func newAlertsCreateCmd(a *app) *cobra.Command {
	var f alertFlags
	c := &cobra.Command{
		Use:   "create",
		Short: "Add an alert: email to the admins, a signed webhook, Slack, or Abu",
		Long: "Add where HKr sends an alert when a scan confirms a finding. email goes\n" +
			"to every admin with an address; webhook and slack need --url, https://\n" +
			"on the public internet. A webhook's signing secret is shown once, here.\n" +
			"An organization has at most 20. Needs a token with setup changes.\n\n" +
			"abu opens a request in --channel for each finding HKr can't fix itself,\n" +
			"the ones already confirmed included, and everyone in the organization's\n" +
			"Abu sees them: it asks first, and needs --yes without a terminal. Its\n" +
			"credential, which an admin creates for HKr on Abu's Agents page, is\n" +
			"piped in, or pasted at a prompt that doesn't show it. An organization\n" +
			"has at most one.\n\n" +
			"--live-scans adds a thread for each scan, except of networks behind a\n" +
			"connector. A reply there that starts with @HKr directs the scan, from\n" +
			"someone who may change scans in HKr.",
		Example: "  chroma hkr alerts create --kind email --name Admins --min-severity critical\n" +
			"  chroma hkr alerts create --kind webhook --name 'SOC intake' --url https://hooks.example.com/hkr --domain shop.example.com\n" +
			"  chroma hkr alerts create --kind abu --name Abu --channel infra --min-severity high",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			switch f.kind {
			case "email", "webhook", "slack", "abu":
			case "":
				return usageError{errors.New("--kind is needed: email, webhook, slack or abu")}
			default:
				return usageError{fmt.Errorf("invalid --kind %q: email, webhook, slack or abu", f.kind)}
			}
			if (f.kind == "webhook" || f.kind == "slack") && f.url == "" {
				return usageError{fmt.Errorf("--url is needed for a %s", f.kind)}
			}
			switch {
			case f.kind == "abu" && f.url != "":
				return usageError{errors.New("--url isn't for abu: HKr knows where Abu is")}
			case f.kind == "abu" && f.channel == "":
				return usageError{errors.New("--channel is needed for abu: see chroma abu channels list")}
			case f.kind != "abu" && cmd.Flags().Changed("channel"):
				return usageError{errors.New("--channel is only for abu")}
			case f.kind != "abu" && cmd.Flags().Changed("live-scans"):
				return usageError{errors.New("--live-scans is only for abu")}
			}
			if f.name == "" {
				return usageError{errors.New("--name is needed")}
			}
			ctx := cmd.Context()
			cl, org, err := a.inOrg(ctx)
			if err != nil {
				return err
			}
			body, err := f.body(cmd, a, cl, org)
			if err != nil {
				return err
			}
			body["kind"] = f.kind
			if f.kind == "abu" {
				if f.credential == "" {
					threads := ""
					if f.liveScans {
						threads = ", and a thread for each scan"
					}
					if err := a.confirm(fmt.Sprintf("HKr will open a request in Abu's %s channel for each finding it can't fix itself, the ones already confirmed included%s. Everyone in %s's Abu will see them. Add the alert?", f.channel, threads, org),
						"HKr will open a request in Abu for each finding it can't fix itself, the ones already confirmed included: pass --yes to add the alert"); err != nil {
						return err
					}
				}
				if err := f.readCredential(a, "create"); err != nil {
					return err
				}
				body["credential"] = f.credential.Reveal()
			}
			var al api.Alert
			raw, err := cl.Send(ctx, http.MethodPost, api.AlertsPath(org), nil, body, &al)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Created alert %s: %s (%s).", al.ID, render.Safe(al.Name), al.Kind)
			if al.Kind == "webhook" && al.SigningSecret != "" {
				a.out("Signing secret: %s", render.Safe(al.SigningSecret))
				a.progress("HKr shows it only now: keep it where the webhook's receiver checks signatures.")
			}
			return nil
		},
	}
	f.add(c, true)
	return c
}

func newAlertsUpdateCmd(a *app) *cobra.Command {
	var (
		f               alertFlags
		enable, disable bool
	)
	c := &cobra.Command{
		Use:   "update <alert>",
		Short: "Change an alert: its name, URL, filters, or pause it",
		Long: "Change an alert. --disable pauses it (what it would have sent is\n" +
			"skipped), --enable turns it back on. Its kind can't change. Needs a token\n" +
			"with setup changes.\n\n" +
			"When Abu refuses an alert's credential, renew it there and give HKr the\n" +
			"new one with --new-credential, piped in or pasted at a prompt.",
		Example: "  chroma hkr alerts update AwhSoc7Kq2Xp --disable\n" +
			"  chroma hkr alerts update AwhSoc7Kq2Xp --min-severity critical --domain shop.example.com\n" +
			"  chroma hkr alerts update AbuTeam7Kq2X --new-credential",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if enable && disable {
				return usageError{errors.New("pass --enable or --disable, not both")}
			}
			ctx := cmd.Context()
			cl, org, err := a.inOrg(ctx)
			if err != nil {
				return err
			}
			body, err := f.body(cmd, a, cl, org)
			if err != nil {
				return err
			}
			if enable || disable {
				body["enabled"] = enable
			}
			if f.newCredential {
				if err := f.readCredential(a, "--new-credential"); err != nil {
					return err
				}
				body["credential"] = f.credential.Reveal()
			}
			if len(body) == 0 {
				return usageError{errors.New("nothing to change: pass --name, --url, --min-severity, --domain, --channel, --live-scans, --new-credential, --enable or --disable")}
			}
			var al api.Alert
			raw, err := cl.Send(ctx, http.MethodPatch, api.AlertsPath(org)+"/"+api.Seg(args[0]), nil, body, &al)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Updated alert %s: %s, %s.", al.ID, alertStatus(al), severityText(al.MinSeverity))
			return nil
		},
	}
	f.add(c, false)
	c.Flags().BoolVar(&enable, "enable", false, "turn it back on")
	c.Flags().BoolVar(&disable, "disable", false, "pause it")
	return c
}

func newAlertsDeleteCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "delete <alert>",
		Short:   "Remove an alert, and what it delivered",
		Long:    "Remove an alert, and what it delivered. The requests an abu one opened\nstay in Abu; revoke its credential there too.",
		Example: "  chroma hkr alerts delete AwhSoc7Kq2Xp --yes",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.confirm(fmt.Sprintf("Delete alert %s and its deliveries?", args[0]), "pass --yes to delete it"); err != nil {
				return err
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			if _, err := cl.Send(cmd.Context(), http.MethodDelete, api.AlertsPath(org)+"/"+api.Seg(args[0]), nil, nil, nil); err != nil {
				return err
			}
			if !a.rt.Flags.JSON {
				a.out("Deleted alert %s.", args[0])
			}
			return nil
		},
	}
}

func newAlertsDeliveriesCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:     "deliveries",
		Short:   "The alerts sent, or being sent, newest first",
		Example: "  chroma hkr alerts deliveries",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.AlertsPath(org)+"/deliveries", nil, func(ds []api.Delivery) string {
				rows := make([][]string, 0, len(ds))
				for _, d := range ds {
					rows = append(rows, []string{render.Time(d.CreatedAt, a.env.Location, "2 Jan 2006 15:04"),
						render.Safe(d.AlertName), render.Safe(render.Clip(d.Event.Finding.Title, 60)), d.Event.Finding.Severity,
						d.Status, fmt.Sprint(d.Attempts), cmpOr(render.Safe(d.LastError), "—")})
				}
				return render.Table([]string{"WHEN", "ALERT", "FINDING", "SEVERITY", "STATUS", "ATTEMPTS", "ERROR"}, rows)
			}, "Nothing sent yet.")
		},
	}
	l.add(c)
	return c
}

// alertText is one alert, as show prints it.
func alertText(al api.Alert) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (%s)\n", render.Safe(al.Name), al.Kind)
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%-10s%s\n", label, value)
		}
	}
	line("To", destinationText(al))
	line("Secret", render.Safe(cmpOr(al.SigningSecret, al.Credential)))
	sends := severityText(al.MinSeverity)
	if len(al.DomainIDs) > 0 {
		sends += ", from " + domainsText(al.DomainIDs)
	} else {
		sends += ", from every domain"
	}
	line("Sends", sends)
	if al.LiveScans {
		line("Scans", "a thread for each")
	}
	status := alertStatus(al)
	if fix := stateFix(al); fix != "" {
		status += ": " + fix
	}
	line("Status", status)
	line("ID", al.ID)
	return strings.TrimRight(b.String(), "\n")
}

// destinationText is where an alert goes: an email alert goes to every
// admin, so it has no address of its own.
func destinationText(al api.Alert) string {
	switch al.Kind {
	case "email":
		return "every admin"
	case "abu":
		return "Abu's " + render.Safe(al.Channel) + " channel"
	}
	return render.Safe(al.Destination)
}

func domainsText(ids []string) string {
	if len(ids) == 0 {
		return "every domain"
	}
	return render.Safe(strings.Join(ids, ", "))
}

// severityText is "high and worse", or every finding.
func severityText(min string) string {
	if min == "" {
		return "every confirmed finding"
	}
	return render.Safe(min) + " and worse"
}

// abuText is a request in Abu, its status and where it is, or "" for none.
func abuText(r *api.AbuRequest) string {
	if r == nil {
		return ""
	}
	return r.Status + ": " + r.URL
}

// alertStatus is on or off, and what keeps an abu alert from getting
// through.
func alertStatus(al api.Alert) string {
	s := enabledText(al.Enabled)
	switch al.State {
	case "", "ok":
		return s
	case "refused":
		return s + ", credential refused"
	}
	return s + ", " + render.Safe(strings.ReplaceAll(al.State, "_", " "))
}

// stateFix is what to do about an abu alert that isn't getting through.
func stateFix(al api.Alert) string {
	switch al.State {
	case "refused":
		return "renew it in Abu, then run chroma hkr alerts update " + al.ID + " --new-credential"
	case "terms_pending":
		return "it waits until an owner of the organization accepts Abu's terms"
	case "channel_gone":
		return "choose another with chroma hkr alerts update " + al.ID + " --channel <channel>"
	case "unreachable":
		return "HKr can't reach Abu, and keeps trying"
	}
	return ""
}

func enabledText(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
