package api

import "github.com/chrom-ar/chroma-cli/internal/secret"

// Source is an identity provider (Auth0, Okta) or an AWS account that
// posts a project's sign-ins, account changes and cloud changes to URL.
type Source struct {
	ID          string   `json:"id"`
	Provider    string   `json:"provider"`
	Name        string   `json:"name"`
	Environment string   `json:"environment"`
	Hint        string   `json:"hint"`
	URL         string   `json:"url"`
	LastEventAt *string  `json:"last_event_at"`
	Refused     *Refusal `json:"refused"` // What was refused since the last event stored, or nil.
	CreatedBy   *User    `json:"created_by"`
	CreatedAt   string   `json:"created_at"`
	// Regions are AWS's that report, whether or not an event came from them.
	Regions []SourceRegion `json:"regions"`
	// LeftOutToday is how many firewall events were too many to keep since
	// midnight UTC: the whole project's, the same on each of its firewalls.
	// Nil for other providers.
	LeftOutToday *int `json:"left_out_today"`
	// Only in the answers to create and rotate, once.
	Secret secret.Token `json:"secret"`
}

// SourceRegion is an AWS region that reports. Quiet is one that stopped.
type SourceRegion struct {
	Region     string  `json:"region"`
	LastSeenAt *string `json:"last_seen_at"`
	Quiet      bool    `json:"quiet"`
}

// Refusal counts a source's refused events: unauthorized, invalid,
// rejected, over_budget or over_ceiling.
type Refusal struct {
	Count  int    `json:"count"`
	Reason string `json:"reason"`
	At     string `json:"at"`
}
