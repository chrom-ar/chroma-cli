package api

import (
	"context"
	"net/http"
	"net/url"
)

// Seg escapes one path segment: a slug, an id.
func Seg(s string) string { return url.PathEscape(s) }

// OrgPath is /orgs/:org.
func OrgPath(org string) string { return "/orgs/" + Seg(org) }

// ChannelPath is /orgs/:org/channels/:channel.
func ChannelPath(org, channel string) string { return OrgPath(org) + "/channels/" + Seg(channel) }

// RequestPath is /orgs/:org/requests/:id.
func RequestPath(org, id string) string { return OrgPath(org) + "/requests/" + Seg(id) }

// Me is GET /me.
func (c *Client) Me(ctx context.Context) (*Me, []byte, error) {
	var me Me
	raw, err := c.Get(ctx, "/me", nil, &me)
	if err != nil {
		return nil, nil, err
	}
	return &me, raw, nil
}

// RevokeToken is DELETE /me/token: the token making the call.
func (c *Client) RevokeToken(ctx context.Context) error {
	_, err := c.Send(ctx, http.MethodDelete, "/me/token", nil, nil, nil)
	return err
}
