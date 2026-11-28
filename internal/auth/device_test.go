package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/auth/authtest"
)

// clock is a fake sleep: it records each wait and never waits.
type clock struct{ waits []time.Duration }

func (c *clock) sleep(ctx context.Context, d time.Duration) error {
	c.waits = append(c.waits, d)
	return ctx.Err()
}

// at returns when each poll happened, in seconds since the code was shown.
func (c *clock) at() []int {
	var out []int
	var total time.Duration
	for _, w := range c.waits {
		total += w
		out = append(out, int(total/time.Second))
	}
	return out
}

func endpoints(t *testing.T, is *authtest.Issuer) Endpoints {
	t.Helper()
	e, err := Metadata(t.Context(), http.DefaultClient, is.URL())
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func deviceLogin(t *testing.T, polls ...string) (*authtest.Issuer, *clock, string, error) {
	t.Helper()
	is := authtest.NewIssuer(t, authtest.Options{Polls: polls})
	c := &clock{}
	var shown *DeviceCode
	tok, err := DeviceLogin(t.Context(), http.DefaultClient, endpoints(t, is), "chroma on test-host", false,
		func(d *DeviceCode) { shown = d }, c.sleep)
	if shown == nil || shown.UserCode != authtest.UserCode || shown.VerificationURIComplete == "" {
		t.Errorf("shown = %+v, want the code shown before polling", shown)
	}
	return is, c, tok.Reveal(), err
}

func TestDeviceLoginPollsUntilApproved(t *testing.T) {
	is, c, tok, err := deviceLogin(t, "authorization_pending", "authorization_pending", "ok")
	if err != nil {
		t.Fatal(err)
	}
	if tok != "rt_test_1" {
		t.Errorf("token = %q, want the sign-in's refresh token", tok)
	}
	if got := c.at(); !slices.Equal(got, []int{5, 10, 15}) {
		t.Errorf("polled at %v s, want every 5 s", got)
	}
	reqs := is.Requests()
	start := reqs[1] // After the metadata.
	if start.Path != "/oauth/device_authorization" || start.Form["client_id"] != "chroma" ||
		start.Form["token_name"] != "chroma on test-host" {
		t.Errorf("device authorization = %+v", start)
	}
	poll := reqs[2]
	if poll.Form["grant_type"] != "urn:ietf:params:oauth:grant-type:device_code" ||
		poll.Form["device_code"] != authtest.DeviceCode || poll.Form["client_id"] != "chroma" {
		t.Errorf("poll = %+v", poll)
	}
	if _, ok := poll.Form["resource"]; ok {
		t.Errorf("poll sent a resource: %+v", poll)
	}
}

func TestDeviceLoginSlowsDown(t *testing.T) {
	_, c, _, err := deviceLogin(t, "slow_down", "authorization_pending", "ok")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.at(); !slices.Equal(got, []int{5, 15, 25}) {
		t.Errorf("polled at %v s, want 5, 15, 25", got)
	}
}

// A proxy's hiccup or a busy auth waits longer instead of ending the
// sign-in; a 429 waits at least its Retry-After.
func TestDeviceLoginWaitsOutServerTrouble(t *testing.T) {
	_, c, _, err := deviceLogin(t, "502", "drop", "429", "ok")
	if err != nil {
		t.Fatal(err)
	}
	// 502: +5 (10). Dropped: same interval (10). 429: +5 (15), but
	// Retry-After asks 30.
	if got := c.at(); !slices.Equal(got, []int{5, 15, 25, 55}) {
		t.Errorf("polled at %v s, want 5, 15, 25, 55", got)
	}
}

func TestDeviceLoginEnds(t *testing.T) {
	tests := []struct {
		name  string
		polls []string
		want  error
	}{
		{"denied", []string{"authorization_pending", "access_denied"}, ErrDenied},
		{"expired by auth", []string{"expired_token"}, ErrExpired},
		{"expired by the clock", []string{"authorization_pending"}, ErrExpired},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, c, _, err := deviceLogin(t, tt.polls...)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
			if len(c.waits) > authtest.ExpiresIn/authtest.Interval {
				t.Errorf("polled %d times, past the code's expiry", len(c.waits))
			}
		})
	}
}

func TestDeviceLoginOtherRefusalsEndIt(t *testing.T) {
	_, _, _, err := deviceLogin(t, "invalid_client")
	if err == nil || !strings.Contains(err.Error(), "invalid_client") {
		t.Errorf("err = %v, want auth's error named", err)
	}
}

func TestDeviceLoginStopsOnCancel(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{Polls: []string{"authorization_pending"}})
	ctx, cancel := context.WithCancel(t.Context())
	polls := 0
	sleep := func(ctx context.Context, _ time.Duration) error {
		if polls++; polls == 2 {
			cancel()
		}
		return ctx.Err()
	}
	tok, err := DeviceLogin(ctx, http.DefaultClient, endpoints(t, is), "h", false, func(*DeviceCode) {}, sleep)
	if !errors.Is(err, context.Canceled) || tok != "" {
		t.Errorf("DeviceLogin = %q, %v, want nothing and context.Canceled", tok.Reveal(), err)
	}
}

func TestDeviceLoginTrimsALongName(t *testing.T) {
	is := authtest.NewIssuer(t, authtest.Options{})
	name := strings.Repeat("é", 70)
	if _, err := DeviceLogin(t.Context(), http.DefaultClient, endpoints(t, is), name, false, func(*DeviceCode) {}, (&clock{}).sleep); err != nil {
		t.Fatal(err)
	}
	if got := is.Requests()[1].Form["token_name"]; got != strings.Repeat("é", 60) {
		t.Errorf("token_name = %q (%d runes), want 60 runes", got, len([]rune(got)))
	}
}

func TestDeviceCodeNeverPrints(t *testing.T) {
	d := DeviceCode{DeviceCode: "dc_test_device", UserCode: "WDJB-MJHT"}
	if s := fmt.Sprintf("%v %+v %#v", d, d, &d); strings.Contains(s, "dc_test_device") {
		t.Errorf("leaked: %s", s)
	}
}

// An agent's sign-in asks auth to pre-select "Is this for an agent?";
// anyone else's says nothing, so the toggle starts off.
func TestDeviceLoginAsksForAnAgent(t *testing.T) {
	for _, agent := range []bool{true, false} {
		is := authtest.NewIssuer(t, authtest.Options{Polls: []string{"ok"}})
		if _, err := DeviceLogin(t.Context(), http.DefaultClient, endpoints(t, is), "h", agent, func(*DeviceCode) {}, (&clock{}).sleep); err != nil {
			t.Fatal(err)
		}
		got, sent := is.Requests()[1].Form["agent"]
		if agent && got != "true" || !agent && sent {
			t.Errorf("agent %v: the device request's agent = %q (sent %v)", agent, got, sent)
		}
	}
}
