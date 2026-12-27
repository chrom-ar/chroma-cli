package api

import "encoding/json"

// Incident is detections that look like one attack. The list has only
// its first fields; what comes after StillGoing is one incident's.
type Incident struct {
	ID              string   `json:"id"`
	Number          int      `json:"number"` // What people call it by: Incident #12.
	Status          string   `json:"status"` // suggested, open, closed or dismissed.
	Severity        string   `json:"severity"`
	Subjects        []string `json:"subjects"` // The first three at most.
	DetectionsCount int      `json:"detections_count"`
	GotIn           *GotIn   `json:"got_in"`
	// GotInState is in, none, shared_address or unavailable; "" from a
	// Collector that doesn't send it yet.
	GotInState string `json:"got_in_state"`
	Assignee   *User  `json:"assignee"`
	LastSeenAt string `json:"last_seen_at"`
	URL        string `json:"url"`

	StillGoing      *StillGoing `json:"still_going"`
	ClosedAt        *string     `json:"closed_at"`
	ClosedBy        *User       `json:"closed_by"`
	DismissedBefore *struct {
		At    string `json:"at"`
		Count int    `json:"count"`
	} `json:"dismissed_before"`
	AlsoOpen   []Detection `json:"also_open"` // Linked to it, not in it.
	Story      Part        `json:"story"`
	Detections Part        `json:"detections"`
	Notes      Part        `json:"notes"`
}

// Part is one of an incident's lists: its first page, and where the rest is.
type Part struct {
	Data       []json.RawMessage `json:"data"`
	NextCursor *string           `json:"next_cursor"`
}

// GotIn is the first sign-in that worked, and how many failed before it.
type GotIn struct {
	At       string  `json:"at"`
	IP       *string `json:"ip"`
	Account  *string `json:"account"`
	Failures int     `json:"failures"`
}

// StillGoing is whether the attack goes on: going, blocked, stopped,
// quiet or unavailable. At is its newest record, nil for the last two.
type StillGoing struct {
	State string  `json:"state"`
	At    *string `json:"at"`
}

// Seen is a subject of an incident, with the rules that caught it.
type Seen struct {
	Subject     map[string]any `json:"subject"`
	Rules       []string       `json:"rules"`
	FirstSeenAt string         `json:"first_seen_at"`
}

// Note is what someone wrote on an incident; Author is nil if their
// account is gone.
type Note struct {
	ID     string `json:"id"`
	Body   string `json:"body"`
	Author *User  `json:"author"`
	At     string `json:"at"`
}
