// Package authtest is a fake auth.chrom.ar for tests: OpenID metadata,
// the device grant, rotating refresh tokens and revocation, as the
// chroma client sees them.
package authtest

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
)

// Options script the issuer.
type Options struct {
	// Polls are the device poll outcomes, in order; the last repeats.
	// "authorization_pending", "slow_down", "access_denied",
	// "expired_token" and "invalid_client" are answered as RFC 8628
	// errors, "ok" approves, "502" is a proxy failure, "429" asks to wait
	// 30 seconds, and "drop" closes the connection unanswered.
	Polls []string
	// Resources are the products the approved organization has on; a
	// refresh for any other gives invalid_target.
	Resources []string
	// AccessToken, when set, is every access token issued; otherwise
	// they are at_test_<resource>_<n>.
	AccessToken string
	// AccessTokens, by resource, beat AccessToken: each product's fixtures
	// expect their own.
	AccessTokens map[string]string
	// OnRefresh, when set, runs after a refresh token is rotated and
	// before the answer is sent: where a client could lose the answer.
	OnRefresh func()
}

// Request is one request the issuer received.
type Request struct {
	Method, Path string
	Form         map[string]string
}

// Issuer is the running fake.
type Issuer struct {
	srv  *httptest.Server
	opts Options

	mu       sync.Mutex
	requests []Request
	polls    int
	issued   []string // Every refresh token handed out, oldest first.
	current  string   // The one that works; "" once revoked.
	accesses int
	reused   int
}

// T is the part of testing.TB the issuer needs.
type T interface {
	Cleanup(func())
}

// DeviceCode, UserCode and Interval are what device authorization answers.
const (
	DeviceCode = "dc_test_device"
	UserCode   = "WDJB-MJHT"
	Interval   = 5
	ExpiresIn  = 600
)

// NewIssuer starts the fake; it stops when the test ends.
func NewIssuer(t T, opts Options) *Issuer {
	is := &Issuer{opts: opts}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", is.metadata)
	mux.HandleFunc("POST /oauth/device_authorization", is.deviceAuthorization)
	mux.HandleFunc("POST /oauth/token", is.token)
	mux.HandleFunc("POST /oauth/revoke", is.revoke)
	// Unstarted, so is.srv is set before a request can read its URL.
	is.srv = httptest.NewUnstartedServer(is.record(mux))
	is.srv.Start()
	t.Cleanup(is.srv.Close)
	return is
}

// URL is the issuer.
func (is *Issuer) URL() string { return is.srv.URL }

// Requests returns what was received, in order.
func (is *Issuer) Requests() []Request {
	is.mu.Lock()
	defer is.mu.Unlock()
	return slices.Clone(is.requests)
}

// Reused counts the refreshes made with a refresh token already used.
func (is *Issuer) Reused() int {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.reused
}

// Current is the refresh token that works now; "" when none does.
func (is *Issuer) Current() string {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.current
}

// EndSignIn revokes the sign-in, as a logout elsewhere, a deactivation
// or 30 days unused would.
func (is *Issuer) EndSignIn() {
	is.mu.Lock()
	defer is.mu.Unlock()
	is.current = ""
}

// Approve hands out a sign-in as an approved device poll would, for
// tests that start already signed in.
func (is *Issuer) Approve() string {
	is.mu.Lock()
	defer is.mu.Unlock()
	return is.newRefresh()
}

func (is *Issuer) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		form := map[string]string{}
		for k := range r.PostForm {
			form[k] = r.PostForm.Get(k)
		}
		is.mu.Lock()
		is.requests = append(is.requests, Request{Method: r.Method, Path: r.URL.Path, Form: form})
		is.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func (is *Issuer) metadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"issuer":                        is.URL(),
		"device_authorization_endpoint": is.URL() + "/oauth/device_authorization",
		"token_endpoint":                is.URL() + "/oauth/token",
		"revocation_endpoint":           is.URL() + "/oauth/revoke",
	})
}

func (is *Issuer) deviceAuthorization(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("client_id") != "chroma" {
		oauthError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_code":               DeviceCode,
		"user_code":                 UserCode,
		"verification_uri":          is.URL() + "/device",
		"verification_uri_complete": is.URL() + "/device?code=" + strings.ReplaceAll(UserCode, "-", ""),
		"expires_in":                ExpiresIn,
		"interval":                  Interval,
	})
}

func (is *Issuer) token(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("client_id") != "chroma" {
		oauthError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	switch r.PostForm.Get("grant_type") {
	case "urn:ietf:params:oauth:grant-type:device_code":
		is.devicePoll(w, r)
	case "refresh_token":
		is.refresh(w, r)
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type")
	}
}

func (is *Issuer) devicePoll(w http.ResponseWriter, r *http.Request) {
	if r.PostForm.Get("device_code") != DeviceCode {
		oauthError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	is.mu.Lock()
	outcome := "ok"
	if len(is.opts.Polls) > 0 {
		outcome = is.opts.Polls[min(is.polls, len(is.opts.Polls)-1)]
	}
	is.polls++
	is.mu.Unlock()

	switch outcome {
	case "ok":
		is.mu.Lock()
		refresh := is.newRefresh()
		access := is.newAccess("")
		is.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": access, "token_type": "Bearer", "expires_in": 300, "refresh_token": refresh,
		})
	case "502":
		http.Error(w, "Bad Gateway", http.StatusBadGateway)
	case "429":
		w.Header().Set("Retry-After", "30")
		oauthError(w, http.StatusTooManyRequests, "slow_down")
	case "drop":
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
			}
		}
	default:
		oauthError(w, http.StatusBadRequest, outcome)
	}
}

func (is *Issuer) refresh(w http.ResponseWriter, r *http.Request) {
	given := r.PostForm.Get("refresh_token")
	resource := r.PostForm.Get("resource")
	is.mu.Lock()
	defer is.mu.Unlock()
	switch {
	case given == "" || !slices.Contains(is.issued, given):
		oauthError(w, http.StatusBadRequest, "invalid_grant")
		return
	case given != is.current:
		if is.current != "" {
			is.reused++
			is.current = "" // Reuse revokes the whole sign-in.
		}
		oauthError(w, http.StatusBadRequest, "invalid_grant")
		return
	case resource != "" && !slices.Contains(is.opts.Resources, resource):
		oauthError(w, http.StatusBadRequest, "invalid_target")
		return
	}
	next := is.newRefresh()
	if is.opts.OnRefresh != nil {
		is.mu.Unlock()
		is.opts.OnRefresh()
		is.mu.Lock()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": is.newAccess(resource), "token_type": "Bearer", "expires_in": 300, "refresh_token": next,
	})
}

func (is *Issuer) revoke(w http.ResponseWriter, r *http.Request) {
	is.mu.Lock()
	if r.PostForm.Get("token") == is.current {
		is.current = ""
	}
	is.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (is *Issuer) newRefresh() string {
	t := fmt.Sprintf("rt_test_%d", len(is.issued)+1)
	is.issued = append(is.issued, t)
	is.current = t
	return t
}

func (is *Issuer) newAccess(resource string) string {
	is.accesses++
	if tok, ok := is.opts.AccessTokens[resource]; ok {
		return tok
	}
	if is.opts.AccessToken != "" {
		return is.opts.AccessToken
	}
	return fmt.Sprintf("at_test_%s_%d", cmp.Or(resource, "issuer"), is.accesses)
}

func oauthError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
