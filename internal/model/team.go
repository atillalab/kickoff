package model

import "strings"

// Team is a normalized participant in a Match.
type Team struct {
	// ID is the normalized key used for query matching.
	// Derived from the name via NormalizeTeamName unless the
	// source provides a stable upstream ID (TODO §2).
	ID string `json:"id"`
	// Name is the display name as reported by the source.
	Name string `json:"name"`
}

// NewTeam builds a Team with a normalized ID from a display name.
func NewTeam(displayName string) Team {
	return Team{ID: NormalizeTeamName(displayName), Name: displayName}
}

// NormalizeTeamName maps display variants to one comparable key so
// queries match consistently (TODO §2: "Arsenal" == " arsenal ").
func NormalizeTeamName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// EqualTeam reports whether two teams refer to the same side.
func EqualTeam(a, b Team) bool {
	if a.ID != "" && b.ID != "" {
		return a.ID == b.ID
	}
	return NormalizeTeamName(a.Name) == NormalizeTeamName(b.Name)
}
