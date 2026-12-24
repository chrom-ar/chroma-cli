package hkr

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

const (
	testCredential = "abup_test_not_a_real_one" //nolint:gosec // A fake credential.
	abuAlert       = `{"id":"AbuTeam7Kq2X","kind":"abu","name":"Abu","enabled":true,"destination":null,"signing_secret":null,"credential":"••••••al_one","channel":"infra","live_scans":true,"state":"ok","min_severity":"high","domain_ids":[]}`
)

// alertsRun is one run of chroma hkr alerts: at a terminal when typed
// says what's answered and pasted there, else with piped on stdin.
type alertsRun struct {
	typed  bool
	stdin  string
	hidden string
	answer string // HKr's; abuAlert by default.
}

func (r alertsRun) run(t *testing.T, args ...string) (code int, stdout, stderr string, sent []map[string]any) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			b, _ := io.ReadAll(req.Body)
			var body map[string]any
			if err := json.Unmarshal(b, &body); err != nil {
				t.Errorf("body %s: %v", b, err)
			}
			sent = append(sent, body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, cmpOr(r.answer, abuAlert))
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"HKR_URL": srv.URL, "HKR_TOKEN": "hkrp_test", "HKR_ORG": "acme"}
	var out, errs bytes.Buffer
	code = Run(t.Context(), append([]string{"alerts"}, args...), Env{
		Stdout: &out, Stderr: &errs, Stdin: strings.NewReader(r.stdin), StdinIsTerminal: r.typed,
		ReadHidden: func() (string, error) { return r.hidden, nil },
		Getenv:     func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
	})
	if strings.Contains(out.String()+errs.String(), testCredential) {
		t.Error("the credential was printed")
	}
	return code, out.String(), errs.String(), sent
}

var createAbu = []string{"create", "--kind", "abu", "--name", "Abu", "--channel", "infra", "--min-severity", "high", "--live-scans"}

var abuSent = []map[string]any{{
	"kind": "abu", "name": "Abu", "channel": "infra", "min_severity": "high", "live_scans": true, "credential": testCredential,
}}

func TestAlertsCreateAbuAsks(t *testing.T) {
	code, stdout, stderr, sent := alertsRun{typed: true, stdin: "y\n", hidden: testCredential + "\n"}.run(t, createAbu...)
	if code != ExitOK || !strings.Contains(stdout, "Created alert AbuTeam7Kq2X: Abu (abu).") {
		t.Errorf("exit %d: %s%s", code, stdout, stderr)
	}
	for _, want := range []string{"in Abu's infra channel", "already confirmed", "a thread for each scan", "Everyone in acme's Abu", "[y/N]", "it won't show"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q: %s", want, stderr)
		}
	}
	if diff := cmp.Diff(abuSent, sent); diff != "" {
		t.Error(diff)
	}
}

func TestAlertsCreateAbuDeclined(t *testing.T) {
	code, _, _, sent := alertsRun{typed: true, stdin: "n\n", hidden: testCredential}.run(t, createAbu...)
	if code != ExitError || len(sent) != 0 {
		t.Errorf("exit %d, sent %v", code, sent)
	}
}

func TestAlertsCreateAbuPiped(t *testing.T) {
	r := alertsRun{stdin: testCredential + "\n"}
	code, _, stderr, sent := r.run(t, createAbu...)
	if code != ExitUsage || len(sent) != 0 || !strings.Contains(stderr, "pass --yes") {
		t.Errorf("without --yes: exit %d, sent %v: %s", code, sent, stderr)
	}
	code, _, stderr, sent = r.run(t, append(createAbu, "--yes")...)
	if code != ExitOK {
		t.Errorf("exit %d: %s", code, stderr)
	}
	if diff := cmp.Diff(abuSent, sent); diff != "" {
		t.Error(diff)
	}
}

func TestAlertsAbuUsage(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"no channel", []string{"create", "--kind", "abu", "--name", "Abu", "--yes"}, "--channel is needed for abu"},
		{"no credential", []string{"create", "--kind", "abu", "--name", "Abu", "--channel", "infra", "--yes"}, "needs the credential"},
		{"a URL", []string{"create", "--kind", "abu", "--name", "Abu", "--channel", "infra", "--url", "https://abu.test"}, "--url isn't for abu"},
		{"a channel for email", []string{"create", "--kind", "email", "--name", "A", "--channel", "infra"}, "--channel is only for abu"},
		{"live scans for email", []string{"create", "--kind", "email", "--name", "A", "--live-scans"}, "--live-scans is only for abu"},
		{"update without the credential", []string{"update", "AbuTeam7Kq2X", "--new-credential"}, "needs the credential"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, _, stderr, sent := alertsRun{}.run(t, tt.args...)
			if code != ExitUsage || len(sent) != 0 || !strings.Contains(stderr, tt.want) {
				t.Errorf("exit %d, sent %v: %s", code, sent, stderr)
			}
		})
	}
}

func TestAlertsUpdateAbu(t *testing.T) {
	code, stdout, stderr, sent := alertsRun{stdin: testCredential + "\n"}.run(t,
		"update", "AbuTeam7Kq2X", "--new-credential", "--channel", "security", "--live-scans=false")
	if code != ExitOK || !strings.Contains(stdout, "Updated alert AbuTeam7Kq2X: on, high and worse.") {
		t.Errorf("exit %d: %s%s", code, stdout, stderr)
	}
	want := []map[string]any{{"credential": testCredential, "channel": "security", "live_scans": false}}
	if diff := cmp.Diff(want, sent); diff != "" {
		t.Error(diff)
	}
}

func TestAlertsShowAbu(t *testing.T) {
	_, stdout, _, _ := alertsRun{}.run(t, "show", "AbuTeam7Kq2X")
	want := `Abu (abu)
To        Abu's infra channel
Secret    ••••••al_one
Sends     high and worse, from every domain
Scans     a thread for each
Status    on
ID        AbuTeam7Kq2X
`
	if diff := cmp.Diff(want, stdout); diff != "" {
		t.Error(diff)
	}
}

// An alert that isn't getting through says so, and what to do about it.
func TestAlertsAbuStates(t *testing.T) {
	for state, want := range map[string][2]string{
		"refused":       {"on, credential refused", "alerts update AbuTeam7Kq2X --new-credential"},
		"terms_pending": {"on, terms pending", "accepts Abu's terms"},
		"channel_gone":  {"on, channel gone", "alerts update AbuTeam7Kq2X --channel"},
		"unreachable":   {"on, unreachable", "keeps trying"},
		"new_one":       {"on, new one", ""},
	} {
		t.Run(state, func(t *testing.T) {
			one := strings.Replace(abuAlert, `"state":"ok"`, `"state":"`+state+`"`, 1)
			_, stdout, _, _ := alertsRun{answer: one}.run(t, "show", "AbuTeam7Kq2X")
			if !strings.Contains(stdout, "Status    "+want[0]) || !strings.Contains(stdout, want[1]) {
				t.Errorf("show:\n%s", stdout)
			}
			_, stdout, _, _ = alertsRun{answer: `{"data":[` + one + `],"next_cursor":null}`}.run(t, "list")
			if !strings.Contains(stdout, "Abu's infra channel") || !strings.Contains(stdout, want[0]) {
				t.Errorf("list:\n%s", stdout)
			}
		})
	}
}

func TestScanAbuThread(t *testing.T) {
	a := newTestApp(Env{})
	s := &api.Scan{Number: 3, AbuRequest: &api.AbuRequest{URL: "https://abu.test/requests/R1", Status: "resolved"}}
	if got := a.scanText(s, "shop.example.com", nil, ""); !strings.Contains(got, "\nAbu       resolved: https://abu.test/requests/R1") {
		t.Error(got)
	}
}

func TestFindingAbuRequest(t *testing.T) {
	a := newTestApp(Env{})
	f := &api.Finding{Ref: "F-01", Title: "T", AbuRequest: &api.AbuRequest{URL: "https://abu.test/requests/R1", Status: "claimed"}}
	if got := a.findingText(f); !strings.Contains(got, "\nAbu       claimed: https://abu.test/requests/R1") {
		t.Error(got)
	}
}
