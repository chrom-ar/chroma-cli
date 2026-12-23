package api

// Permissions is the level in each area: {"issues": "change"}.
type Permissions map[string]string

// Role is what the people who have it may do. Key is owner, admin or
// member for a starting role, whatever its name is now.
type Role struct {
	ID          string      `json:"id"`
	Key         *string     `json:"key"`
	Name        string      `json:"name"`
	Description *string     `json:"description"`
	Holders     int         `json:"holders"`
	Permissions Permissions `json:"permissions"`
}
