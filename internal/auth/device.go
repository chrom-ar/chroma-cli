package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// Errors that end signing in.
var (
	ErrDenied  = errors.New("the sign-in was denied in the browser")
	ErrExpired = errors.New("the code expired before it was approved; run chroma login again")
)

const (
	defaultInterval = 5 * time.Second
	slowDownStep    = 5 * time.Second
	defaultExpiry   = 10 * time.Minute
	maxTokenName    = 60
)

// DeviceCode is what the person approves. DeviceCode is a secret: never
// shown, only sent back while polling.
type DeviceCode struct {
	DeviceCode              secret.Token
	UserCode                string
	VerificationURI         string
	VerificationURIComplete string
	ExpiresIn, Interval     int
}

// DeviceLogin signs in with the device grant (RFC 8628) as ClientID,
// asking auth to name the tokens tokenName and, with agent, to pre-select
// "Is this for an agent?" (the person can still change it). show is
// called once with the code to approve; sleep waits between polls. It
// returns the sign-in's refresh token.
func DeviceLogin(ctx context.Context, h *http.Client, e Endpoints, tokenName string, agent bool,
	show func(*DeviceCode), sleep func(context.Context, time.Duration) error) (secret.Token, error) {
	code, err := startDevice(ctx, h, e, tokenName, agent)
	if err != nil {
		return "", err
	}
	show(code)

	interval := time.Duration(code.Interval) * time.Second
	if interval <= 0 {
		interval = defaultInterval
	}
	expiry := time.Duration(code.ExpiresIn) * time.Second
	if expiry <= 0 {
		expiry = defaultExpiry
	}
	// The waits are counted rather than read from the clock, so tests run
	// instantly; auth's own expired_token stays the final word.
	var waited time.Duration
	wait := interval
	for {
		if waited+wait > expiry {
			return "", ErrExpired
		}
		if err := sleep(ctx, wait); err != nil {
			return "", err
		}
		waited += wait
		tokens, err := pollDevice(ctx, h, e, code.DeviceCode)
		if err == nil {
			return tokens.Refresh, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		var oe *oauthError
		if !errors.As(err, &oe) {
			return "", fmt.Errorf("waiting for approval: %w", err)
		}
		switch {
		case oe.Code == "network":
			// A blip while waiting: try again at the next interval.
		case oe.Code == "slow_down", oe.Status == http.StatusTooManyRequests, oe.Status >= 500:
			interval += slowDownStep
		case oe.Code == "authorization_pending":
		case oe.Code == "access_denied":
			return "", ErrDenied
		case oe.Code == "expired_token":
			return "", ErrExpired
		default:
			return "", err
		}
		wait = max(interval, oe.RetryAfter)
	}
}

func startDevice(ctx context.Context, h *http.Client, e Endpoints, tokenName string, agent bool) (*DeviceCode, error) {
	form := url.Values{"client_id": {ClientID}}
	if name := truncate(tokenName, maxTokenName); name != "" {
		form.Set("token_name", name)
	}
	if agent {
		form.Set("agent", "true")
	}
	var raw struct {
		DeviceCode              string `json:"device_code"`
		UserCode                string `json:"user_code"`
		VerificationURI         string `json:"verification_uri"`
		VerificationURIComplete string `json:"verification_uri_complete"`
		ExpiresIn               int    `json:"expires_in"`
		Interval                int    `json:"interval"`
	}
	if err := postForm(ctx, h, e.DeviceAuthorization, form, &raw); err != nil {
		return nil, err
	}
	if raw.DeviceCode == "" || raw.UserCode == "" || raw.VerificationURI == "" {
		return nil, errMissingFields(e.DeviceAuthorization)
	}
	return &DeviceCode{
		DeviceCode: secret.Token(raw.DeviceCode), UserCode: raw.UserCode,
		VerificationURI: raw.VerificationURI, VerificationURIComplete: raw.VerificationURIComplete,
		ExpiresIn: raw.ExpiresIn, Interval: raw.Interval,
	}, nil
}

func pollDevice(ctx context.Context, h *http.Client, e Endpoints, deviceCode secret.Token) (Tokens, error) {
	return tokenRequest(ctx, h, e, url.Values{
		"grant_type":  {"urn:ietf:params:oauth:grant-type:device_code"},
		"device_code": {deviceCode.Reveal()},
		"client_id":   {ClientID},
	})
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
