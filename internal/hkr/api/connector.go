package api

import "github.com/chrom-ar/chroma-cli/internal/secret"

// Connector is GET …/domains/:domain/connector: what a network's
// connector is, and what it reported it can reach.
type Connector struct {
	ID                 string    `json:"id"`
	Hostname           string    `json:"hostname"`
	Version            string    `json:"version"`
	Online             bool      `json:"online"`
	EnrolledAt         string    `json:"enrolled_at"`
	LastSeenAt         string    `json:"last_seen_at"`
	RevokedAt          string    `json:"revoked_at"`
	ReportedBoundary   *Boundary `json:"reported_boundary"` // nil until it first connects.
	BoundaryReportedAt string    `json:"boundary_reported_at"`
}

// Boundary is what a connector found it can reach and enforces: the
// record of what the customer authorized.
type Boundary struct {
	Segments   []string `json:"segments"`
	Excluded   []string `json:"excluded"`
	Interfaces []string `json:"interfaces"`
}

// Enrollment is a connector's one-time token, valid for an hour on one
// machine, and the command that uses it. HKr shows it only once; both
// redact themselves unless revealed on purpose.
type Enrollment struct {
	Token     secret.Token `json:"token"`
	Command   secret.Token `json:"command"`
	ExpiresAt string       `json:"expires_at"`
}

// ConnectorPath is …/domains/:domain/connector.
func ConnectorPath(org, domain string) string { return DomainPath(org, domain) + "/connector" }

// NetworksPath is /orgs/:org/networks.
func NetworksPath(org string) string { return OrgPath(org) + "/networks" }

// ConnectorRequest is a call HKr made to a network's connector: the
// audit of what it was asked to do there.
type ConnectorRequest struct {
	ID          string `json:"id"`
	Op          string `json:"op"`
	RunID       string `json:"run_id"`
	ContainerID string `json:"container_id"`
	StartedAt   string `json:"started_at"`
	DurationMS  int64  `json:"duration_ms"`
	Outcome     string `json:"outcome"` // ok, error, cancelled or disconnected.
	Error       string `json:"error"`
}
