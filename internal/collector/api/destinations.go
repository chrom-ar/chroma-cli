package api

import (
	"encoding/json"

	"github.com/chrom-ar/chroma-cli/internal/secret"
)

// Destination is where Collector posts what it tells people by email: a
// chat channel or a signed webhook.
type Destination struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// URL is masked for a chat app, whose URL lets anyone post to the
	// channel; a webhook's is whole.
	URL               string            `json:"url"`
	Kinds             []string          `json:"kinds"`
	ThreatFloor       string            `json:"threat_floor"`
	IssueFloor        string            `json:"issue_floor"`
	IssueEnvironments []string          `json:"issue_environments"` // nil: every environment but the quiet ones.
	Locale            string            `json:"locale"`
	Projects          json.RawMessage   `json:"projects"` // "all", the slugs picked, or null for a project's own.
	Status            DestinationStatus `json:"status"`
	LastSuccessAt     *string           `json:"last_success_at"`
	CreatedBy         *User             `json:"created_by"`
	CreatedAt         string            `json:"created_at"`
	// Only a webhook's, in the answers to create and rotate, once.
	Secret secret.Token `json:"secret"`
}

// DestinationStatus is ok, failing (since when, and the last error), or
// off: switched off after three days of failures.
type DestinationStatus struct {
	State string  `json:"state"`
	Error *string `json:"error"`
	Since *string `json:"since"`
}

// DestinationTest is whether a test message arrived, and why not.
type DestinationTest struct {
	Delivered bool    `json:"delivered"`
	Error     *string `json:"error"`
}
