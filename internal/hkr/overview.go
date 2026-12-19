package hkr

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/spf13/cobra"
)

func newOverviewCmd(a *app) *cobra.Command {
	var days string
	c := &cobra.Command{
		Use:   "overview",
		Short: "How the security work is going: open, closed, time to fix",
		Long: "The numbers on the web app's Overview page for the last --period days\n" +
			"(7, 30 or 90; HKr's default is 30), each with the command that lists\n" +
			"what it counts. --json adds the daily series of open findings.",
		Example: "  chroma hkr overview\n  chroma hkr overview --period 7d\n  chroma hkr overview --period 90 --json",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			p := ""
			if cmd.Flags().Changed("period") {
				var err error
				if p, err = period(days); err != nil {
					return err
				}
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			o, raw, err := cl.Overview(cmd.Context(), org, p)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s", overviewText(o))
			return nil
		},
	}
	c.Flags().StringVar(&days, "period", "", "7, 30 or 90 days (30d works too); HKr's default is 30")
	return c
}

// period is HKr's period for --period: 7, 30 or 90, or those as days
// (30d) the way --closed-since counts them.
func period(v string) (string, error) {
	n := strings.TrimSuffix(v, "d")
	switch n {
	case "7", "30", "90":
		return n, nil
	}
	return "", usageError{fmt.Errorf("--period must be 7, 30 or 90 (days), not %q", v)}
}

func overviewText(o *api.Overview) string {
	if !o.HasDomains {
		return "No domains yet: chroma hkr status shows the next step."
	}
	since := o.Since
	if t, err := time.Parse(time.RFC3339, o.Since); err == nil {
		since = t.UTC().Format(time.DateOnly)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Last %d days, since %s (UTC):\n\n", o.Period, render.Safe(since))

	rows := [][]string{
		{"Confirmed open", strconv.Itoa(o.ConfirmedOpen), "chroma hkr findings list --confirmed"},
		{"Serious open", fmt.Sprintf("%d, from %d at the start", o.SeriousOpen, o.SeriousOpenAtStart), "chroma hkr findings list --severity high"},
	}
	if l := o.LongestOpen; l != nil {
		rows = append(rows, []string{"Longest open",
			fmt.Sprintf("%s: %s (%s)", nUnits(l.Days, "day"), render.Clip(l.Title, 60), l.Domain.RootDomain),
			"chroma hkr findings show " + l.ID})
	} else {
		rows = append(rows, []string{"Longest open", "none critical or high"})
	}
	c, f := o.Closed, o.Closed.Fixed
	fixed := f.Scan + f.Evidence + f.HKrFix + f.Suggestion + f.NotReproduced
	rows = append(rows, []string{"Closed", strconv.Itoa(fixed + c.Accepted + c.FalsePositive + c.Retired),
		"chroma hkr findings list --closed-since " + since})
	if fixed > 0 {
		rows = append(rows, []string{"", fmt.Sprintf("fixed %d: %s", fixed, counts(
			tally{f.Scan, "by scan"}, tally{f.Evidence, "on evidence"}, tally{f.HKrFix, "by HKr's fix"},
			tally{f.Suggestion, "HKr's suggestion"}, tally{f.NotReproduced, "not reproduced"}))})
	}
	if byPeople := counts(tally{c.Accepted, "accepted"}, tally{c.FalsePositive, "false positive"}, tally{c.Retired, "retired"}); byPeople != "" {
		rows = append(rows, []string{"", byPeople})
	}
	median := "fewer than 3 fixed"
	if o.MedianFixSeconds != nil {
		median = fixDuration(*o.MedianFixSeconds) + " from confirmation"
	}
	rows = append(rows,
		[]string{"Median fix", median},
		[]string{"Scans", fmt.Sprintf("%d started, %d failed", o.Scans.Total, o.Scans.Failed)})
	if o.SpendUSD != nil {
		rows = append(rows, []string{"Spend", "$" + *o.SpendUSD})
	}
	// The first row is a row like the others: this table has no header.
	b.WriteString(render.Table(rows[0], rows[1:]))
	b.WriteString("\n\n")

	if len(o.Risk) == 0 {
		b.WriteString("No open findings.")
		return b.String()
	}
	fmt.Fprintf(&b, "Most at risk, %d of the %d domains with open findings:\n", len(o.Risk), o.RiskDomains)
	risk := make([][]string, 0, len(o.Risk))
	for _, r := range o.Risk {
		n := r.Counts
		risk = append(risk, []string{r.Domain.ID, r.Domain.RootDomain, strconv.Itoa(n.Critical), strconv.Itoa(n.High),
			strconv.Itoa(n.Medium), strconv.Itoa(n.Low), strconv.Itoa(n.Informational), strconv.Itoa(r.Total)})
	}
	b.WriteString(render.Table([]string{"ID", "DOMAIN", "CRITICAL", "HIGH", "MEDIUM", "LOW", "INFO", "TOTAL"}, risk))
	b.WriteString("\nA domain's findings: chroma hkr findings list --domain <id>")
	return b.String()
}

type tally struct {
	n    int
	what string
}

// counts is "1 accepted, 1 false positive", leaving out zeros.
func counts(ts ...tally) string {
	var parts []string
	for _, t := range ts {
		if t.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", t.n, t.what))
		}
	}
	return strings.Join(parts, ", ")
}

func nUnits(n int, unit string) string { return fmt.Sprintf("%d %s%s", n, unit, plural(n)) }

// fixDuration is a median time to fix in its largest whole unit.
func fixDuration(secs int64) string {
	d := time.Duration(secs) * time.Second
	switch {
	case d >= 24*time.Hour:
		return nUnits(int(d/(24*time.Hour)), "day")
	case d >= time.Hour:
		return nUnits(int(d/time.Hour), "hour")
	}
	return nUnits(max(1, int(d/time.Minute)), "minute")
}
