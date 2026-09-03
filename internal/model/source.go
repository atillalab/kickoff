package model

import "time"

// SourceState tracks where data came from and how fresh it is (TODO §2).
// Stored alongside the cached matches so output can report provenance
// and staleness (TODO §4, §6).
type SourceState struct {
	// SourceURL is the exact upstream address last attempted.
	SourceURL string `json:"sourceUrl"`
	// Organization and Season scope the cached payload.
	Organization OrganizationID `json:"organization"`
	Season       string         `json:"season,omitempty"`

	// LastSuccessfulCheck is the last time the cache was refreshed.
	// Nil means no successful sync has happened yet.
	LastSuccessfulCheck *time.Time `json:"lastSuccessfulCheck,omitempty"`
	// LastAttemptAt is the last sync attempt, successful or not.
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitempty"`
	// LastAttemptError is "" on success, otherwise the failure reason.
	LastAttemptError string `json:"lastAttemptError,omitempty"`
}

// Succeeded reports whether the last attempt refreshed the cache.
func (s SourceState) Succeeded() bool {
	return s.LastAttemptError == "" && s.LastSuccessfulCheck != nil
}

// AgeSinceSuccess returns time elapsed since the last good sync,
// or -1 when there has never been one (=> "no data", TODO §4).
func AgeSinceSuccess(s SourceState, now time.Time) time.Duration {
	if s.LastSuccessfulCheck == nil {
		return -1
	}
	return now.Sub(*s.LastSuccessfulCheck)
}
