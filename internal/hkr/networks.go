package hkr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newNetworksCmd(a *app) *cobra.Command {
	return group("networks", "Internal networks HKr tests from inside, through a connector",
		"  chroma hkr networks create HQ --root-domain corp.internal --exclude 10.0.5.0/24",
		newNetworksCreateCmd(a), newNetworksExclusionsCmd(a))
}

func newNetworksCreateCmd(a *app) *cobra.Command {
	var (
		root    string
		exclude []string
	)
	c := &cobra.Command{
		Use:   "create <name>",
		Short: "Add an internal network for HKr to test from inside",
		Long: "Add an internal network. HKr tests it from inside, through a connector\n" +
			"you run on a machine there (chroma hkr connector enroll), instead of\n" +
			"proving and attesting it. --root-domain is its internal DNS suffix;\n" +
			"--exclude is an address or network the connector must leave out.\n" +
			"It's listed with the domains, and they take it wherever they take one.",
		Example: "  chroma hkr networks create HQ --root-domain corp.internal --exclude 10.0.5.0/24 --exclude 10.0.9.7",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(root) == "" {
				return usageError{errors.New("--root-domain is needed: the network's internal DNS suffix, like corp.internal")}
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			exclusions := make([]string, 0, len(exclude))
			for _, e := range exclude {
				if e = strings.TrimSpace(e); e != "" {
					exclusions = append(exclusions, e)
				}
			}
			body := map[string]any{"name": strings.TrimSpace(args[0]), "root_domain": strings.TrimSpace(root), "lan_exclusions": exclusions}
			d, raw, err := cl.SendDomain(cmd.Context(), http.MethodPost, api.NetworksPath(org), body)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Created network %s (%s): %s", render.Safe(d.Name), render.Safe(d.RootDomain), d.ID)
			a.progress("Next: chroma hkr connector enroll %s", d.ID)
			return nil
		},
	}
	c.Flags().StringVar(&root, "root-domain", "", "its internal DNS suffix, like corp.internal (required)")
	c.Flags().StringArrayVar(&exclude, "exclude", nil, "an address or network the connector leaves out, like 10.0.5.0/24 (repeat for more)")
	return c
}

func newConnectorCmd(a *app) *cobra.Command {
	return group("connector", "A network's connector: enrolling it, its status, revoking it",
		"  chroma hkr connector enroll corp.internal\n  chroma hkr connector status corp.internal",
		newConnectorEnrollCmd(a), newConnectorStatusCmd(a), newConnectorHostsCmd(a), newConnectorReleaseCmd(a),
		newConnectorFramesCmd(a), newConnectorRequestsCmd(a), newConnectorCleanupCmd(a), newConnectorRevokeCmd(a))
}

func newConnectorEnrollCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "enroll <network>",
		Short: "The command and token that enroll a connector, on a machine inside the network",
		Long: "Print the command that enrolls a network's connector, and the token it\n" +
			"asks for. Run it on a machine inside the network within the hour; the\n" +
			"token works on one machine, and HKr shows it only now. Enrolling again\n" +
			"replaces the connector.",
		Example: "  chroma hkr connector enroll corp.internal",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			var e api.Enrollment
			raw, err := cl.Send(ctx, http.MethodPost, api.ConnectorPath(org, id)+"/enrollments", nil, nil, &e)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			// The token is printed on purpose, for the person to paste on the
			// network's machine, and apart from the command: in a command
			// line, other processes there could read it.
			command := render.Safe(e.Command.Reveal())
			a.out("1. Run this on a machine inside the network:\n   %s", command)
			a.out("2. Paste this token when it asks:\n   %s", render.Safe(e.Token.Reveal()))
			a.progress("Before %s, on one machine; HKr shows it only now.",
				render.Time(e.ExpiresAt, a.env.Location, "2 Jan 2006 15:04"))
			a.progress("Scripted: pipe it in, e.g. %s < token-file", command)
			a.progress("Then: chroma hkr connector status %s", render.Safe(args[0]))
			return nil
		},
	}
}

func newConnectorStatusCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "status <network>",
		Short:   "A network's connector: online or not, and what it reported it can reach",
		Example: "  chroma hkr connector status corp.internal",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			var c api.Connector
			raw, err := cl.Get(ctx, api.ConnectorPath(org, id), nil, &c)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s", connectorText(c, a))
			return nil
		},
	}
}

func newConnectorRequestsCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "requests <network>",
		Short: "What HKr asked a network's connector to do, newest first",
		Long: "Every call HKr made to a network's connector, newest first, kept 90\n" +
			"days: the record of what it was asked to do in the network.",
		Example: "  chroma hkr connector requests corp.internal",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.ConnectorPath(org, id)+"/requests", nil, func(rs []api.ConnectorRequest) string {
				rows := make([][]string, 0, len(rs))
				for _, r := range rs {
					rows = append(rows, []string{render.Time(r.StartedAt, a.env.Location, "2 Jan 2006 15:04"),
						render.Safe(r.Op), render.Safe(r.Outcome), requestDuration(r.DurationMS), cmpOr(render.Safe(r.Error), "—")})
				}
				return render.Table([]string{"WHEN", "OP", "OUTCOME", "DURATION", "ERROR"}, rows)
			}, "HKr hasn't asked the connector anything yet.")
		},
	}
	l.add(c)
	return c
}

// requestDuration is 12ms, 1.5s or 1m2s.
func requestDuration(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	switch {
	case d < time.Second:
		return d.String()
	case d < time.Minute:
		return d.Round(100 * time.Millisecond).String()
	}
	return d.Round(time.Second).String()
}

func newConnectorRevokeCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:     "revoke <network>",
		Short:   "End a network's connector for good, and a scan it runs",
		Example: "  chroma hkr connector revoke corp.internal --yes",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := a.confirm(fmt.Sprintf("Revoke the connector of %s? It disconnects at once, and a scan it runs ends.", render.Safe(args[0])), "pass --yes to revoke it"); err != nil {
				return err
			}
			ctx := cmd.Context()
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			var c api.Connector
			raw, err := cl.Send(ctx, http.MethodPost, api.ConnectorPath(org, id)+"/revoke", nil, nil, &c)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Revoked the connector on %s.", render.Safe(c.Hostname))
			return nil
		},
	}
}

// connectorText is a connector, as status prints it.
func connectorText(c api.Connector, a *app) string {
	var b strings.Builder
	state := "offline"
	switch {
	case c.RevokedAt != "":
		state = "revoked " + render.Time(c.RevokedAt, a.env.Location, "2 Jan 2006 15:04")
	case c.Online:
		state = "online"
	}
	fmt.Fprintf(&b, "%s (%s), %s\n", render.Safe(c.Hostname), render.Safe(c.Version), state)
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%-10s%s\n", label, value)
		}
	}
	if h := c.Host; h != nil {
		line("Host", render.Safe(h.Arch+" · "+h.Runtime+" · kernel "+h.Kernel))
	}
	if r := c.ReportedBoundary; r != nil {
		reaches := render.Safe(strings.Join(r.Segments, ", "))
		if len(r.Interfaces) > 0 {
			reaches += " on " + render.Safe(strings.Join(r.Interfaces, ", "))
		}
		line("Reaches", reaches)
		label := "Excluded"
		for _, e := range r.Excluded {
			for _, l := range exclusionLines(e) {
				line(label, l)
				label = ""
			}
		}
		if c.BoundaryMismatch {
			line("Boundary", "differs from the network's exclusions (it was given "+render.Safe(strings.Join(r.Requested, ", "))+
				"): scans are refused until it reconnects and reports again")
		}
	} else {
		line("Reaches", "not reported yet: it reports when it first connects")
	}
	if len(c.Leftovers) > 0 {
		width := 0
		for _, l := range c.Leftovers {
			width = max(width, utf8.RuneCountInString(render.Safe(l.ContainerID)))
		}
		label := "Leftovers"
		for _, l := range c.Leftovers {
			line(label, fmt.Sprintf("%-*s  %s (%s)", width, render.Safe(l.ContainerID), render.Safe(l.Error),
				render.Time(l.FailedAt, a.env.Location, "2 Jan 2006 15:04")))
			label = ""
		}
		line("", "HKr retries them; now: chroma hkr connector cleanup "+render.Safe(a.domainArg)+" <id>")
	}
	seen := "never"
	if c.LastSeenAt != "" {
		seen = render.Time(c.LastSeenAt, a.env.Location, "2 Jan 2006 15:04")
	}
	line("Last seen", seen)
	line("Enrolled", render.Time(c.EnrolledAt, a.env.Location, "2 Jan 2006 15:04"))
	line("ID", render.Safe(c.ID))
	return strings.TrimRight(b.String(), "\n")
}

// rootDomainCell is a domain's root domain in the domains list, a network
// marked as one.
func rootDomainCell(d api.Domain) string {
	if d.Deployment == "on_prem" {
		return render.Safe(d.RootDomain) + " (network)"
	}
	return render.Safe(d.RootDomain)
}

// setupText is what a domain's setup lacks. A network's setup is its
// connector, which only chroma hkr connector status knows.
func setupText(d api.Domain) []string {
	if d.Deployment == "on_prem" {
		return nil
	}
	var setup []string
	if !d.Verified {
		setup = append(setup, "not verified")
	}
	if !d.Attested {
		setup = append(setup, "not attested")
	}
	return setup
}

// exclusionLines is a range the connector leaves out, then each host it
// found there, its hardware addresses aligned under one another.
func exclusionLines(e api.Exclusion) []string {
	lines := []string{render.Safe(e.Prefix)}
	ips := make([]string, len(e.Hosts))
	width := 0
	for i, h := range e.Hosts {
		ips[i] = render.Safe(h.IP)
		if len(h.MACs) > 0 {
			width = max(width, utf8.RuneCountInString(ips[i]))
		}
	}
	for i, h := range e.Hosts {
		if len(h.MACs) == 0 {
			lines = append(lines, "  "+ips[i])
			continue
		}
		line := fmt.Sprintf("  %-*s  %s", width, ips[i], render.Safe(strings.Join(h.MACs, ", ")))
		if h.Gateway {
			line += " (the gateway's, so blocked by address only)"
		}
		lines = append(lines, line)
	}
	return lines
}

func newConnectorHostsCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "hosts <network>",
		Short: "Hosts the connector slowed or stopped during scans",
		Long: "The hosts the connector protected during the network's scans: paced\n" +
			"(rate-limited until it recovers by itself) or halted (left alone for the\n" +
			"rest of that scan, unless released), and ok after either. Stopped ones\n" +
			"first, then slowed ones, then the rest.",
		Example: "  chroma hkr connector hosts corp.internal",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			var halted string
			err = printList(cmd.Context(), a, cl, &l, api.ConnectorPath(org, id)+"/targets", nil, func(ts []api.ConnectorTarget) string {
				rows := make([][]string, 0, len(ts))
				for _, t := range ts {
					limit := "—"
					if t.LimitPPS > 0 {
						limit = fmt.Sprintf("%d pps", t.LimitPPS)
					}
					rows = append(rows, []string{render.Safe(t.Address), render.Safe(t.State), render.Safe(t.Reason),
						fmt.Sprintf("%dms → %dms", t.BaselineMS, t.CurrentMS), fmt.Sprintf("%.0f%%", t.ErrorRate*100), limit,
						render.Time(t.ChangedAt, a.env.Location, "2 Jan 2006 15:04")})
					if t.State == "halted" && halted == "" {
						halted = t.Address
					}
				}
				return render.Table([]string{"ADDRESS", "STATE", "REASON", "LATENCY", "ERRORS", "LIMIT", "CHANGED"}, rows)
			}, "The connector hasn't had to slow or stop any host.")
			if err == nil && halted != "" {
				a.progress("Let a scan reach a halted host again (admins): chroma hkr connector release %s %s", render.Safe(args[0]), render.Safe(halted))
			}
			return err
		},
	}
	l.add(c)
	return c
}

func newConnectorReleaseCmd(a *app) *cobra.Command {
	var run string
	c := &cobra.Command{
		Use:   "release <network> <address>",
		Short: "Let a scan reach a host the connector halted (organization admins)",
		Long: "Let a scan reach a host the connector halted again. It finds the scan\n" +
			"that halted it (chroma hkr connector hosts); when several did, pass --run.\n" +
			"Organization admins only.",
		Example: "  chroma hkr connector release corp.internal 10.0.0.51",
		Args:    argsBetween(2, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.domainArg = args[0]
			ctx := cmd.Context()
			if err := a.confirm(fmt.Sprintf("Release %s? The scan that halted it can reach it again.", render.Safe(args[1])), "pass --yes to release it"); err != nil {
				return err
			}
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			if run == "" {
				page, err := api.List[api.ConnectorTarget](ctx, cl, api.ConnectorPath(org, id)+"/targets", nil, true)
				if err != nil {
					return err
				}
				if run, err = haltedRun(page.Items, args[0], args[1]); err != nil {
					return err
				}
			}
			raw, err := cl.Send(ctx, http.MethodPost, api.ConnectorPath(org, id)+"/release", nil,
				map[string]string{"run_id": run, "address": args[1]}, nil)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("Released %s: the scan can reach it again.", render.Safe(args[1]))
			return nil
		},
	}
	c.Flags().StringVar(&run, "run", "", "the scan's run id, when several halted it (chroma hkr connector hosts --json)")
	return c
}

// haltedRun is the run of the one scan that halted address.
func haltedRun(ts []api.ConnectorTarget, network, address string) (string, error) {
	var runs []string
	for _, t := range ts {
		if t.Address == address && t.State == "halted" {
			runs = append(runs, t.RunID)
		}
	}
	switch len(runs) {
	case 0:
		return "", fmt.Errorf("no scan of %s has halted %s", render.Safe(network), render.Safe(address))
	case 1:
		return runs[0], nil
	}
	return "", usageError{fmt.Errorf("several scans halted %s (%s): pass --run with one", render.Safe(address), render.Safe(strings.Join(runs, ", ")))}
}

func newConnectorFramesCmd(a *app) *cobra.Command {
	var l listFlags
	c := &cobra.Command{
		Use:   "frames <network>",
		Short: "Link-layer frames the scans sent, or the connector kept off the network",
		Long: "The link-layer frames the network's scans sent (ARP, LLDP, CDP, STP and\n" +
			"the rest), counted by the connector, latest first. BLOCKED ones never left\n" +
			"the connector; only ARP and LLDP ever leave. OUTSIDE marks a frame about\n" +
			"something outside what was authorized: these aren't fenced, so a scan\n" +
			"still sees its whole segment passively.",
		Example: "  chroma hkr connector frames corp.internal",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.ConnectorPath(org, id)+"/l2_activity", nil, func(fs []api.Frame) string {
				rows := make([][]string, 0, len(fs))
				for _, f := range fs {
					sent, outside := "sent", "no"
					if f.Refused {
						sent = "blocked"
					}
					if f.OutsideBoundary {
						outside = "yes"
					}
					rows = append(rows, []string{render.Safe(f.Kind), render.Safe(f.Target), sent, outside, fmt.Sprint(f.Count),
						render.Time(f.LastSeenAt, a.env.Location, "2 Jan 2006 15:04")})
				}
				return render.Table([]string{"KIND", "TARGET", "SENT/BLOCKED", "OUTSIDE", "COUNT", "LAST"}, rows)
			}, "No link-layer frames yet.")
		},
	}
	l.add(c)
	return c
}

func newNetworksExclusionsCmd(a *app) *cobra.Command {
	var (
		add, remove []string
		clear       bool
	)
	c := &cobra.Command{
		Use:   "exclusions <network>",
		Short: "What the connector leaves out of a network: show or change it",
		Long: "Show a network's exclusions, or change them: --add and --remove an\n" +
			"address or network, --clear leaves nothing out (then --add starts the\n" +
			"list afresh). An online connector takes the change at once; until it\n" +
			"reports back, usually a few seconds, a scan is refused.",
		Example: "  chroma hkr networks exclusions corp.internal\n" +
			"  chroma hkr networks exclusions corp.internal --add 10.0.9.7 --remove 10.0.5.0/24",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a.domainArg = args[0]
			change := clear || len(add) > 0 || len(remove) > 0
			if clear && len(remove) > 0 {
				return usageError{errors.New("--clear already removes every exclusion: pass --clear or --remove")}
			}
			if clear {
				if err := a.confirm(fmt.Sprintf("Leave nothing of %s out of its scans?", render.Safe(args[0])), "pass --yes to clear them"); err != nil {
					return err
				}
			}
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			d, raw, err := cl.Domain(ctx, org, id)
			if err != nil {
				return err
			}
			if change {
				list, err := exclusionsAfter(d.LANExclusions, add, remove, clear)
				if err != nil {
					return err
				}
				if d, raw, err = cl.SendDomain(ctx, http.MethodPatch, api.DomainPath(org, id)+"/exclusions",
					map[string]any{"lan_exclusions": list}); err != nil {
					return err
				}
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			if len(d.LANExclusions) == 0 {
				a.out("Nothing excluded.")
			} else {
				a.out("Excluded: %s", render.Safe(strings.Join(d.LANExclusions, ", ")))
			}
			if change {
				a.progress("An online connector takes it at once; until it reports back, usually a few seconds, a scan is refused.")
			}
			return nil
		},
	}
	c.Flags().StringArrayVar(&add, "add", nil, "an address or network to leave out, like 10.0.9.7 or 10.0.5.0/24 (repeat for more)")
	c.Flags().StringArrayVar(&remove, "remove", nil, "an exclusion to drop (repeat for more)")
	c.Flags().BoolVar(&clear, "clear", false, "leave nothing out")
	return c
}

// exclusionsAfter is the list to send: current, without remove (or
// emptied by clear), then add as typed, since HKr normalises and checks
// it. Never nil: HKr reads null as no change, [] as nothing left out.
func exclusionsAfter(current, add, remove []string, clear bool) ([]string, error) {
	list := []string{}
	if !clear {
		list = append(list, current...)
	}
	for _, r := range remove {
		i := slices.IndexFunc(list, func(e string) bool { return sameRange(e, r) })
		if i < 0 {
			return nil, fmt.Errorf("%s isn't excluded", render.Safe(r))
		}
		list = slices.Delete(list, i, i+1)
	}
	for _, e := range add {
		e = strings.TrimSpace(e)
		if e != "" && !slices.ContainsFunc(list, func(x string) bool { return sameRange(x, e) }) {
			list = append(list, e)
		}
	}
	return list, nil
}

// sameRange compares two exclusions as HKr stores them: 10.0.9.7 is
// 10.0.9.7/32. What doesn't parse is compared as typed.
func sameRange(a, b string) bool {
	return rangeKey(a) == rangeKey(b)
}

func rangeKey(s string) string {
	s = strings.TrimSpace(s)
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Masked().String()
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return netip.PrefixFrom(addr, addr.BitLen()).String()
	}
	return s
}

func newConnectorCleanupCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "cleanup <network> [<id>]",
		Short: "Retry removing scan toolboxes the connector left on its machine",
		Long: "Ask the connector to remove now a scan toolbox it couldn't before, or,\n" +
			"without an id, every one (chroma hkr connector status lists them). HKr\n" +
			"retries them by itself too; this doesn't wait for the connector's answer.",
		Example: "  chroma hkr connector cleanup corp.internal 3f9a1c2b7d4e\n  chroma hkr connector cleanup corp.internal",
		Args:    argsBetween(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			a.domainArg = args[0]
			cl, org, id, err := a.inDomain(ctx, args[0])
			if err != nil {
				return err
			}
			path := api.ConnectorPath(org, id) + "/cleanup"
			if len(args) == 2 {
				raw, err := cl.Send(ctx, http.MethodPost, path, nil, map[string]string{"container_id": args[1]}, nil)
				if err != nil {
					return err
				}
				if a.rt.Flags.JSON {
					return a.printJSON(raw)
				}
				a.out("Retrying the removal of %s.", render.Safe(args[1]))
				a.progress("see it: chroma hkr connector status %s", render.Safe(args[0]))
				return nil
			}
			var c struct {
				Leftovers []api.Leftover `json:"leftovers"`
			}
			raw, err := cl.Get(ctx, api.ConnectorPath(org, id), nil, &c)
			if err != nil {
				return err
			}
			// --json prints the leftovers retried as HKr listed them.
			var listed struct {
				Leftovers []json.RawMessage `json:"leftovers"`
			}
			if err := json.Unmarshal(raw, &listed); err != nil {
				return fmt.Errorf("reading the connector: %w", err)
			}
			ids := make([]string, len(c.Leftovers))
			for i, l := range c.Leftovers {
				ids[i] = l.ContainerID
			}
			retried, err := retryLeftovers(ctx, cl, path, ids)
			switch {
			case a.rt.Flags.JSON:
				done := make([]json.RawMessage, 0, len(retried))
				for _, i := range retried {
					done = append(done, listed.Leftovers[i])
				}
				out, jsonErr := json.Marshal(done)
				if jsonErr != nil {
					return jsonErr
				}
				if printErr := a.printJSON(out); printErr != nil {
					return printErr
				}
			case len(ids) == 0:
				a.out("Nothing to clean up: the connector removed every toolbox.")
			default:
				for _, i := range retried {
					a.out("Retrying the removal of %s.", render.Safe(ids[i]))
				}
				if len(retried) > 0 {
					a.progress("see it: chroma hkr connector status %s", render.Safe(args[0]))
				}
			}
			return err
		},
	}
}

// retryLeftovers asks the connector to remove each toolbox in ids, and
// returns the indexes of those it was asked about. One removed since
// the leftovers were read is unknown by then: skipped, as it's done.
func retryLeftovers(ctx context.Context, cl *api.Client, path string, ids []string) ([]int, error) {
	var retried []int
	for i, id := range ids {
		_, err := cl.Send(ctx, http.MethodPost, path, nil, map[string]string{"container_id": id}, nil)
		var apiErr *api.Error
		switch {
		case errors.As(err, &apiErr) && apiErr.Code == "unknown_leftover":
			continue
		case err != nil:
			return retried, err
		}
		retried = append(retried, i)
	}
	return retried, nil
}
