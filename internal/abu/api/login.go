package api

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// Grant is the answer to POST /login/exchange: Abu's own token and whose
// it is.
type Grant struct {
	Token secret.Token
	User  User
}

// UnmarshalJSON reads the token into a Token.
func (g *Grant) UnmarshalJSON(b []byte) error {
	var raw struct {
		Token string `json:"access_token"`
		User  User   `json:"user"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*g = Grant{secret.Token(raw.Token), raw.User}
	return nil
}

// Exchange trades auth's access token for an Abu token (RFC 8693, POST
// /login/exchange). Each access token trades once, so the client must
// not retry it: make it with NoRetry. org, when set, is where an agent
// acts; a refusal that asks for it (organization_required) leaves access
// unspent.
func (c *Client) Exchange(ctx context.Context, access secret.Token, org string) (*Grant, error) {
	body := map[string]string{ //nolint:gosec // G101: OAuth's URNs, not credentials.
		"grant_type":         "urn:ietf:params:oauth:grant-type:token-exchange",
		"subject_token":      access.Reveal(),
		"subject_token_type": "urn:ietf:params:oauth:token-type:access_token",
	}
	if org != "" {
		body["organization"] = org
	}
	var g Grant
	if _, err := c.Send(ctx, http.MethodPost, "/login/exchange", nil, body, &g); err != nil {
		return nil, err
	}
	if g.Token == "" {
		return nil, &Error{Status: http.StatusOK, Code: "http_error", Message: "Abu's sign-in answer has no token; is this an Abu URL?"}
	}
	return &g, nil
}
