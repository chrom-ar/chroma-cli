package api

// Action is what Collector asked a project's app to do: block an IP
// ("block_ip") or cut sessions ("cut_sessions").
type Action struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"`
	IP         *string `json:"ip"`
	User       *string `json:"user"`
	Account    *string `json:"account"`
	Active     bool    `json:"active"`
	ExpiresAt  *string `json:"expires_at"` // Null on a block that stands until undone.
	UndoneAt   *string `json:"undone_at"`
	Refused    int     `json:"refused"`
	PickedUpAt *string `json:"picked_up_at"`
	Webhook    Webhook `json:"webhook"`
	TakenBy    *User   `json:"taken_by"`
	CreatedAt  string  `json:"created_at"`
}

// Webhook is how telling the app about an action went: none, pending,
// delivered or failing (with Error).
type Webhook struct {
	State string  `json:"state"`
	Error *string `json:"error"`
}

// NeverBlock is an address or range Collector refuses to block.
type NeverBlock struct {
	ID        string  `json:"id"`
	CIDR      string  `json:"cidr"`
	Label     *string `json:"label"`
	CreatedAt string  `json:"created_at"`
}
