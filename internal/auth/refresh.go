package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// Errors a refresh ends with.
var (
	// ErrSignInEnded: revoked, expired after 30 days unused, or the person
	// was deactivated. Only signing in again helps.
	ErrSignInEnded = errors.New("your chroma sign-in has ended; run chroma login")
	// ErrNotForProduct: the organization approved doesn't have the
	// product on.
	ErrNotForProduct = errors.New("isn't on for the organization you approved")
)

// Tokens are what a token request answers.
type Tokens struct {
	Access  secret.Token // Lives five minutes: exchange it at once.
	Refresh secret.Token // Rotated: only the newest works.
}

// Refresh trades the sign-in's refresh token for an access token for
// resource (a product, such as "collector") and the next refresh token,
// which replaces it: using the old one again ends the sign-in.
func Refresh(ctx context.Context, h *http.Client, e Endpoints, refresh secret.Token, resource string) (Tokens, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {refresh.Reveal()},
		"client_id":     {ClientID},
	}
	if resource != "" {
		form.Set("resource", resource)
	}
	t, err := tokenRequest(ctx, h, e, form)
	var oe *oauthError
	if errors.As(err, &oe) {
		switch oe.Code {
		case "invalid_grant":
			return Tokens{}, ErrSignInEnded
		case "invalid_target":
			return Tokens{}, fmt.Errorf("%s %w", resource, ErrNotForProduct)
		}
	}
	return t, err
}

// Revoke ends the sign-in (RFC 7009).
func Revoke(ctx context.Context, h *http.Client, e Endpoints, refresh secret.Token) error {
	return postForm(ctx, h, e.Revocation, url.Values{"client_id": {ClientID}, "token": {refresh.Reveal()}}, nil)
}

func tokenRequest(ctx context.Context, h *http.Client, e Endpoints, form url.Values) (Tokens, error) {
	var raw struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if err := postForm(ctx, h, e.Token, form, &raw); err != nil {
		return Tokens{}, err
	}
	if raw.Access == "" || raw.Refresh == "" {
		return Tokens{}, errMissingFields(e.Token)
	}
	return Tokens{Access: secret.Token(raw.Access), Refresh: secret.Token(raw.Refresh)}, nil
}
