package hkr

import (
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

func ptr[T any](v T) *T { return &v }

// The list says, per finding, how HKr's own reading of its evidence went;
// a finding never confirmed has none.
func TestFindingsTableEvidence(t *testing.T) {
	got := findingsTable([]api.Finding{
		{ID: "FndHigh7Kq2X", Severity: "high", Status: "confirmed", VerificationState: "verified", Title: "IDOR"},
		{ID: "FndLow8Mn3Yq", Severity: "low", Status: "suspected", Title: "XSS"},
		{ID: "FndMid9Pq4Zr", Severity: "medium", Status: "confirmed", VerificationState: "not_assessed", Title: "SQLi"},
	})
	for _, want := range []string{
		"ID            SEVERITY  STATUS     EVIDENCE      DOMAIN  TITLE",
		"FndHigh7Kq2X  high      confirmed  verified              IDOR",
		"FndLow8Mn3Yq  low       suspected  —                     XSS",
		"FndMid9Pq4Zr  medium    confirmed  not assessed          SQLi",
	} {
		if !strings.Contains(got, want+"\n") && !strings.HasSuffix(got, want) {
			t.Errorf("table lacks %q:\n%s", want, got)
		}
	}
}

// show says what the check found and why, how the agent ran its proof,
// and the quotes HKr looked for.
func TestFindingTextEvidence(t *testing.T) {
	a := newTestApp(Env{Location: time.UTC})
	got := a.findingText(&api.Finding{
		Ref: "F-12", Title: "IDOR", Severity: "high", Status: "confirmed",
		VerificationState: "verified", VerificationReason: "quotes_found", VerificationCheckedAt: "2026-11-18T12:00:00Z",
		PoE: ptr(3), ProofBasis: "executed_live", EvidenceQuotes: []string{`"user_id": 42`, "ada@example.com"},
	})
	for _, want := range []string{
		"\nEvidence  verified: every quote turned up in the saved evidence (checked 18 Nov 2026 12:00)\n",
		"\nProof     level 3 of 4, run live against the target\n",
		"\nEVIDENCE QUOTES\n> \"user_id\": 42\n> ada@example.com",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("show lacks %q:\n%s", want, got)
		}
	}

	pending := a.findingText(&api.Finding{Ref: "F-1", Title: "x", Status: "confirmed", VerificationState: "pending"})
	if !strings.Contains(pending, "\nEvidence  check pending\n") || strings.Contains(pending, "Proof") || strings.Contains(pending, "EVIDENCE QUOTES") {
		t.Errorf("pending:\n%s", pending)
	}
	if never := a.findingText(&api.Finding{Ref: "F-2", Title: "x", Status: "suspected"}); strings.Contains(never, "Evidence") {
		t.Errorf("never confirmed:\n%s", never)
	}
}

// A state or reason HKr adds later shows as its code, not as nothing.
func TestEvidenceTextUnknown(t *testing.T) {
	if got := evidenceState("disputed"); got != "disputed" {
		t.Errorf("state = %q", got)
	}
	if got := evidenceReason("new_reason"); got != "new_reason" {
		t.Errorf("reason = %q", got)
	}
}

// show says how a fixed finding came to be fixed, and that a fix on
// someone's evidence isn't verified until a scan retests it.
func TestFindingTextFixed(t *testing.T) {
	a := newTestApp(Env{Location: time.UTC})
	ada := &api.User{Name: "Ada", LastName: "Lovelace"}
	for _, tt := range []struct {
		name  string
		fixed *api.Fixed
		want  []string
	}{
		{"suggestion", &api.Fixed{Basis: "suggestion", By: ada},
			[]string{"\nStatus    fixed: HKr's suggestion, confirmed (Ada Lovelace)\n"}},
		{"hkr fix", &api.Fixed{Basis: "hkr_fix"},
			[]string{"\nStatus    fixed by HKr's fix\n"}},
		{"evidence", &api.Fixed{Basis: "evidence", Evidence: ptr("Commit 4fa1cd9 checks the owner."), By: ada,
			Links: []string{"https://example.com/c/1", "https://example.com/c/2"}},
			[]string{
				"\nStatus    fixed on evidence, not verified by a scan yet (Ada Lovelace): Commit 4fa1cd9 checks the owner.\n",
				"\nLinks     https://example.com/c/1\n          https://example.com/c/2\n",
			}},
		{"scan", &api.Fixed{Basis: "scan", Evidence: ptr("Commit 4fa1cd9."), By: ada, VerifiedByScan: ptr(12), Verification: ptr("Another customer's order now answers 404.")},
			[]string{"\nStatus    fixed on evidence (Ada Lovelace), verified by scan 12: Another customer's order now answers 404.\n"}},
		{"refuted", nil, []string{"\nStatus    fixed\n"}},
		{"later basis", &api.Fixed{Basis: "something_new"}, []string{"\nStatus    fixed\n"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := a.findingText(&api.Finding{Ref: "F-1", Title: "x", Status: "fixed", Fixed: tt.fixed}) + "\n"
			for _, want := range tt.want {
				if !strings.Contains(got, want) {
					t.Errorf("show lacks %q:\n%s", want, got)
				}
			}
			if tt.name != "evidence" && strings.Contains(got, "Links") {
				t.Errorf("Links with none:\n%s", got)
			}
		})
	}
}

// The list flags a fix no scan has verified.
func TestFindingsTableUnverifiedFix(t *testing.T) {
	got := findingsTable([]api.Finding{
		{ID: "FndHigh7Kq2X", Severity: "high", Status: "fixed", Fixed: &api.Fixed{Basis: "evidence"}, Title: "IDOR"},
		{ID: "FndMid9Pq4Zr", Severity: "medium", Status: "fixed", Fixed: &api.Fixed{Basis: "scan"}, Title: "SQLi"},
	})
	for _, want := range []string{"high      fixed, unverified", "medium    fixed  "} {
		if !strings.Contains(got, want) {
			t.Errorf("table lacks %q:\n%s", want, got)
		}
	}
}

// --closed-since takes a day, or days ago counted back from today in UTC.
func TestClosedSince(t *testing.T) {
	now := time.Date(2026, 12, 19, 1, 0, 0, 0, time.FixedZone("ART", -3*3600)) // Still the 18th in Buenos Aires.
	for _, tt := range []struct{ in, want string }{
		{"2026-12-01", "2026-12-01"},
		{"7d", "2026-12-12"},
		{"0d", "2026-12-19"},
	} {
		if got, err := closedSince(tt.in, now); err != nil || got != tt.want {
			t.Errorf("closedSince(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	for _, bad := range []string{"yesterday", "2026-13-40", "7", "-3d", "d", "2026-12-1"} {
		if _, err := closedSince(bad, now); err == nil {
			t.Errorf("closedSince(%q) took it", bad)
		}
	}
}

// Without --state, --closed-since asks for every state: open ones never match.
func TestClosedSinceState(t *testing.T) {
	for _, tt := range []struct{ in, want string }{{"", "all"}, {"fixed", "fixed"}, {"closed", "closed"}, {"all", "all"}} {
		if got, err := closedSinceState(tt.in); err != nil || got != tt.want {
			t.Errorf("closedSinceState(%q) = %q, %v; want %q", tt.in, got, err, tt.want)
		}
	}
	if _, err := closedSinceState("open"); err == nil {
		t.Error("open was taken")
	}
}

// --confirmed and --fixed-basis are HKr's confirmed=1 and fixed_basis. A
// basis means fixed findings unless --state says all, and it narrows
// --closed-since's every state the same way.
func TestFindingsQuery(t *testing.T) {
	now := time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name  string
		f     findingsFilter
		want  api.Query
		empty string
	}{
		{"default", findingsFilter{}, api.Query{}, "No open findings."},
		{"confirmed", findingsFilter{confirmed: true}, api.Query{"confirmed": "1"}, "No open findings."},
		{"basis", findingsFilter{fixedBasis: "hkr-fix"}, api.Query{"state": "fixed", "fixed_basis": "hkr_fix"},
			"No findings fixed with --fixed-basis hkr-fix."},
		{"basis in all", findingsFilter{state: "all", fixedBasis: "not-reproduced"}, api.Query{"state": "all", "fixed_basis": "not_reproduced"},
			"No findings fixed with --fixed-basis not-reproduced."},
		{"basis since", findingsFilter{fixedBasis: "scan", closedSince: "7d"}, api.Query{"state": "fixed", "fixed_basis": "scan", "closed_since": "2026-12-12"},
			"Nothing fixed with --fixed-basis scan since 2026-12-12."},
		{"since", findingsFilter{closedSince: "2026-12-01"}, api.Query{"state": "all", "closed_since": "2026-12-01"},
			"Nothing fixed or closed since 2026-12-01."},
		{"ruled out", findingsFilter{state: "ruled-out"}, api.Query{"state": "ruled_out"}, "No findings ruled out."},
		{"state", findingsFilter{state: "false-positive", severity: "high"}, api.Query{"state": "false_positive", "severity": "high,critical"},
			"No findings closed as false positives."},
	} {
		t.Run(tt.name, func(t *testing.T) {
			q, empty, err := tt.f.query(now)
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range q {
				if v == "" {
					delete(q, k)
				}
			}
			if !maps.Equal(q, tt.want) || empty != tt.empty {
				t.Errorf("query = %v, %q; want %v, %q", q, empty, tt.want, tt.empty)
			}
		})
	}
}

// Only fixed findings have a basis, and HKr's spelling (hkr_fix) is not
// the flag's, as with --state false-positive.
func TestFindingsQueryBasisRefused(t *testing.T) {
	for _, f := range []findingsFilter{
		{fixedBasis: "scan", state: "open"},
		{fixedBasis: "scan", state: "accepted"},
		{fixedBasis: "scan", state: "closed"},
		{fixedBasis: "scan", state: "ruled-out"},
		{fixedBasis: "hkr_fix"},
		{fixedBasis: "manual"},
	} {
		var u usageError
		if _, _, err := f.query(time.Now()); !errors.As(err, &u) {
			t.Errorf("%+v: err = %v, want a usage error", f, err)
		}
	}
}
