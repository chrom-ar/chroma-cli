package hkr

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/hkr/api"
)

// A network shows as one in the domains list.
func TestRootDomainCell(t *testing.T) {
	if got := rootDomainCell(api.Domain{RootDomain: "corp.internal", Deployment: "on_prem"}); got != "corp.internal (network)" {
		t.Errorf("on_prem = %q", got)
	}
	if got := rootDomainCell(api.Domain{RootDomain: "shop.example.com", Deployment: "cloud"}); got != "shop.example.com" {
		t.Errorf("cloud = %q", got)
	}
}

// A network's setup is its connector, not proving and attesting.
func TestDomainSetupText(t *testing.T) {
	if got := setupText(api.Domain{Deployment: "on_prem", LANExclusions: []string{"10.0.5.0/24"}}); got != nil {
		t.Errorf("network setup = %v", got)
	}
	if got := setupText(api.Domain{Deployment: "cloud"}); strings.Join(got, ", ") != "not verified, not attested" {
		t.Errorf("domain setup = %v", got)
	}
}

// A scan refused over the connector says what to do next.
func TestConnectorHints(t *testing.T) {
	a := newTestApp(Env{})
	a.domainArg = "DomNet7Kq2Xp"
	for code, want := range map[string]string{
		"no_connector":          "run: chroma hkr connector enroll DomNet7Kq2Xp",
		"connector_offline":     "start the connector on its machine; see it: chroma hkr connector status DomNet7Kq2Xp",
		"boundary_not_reported": "the connector reports it when it first connects; see it: chroma hkr connector status DomNet7Kq2Xp",
		"unsupported_arch":      "enroll it on a 64-bit Intel, AMD or ARM machine: chroma hkr connector enroll DomNet7Kq2Xp",
		"unknown_leftover":      "see them: chroma hkr connector status DomNet7Kq2Xp",
	} {
		if got := a.hint(&api.Error{Status: 409, Code: code}); got != want {
			t.Errorf("%s: hint = %q, want %q", code, got, want)
		}
	}
}

// A connector that hasn't connected yet has no machine to show.
func TestConnectorTextHost(t *testing.T) {
	a := newTestApp(Env{})
	if got := connectorText(api.Connector{Hostname: "probe", Version: "0.1.0"}, a); strings.Contains(got, "Host") {
		t.Errorf("no host: %q", got)
	}
	c := api.Connector{Hostname: "probe", Version: "0.1.0", Host: &api.ConnectorHost{Arch: "arm64", Runtime: "bundled", Kernel: "6.1.0\x1b[2J"}}
	if got := connectorText(c, a); !strings.Contains(got, "Host      arm64 · bundled · kernel 6.1.0") || strings.Contains(got, "\x1b") {
		t.Errorf("host: %q", got)
	}
}

// A network's missing connector, or a leftover it no longer has, is a
// real 404, not a token narrowed to another organization: no GET /me is
// made to tell them apart.
func TestLimitsNetworkNotFoundIsNotOtherOrg(t *testing.T) {
	srv := limitsServer(t, map[string]string{})
	a := limitsApp(t, srv.URL, "", "")
	a.org = "acme"
	for _, code := range []string{"no_connector", "unknown_leftover"} {
		err := &api.Error{Status: 404, Code: code}
		if got := a.limits(t.Context(), err); !errors.Is(got, err) {
			t.Errorf("%s: limits = %v", code, got)
		}
	}
}

func TestRequestDuration(t *testing.T) {
	for ms, want := range map[int64]string{12: "12ms", 1534: "1.5s", 62_400: "1m2s"} {
		if got := requestDuration(ms); got != want {
			t.Errorf("requestDuration(%d) = %q, want %q", ms, got, want)
		}
	}
}

// release finds the one scan that halted the address; with several it
// asks for --run.
func TestHaltedRun(t *testing.T) {
	ts := []api.ConnectorTarget{
		{RunID: "RunA", Address: "10.0.0.51", State: "halted"},
		{RunID: "RunB", Address: "10.0.0.50", State: "paced"},
		{RunID: "RunC", Address: "10.0.0.52", State: "halted"},
		{RunID: "RunD", Address: "10.0.0.52", State: "halted"},
	}
	if run, err := haltedRun(ts, "net", "10.0.0.51"); err != nil || run != "RunA" {
		t.Errorf("one = %q, %v", run, err)
	}
	if _, err := haltedRun(ts, "net", "10.0.0.50"); err == nil || err.Error() != "no scan of net has halted 10.0.0.50" {
		t.Errorf("paced = %v", err)
	}
	_, err := haltedRun(ts, "net", "10.0.0.52")
	var u usageError
	if !errors.As(err, &u) || !strings.Contains(err.Error(), "RunC, RunD") || !strings.Contains(err.Error(), "--run") {
		t.Errorf("several = %v", err)
	}
}

// A connector whose exclusions differ from the network's says so, and so
// does a scan refused for it.
func TestBoundaryMismatch(t *testing.T) {
	a := newTestApp(Env{})
	text := connectorText(api.Connector{Hostname: "probe", BoundaryMismatch: true,
		ReportedBoundary: &api.Boundary{Requested: []string{"10.0.5.0/24"}}}, a)
	if !strings.Contains(text, "differs from the network's exclusions (it was given 10.0.5.0/24)") {
		t.Errorf("status = %q", text)
	}
	a.domainArg = "net"
	if got, want := a.hint(&api.Error{Status: 409, Code: "boundary_mismatch"}),
		"the connector takes the network's exclusions when it reconnects; see it: chroma hkr connector status net"; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

// release looks for the halted host on every page of hosts, not only the
// first.
func TestReleaseFindsHaltedHostOnALaterPage(t *testing.T) {
	var released string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/connector/targets") && r.URL.Query().Get("cursor") == "":
			_, _ = w.Write([]byte(`{"data":[{"run_id":"RunA","address":"10.0.0.50","state":"paced"}],"next_cursor":"c2"}`))
		case strings.HasSuffix(r.URL.Path, "/connector/targets"):
			_, _ = w.Write([]byte(`{"data":[{"run_id":"RunB","address":"10.0.0.51","state":"halted"}],"next_cursor":null}`))
		case strings.HasSuffix(r.URL.Path, "/connector/release"):
			b, _ := io.ReadAll(r.Body)
			released = string(b)
			_, _ = w.Write([]byte(`{"released":true}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	var stderr strings.Builder
	env := map[string]string{"HKR_URL": srv.URL, "HKR_TOKEN": "hkrp_test", "HKR_ORG": "acme"}
	code := Run(t.Context(), []string{"connector", "release", "DomNet7Kq2Xp", "10.0.0.51", "--yes"}, Env{
		Stdout: io.Discard, Stderr: &stderr, ConfigDir: t.TempDir(),
		Getenv: func(k string) string { return env[k] },
	})
	if code != 0 || !strings.Contains(released, `"run_id":"RunB"`) {
		t.Errorf("code %d, released %s, stderr %s", code, released, stderr.String())
	}
}

// A connector that didn't answer in time is worth trying again.
func TestConnectorTimeoutHint(t *testing.T) {
	a := newTestApp(Env{})
	if got, want := a.hint(&api.Error{Status: 504, Code: "connector_timeout"}), "the connector didn't answer in time: run this again"; got != want {
		t.Errorf("hint = %q, want %q", got, want)
	}
}

// The exclusions chroma sends: the current ones, changed as asked, with
// what's added as typed (HKr normalises it) and nothing twice.
func TestExclusionsAfter(t *testing.T) {
	cur := []string{"10.0.5.0/24", "10.0.9.7/32"}
	for _, tt := range []struct {
		name        string
		add, remove []string
		clear       bool
		want        string
		err         string
	}{
		{name: "add", add: []string{"10.0.8.1"}, want: "10.0.5.0/24 10.0.9.7/32 10.0.8.1"},
		{name: "add again", add: []string{"10.0.9.7", "10.0.5.0/24"}, want: "10.0.5.0/24 10.0.9.7/32"},
		{name: "add unparsable", add: []string{"nope"}, want: "10.0.5.0/24 10.0.9.7/32 nope"},
		{name: "remove as typed", remove: []string{"10.0.9.7"}, want: "10.0.5.0/24"},
		{name: "remove missing", remove: []string{"10.0.6.0/24"}, err: "10.0.6.0/24 isn't excluded"},
		{name: "clear", clear: true, want: ""},
		{name: "clear then add", clear: true, add: []string{"10.0.1.0/24"}, want: "10.0.1.0/24"},
	} {
		got, err := exclusionsAfter(cur, tt.add, tt.remove, tt.clear)
		if tt.err != "" {
			if err == nil || err.Error() != tt.err {
				t.Errorf("%s: err = %v, want %q", tt.name, err, tt.err)
			}
			continue
		}
		if err != nil || strings.Join(got, " ") != tt.want {
			t.Errorf("%s: got %q, %v; want %q", tt.name, got, err, tt.want)
		}
		if got == nil {
			t.Errorf("%s: nil, which would send null instead of []", tt.name)
		}
	}
}

// Each host found in an exclusion gets its own line with every hardware
// address the connector refuses for it; the gateway's can't be refused.
func TestExclusionLines(t *testing.T) {
	e := api.Exclusion{Prefix: "10.0.5.0/24", Hosts: []api.ExcludedHost{
		{IP: "10.0.5.7", MACs: []string{"aa:bb:cc:dd:ee:07", "aa:bb:cc:dd:ee:17"}},
		{IP: "10.0.5.100", MACs: []string{"aa:bb:cc:dd:ee:01"}, Gateway: true},
		{IP: "10.0.5.9\x1b"},
	}}
	want := []string{
		"10.0.5.0/24",
		"  10.0.5.7    aa:bb:cc:dd:ee:07, aa:bb:cc:dd:ee:17",
		"  10.0.5.100  aa:bb:cc:dd:ee:01 (the gateway's, so blocked by address only)",
		"  10.0.5.9\ufffd",
	}
	if got := exclusionLines(e); !slices.Equal(got, want) {
		t.Errorf("exclusionLines =\n%q\nwant\n%q", got, want)
	}
}

// Toolboxes the connector couldn't remove show under the status, with
// how to retry one now.
func TestConnectorTextLeftovers(t *testing.T) {
	a := newTestApp(Env{Location: time.UTC})
	a.domainArg = "corp.internal"
	c := api.Connector{Hostname: "probe", Version: "0.1.0", Leftovers: []api.Leftover{
		{ContainerID: "3f9a1c2b7d4e", Error: "device busy", FailedAt: "2026-12-03T14:02:00Z"},
		{ContainerID: "a71e0c9d2b11", Error: "offline\x1b", FailedAt: "2026-12-03T15:40:00Z"},
	}}
	got := connectorText(c, a)
	for _, want := range []string{
		"\nLeftovers 3f9a1c2b7d4e  device busy (3 Dec 2026 14:02)\n",
		"\n          a71e0c9d2b11  offline� (3 Dec 2026 15:40)\n",
		"\n          HKr retries them; now: chroma hkr connector cleanup corp.internal <id>\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if got := connectorText(api.Connector{Hostname: "probe"}, a); strings.Contains(got, "Leftovers") {
		t.Errorf("no leftovers: %q", got)
	}
}

// Retrying every leftover skips one removed in the meantime, and stops
// at any other refusal.
func TestRetryLeftovers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ContainerID string `json:"container_id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		switch body.ContainerID {
		case "gone":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"unknown_leftover","message":"gone"}}`))
		case "broken":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"forbidden","message":"no"}}`))
		default:
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"retrying":true}`))
		}
	}))
	t.Cleanup(srv.Close)
	cl, err := api.New(api.Options{URL: srv.URL, Token: "hkrp_test"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := retryLeftovers(t.Context(), cl, "/cleanup", []string{"a", "gone", "c"})
	if err != nil || !slices.Equal(got, []int{0, 2}) {
		t.Errorf("retried %v, %v", got, err)
	}
	got, err = retryLeftovers(t.Context(), cl, "/cleanup", []string{"a", "broken", "c"})
	if err == nil || !slices.Equal(got, []int{0}) {
		t.Errorf("retried %v, %v", got, err)
	}
}
