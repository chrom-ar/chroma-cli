package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"

	"github.com/chrom-ar/chroma-cli/internal/auth"
	"github.com/chrom-ar/chroma-cli/internal/auth/authtest"
	"github.com/chrom-ar/chroma-cli/internal/collector"
	"github.com/chrom-ar/chroma-cli/internal/core"
	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// fakeProduct is a second product beside Collector, whose exchange and
// revocation can be made to fail.
type fakeProduct struct {
	url         string
	noAuth      bool         // Its discovery answers 404: not in auth mode yet.
	contacted   atomic.Int32 // Requests its server got.
	exchangeErr error
	revokeErr   error
}

func newFakeProduct(t *testing.T, issuer string) *fakeProduct {
	t.Helper()
	f := &fakeProduct{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.contacted.Add(1)
		if r.URL.Path != "/.well-known/chroma-auth" || f.noAuth {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer})
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (*fakeProduct) Name() string                                { return "fake" }
func (*fakeProduct) Title() string                               { return "Fake" }
func (*fakeProduct) Command(*core.Runtime) *cobra.Command        { return &cobra.Command{Use: "fake"} }
func (f *fakeProduct) DefaultURL() string                        { return f.url }
func (f *fakeProduct) URL(*core.Runtime, string) (string, error) { return f.url, nil }
func (*fakeProduct) TokenEnv() string                            { return "FAKE_TOKEN" }

func (f *fakeProduct) Exchange(context.Context, *core.Runtime, string, secret.Token) (secret.Token, error) {
	if f.exchangeErr != nil {
		return "", f.exchangeErr
	}
	return "fake_test_token", nil
}

func (*fakeProduct) Me(context.Context, *core.Runtime, string, secret.Token) (core.Account, error) {
	return core.Account{
		Email: "fake@example.com", TokenName: "fake", Access: "write access",
		Raw:  json.RawMessage(`{"fake":true}`),
		Show: func(w io.Writer) error { _, err := fmt.Fprintln(w, "Fake: fake@example.com"); return err },
	}, nil
}

func (f *fakeProduct) Revoke(context.Context, *core.Runtime, string, secret.Token) error {
	return f.revokeErr
}

// twoProducts is a machine whose chroma knows Collector and the fake, in
// that order or the fake first.
func twoProducts(t *testing.T, opts authtest.Options, fakeFirst bool, fixtures ...string) (*machine, *fakeProduct) {
	t.Helper()
	if opts.AccessToken == "" {
		opts.AccessToken = "auth_access_token_test" //nolint:gosec // G101: a fake.
	}
	m := newMachine(t, opts, fixtures...)
	f := newFakeProduct(t, m.issuer.URL())
	m.products = []core.Product{collector.Product{}, f}
	if fakeFirst {
		m.products = []core.Product{f, collector.Product{}}
	}
	return m, f
}

var bothOn = []string{"collector", "fake"}

func TestLoginGoesOnPastAFailingProduct(t *testing.T) {
	for _, fakeFirst := range []bool{false, true} {
		t.Run(fmt.Sprintf("fake first %v", fakeFirst), func(t *testing.T) {
			m, f := twoProducts(t, authtest.Options{Polls: []string{"ok"}, Resources: bothOn}, fakeFirst,
				"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
			f.exchangeErr = errors.New("fake is down")
			code, stderr := m.run(t.Context(), instant, "login", "--no-browser")
			if code != 1 {
				t.Errorf("exit %d, want 1; stderr: %s", code, stderr)
			}
			if !strings.Contains(stderr, "warning: Fake: fake is down") || strings.Contains(stderr, "error:") {
				t.Errorf("stderr doesn't name Fake's failure: %s", stderr)
			}
			if _, err := m.tokens().Get(auth.Key{Product: "collector", URL: m.collector.URL}); err != nil {
				t.Errorf("Collector's token wasn't kept: %v", err)
			}
			if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err != nil {
				t.Errorf("the sign-in wasn't kept: %v", err)
			}
		})
	}
}

func TestLoginNamedProductFailureFails(t *testing.T) {
	m, f := twoProducts(t, authtest.Options{Polls: []string{"ok"}, Resources: bothOn}, false, "chroma_auth.discovery.ok")
	f.exchangeErr = errors.New("fake is down")
	code, stderr := m.run(t.Context(), instant, "login", "fake", "--no-browser")
	if code != 1 || !strings.Contains(stderr, "error: fake is down") {
		t.Errorf("exit %d, want 1 with the error; stderr: %s", code, stderr)
	}
}

func TestWhoamiSkipsProductNotOn(t *testing.T) {
	m, _ := twoProducts(t, authtest.Options{Resources: []string{"collector"}}, true,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	code, stdout, stderr := m.runOut(t.Context(), "whoami", "--json")
	if code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatalf("stdout isn't JSON: %v\n%s", err, stdout)
	}
	if _, ok := got["fake"]; ok {
		t.Errorf("--json has a key for a product that isn't on: %s", stdout)
	}
	if _, ok := got["collector"]; !ok {
		t.Errorf("--json has no collector: %s", stdout)
	}
}

func TestWhoamiGoesOnPastAFailingProduct(t *testing.T) {
	m, f := twoProducts(t, authtest.Options{Resources: bothOn}, true,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	f.exchangeErr = errors.New("fake is down")
	code, stdout, stderr := m.runOut(t.Context(), "whoami")
	if code != 1 {
		t.Errorf("exit %d, want 1; stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "@") {
		t.Errorf("Collector isn't shown: %q", stdout)
	}
	if !strings.Contains(stderr, "fake is down") {
		t.Errorf("stderr doesn't say why Fake failed: %s", stderr)
	}
}

// A token the product won't revoke is still forgotten, with a warning, as
// for Collector alone: logout goes on to the next product and the sign-in.
func TestLogoutGoesOnPastAFailingRevoke(t *testing.T) {
	m, f := twoProducts(t, authtest.Options{}, true, "chroma_auth.discovery.ok", "me.token.delete.ok")
	m.signedIn()
	m.keepToken(m.collector.URL, "cltp_test_a")
	cfg, err := auth.LoadConfig(m.configPath())
	if err != nil {
		t.Fatal(err)
	}
	cfg.AddProductURL("fake", f.url)
	if err := cfg.Save(m.configPath()); err != nil {
		t.Fatal(err)
	}
	if err := m.tokens().Set(auth.Key{Product: "fake", URL: f.url}, "fake_test_token"); err != nil {
		t.Fatal(err)
	}
	f.revokeErr = errors.New("fake can't revoke")
	code, stderr := m.run(t.Context(), instant, "logout")
	if code != 0 || !strings.Contains(stderr, "fake can't revoke") {
		t.Errorf("exit %d, want 0 with a warning; stderr: %s", code, stderr)
	}
	if _, err := m.tokens().Get(auth.SignInKey(m.issuer.URL())); err == nil {
		t.Error("the sign-in wasn't ended")
	}
	if _, err := m.tokens().Get(auth.Key{Product: "collector", URL: m.collector.URL}); err == nil {
		t.Error("Collector's token is still kept")
	}
}

// A product the approved organization doesn't have is skipped without a
// word to it: an HKr that's down mustn't fail a Collector-only login.
func TestLoginSkipsProductNotOnWithoutContactingIt(t *testing.T) {
	m, f := twoProducts(t, authtest.Options{Polls: []string{"ok"}, Resources: []string{"collector"}}, true,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	code, stderr := m.run(t.Context(), instant, "login", "--no-browser")
	if code != 0 || !strings.Contains(stderr, "Fake isn't on for the organization you approved; skipped.") {
		t.Errorf("exit %d, want 0 with a skip line; stderr: %s", code, stderr)
	}
	if n := f.contacted.Load(); n != 0 {
		t.Errorf("Fake got %d requests, want none", n)
	}
}

// A product not signing in through auth yet is said so, with the issuer
// in use and what to do meanwhile; not that it's "too old".
func TestLoginProductNotInAuthModeYet(t *testing.T) {
	m, f := twoProducts(t, authtest.Options{Polls: []string{"ok"}, Resources: bothOn}, false,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	f.noAuth = true
	code, stderr := m.run(t.Context(), instant, "login", "--no-browser")
	want := fmt.Sprintf("warning: Fake: %s doesn't sign in through %s yet", f.url, m.issuer.URL())
	if code != 1 || !strings.Contains(stderr, want) || !strings.Contains(stderr, "FAKE_TOKEN") || strings.Contains(stderr, "too old") {
		t.Errorf("exit %d, want 1 with %q and a FAKE_TOKEN hint; stderr: %s", code, want, stderr)
	}
}

// A named product the organization doesn't have says so by its name,
// with what to do.
func TestWhoamiNamedProductNotOn(t *testing.T) {
	m, _ := twoProducts(t, authtest.Options{Resources: []string{"collector"}}, false,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	cfg, err := auth.LoadConfig(m.configPath())
	if err != nil {
		t.Fatal(err)
	}
	cfg.AddProductURL("fake", m.products[1].DefaultURL())
	if err := cfg.Save(m.configPath()); err != nil {
		t.Fatal(err)
	}
	code, stderr := m.run(t.Context(), instant, "whoami", "fake")
	if code != 1 || !strings.Contains(stderr, "error: Fake isn't on for the organization you approved") ||
		!strings.Contains(stderr, "run chroma login and approve an organization that has Fake on") {
		t.Errorf("exit %d; stderr: %s", code, stderr)
	}
}

// whoami keeps each product's text apart with a blank line.
func TestWhoamiSeparatesProducts(t *testing.T) {
	m, _ := twoProducts(t, authtest.Options{Resources: bothOn}, true,
		"chroma_auth.discovery.ok", "login.exchange.ok", "me.ok")
	m.signedIn()
	code, stdout, stderr := m.runOut(t.Context(), "whoami")
	if code != 0 {
		t.Fatalf("exit %d; stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "Fake: fake@example.com\n\n") || strings.HasSuffix(stdout, "\n\n") {
		t.Errorf("stdout = %q, want one blank line between products and none at the end", stdout)
	}
}
