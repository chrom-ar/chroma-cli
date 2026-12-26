package collector

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/collector/api"
	"github.com/chrom-ar/chroma-cli/internal/exit"
)

// A source says whether events arrive: none yet, the last one, or why
// Collector refuses them.
func TestSourceStatus(t *testing.T) {
	now := time.Date(2026, 11, 13, 12, 5, 0, 0, time.UTC)
	last := "2026-11-13T12:00:00Z"
	heard := api.SourceRegion{Region: "us-east-1", LastSeenAt: &last}
	leftOut := func(n int) *int { return &n }
	quiet := func(name string) api.SourceRegion {
		return api.SourceRegion{Region: name, LastSeenAt: &last, Quiet: true}
	}
	for _, tt := range []struct {
		s    api.Source
		want string
	}{
		{api.Source{}, "waiting"},
		{api.Source{LastEventAt: &last}, "receiving · 5m ago"},
		{api.Source{LastEventAt: &last, Refused: &api.Refusal{Count: 3, Reason: "over_budget", At: last}}, "refusing: over budget (3, 5m ago)"},
		// AWS: its regions report by themselves, before any event comes.
		{api.Source{Regions: []api.SourceRegion{heard}}, "1 region, no events yet (is CloudTrail on?)"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{heard, heard}}, "receiving · 5m ago · 2 regions"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{quiet("eu-west-1"), heard}},
			"receiving · 5m ago · 2 regions, eu-west-1 quiet since 5m ago"},
		{api.Source{LastEventAt: &last, Regions: []api.SourceRegion{quiet("a"), quiet("b"), quiet("c"), quiet("d"), quiet("e")}},
			"receiving · 5m ago · 5 regions, a quiet since 5m ago, b quiet since 5m ago, c quiet since 5m ago and 2 more quiet"},
		{api.Source{Regions: []api.SourceRegion{{Region: "a", Quiet: true}}}, "1 region, no events yet (is CloudTrail on?), a quiet"},
		// A firewall: what was over the budget doesn't come later.
		{api.Source{LastEventAt: &last, LeftOutToday: leftOut(12000)}, "receiving · 5m ago · 12000 left out today (too many at once)"},
		{api.Source{LastEventAt: &last, LeftOutToday: leftOut(0)}, "receiving · 5m ago"},
		{api.Source{LeftOutToday: leftOut(1)}, "waiting · 1 left out today (too many at once)"},
	} {
		if got := sourceStatus(tt.s, now); got != tt.want {
			t.Errorf("sourceStatus(%+v) = %q, want %q", tt.s, got, tt.want)
		}
	}
}

// A firewall's source is set up with a template, as an AWS account's:
// what it needs is the secret alone, not a URL and a header.
func TestFirewallSourceSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"Src7Kq2XpAb2","name":"Edge","provider":"aws_waf","environment":"prod","secret":"clti_test_waf","url":"https://clt.test/api/sources/Src7Kq2XpAb2"}`)
	}))
	t.Cleanup(srv.Close)
	vars := map[string]string{"COLLECTOR_URL": srv.URL, "COLLECTOR_TOKEN": "cltp_test", "COLLECTOR_ORG": "acme", "COLLECTOR_PROJECT": "shop"}
	for _, tt := range []struct {
		args []string
		says string
	}{
		{[]string{"create", "Edge", "--provider", "aws_waf", "--env", "prod"}, `AWS WAF source "Edge" (Src7Kq2XpAb2), for prod. The template`},
		{[]string{"rotate", "Src7Kq2XpAb2"}, "Update its template with it, in every region where you applied it:"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(t.Context(), append([]string{"sources"}, tt.args...), Env{
			Stdout: &stdout, Stderr: &stderr, Getenv: func(k string) string { return vars[k] }, ConfigDir: t.TempDir(),
		})
		if code != exit.OK || stdout.String() != "Secret  clti_test_waf\n" || !strings.Contains(stderr.String(), tt.says) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", tt.args, code, stdout.String(), stderr.String())
		}
	}
}
