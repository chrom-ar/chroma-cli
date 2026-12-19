package api

import "context"

// Overview is GET …/overview: the numbers the web app's Overview page
// shows. The daily series is left to --json.
type Overview struct {
	Period             int            `json:"period"`
	Since              string         `json:"since"`
	ConfirmedOpen      int            `json:"confirmed_open"`
	SeriousOpen        int            `json:"serious_open"`
	SeriousOpenAtStart int            `json:"serious_open_at_start"`
	LongestOpen        *LongestOpen   `json:"longest_open"`
	Risk               []DomainRisk   `json:"risk"`
	RiskDomains        int            `json:"risk_domains"`
	Closed             OverviewClosed `json:"closed"`
	MedianFixSeconds   *int64         `json:"median_fix_seconds"`
	Scans              ScanCounts     `json:"scans"`
	SpendUSD           *string        `json:"spend_usd"` // Absent for a token that can't read billing.
	HasDomains         bool           `json:"has_domains"`
}

// LongestOpen is the critical or high finding open longest.
type LongestOpen struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Days   int       `json:"days"`
	Domain DomainRef `json:"domain"`
}

// DomainRisk is a domain's open findings by severity.
type DomainRisk struct {
	Domain DomainRef      `json:"domain"`
	Counts SeverityCounts `json:"counts"`
	Total  int            `json:"total"`
}

// SeverityCounts is a count per severity.
type SeverityCounts struct {
	Critical      int `json:"critical"`
	High          int `json:"high"`
	Medium        int `json:"medium"`
	Low           int `json:"low"`
	Informational int `json:"informational"`
}

// OverviewClosed is what was fixed, by basis, or closed by a person in
// the period.
type OverviewClosed struct {
	Fixed         FixedCounts `json:"fixed"`
	Accepted      int         `json:"accepted"`
	FalsePositive int         `json:"false_positive"`
	Retired       int         `json:"retired"`
}

// FixedCounts is a count per fixed_basis.
type FixedCounts struct {
	Scan          int `json:"scan"`
	Evidence      int `json:"evidence"`
	HKrFix        int `json:"hkr_fix"`
	Suggestion    int `json:"suggestion"`
	NotReproduced int `json:"not_reproduced"`
}

// ScanCounts is the scans started in the period, and how many failed.
type ScanCounts struct {
	Total  int `json:"total"`
	Failed int `json:"failed"`
}

// Overview gets the organization's overview; period is "" for HKr's
// default.
func (c *Client) Overview(ctx context.Context, org, period string) (*Overview, []byte, error) {
	var o Overview
	raw, err := c.Get(ctx, OrgPath(org)+"/overview", Query{"period": period}, &o)
	if err != nil {
		return nil, nil, err
	}
	return &o, raw, nil
}
