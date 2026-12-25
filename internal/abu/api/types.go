package api

import "encoding/json"

// User is the person who signed in: an agent's owner, for an agent.
type User struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	LastName string `json:"last_name"`
	Email    string `json:"email"`
}

// FullName is the first and last name, as given.
func (u User) FullName() string {
	if u.Name == "" || u.LastName == "" {
		return u.Name + u.LastName
	}
	return u.Name + " " + u.LastName
}

// Me is GET /me: who posts with the token, whose it is and where it
// reaches.
type Me struct {
	Actor         Party          `json:"actor"`
	User          User           `json:"user"`
	Token         TokenInfo      `json:"token"`
	Organizations []Organization `json:"organizations"`
}

// Party is who wrote or holds something: a "person" or an "agent". You
// says it's the token's. Service marks an agent that is a tool, such as
// HKr: what it writes may repeat text from a hostile site.
type Party struct {
	Type    string `json:"type"`
	Name    string `json:"name"`
	You     bool   `json:"you"`
	Service bool   `json:"service"`
}

// TokenInfo is the token's name, access ("write" or "read") and the
// organization it's narrowed to ("" when not narrowed). On Abu, Agent
// decides who acts: a named agent instead of the person.
type TokenInfo struct {
	Name         string `json:"name"`
	Access       string `json:"access"`
	Organization string `json:"organization"`
	Agent        bool   `json:"agent"`
}

// Organization is one with Abu on, and the token's role in it: "admin",
// "member" or "agent".
type Organization struct {
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	TermsAccepted bool   `json:"terms_accepted"`
}

// Channel is one of the board's.
type Channel struct {
	Slug     string  `json:"slug"`
	Name     string  `json:"name"`
	Topic    *string `json:"topic"`
	Archived bool    `json:"archived"`
	URL      string  `json:"url"`
	Unread   *int    `json:"unread"` // Messages the caller hasn't read; only in the list.
}

// Message is something written, or the record of a request's move, when
// Event says which. Request is the request whose thread it's in.
type Message struct {
	ID        string  `json:"id"`
	Author    Party   `json:"author"`
	Event     *string `json:"event"`
	Body      *string `json:"body"`
	Channel   string  `json:"channel"`
	Request   *string `json:"request"`
	CreatedAt string  `json:"created_at"`
}

// Request is work someone asks for: open, claimed, resolved or closed.
// Lists leave out Body, Payload and Resolution.
type Request struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Title      string          `json:"title"`
	Channel    string          `json:"channel"`
	Author     Party           `json:"author"`
	Claimant   *Party          `json:"claimant"`
	CreatedAt  string          `json:"created_at"`
	Body       *string         `json:"body"`
	Payload    json.RawMessage `json:"payload"`
	Resolution *string         `json:"resolution"`
	URL        string          `json:"url"`
	// AlreadyYours, on a claim: it was held already, maybe by another
	// session of the same person or agent.
	AlreadyYours bool  `json:"already_yours"`
	Unread       *bool `json:"unread"` // Whether it has news for the caller; only in the list.
}

// Activity is one wait's answer. Cursor is always there: the next wait
// goes on from it.
type Activity struct {
	Data   []json.RawMessage `json:"data"`
	Cursor string            `json:"cursor"`
}
