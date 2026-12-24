package hkr

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
	"github.com/chrom-ar/chroma-cli/internal/hkr/target"
	"github.com/chrom-ar/chroma-cli/internal/render"
	"github.com/spf13/cobra"
)

func newFindingsCmd(a *app) *cobra.Command {
	return group("findings", "What HKr found, its evidence and fixes",
		"  chroma hkr findings list --severity high\n"+
			"  chroma hkr findings show Fx7Kq2XpAb2m --markdown > finding.md\n"+
			"  chroma hkr findings fix Fx7Kq2XpAb2m --wait",
		newFindingsListCmd(a), newFindingsShowCmd(a), newFindingsEvidenceCmd(a),
		newFindingsFixCmd(a), newFindingsFixesCmd(a),
		newFindingsMarkFixedCmd(a), newFindingsCloseCmd(a), newFindingsAcceptCmd(a),
		newFindingChangeCmd(a, "reopen", "Undo a close (accepted, false positive, retired) or a fix on evidence: open it again", ""))
}

// severities, least severe first.
var severities = []string{"informational", "low", "medium", "high", "critical"}

// severityQuery reads --severity: one level is a minimum (high: high and
// critical), a comma-separated list is exactly those.
func severityQuery(v string) (string, error) {
	if v == "" {
		return "", nil
	}
	levels := strings.Split(v, ",")
	for i, l := range levels {
		levels[i] = strings.ToLower(strings.TrimSpace(l))
		if !slices.Contains(severities, levels[i]) {
			return "", usageError{fmt.Errorf("unknown severity %q: use critical, high, medium, low or informational", l)}
		}
	}
	if len(levels) == 1 {
		return strings.Join(severities[slices.Index(severities, levels[0]):], ","), nil
	}
	return strings.Join(levels, ","), nil
}

func oneOf(flag, v string, allowed ...string) error {
	if v == "" || slices.Contains(allowed, v) {
		return nil
	}
	last := len(allowed) - 1
	return usageError{fmt.Errorf("unknown %s %q: use %s or %s", flag, v, strings.Join(allowed[:last], ", "), allowed[last])}
}

func newFindingsListCmd(a *app) *cobra.Command {
	var (
		l listFlags
		f findingsFilter
	)
	c := &cobra.Command{
		Use:   "list",
		Short: "Findings across your domains, most severe first",
		Long: "Findings across your domains, most severe first. --state open (the\n" +
			"default) is suspected, confirmed, not fixed and partially fixed; fixed\n" +
			"includes confirmed findings a later scan refuted; ruled-out is leads a\n" +
			"scan refuted before they were confirmed; closed is accepted,\n" +
			"false-positive, retired and ruled-out together. --severity high means\n" +
			"high and critical; a list (high,low) means exactly those.\n" +
			"--closed-since lists what was fixed or closed on or after a UTC day,\n" +
			"in every state unless --state narrows it. --fixed-basis lists fixed\n" +
			"findings by how they were fixed.",
		Example: "  chroma hkr findings list\n" +
			"  chroma hkr findings list --severity high --confirmed --json\n" +
			"  chroma hkr findings list --state accepted --domain Dm2Kq2XpAb2m\n" +
			"  chroma hkr findings list --closed-since 30d\n" +
			"  chroma hkr findings list --fixed-basis evidence",
		Args: noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			q, empty, err := f.query(a.env.Now())
			if err != nil {
				return err
			}
			cl, org, err := a.inOrg(cmd.Context())
			if err != nil {
				return err
			}
			return printList(cmd.Context(), a, cl, &l, api.OrgPath(org)+"/findings", q, findingsTable, empty)
		},
	}
	fl := c.Flags()
	fl.StringVar(&f.state, "state", "", "open (default), fixed, accepted, false-positive, retired, ruled-out, closed or all")
	fl.StringVar(&f.severity, "severity", "", "a minimum (high), or a list (high,low)")
	fl.StringVar(&f.domain, "domain", "", "only this domain (its id)")
	fl.StringVar(&f.class, "class", "", "only this class: idor, sqli, xss-stored, …")
	fl.StringVar(&f.source, "source", "", "scan or review")
	fl.BoolVar(&f.confirmed, "confirmed", false, "only proven findings, not suspected ones")
	fl.StringVar(&f.closedSince, "closed-since", "", "fixed or closed on or after this UTC day: 2026-12-01, or days ago (30d)")
	fl.StringVar(&f.fixedBasis, "fixed-basis", "", "fixed by: scan, evidence, hkr-fix, suggestion or not-reproduced")
	l.add(c)
	return c
}

// findingsFilter is what findings list narrows by, as its flags spell it.
type findingsFilter struct {
	state, severity, domain, class, source, closedSince, fixedBasis string
	confirmed                                                       bool
}

// query is HKr's query for f, and what to say when nothing matches.
func (f findingsFilter) query(now time.Time) (api.Query, string, error) {
	state := f.state
	if err := oneOf("--state", state, "open", "fixed", "accepted", "false-positive", "retired", "ruled-out", "closed", "all"); err != nil {
		return nil, "", err
	}
	if err := oneOf("--source", f.source, "scan", "review"); err != nil {
		return nil, "", err
	}
	if err := oneOf("--fixed-basis", f.fixedBasis, "scan", "evidence", "hkr-fix", "suggestion", "not-reproduced"); err != nil {
		return nil, "", err
	}
	sev, err := severityQuery(f.severity)
	if err != nil {
		return nil, "", err
	}
	if f.fixedBasis != "" {
		switch state {
		case "":
			state = "fixed"
		case "fixed", "all":
		default:
			return nil, "", usageError{errors.New("only fixed findings have a --fixed-basis: use --state fixed or all")}
		}
	}
	since := ""
	if f.closedSince != "" {
		if since, err = closedSince(f.closedSince, now); err != nil {
			return nil, "", err
		}
		if state, err = closedSinceState(state); err != nil {
			return nil, "", err
		}
	}
	confirmed := ""
	if f.confirmed {
		confirmed = "1"
	}
	q := api.Query{
		"state": strings.ReplaceAll(state, "-", "_"), "severity": sev, "domain": f.domain, "class": f.class,
		"source": f.source, "confirmed": confirmed, "closed_since": since,
		"fixed_basis": strings.ReplaceAll(f.fixedBasis, "-", "_"),
	}
	if state == "open" {
		delete(q, "state") // The default; leaving it out keeps the request what HKr expects.
	}
	return q, findingsEmpty(state, since, f.fixedBasis), nil
}

func findingsEmpty(state, since, basis string) string {
	switch {
	case basis != "" && since != "":
		return "Nothing fixed with --fixed-basis " + basis + " since " + since + "."
	case basis != "":
		return "No findings fixed with --fixed-basis " + basis + "."
	case since != "":
		return "Nothing fixed or closed since " + since + "."
	}
	switch state {
	case "fixed", "accepted", "retired", "closed":
		return "No " + state + " findings."
	case "false-positive":
		return "No findings closed as false positives."
	case "ruled-out":
		return "No findings ruled out."
	case "all":
		return "No findings."
	}
	return "No open findings."
}

// closedSince reads --closed-since: a day (2026-12-01), or that many days
// before today (7d). HKr counts in UTC days, so today is UTC's.
func closedSince(v string, now time.Time) (string, error) {
	bad := usageError{fmt.Errorf("--closed-since must be a date (2026-12-01) or days ago (7d), not %q", v)}
	if days, ok := strings.CutSuffix(v, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil || n < 0 || n > 36500 || days != strconv.Itoa(n) {
			return "", bad
		}
		return now.UTC().AddDate(0, 0, -n).Format(time.DateOnly), nil
	}
	if _, err := time.Parse(time.DateOnly, v); err != nil {
		return "", bad
	}
	return v, nil
}

// closedSinceState is the state --closed-since lists: every one unless
// --state says otherwise. Open findings never match it.
func closedSinceState(state string) (string, error) {
	switch state {
	case "":
		return "all", nil
	case "open":
		return "", usageError{errors.New("open findings never match --closed-since: use --state fixed, closed or all")}
	}
	return state, nil
}

func findingsTable(fs []api.Finding) string {
	rows := make([][]string, 0, len(fs))
	for _, f := range fs {
		status := f.Status
		if f.Fixed != nil && f.Fixed.Basis == "evidence" {
			status = "fixed, unverified"
		}
		rows = append(rows, []string{f.ID, f.Severity, status, evidenceState(f.VerificationState),
			render.Safe(f.Domain.RootDomain), render.Safe(render.Clip(f.Title, 80))})
	}
	return render.Table([]string{"ID", "SEVERITY", "STATUS", "EVIDENCE", "DOMAIN", "TITLE"}, rows)
}

// finding is a signed-in client, the organization, and the finding id
// that ref (an id or a web URL) names.
func (a *app) finding(cmd *cobra.Command, ref string) (*api.Client, string, string, error) {
	cl, err := a.client(cmd.Context())
	if err != nil {
		return nil, "", "", err
	}
	id, err := target.ParseFinding(ref, cl.Origin())
	if err != nil {
		return nil, "", "", err
	}
	org, err := a.resolver(cl).Org(cmd.Context())
	if err != nil {
		return nil, "", "", err
	}
	a.org = org
	return cl, org, id, nil
}

func newFindingsShowCmd(a *app) *cobra.Command {
	var markdown bool
	c := &cobra.Command{
		Use:   "show <id|url>",
		Short: "One finding in full: reproduction, impact, remediation",
		Long: "One finding in full. --markdown prints HKr's own Markdown for it, the\n" +
			"same as the web app's finding.md, written to hand to an AI.",
		Example: "  chroma hkr findings show Fx7Kq2XpAb2m\n" +
			"  chroma hkr findings show https://app.hkr.chrom.ar/findings/Fx7Kq2XpAb2m\n" +
			"  chroma hkr findings show Fx7Kq2XpAb2m --markdown > finding.md",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, org, id, err := a.finding(cmd, args[0])
			if err != nil {
				return err
			}
			if markdown {
				md, err := cl.Markdown(cmd.Context(), api.FindingPath(org, id), nil)
				if err != nil {
					return err
				}
				fmt.Fprintln(a.env.Stdout, strings.TrimRight(render.SafeText(md), "\n"))
				return nil
			}
			f, raw, err := cl.Finding(cmd.Context(), org, id)
			if err != nil {
				return err
			}
			if a.rt.Flags.JSON {
				return a.printJSON(raw)
			}
			a.out("%s", a.findingText(f))
			return nil
		},
	}
	c.Flags().BoolVar(&markdown, "markdown", false, "HKr's Markdown for the finding, for an AI")
	return c
}

func (a *app) findingText(f *api.Finding) string {
	var b strings.Builder
	line := func(label, value string) {
		if value != "" {
			fmt.Fprintf(&b, "%-10s%s\n", label, render.Safe(value))
		}
	}
	fmt.Fprintf(&b, "%s  %s\n", render.Safe(f.Ref), render.Safe(f.Title))
	sev := f.Severity
	switch {
	case f.CVSSScore != nil && f.CVSSVector != "":
		sev += fmt.Sprintf(" (CVSS %.1f, %s)", *f.CVSSScore, f.CVSSVector)
	case f.CVSSScore != nil:
		sev += fmt.Sprintf(" (CVSS %.1f)", *f.CVSSScore)
	}
	line("Severity", sev)
	status := f.Status
	switch {
	case f.Closed != nil:
		status = strings.ReplaceAll(f.Closed.Kind, "_", " ") + ": " + f.Closed.Reason
		if f.Closed.By != nil {
			status += " (" + f.Closed.By.FullName() + ")"
		}
	case f.Accepted != nil:
		status += ": " + f.Accepted.Reason
		if f.Accepted.By != nil {
			status += " (" + f.Accepted.By.FullName() + ")"
		}
	}
	if f.Fixed != nil {
		status = fixedText(f.Fixed)
	}
	line("Status", status)
	if f.Fixed != nil {
		label := "Links"
		for _, link := range f.Fixed.Links {
			fmt.Fprintf(&b, "%-10s%s\n", label, render.Safe(link))
			label = ""
		}
	}
	line("Evidence", a.evidenceText(f))
	line("Proof", proofText(f))
	line("Class", f.Class)
	line("Domain", fmt.Sprintf("%s (%s)", f.Domain.Name, f.Domain.RootDomain))
	line("Target", f.Target)
	line("Found", render.Time(f.FirstSeenAt, a.env.Location, "2 Jan 2006 15:04"))
	line("URL", f.URL)
	if r := f.AbuRequest; r != nil {
		line("Abu", r.Status+": "+r.URL)
	}
	if s := f.SuggestedFixed; s != nil {
		fmt.Fprintf(&b, "\nHKr thinks this is fixed: %s\n", render.Safe(s.Reason))
		if s.URL != "" {
			fmt.Fprintf(&b, "  %s\n", render.Safe(s.URL))
		}
		fmt.Fprintf(&b, "  Confirm with: chroma hkr findings mark-fixed %s\n", f.ID)
	}
	if len(f.EvidenceQuotes) > 0 {
		b.WriteString("\nEVIDENCE QUOTES\n")
		for _, q := range f.EvidenceQuotes {
			fmt.Fprintf(&b, "> %s\n", render.Safe(q))
		}
	}
	for _, s := range []struct{ title, text string }{
		{"AFFECTED", f.Affected},
		{"SUMMARY", f.Summary},
		{"SEVERITY JUSTIFICATION", f.SeverityJustification},
		{"REPRODUCTION", f.Reproduction},
		{"IMPACT", f.Impact},
		{"REMEDIATION", f.Remediation},
	} {
		if strings.TrimSpace(s.text) != "" {
			fmt.Fprintf(&b, "\n%s\n%s\n", s.title, strings.TrimRight(render.SafeText(s.text), "\n"))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// fixedText says how a finding came to be fixed: "fixed on evidence, not
// verified by a scan yet (Ada Lovelace): Commit 4fa1cd9…".
func fixedText(f *api.Fixed) string {
	by := ""
	if f.By != nil && f.By.FullName() != "" {
		by = " (" + f.By.FullName() + ")"
	}
	switch f.Basis {
	case "suggestion":
		return "fixed: HKr's suggestion, confirmed" + by
	case "hkr_fix":
		return "fixed by HKr's fix"
	case "evidence":
		return "fixed on evidence, not verified by a scan yet" + by + ": " + deref(f.Evidence)
	case "scan":
		s := "fixed on evidence" + by + ", verified by a later scan"
		if f.VerifiedByScan != nil {
			s = fmt.Sprintf("fixed on evidence%s, verified by scan %d", by, *f.VerifiedByScan)
		}
		if v := deref(f.Verification); v != "" {
			s += ": " + v
		}
		return s
	}
	return "fixed"
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func newFindingsMarkFixedCmd(a *app) *cobra.Command {
	var (
		evidence string
		links    []string
	)
	c := &cobra.Command{
		Use:   "mark-fixed <id|url> [--evidence <how> [--link <url>]...]",
		Short: "Mark it fixed: confirm HKr's suggestion, or on your evidence",
		Long: "Without --evidence, confirm HKr's suggestion that a change fixed it.\n\n" +
			"With --evidence, mark an open finding fixed on your word, for what a scan\n" +
			"can't observe (a flaw behind a sign-in, a limit that answers the same\n" +
			"either way). Say how it was fixed, and --link the commit or pull\n" +
			"request. It shows as not verified until a later scan retests it;\n" +
			"chroma hkr findings reopen undoes it.",
		Example: "  chroma hkr findings mark-fixed Fx7Kq2XpAb2m\n" +
			"  chroma hkr findings mark-fixed Fx7Kq2XpAb2m --evidence 'Orders now check their owner' --link https://github.com/acme/web/commit/4fa1cd9",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			onEvidence := cmd.Flags().Changed("evidence")
			switch {
			case onEvidence && strings.TrimSpace(evidence) == "":
				return usageError{errors.New("mark-fixed needs --evidence to say how it was fixed")}
			case !onEvidence && len(links) > 0:
				return usageError{errors.New("--link goes with --evidence: say how it was fixed")}
			}
			cl, org, id, err := a.finding(cmd, args[0])
			if err != nil {
				return err
			}
			var body any
			done := "is marked fixed"
			if onEvidence {
				b := map[string]any{"evidence": evidence}
				if len(links) > 0 {
					b["links"] = links
				}
				body = b
				done = "is marked fixed on your evidence; a later scan retests it when it can"
			}
			f, raw, err := cl.ChangeFinding(cmd.Context(), org, id, "mark-fixed", body)
			if err != nil {
				return err
			}
			return a.changed(f, raw, done)
		},
	}
	c.Flags().StringVar(&evidence, "evidence", "", "how it was fixed, for what a scan can't observe")
	c.Flags().StringArrayVar(&links, "link", nil, "a commit, pull request or page that shows it (repeatable; with --evidence)")
	return c
}

// newFindingChangeCmd is a change that takes nothing but the finding:
// reopen.
func newFindingChangeCmd(a *app, action, short, done string) *cobra.Command {
	return &cobra.Command{
		Use:     action + " <id|url>",
		Short:   short,
		Example: "  chroma hkr findings " + action + " Fx7Kq2XpAb2m",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cl, org, id, err := a.finding(cmd, args[0])
			if err != nil {
				return err
			}
			f, raw, err := cl.ChangeFinding(cmd.Context(), org, id, action, nil)
			if err != nil {
				return err
			}
			return a.changed(f, raw, done)
		},
	}
}

// changed reports a finding after a change: "F-01 is accepted.", or, with
// no words, its status ("open again (confirmed)").
func (a *app) changed(f *api.Finding, raw []byte, done string) error {
	if a.rt.Flags.JSON {
		return a.printJSON(raw)
	}
	if done == "" {
		done = "is open again (" + f.Status + ")"
	}
	a.out("%s %s.", render.Safe(cmpOr(f.Ref, f.ID)), done)
	return nil
}

// closeAs is what --as takes, HKr's kind for it, and how chroma says it's done.
var closeAs = map[string]struct{ kind, done string }{
	"false-positive": {"false_positive", "is closed as a false positive"},
	"retired":        {"retired", "is retired"},
	"accepted":       {"accepted", "is accepted"},
}

func newFindingsCloseCmd(a *app) *cobra.Command {
	var as, reason string
	c := &cobra.Command{
		Use:   "close <id|url> --as false-positive|retired|accepted --reason <why>",
		Short: "Close it: a false positive, retired, or its risk accepted",
		Long: "Close an open finding, saying why: false-positive (it was never real),\n" +
			"retired (what it was about is gone) or accepted (the organization lives\n" +
			"with the risk). It stops counting as open; the reason is kept with it,\n" +
			"and chroma hkr findings reopen undoes it. A scan that finds a retired\n" +
			"finding again reopens it.",
		Example: "  chroma hkr findings close Fx7Kq2XpAb2m --as false-positive --reason 'The page escapes it'\n" +
			"  chroma hkr findings close Fx7Kq2XpAb2m --as retired --reason 'The repository was deleted'",
		Args: argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if as == "" {
				return usageError{errors.New("close needs --as: false-positive, retired or accepted")}
			}
			to, ok := closeAs[as]
			if !ok {
				return usageError{fmt.Errorf("unknown --as %q: use false-positive, retired or accepted", as)}
			}
			if strings.TrimSpace(reason) == "" {
				return usageError{errors.New("close needs --reason: why it's closed")}
			}
			cl, org, id, err := a.finding(cmd, args[0])
			if err != nil {
				return err
			}
			f, raw, err := cl.ChangeFinding(cmd.Context(), org, id, "close", map[string]string{"kind": to.kind, "reason": reason})
			if err != nil {
				return err
			}
			return a.changed(f, raw, to.done)
		},
	}
	c.Flags().StringVar(&as, "as", "", "false-positive, retired or accepted (required)")
	c.Flags().StringVar(&reason, "reason", "", "why it's closed (required)")
	return c
}

func newFindingsAcceptCmd(a *app) *cobra.Command {
	var reason string
	c := &cobra.Command{
		Use:   "accept <id|url> --reason <why>",
		Short: "Accept the risk: the organization lives with it",
		Long: "Accept a finding's risk, saying why: it stops counting as open. The\n" +
			"reason is kept with it, and chroma hkr findings reopen undoes it.",
		Example: "  chroma hkr findings accept Fx7Kq2XpAb2m --reason 'Only reachable from the office VPN'",
		Args:    argsBetween(1, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(reason) == "" {
				return usageError{errors.New("accept needs --reason: why the organization lives with this risk")}
			}
			cl, org, id, err := a.finding(cmd, args[0])
			if err != nil {
				return err
			}
			f, raw, err := cl.ChangeFinding(cmd.Context(), org, id, "accept", map[string]string{"reason": reason})
			if err != nil {
				return err
			}
			return a.changed(f, raw, "is accepted")
		},
	}
	c.Flags().StringVar(&reason, "reason", "", "why the organization lives with this risk (required)")
	return c
}

// evidenceState is HKr's check of a finding's evidence, in a word or two:
// "—" for a finding never confirmed, an unknown state as is.
func evidenceState(state string) string {
	switch state {
	case "":
		return "—"
	case "unverified":
		return "not verified"
	case "not_assessed":
		return "not assessed"
	case "blocked":
		return "unreachable"
	}
	return render.Safe(state)
}

// evidenceText is the check, why it came out so, and when it ran.
func (a *app) evidenceText(f *api.Finding) string {
	switch f.VerificationState {
	case "":
		return ""
	case "pending":
		return "check pending"
	}
	text := evidenceState(f.VerificationState)
	if f.VerificationReason != "" {
		text += ": " + evidenceReason(f.VerificationReason)
	}
	if f.VerificationCheckedAt != "" {
		text += " (checked " + render.Time(f.VerificationCheckedAt, a.env.Location, "2 Jan 2006 15:04") + ")"
	}
	return text
}

// evidenceReason is why the check came out as it did; an unknown reason
// as is.
func evidenceReason(reason string) string {
	switch reason {
	case "quotes_found":
		return "every quote turned up in the saved evidence"
	case "quote_missing":
		return "a quote isn't in the saved evidence"
	case "no_quotes":
		return "the agent gave no quotes to look for"
	case "proof_too_weak":
		return "the proof claimed falls short of data, credentials or code execution"
	case "no_evidence":
		return "no evidence was saved"
	case "binary_evidence":
		return "part of the evidence isn't text"
	case "unreadable_evidence":
		return "part of the evidence couldn't be decoded"
	case "beyond_read_cap":
		return "the evidence is longer than HKr reads"
	case "storage_unreachable":
		return "HKr couldn't reach the saved evidence"
	case "predates_check":
		return "confirmed before HKr checked evidence"
	}
	return render.Safe(reason)
}

// proofText is the agent's proof: its level and how it says it ran it.
func proofText(f *api.Finding) string {
	var parts []string
	if f.PoE != nil {
		parts = append(parts, fmt.Sprintf("level %d of 4", *f.PoE))
	}
	switch f.ProofBasis {
	case "":
	case "executed_live":
		parts = append(parts, "run live against the target")
	case "executed_lab":
		parts = append(parts, "run in a lab copy")
	case "static_unexecuted":
		parts = append(parts, "read from the code, not run")
	default:
		parts = append(parts, render.Safe(f.ProofBasis))
	}
	return strings.Join(parts, ", ")
}
