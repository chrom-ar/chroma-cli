package hkr

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

func newNetworksCmd(a *app) *cobra.Command {
	return group("networks", "Internal networks HKr tests from inside, through a connector",
		"  chroma hkr networks create HQ --root-domain corp.internal --exclude 10.0.5.0/24",
		newNetworksCreateCmd(a))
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
		newConnectorEnrollCmd(a), newConnectorStatusCmd(a), newConnectorRequestsCmd(a), newConnectorRevokeCmd(a))
}

func newConnectorEnrollCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "enroll <network>",
		Short: "The command that enrolls a connector, on a machine inside the network",
		Long: "Print the command that enrolls a network's connector. Run it on a machine\n" +
			"inside the network within the hour; it works on one machine, and HKr\n" +
			"shows it only now. Enrolling again replaces the connector.",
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
			// Printed on purpose: it's what the person copies to the
			// network's machine.
			a.out("%s", render.Safe(e.Command.Reveal()))
			a.progress("Run it on a machine inside the network before %s. It works on one machine; HKr shows it only now.",
				render.Time(e.ExpiresAt, a.env.Location, "2 Jan 2006 15:04"))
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
	if r := c.ReportedBoundary; r != nil {
		reaches := render.Safe(strings.Join(r.Segments, ", "))
		if len(r.Interfaces) > 0 {
			reaches += " on " + render.Safe(strings.Join(r.Interfaces, ", "))
		}
		line("Reaches", reaches)
		line("Excluded", render.Safe(strings.Join(r.Excluded, ", ")))
	} else {
		line("Reaches", "not reported yet: it reports when it first connects")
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
