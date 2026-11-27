// Package auth signs this machine in at auth.chrom.ar (the device grant,
// RFC 8628) and keeps the sign-in and each product's token.
package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// DefaultIssuer is where chroma signs in, unless told otherwise.
const DefaultIssuer = "https://auth.chrom.ar"

// ClientID is chroma's client at auth.
const ClientID = "chroma"

// ErrNoAuth means a product doesn't sign people in through auth.
var ErrNoAuth = errors.New("it doesn't sign in through auth.chrom.ar")

// Endpoints are the issuer's, from its OpenID metadata.
type Endpoints struct {
	Issuer, DeviceAuthorization, Token, Revocation string
}

// Metadata reads the issuer's endpoints. The issuer must be https
// (plain http only on this machine, for development) and the metadata
// must name it: anything else could hand the sign-in to another server.
func Metadata(ctx context.Context, h *http.Client, issuer string) (Endpoints, error) {
	issuer = strings.TrimRight(issuer, "/")
	if err := CheckHTTPS(issuer); err != nil {
		return Endpoints{}, err
	}
	u := issuer + "/.well-known/openid-configuration"
	var m struct {
		Issuer              string `json:"issuer"`
		DeviceAuthorization string `json:"device_authorization_endpoint"`
		Token               string `json:"token_endpoint"`
		Revocation          string `json:"revocation_endpoint"`
	}
	if err := getJSON(ctx, h, u, &m); err != nil {
		return Endpoints{}, err
	}
	if m.DeviceAuthorization == "" || m.Token == "" || m.Revocation == "" {
		return Endpoints{}, errMissingFields(u)
	}
	if strings.TrimRight(m.Issuer, "/") != issuer {
		return Endpoints{}, fmt.Errorf("%s says it is %q; refusing to sign in there", issuer, m.Issuer)
	}
	return Endpoints{Issuer: issuer, DeviceAuthorization: m.DeviceAuthorization, Token: m.Token, Revocation: m.Revocation}, nil
}

// CheckHTTPS refuses a URL that isn't https, except plain http on this
// machine, for development: a sign-in and the tokens it hands out can be
// used by whoever reads them on the way.
func CheckHTTPS(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%q isn't a URL", raw)
	}
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && isLoopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("%s must use https", raw)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Discover asks a product which issuer it trusts.
func Discover(ctx context.Context, h *http.Client, productURL string) (string, error) {
	u := strings.TrimRight(productURL, "/") + "/.well-known/chroma-auth"
	var d struct {
		Issuer string `json:"issuer"`
	}
	err := getJSON(ctx, h, u, &d)
	var e *oauthError
	if errors.As(err, &e) && e.Status == http.StatusNotFound {
		return "", fmt.Errorf("%s is too old for chroma: %w", productURL, ErrNoAuth)
	}
	if err != nil {
		return "", err
	}
	if d.Issuer == "" {
		return "", errMissingFields(u)
	}
	return strings.TrimRight(d.Issuer, "/"), nil
}
