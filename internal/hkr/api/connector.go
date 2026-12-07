package api

import "github.com/chrom-ar/chroma-cli/internal/secret"

// Connector is GET …/domains/:domain/connector: what a network's
// connector is, and what it reported it can reach.
type Connector struct {
	ID                 string         `json:"id"`
	Hostname           string         `json:"hostname"`
	Version            string         `json:"version"`
	Online             bool           `json:"online"`
	Host               *ConnectorHost `json:"host"` // nil until it first connects.
	EnrolledAt         string         `json:"enrolled_at"`
	LastSeenAt         string         `json:"last_seen_at"`
	RevokedAt          string         `json:"revoked_at"`
	ReportedBoundary   *Boundary      `json:"reported_boundary"` // nil until it first connects.
	BoundaryReportedAt string         `json:"boundary_reported_at"`
	// BoundaryMismatch is when the exclusions it was last given differ
	// from the network's: scans are refused until it reports again.
	BoundaryMismatch bool `json:"boundary_mismatch"`
	// Leftovers are scan toolboxes it couldn't remove from its machine,
	// oldest first; HKr retries them until they're gone.
	Leftovers []Leftover `json:"leftovers"`
}

// Leftover is a toolbox a connector couldn't remove, and its latest
// error ("offline" while the connector is away).
type Leftover struct {
	ContainerID string `json:"container_id"`
	RunID       string `json:"run_id"` // "" when no scan is known.
	Error       string `json:"error"`
	FailedAt    string `json:"failed_at"`
}

// ConnectorHost is the machine a connector runs on.
type ConnectorHost struct {
	Arch    string `json:"arch"`
	Runtime string `json:"runtime"` // docker, podman, or bundled when it runs the toolbox itself.
	Kernel  string `json:"kernel"`
}

// Boundary is what a connector found it can reach and enforces: the
// record of what the customer authorized.
type Boundary struct {
	Segments   []string    `json:"segments"`
	Excluded   []Exclusion `json:"excluded"`
	Interfaces []string    `json:"interfaces"`
	Requested  []string    `json:"requested"` // The network's exclusions, as it was last given them.
}

// Exclusion is a range the connector leaves out, and the hosts it found
// in it.
type Exclusion struct {
	Prefix string         `json:"prefix"`
	Hosts  []ExcludedHost `json:"hosts"`
}

// ExcludedHost is blocked by address and by every hardware address seen
// for it, unless it's the Gateway: the gateway's hardware address can't
// be refused, so that host is blocked by address only.
type ExcludedHost struct {
	IP      string   `json:"ip"`
	MACs    []string `json:"macs"`
	Gateway bool     `json:"gateway"`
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

// Frame is link-layer traffic the network's scans sent, or the connector
// kept off the network (Refused), counted per kind and target.
type Frame struct {
	ID              string `json:"id"`
	RunID           string `json:"run_id"`
	Kind            string `json:"kind"`   // arp_request, arp_reply, lldp, cdp, stp or other.
	Target          string `json:"target"` // The address asked about for ARP, else the destination hardware address.
	Ethertype       string `json:"ethertype"`
	Count           int    `json:"count"`
	FirstSeenAt     string `json:"first_seen_at"`
	LastSeenAt      string `json:"last_seen_at"`
	OutsideBoundary bool   `json:"outside_boundary"`
	Refused         bool   `json:"refused"`
}

// ConnectorTarget is a host the connector protected during a scan:
// paced (rate-limited to LimitPPS), halted (dropped for the rest of the
// scan, unless released) or ok after either.
type ConnectorTarget struct {
	RunID      string  `json:"run_id"`
	Address    string  `json:"address"`
	State      string  `json:"state"`
	Reason     string  `json:"reason"`
	BaselineMS int     `json:"baseline_ms"`
	CurrentMS  int     `json:"current_ms"`
	ErrorRate  float64 `json:"error_rate"`
	LimitPPS   int     `json:"limit_pps"`
	ChangedAt  string  `json:"changed_at"`
}
