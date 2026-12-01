package hkr

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/chrom-ar/chroma-cli/internal/exit"
	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/render"
)

// startAll is scans start --all: a scan on every domain that can start
// one. Without --yes it shows the dry run and asks. It exits 1 when
// nothing started, or with --dry-run, when nothing would.
func (a *app) startAll(ctx context.Context, body map[string]any, dryRun bool) error {
	if !dryRun && !a.flags.yes && !a.env.StdinIsTerminal {
		return usageError{errors.New("scans cost credit: pass --yes to start them without a terminal (--dry-run says what they would cost)")}
	}
	cl, org, err := a.inOrg(ctx)
	if err != nil {
		return err
	}
	if dryRun || !a.flags.yes {
		plan, raw, err := cl.StartAllScans(ctx, org, body, true)
		if err != nil {
			return err
		}
		if dryRun {
			if a.rt.Flags.JSON {
				if err := a.printJSON(raw); err != nil {
					return err
				}
			} else {
				a.out("%s", startAllPlanText(*plan))
			}
			if len(plan.WouldStart) == 0 {
				return nothingStarted(a, "no scan would start")
			}
			return nil
		}
		fmt.Fprintln(a.env.Stderr, startAllPlanText(*plan))
		if len(plan.WouldStart) == 0 {
			return nothingStarted(a, "no scan would start")
		}
		question := "Start it?"
		if n := len(plan.WouldStart); n > 1 {
			question = fmt.Sprintf("Start these %d scans?", n)
		}
		if err := a.confirm(question, "scans cost credit: pass --yes"); err != nil {
			return err
		}
	}
	r, raw, err := cl.StartAllScans(ctx, org, body, false)
	if err != nil {
		return err
	}
	if a.rt.Flags.JSON {
		if err := a.printJSON(raw); err != nil {
			return err
		}
	} else {
		for _, s := range r.Started {
			a.out("Started scan %d of %s (%s).", s.Number, render.Safe(s.Domain), s.Status)
		}
		for _, s := range r.Skipped {
			a.out("Skipped %s: %s", render.Safe(s.Domain), skippedText(s))
		}
		if len(r.Started) > 0 {
			s, which := r.Started[0], "it"
			if len(r.Started) > 1 {
				which = "one"
			}
			a.progress("Watch %s: chroma hkr scans follow %s %d", which, render.Safe(s.DomainID), s.Number)
		}
	}
	if len(r.Started) == 0 {
		return nothingStarted(a, "no scan started")
	}
	return nil
}

// nothingStarted exits 1: under --json the answer already printed says
// why, so nothing more is said.
func nothingStarted(a *app, msg string) error {
	if a.rt.Flags.JSON {
		return exit.Silent(ExitError)
	}
	return errors.New(msg)
}

// skippedText is why HKr left a domain out: its message, then its code,
// and where to act when HKr says.
func skippedText(s api.Skipped) string {
	why := render.Safe(s.Code)
	if s.URL != "" && s.Code == "insufficient_balance" {
		why += "; add credit: " + render.Safe(s.URL)
	}
	return render.Safe(s.Message) + " (" + why + ")"
}

// startAllPlanText is the dry run: what would start, each scan's cap, the
// most it could spend against the balance, and what's skipped.
func startAllPlanText(p api.StartAll) string {
	var b strings.Builder
	if n := len(p.WouldStart); n == 0 {
		b.WriteString("Nothing would start.\n")
	} else {
		most := ""
		if p.MaxSpendUSD != "" {
			most = ", at most $" + render.Safe(p.MaxSpendUSD)
		}
		fmt.Fprintf(&b, "Would start %d scan%s%s (balance $%s):\n", n, plural(n), most, render.Safe(p.BalanceUSD))
		rows := make([][]string, 0, n)
		for _, w := range p.WouldStart {
			limit := "until the balance runs out"
			if w.MaxSpendUSD != "" {
				limit = "up to $" + render.Safe(w.MaxSpendUSD)
			}
			rows = append(rows, []string{render.Safe(w.Domain), limit})
		}
		b.WriteString(indentedRows(rows))
	}
	if len(p.Skipped) > 0 {
		b.WriteString("Skipped:\n")
		rows := make([][]string, 0, len(p.Skipped))
		for _, s := range p.Skipped {
			rows = append(rows, []string{render.Safe(s.Domain), skippedText(s)})
		}
		b.WriteString(indentedRows(rows))
	}
	if exceeds(p.MaxSpendUSD, p.BalanceUSD) || (len(p.WouldStart) > 1 && hasUncapped(p.WouldStart)) {
		b.WriteString("Your balance doesn't reach that: one started later may be skipped as insufficient_balance\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

// indentedRows lines up two columns, two spaces in.
func indentedRows(rows [][]string) string {
	width := 0
	for _, r := range rows {
		width = max(width, len([]rune(r[0])))
	}
	var b strings.Builder
	for _, r := range rows {
		fmt.Fprintf(&b, "  %-*s  %s\n", width, r[0], r[1])
	}
	return b.String()
}

// exceeds reports whether the amount spend is more than balance; either
// unreadable counts as not.
func exceeds(spend, balance string) bool {
	s, err1 := strconv.ParseFloat(spend, 64)
	bal, err2 := strconv.ParseFloat(balance, 64)
	return err1 == nil && err2 == nil && s > bal
}

// hasUncapped reports whether a scan would run until the balance runs
// out, which leaves nothing for the ones after it.
func hasUncapped(ws []api.WouldStart) bool {
	for _, w := range ws {
		if w.MaxSpendUSD == "" {
			return true
		}
	}
	return false
}
