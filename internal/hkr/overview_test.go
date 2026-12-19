package hkr

import (
	"fmt"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

func fullOverview() *api.Overview {
	shop := api.DomainRef{ID: "DomShop7Kq2X", RootDomain: "shop.example.com"}
	return &api.Overview{
		Period: 30, Since: "2026-11-19T00:00:00Z", HasDomains: true,
		ConfirmedOpen: 11, SeriousOpen: 5, SeriousOpenAtStart: 6,
		LongestOpen: &api.LongestOpen{ID: "FndHigh7Kq2X", Title: "Orders of other customers readable by id", Days: 40, Domain: shop},
		Risk: []api.DomainRisk{
			{Domain: shop, Counts: api.SeverityCounts{Critical: 1, High: 2, Medium: 2, Low: 1}, Total: 6},
			{Domain: api.DomainRef{ID: "DomBlog8Mn3Y", RootDomain: "blog.example.com"}, Counts: api.SeverityCounts{Low: 2, Informational: 1}, Total: 3},
		},
		RiskDomains: 4,
		Closed: api.OverviewClosed{
			Fixed:    api.FixedCounts{Scan: 3, Evidence: 1, HKrFix: 1, NotReproduced: 1},
			Accepted: 1, FalsePositive: 1,
		},
		MedianFixSeconds: ptr(int64(3369600)),
		Scans:            api.ScanCounts{Total: 3, Failed: 1},
		SpendUSD:         ptr("42.60"),
	}
}

// Each number comes with the command that lists what it counts.
func TestOverviewText(t *testing.T) {
	got := overviewText(fullOverview())
	// The widest value, the longest open finding's, sets the column.
	row := func(label, value, cmd string) string { return fmt.Sprintf("%-14s  %-68s  %s", label, value, cmd) }
	for _, want := range []string{
		"Last 30 days, since 2026-11-19 (UTC):",
		row("Confirmed open", "11", "chroma hkr findings list --confirmed"),
		row("Serious open", "5, from 6 at the start", "chroma hkr findings list --severity high"),
		row("Longest open", "40 days: Orders of other customers readable by id (shop.example.com)", "chroma hkr findings show FndHigh7Kq2X"),
		row("Closed", "8", "chroma hkr findings list --closed-since 2026-11-19"),
		"                fixed 6: 3 by scan, 1 on evidence, 1 by HKr's fix, 1 not reproduced",
		"                1 accepted, 1 false positive",
		"Median fix      39 days from confirmation",
		"Scans           3 started, 1 failed",
		"Spend           $42.60",
		"Most at risk, 2 of the 4 domains with open findings:",
		"ID            DOMAIN            CRITICAL  HIGH  MEDIUM  LOW  INFO  TOTAL",
		"DomShop7Kq2X  shop.example.com  1         2     2       1    0     6",
		"DomBlog8Mn3Y  blog.example.com  0         0     0       2    1     3",
		"A domain's findings: chroma hkr findings list --domain <id>",
	} {
		if !strings.Contains(got, want+"\n") && !strings.HasSuffix(got, want) {
			t.Errorf("overview lacks %q:\n%s", want, got)
		}
	}
}

// A token that can't read billing gets no spend_usd at all; a quiet
// period says so instead of listing zeros.
func TestOverviewTextQuiet(t *testing.T) {
	got := overviewText(&api.Overview{Period: 7, Since: "2026-12-12T00:00:00Z", HasDomains: true})
	for _, want := range []string{
		"Serious open    0, from 0 at the start  chroma hkr findings list --severity high",
		"Longest open    none critical or high",
		"Closed          0                       chroma hkr findings list --closed-since 2026-12-12",
		"Median fix      fewer than 3 fixed",
		"Scans           0 started, 0 failed",
		"No open findings.",
	} {
		if !strings.Contains(got, want+"\n") && !strings.HasSuffix(got, want) {
			t.Errorf("overview lacks %q:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"Spend", "fixed 0", "accepted", "chroma hkr findings show", "Most at risk"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("overview has %q:\n%s", unwanted, got)
		}
	}
}

// Without domains every number is zero: the next step is setup.
func TestOverviewTextNoDomains(t *testing.T) {
	got := overviewText(&api.Overview{Period: 30, Since: "2026-11-19T00:00:00Z"})
	if got != "No domains yet: chroma hkr status shows the next step." {
		t.Errorf("overview = %q", got)
	}
}

func TestFixDuration(t *testing.T) {
	for _, tt := range []struct {
		secs int64
		want string
	}{
		{30, "1 minute"}, {150, "2 minutes"}, {3600, "1 hour"}, {3 * 3600, "3 hours"},
		{86400, "1 day"}, {3369600, "39 days"}, {3369600 + 7000, "39 days"},
	} {
		if got := fixDuration(tt.secs); got != tt.want {
			t.Errorf("fixDuration(%d) = %q, want %q", tt.secs, got, tt.want)
		}
	}
}

// --period takes HKr's 7, 30 or 90, also as days (30d) like --closed-since.
func TestPeriod(t *testing.T) {
	for in, want := range map[string]string{"7": "7", "30": "30", "90": "90", "7d": "7", "90d": "90"} {
		if got, err := period(in); err != nil || got != want {
			t.Errorf("period(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"14", "1w", "30 d", "d", "07", "-7", ""} {
		if _, err := period(in); err == nil {
			t.Errorf("period(%q) was taken", in)
		}
	}
}
