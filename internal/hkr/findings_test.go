package hkr

import (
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
