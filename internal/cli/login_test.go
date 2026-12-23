package cli

import (
	"bytes"
	"cmp"
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/auth/authtest"
	"github.com/chrom-ar/chroma-cli/internal/collector"
	"github.com/chrom-ar/chroma-cli/internal/collector/api/apitest"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// machine is a config directory, an auth and a Collector for chroma to
// run against, as many times as a test needs.
type machine struct {
	t         *testing.T
	dir       string
	issuer    *authtest.Issuer
	collector *apitest.Server
	// products are the ones this chroma knows: Collector alone, unless set.
	products []core.Product
	abuURL   string // None, unless set.
}

func newMachine(t *testing.T, opts authtest.Options, fixtures ...string) *machine {
	t.Helper()
	m := &machine{t: t, dir: t.TempDir(), issuer: authtest.NewIssuer(t, opts)}
	m.collector = apitest.NewServer(t, fixtures...)
	m.collector.Rewrite("http://auth.test", m.issuer.URL())
	return m
}

func (m *machine) tokens() *auth.FileStore {
	return &auth.FileStore{Path: filepath.Join(m.dir, "chroma", "tokens.json")}
}

// signedIn stores a sign-in at the issuer, and no product token, as
// after signing in to this Collector and dropping its token.
func (m *machine) signedIn() {
	m.t.Helper()
	m.signedInOnly()
	cfg := auth.Config{}
	cfg.AddProductURL("collector", m.collector.URL)
	if err := cfg.Save(filepath.Join(m.dir, "chroma", "config.json")); err != nil {
		m.t.Fatal(err)
	}
}

// signedInOnly stores a sign-in at the issuer, and nothing else.
func (m *machine) signedInOnly() {
	m.t.Helper()
	if err := m.tokens().Set(auth.SignInKey(m.issuer.URL()), secret.Token(m.issuer.Approve())); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) run(ctx context.Context, sleep func(context.Context, time.Duration) error, args ...string) (code int, stderr string) {
	var errs bytes.Buffer
	vars := m.vars()
	code = runWith(ctx, args, Env{
		Stderr:    &errs,
		Getenv:    func(k string) string { return vars[k] },
		ConfigDir: m.dir,
		Sleep:     sleep,
	}, m.productList())
	return code, errs.String()
}

// runOut is run, keeping stdout too.
func (m *machine) runOut(ctx context.Context, args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	vars := m.vars()
	code = runWith(ctx, args, Env{
		Stdout:    &out,
		Stderr:    &errs,
		Getenv:    func(k string) string { return vars[k] },
		ConfigDir: m.dir,
		Sleep:     instant,
	}, m.productList())
	return code, out.String(), errs.String()
}

func (m *machine) productList() []core.Product {
	if m.products != nil {
		return m.products
	}
	return []core.Product{collector.Product{}}
}

// vars is the environment: this machine's auth and Collector, and no
// real HKr or Abu.
func (m *machine) vars() map[string]string {
	return map[string]string{"CHROMA_AUTH_URL": m.issuer.URL(), "COLLECTOR_URL": m.collector.URL, "HKR_URL": "http://127.0.0.1:1", "ABU_URL": cmp.Or(m.abuURL, "http://127.0.0.1:1")}
}

func (m *machine) configPath() string { return filepath.Join(m.dir, "chroma", "config.json") }

func instant(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func TestLoginInterrupted(t *testing.T) {
	m := newMachine(t, authtest.Options{Polls: []string{"authorization_pending"}}, "chroma_auth.discovery.ok")
	ctx, cancel := context.WithCancel(t.Context())
	polls := 0
	sleep := func(ctx context.Context, _ time.Duration) error {
		if polls++; polls == 2 {
			cancel()
		}
		return ctx.Err()
	}
	code, stderr := m.run(ctx, sleep, "login", "--no-browser")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	if strings.Contains(stderr, "error:") {
		t.Errorf("stderr = %q, want no error line for an interruption", stderr)
	}
	if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err == nil {
		t.Error("a sign-in was stored")
	}
}

// Two commands that both need Collector's token, at once, must not both
// refresh with the same refresh token: auth would end the sign-in.
func TestConcurrentOnDemandRefresh(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok", "me.token.delete.ok")
	m.signedIn()
	var wg sync.WaitGroup
	codes := make([]int, 2)
	stderrs := make([]string, 2)
	for i := range codes {
		wg.Go(func() {
			codes[i], stderrs[i] = m.run(t.Context(), instant, "whoami")
		})
	}
	wg.Wait()
	for i, code := range codes {
		if code != 0 {
			t.Errorf("run %d: exit %d; stderr: %s", i, code, stderrs[i])
		}
	}
	if n := m.issuer.Reused(); n != 0 {
		t.Errorf("auth saw %d refresh token(s) reused", n)
	}
}

func TestSignInEnded(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}}, "chroma_auth.discovery.ok")
	m.signedIn()
	m.issuer.EndSignIn()
	code, stderr := m.run(t.Context(), instant, "collector", "projects", "list")
	if code != 3 {
		t.Errorf("exit %d, want 3; stderr: %s", code, stderr)
	}
	if !strings.Contains(stderr, "your chroma sign-in has ended; run chroma login") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err == nil {
		t.Error("the ended sign-in is still stored")
	}
}

// Two commands that both lack Collector's token get one between them:
// neither revokes the other's.
func TestConcurrentOnDemandIssuesOneToken(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "login.exchange.ok", "login.exchange.second", "me.ok", "me.token.delete.ok")
	m.signedIn()
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Go(func() { codes[i], _ = m.run(t.Context(), instant, "whoami") })
	}
	wg.Wait()
	if codes[0] != 0 || codes[1] != 0 {
		t.Errorf("exit codes %v", codes)
	}
	exchanges := 0
	for _, r := range m.collector.Requests() {
		if r.Method == http.MethodDelete && r.Path == "/api/v1/me/token" {
			t.Error("a token was revoked")
		}
		if r.Path == "/api/v1/login/exchange" {
			exchanges++
		}
	}
	if exchanges != 1 {
		t.Errorf("%d exchanges, want 1", exchanges)
	}
}

// Auth rotates the refresh token, then the person presses Ctrl-C before
// the answer is read: the new refresh token must still be kept, or the
// next command would reuse the old one and end the sign-in.
func TestInterruptedRefreshKeepsTheSignIn(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	opts := authtest.Options{Resources: []string{"collector"}, OnRefresh: func() {
		cancel()
		time.Sleep(50 * time.Millisecond) // Let the client see it before the answer.
	}}
	m := newMachine(t, opts, "chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	m.run(ctx, instant, "whoami")
	stored, err := m.tokens().Get(auth.SignInKey(m.issuer.URL()))
	if err != nil || stored.Reveal() != m.issuer.Current() {
		t.Errorf("stored %q (%v), auth's current is %q", stored.Reveal(), err, m.issuer.Current())
	}
}

// logout waits for a refresh in progress, so it can't be overwritten by
// the token that refresh keeps.
func TestSignOutWaitsForTheLock(t *testing.T) {
	m := newMachine(t, authtest.Options{}, "chroma_auth.discovery.ok")
	m.signedIn()
	held, release := make(chan struct{}), make(chan struct{})
	go func() {
		_ = auth.WithLock(t.Context(), filepath.Join(m.dir, "chroma", "auth.lock"), func() error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	done := make(chan int)
	go func() {
		code, _ := m.run(t.Context(), instant, "logout")
		done <- code
	}()
	time.Sleep(200 * time.Millisecond)
	if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err != nil {
		t.Errorf("logout went ahead while the lock was held: %v", err)
	}
	close(release)
	if code := <-done; code != 0 {
		t.Errorf("logout exit %d", code)
	}
	if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err == nil {
		t.Error("still signed in after logout")
	}
}

// An access token can be traded by whoever holds it, so it never travels
// in cleartext beyond this machine.
func TestIssueRefusesPlainHTTP(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}}, "chroma_auth.discovery.ok")
	m.signedIn()
	var errs bytes.Buffer
	vars := map[string]string{"CHROMA_AUTH_URL": m.issuer.URL(), "COLLECTOR_URL": "http://collector.example"}
	code := Run(t.Context(), []string{"collector", "projects", "list"}, Env{
		Stderr: &errs, Getenv: func(k string) string { return vars[k] }, ConfigDir: m.dir, Sleep: instant,
	})
	if code != 1 || !strings.Contains(errs.String(), "http://collector.example must use https") {
		t.Errorf("exit %d, stderr %q", code, errs.String())
	}
	for _, r := range m.issuer.Requests() {
		if r.Form["grant_type"] == "refresh_token" {
			t.Error("refreshed for a plain-http Collector")
		}
	}
}

// A token is got on demand only for a Collector chroma signed in to:
// any URL claiming the right issuer would otherwise get one.
func TestOnDemandOnlyForKnownURLs(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}}, "chroma_auth.discovery.ok")
	m.signedInOnly()
	code, stderr := m.run(t.Context(), instant, "collector", "projects", "list")
	if code != 3 || !strings.Contains(stderr, "run: chroma login collector --url "+m.collector.URL) {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	for _, r := range m.issuer.Requests() {
		if r.Form["grant_type"] == "refresh_token" {
			t.Error("refreshed for a Collector never signed in to")
		}
	}
}

// keepToken stores a Collector token, as an earlier command would have.
func (m *machine) keepToken(url, tok string) {
	m.t.Helper()
	if err := m.tokens().Set(auth.Key{Product: "collector", URL: url}, secret.Token(tok)); err != nil {
		m.t.Fatal(err)
	}
}

func (m *machine) count(method, path string) int {
	n := 0
	for _, r := range m.collector.Requests() {
		if r.Method == method && r.Path == path {
			n++
		}
	}
	return n
}

// A kept token revoked in Collector's settings is replaced from the
// sign-in, once, instead of asking for a whole new chroma login.
func TestRevokedTokenIsReplacedFromTheSignIn(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "projects.list.unauthorized", "login.exchange.ok", "me.ok", "projects.list.ok")
	m.signedIn()
	m.keepToken(m.collector.URL, "cltp_test_revoked")
	code, stderr := m.run(t.Context(), instant, "collector", "projects", "list", "--org", "acme")
	if code != 0 {
		t.Errorf("exit %d; stderr: %s", code, stderr)
	}
	if tok, _ := m.tokens().Get(auth.Key{Product: "collector", URL: m.collector.URL}); tok.Reveal() != "cltp_test_token_exchange" {
		t.Errorf("kept %q, want the new token", tok.Reveal())
	}
}

func TestRevokedTokenWithoutASignInSaysSo(t *testing.T) {
	m := newMachine(t, authtest.Options{}, "projects.list.unauthorized")
	m.keepToken(m.collector.URL, "cltp_test_revoked")
	code, stderr := m.run(t.Context(), instant, "collector", "projects", "list", "--org", "acme")
	if code != 3 || !strings.Contains(stderr, "run: chroma login") {
		t.Errorf("exit %d; stderr: %s", code, stderr)
	}
}

func TestWhoamiAsksCollectorOnce(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	if code, stderr := m.run(t.Context(), instant, "whoami"); code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr)
	}
	if n := m.count(http.MethodGet, "/api/v1/me"); n != 1 {
		t.Errorf("GET /me %d times, want 1", n)
	}
}

// logout revokes the token of every Collector signed in to, not only
// the one in use.
func TestLogoutForgetsEveryURL(t *testing.T) {
	m := newMachine(t, authtest.Options{}, "chroma_auth.discovery.ok", "me.token.delete.ok")
	m.signedInOnly()
	other := newMachine(t, authtest.Options{}, "me.token.delete.ok")
	cfg := auth.Config{}
	cfg.AddProductURL("collector", other.collector.URL)
	cfg.AddProductURL("collector", m.collector.URL)
	if err := cfg.Save(filepath.Join(m.dir, "chroma", "config.json")); err != nil {
		t.Fatal(err)
	}
	m.keepToken(m.collector.URL, "cltp_test_a")
	m.keepToken(other.collector.URL, "cltp_test_b")
	if code, stderr := m.run(t.Context(), instant, "logout"); code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr)
	}
	for _, u := range []string{m.collector.URL, other.collector.URL} {
		if _, err := m.tokens().Get(auth.Key{Product: "collector", URL: u}); err == nil {
			t.Errorf("token for %s still kept", u)
		}
	}
	if other.count(http.MethodDelete, "/api/v1/me/token") != 1 {
		t.Error("the other Collector's token wasn't revoked")
	}
}

// --verbose shows requests to auth too, never what's in them.
func TestVerboseLogsAuthRequests(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	code, stderr := m.run(t.Context(), instant, "whoami", "-v")
	if code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr)
	}
	for _, want := range []string{"/.well-known/openid-configuration", "/oauth/token", "status=200"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	for _, leak := range []string{"rt_test", "auth_access_token_test", "cltp_"} {
		if strings.Contains(stderr, leak) {
			t.Errorf("stderr shows %s", leak)
		}
	}
}

// chroma login --agent asks auth to pre-select "Is this for an agent?".
func TestLoginAgentAsksAuth(t *testing.T) {
	m := newMachine(t, authtest.Options{Polls: []string{"ok"}, Resources: []string{"collector"}, AccessToken: "auth_access_token_test"}, //nolint:gosec // G101: a fake.
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	if code, stderr := m.run(t.Context(), instant, "login", "--agent"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, r := range m.issuer.Requests() {
		if r.Path == "/oauth/device_authorization" && r.Form["agent"] != "true" {
			t.Errorf("device request = %+v, want agent=true", r.Form)
		}
	}
}

// With a product named and a sign-in kept there's no approval to ask it
// at, so --agent is a usage error rather than a flag that does nothing.
func TestLoginAgentNeedsAnApproval(t *testing.T) {
	m := newMachine(t, authtest.Options{Resources: []string{"collector"}}, "chroma_auth.discovery.ok")
	m.signedIn()
	code, stderr := m.run(t.Context(), instant, "login", "collector", "--agent")
	if code != 2 || !strings.Contains(stderr, "error: --agent needs a new approval: run chroma login --agent, without a product\n") {
		t.Errorf("exit %d, stderr %q", code, stderr)
	}
	for _, r := range m.issuer.Requests() {
		if r.Path == "/oauth/device_authorization" {
			t.Errorf("asked auth for an approval: %+v", r)
		}
	}
}
