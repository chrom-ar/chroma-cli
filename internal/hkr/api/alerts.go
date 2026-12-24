package api

// Alert is where HKr sends an alert when a scan confirms a finding: email
// to every admin, a signed webhook, Slack, or a request in the
// organization's Abu. Destination, Credential and
// SigningSecret show only their last six characters, except
// SigningSecret in full once, when a webhook is created.
type Alert struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"` // email, webhook, slack, abu.
	Name          string   `json:"name"`
	Enabled       bool     `json:"enabled"`
	Destination   string   `json:"destination"`
	SigningSecret string   `json:"signing_secret"`
	MinSeverity   string   `json:"min_severity"` // "" for every severity.
	DomainIDs     []string `json:"domain_ids"`   // Empty for every domain.
	CreatedAt     string   `json:"created_at"`

	// The rest is only for abu. State is ok, refused, terms_pending,
	// channel_gone or unreachable.
	Credential string `json:"credential"`
	Channel    string `json:"channel"`
	LiveScans  bool   `json:"live_scans"`
	State      string `json:"state"`
}

// Delivery is one alert sent, or being sent.
type Delivery struct {
	ID          string `json:"id"`
	AlertID     string `json:"alert_id"`
	AlertName   string `json:"alert_name"`
	Status      string `json:"status"` // pending, delivered, failed, skipped.
	Attempts    int    `json:"attempts"`
	LastError   string `json:"last_error"`
	DeliveredAt string `json:"delivered_at"`
	CreatedAt   string `json:"created_at"`
	Event       struct {
		Type    string `json:"type"`
		Finding struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Severity string `json:"severity"`
		} `json:"finding"`
	} `json:"event"`
}

// AlertsPath is the organization's alerts.
func AlertsPath(org string) string { return OrgPath(org) + "/alerts" }
