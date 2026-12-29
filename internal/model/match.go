// Package model defines source-independent fixture types.
//
// Design notes (TODO §2):
//   - Never fabricate information missing from the source: unknown
//     kickoff time is nil, unknown status is StatusUnknown.
//   - Identity: ID is the stable internal key; SourceID is the raw
//     source key. Time changes must not create duplicates — adapters
//     must keep ID stable across reschedules (TODO §3).
package model

import "time"

// OrganizationID identifies a league/competition, e.g. "premier-league".
type OrganizationID string

const (
	// OrganizationPremierLeague is the English Premier League.
	OrganizationPremierLeague OrganizationID = "premier-league"
	// OrganizationChampionsLeague is the UEFA Champions League.
	OrganizationChampionsLeague OrganizationID = "champions-league"
	// OrganizationEuropaLeague is the UEFA Europa League.
	OrganizationEuropaLeague OrganizationID = "europa-league"
	// OrganizationConferenceLeague is the UEFA Conference League.
	OrganizationConferenceLeague OrganizationID = "conference-league"
	// OrganizationSuperLig is the Turkish Süper Lig.
	OrganizationSuperLig OrganizationID = "super-lig"
	// OrganizationNationsLeague is the UEFA Nations League.
	OrganizationNationsLeague OrganizationID = "nations-league"
	// OrganizationLaLiga is the Spanish La Liga.
	OrganizationLaLiga OrganizationID = "la-liga"

	// DefaultOrganization is the fallback for the few commands that
	// still default to one league (calendar); matches/next/sync
	// default to all leagues when --league is omitted.
	DefaultOrganization = OrganizationPremierLeague

	// DefaultTimezone is used when --timezone is omitted.
	// --days N covers N calendar days in this zone, today included.
	DefaultTimezone = "Europe/Istanbul"
)

// Organization describes a supported competition.
type Organization struct {
	ID              OrganizationID `json:"id"`
	Name            string         `json:"name"`
	DefaultTimezone string         `json:"defaultTimezone,omitempty"`
}

// SupportedOrganizations lists orgs queryable in this build.
// Display names live here; feed addresses and season slugs live in
// internal/league so each source URL is configured exactly once.
func SupportedOrganizations() []Organization {
	return []Organization{
		{ID: OrganizationPremierLeague, Name: "Premier League", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationChampionsLeague, Name: "UEFA Champions League", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationEuropaLeague, Name: "UEFA Europa League", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationConferenceLeague, Name: "UEFA Conference League", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationSuperLig, Name: "Süper Lig", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationNationsLeague, Name: "UEFA Nations League", DefaultTimezone: DefaultTimezone},
		{ID: OrganizationLaLiga, Name: "La Liga", DefaultTimezone: DefaultTimezone},
	}
}

// MatchStatus is the lifecycle state of a match as reported by the source.
type MatchStatus string

const (
	StatusScheduled MatchStatus = "scheduled"
	StatusPostponed MatchStatus = "postponed"
	StatusCancelled MatchStatus = "cancelled"
	StatusCompleted MatchStatus = "completed"
	// StatusUnknown means the source did not report a usable status.
	StatusUnknown MatchStatus = "unknown"
)

// Match is a normalized fixture shared by all adapters.
type Match struct {
	// ID is the stable internal identity, preserved across time changes.
	ID string `json:"id"`
	// SourceID is the raw key assigned by the upstream source.
	SourceID string `json:"sourceId"`
	// Organization is the league, e.g. "premier-league".
	Organization OrganizationID `json:"organization"`
	// Season is the upstream season label, e.g. "2026-2027".
	Season string `json:"season"`

	Home Team `json:"home"`
	Away Team `json:"away"`

	// StartTime is the kickoff instant. Nil means the source did not
	// provide a determinate start — never substitute midnight or now.
	StartTime *time.Time `json:"startTime,omitempty"`

	// Status is StatusUnknown when the source gives no usable state.
	Status MatchStatus `json:"status"`
}

// HasKnownStartTime reports whether a determinate kickoff is present.
func (m Match) HasKnownStartTime() bool {
	return m.StartTime != nil && !m.StartTime.IsZero()
}

// Validate checks required identity fields without filling gaps.
func (m Match) Validate() error {
	if m.ID == "" {
		return errorString("model: match ID is empty")
	}
	if m.SourceID == "" {
		return errorString("model: source ID is empty")
	}
	if m.Organization == "" {
		return errorString("model: organization is empty")
	}
	if m.Home.Name == "" || m.Away.Name == "" {
		return errorString("model: home/away team name is empty")
	}
	return nil
}

type errorString string

func (e errorString) Error() string { return string(e) }
