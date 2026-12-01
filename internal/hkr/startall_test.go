package hkr

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

func TestStartAllPlanText(t *testing.T) {
	r := api.StartAll{
		WouldStart: []api.WouldStart{
			{DomainID: "DomShop7Kq2X", Domain: "Shop", MaxSpendUSD: "40.00"},
			{DomainID: "DomBlog7Kq2X", Domain: "Blog"},
		},
		Skipped:     []api.Skipped{{DomainID: "DomDocs7Kq2X", Domain: "Docs", Code: "not_verified", Message: "Verify it.\x1b[2J"}},
		MaxSpendUSD: "140.00", BalanceUSD: "120.00",
	}
	got := startAllPlanText(r)
	for _, want := range []string{
		"Would start 2 scans, at most $140.00 (balance $120.00):",
		"  Shop  up to $40.00",
		"  Blog  until the balance runs out",
		"Skipped:",
		"  Docs  Verify it.",
		"(not_verified)",
		"Your balance doesn't reach that: one started later may be skipped as insufficient_balance",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("plan lacks %q:\n%s", want, got)
		}
	}
	if strings.ContainsAny(got, "\x1b") {
		t.Errorf("control characters in %q", got)
	}
}

func TestStartAllPlanTextWithinBalance(t *testing.T) {
	got := startAllPlanText(api.StartAll{
		WouldStart:  []api.WouldStart{{Domain: "Shop", MaxSpendUSD: "300.00"}},
		MaxSpendUSD: "300.00", BalanceUSD: "5000.00",
	})
	if !strings.HasPrefix(got, "Would start 1 scan, at most $300.00 (balance $5000.00):") {
		t.Errorf("plan = %q", got)
	}
	if strings.Contains(got, "Skipped") || strings.Contains(got, "doesn't reach") {
		t.Errorf("plan = %q", got)
	}
}

func TestStartAllPlanTextNothing(t *testing.T) {
	got := startAllPlanText(api.StartAll{
		Skipped:    []api.Skipped{{Domain: "Shop", Code: "run_already_active", Message: "Busy."}},
		BalanceUSD: "5000.00",
	})
	if !strings.HasPrefix(got, "Nothing would start.") {
		t.Errorf("plan = %q", got)
	}
}

// Without --yes, a terminal sees the dry run, is asked, and only then do
// the scans start.
func TestStartAllAsksFirst(t *testing.T) {
	for _, tt := range []struct {
		answer  string
		started bool
	}{{"y\n", true}, {"n\n", false}} {
		var calls []string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls = append(calls, r.Method+" "+r.URL.RequestURI())
			w.Header().Set("Content-Type", "application/json")
			if r.URL.Query().Get("dry_run") == "true" {
				_, _ = w.Write([]byte(`{"would_start":[{"domain_id":"DomShop7Kq2X","domain":"Shop","max_spend_usd":"40.00"}],"skipped":[],"max_spend_usd":"40.00","balance_usd":"120.00"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"started":[{"id":"RunScn7Kq2Xp","number":3,"status":"pending","domain_id":"DomShop7Kq2X","domain":"Shop"}],"skipped":[]}`))
		}))
		var stdout, stderr strings.Builder
		env := map[string]string{"HKR_URL": srv.URL, "HKR_TOKEN": "hkrp_test", "HKR_ORG": "acme"}
		code := Run(t.Context(), []string{"scans", "start", "--all"}, Env{
			Stdout: &stdout, Stderr: &stderr, ConfigDir: t.TempDir(),
			Stdin: strings.NewReader(tt.answer), StdinIsTerminal: true,
			Getenv: func(k string) string { return env[k] },
		})
		srv.Close()
		if !strings.Contains(stderr.String(), "Would start 1 scan, at most $40.00 (balance $120.00):") ||
			!strings.Contains(stderr.String(), "Start it? [y/N]") {
			t.Errorf("%q: stderr = %q", tt.answer, stderr.String())
		}
		started := len(calls) == 2 && calls[1] == "POST /api/v1/orgs/acme/scans"
		if started != tt.started || (code == 0) != tt.started {
			t.Errorf("%q: code %d, calls %v", tt.answer, code, calls)
		}
		if tt.started && !strings.Contains(stdout.String(), "Started scan 3 of Shop (pending).") {
			t.Errorf("stdout = %q", stdout.String())
		}
	}
}

// A domain skipped for lack of credit says where to add it.
func TestSkippedTextAddCredit(t *testing.T) {
	got := skippedText(api.Skipped{Code: "insufficient_balance", Message: "Not enough credit.", URL: "https://auth.example/o/acme/billing?app=hkr"})
	if want := "Not enough credit. (insufficient_balance; add credit: https://auth.example/o/acme/billing?app=hkr)"; got != want {
		t.Errorf("skippedText = %q, want %q", got, want)
	}
}
