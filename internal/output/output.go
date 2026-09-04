// Package output renders human tables and the stable agent JSON
// envelope (TODO §6). In --json mode stdout carries only the JSON
// document; every diagnostic goes to stderr.
package output

import (
	"fmt"
	"strings"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

// SchemaVersion versions the --json envelope. Bump only with a
// documented breaking change (TODO §6).
const SchemaVersion = 1

// Filters records the query parameters applied to Matches.
type Filters struct {
	League   string `json:"league"`
	Timezone string `json:"timezone,omitempty"`
	Days     *int   `json:"days,omitempty"`
	Team     string `json:"team,omitempty"`
	// Tomorrow marks a --tomorrow query (single day after today);
	// Days is 1 in that case.
	Tomorrow bool `json:"tomorrow,omitempty"`
}

// SourceInfo reports provenance for agent consumers.
type SourceInfo struct {
	URL                 string     `json:"url"`
	Season              string     `json:"season,omitempty"`
	LastSuccessfulCheck *time.Time `json:"lastSuccessfulCheck,omitempty"`
	LastAttemptAt       *time.Time `json:"lastAttemptAt,omitempty"`
	LastAttemptError    string     `json:"lastAttemptError,omitempty"`
}

// Freshness tells agents whether data is missing, fresh or stale.
type Freshness struct {
	HasCache   bool   `json:"hasCache"`
	AgeSeconds *int64 `json:"ageSeconds,omitempty"`
	Stale      bool   `json:"stale"`
}

// Envelope is the top-level --json document for query commands.
type Envelope struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Command       string               `json:"command"`
	Matches       []model.Match        `json:"matches"`
	Filters       Filters              `json:"filters"`
	Timezone      string               `json:"timezone,omitempty"`
	Source        SourceInfo           `json:"source"`
	Freshness     Freshness            `json:"freshness"`
	Organizations []model.Organization `json:"organizations,omitempty"`
	GeneratedAt   time.Time            `json:"generatedAt"`
}

// LeaguesEnvelope is the --json document for `kickoff leagues`.
type LeaguesEnvelope struct {
	SchemaVersion int                  `json:"schemaVersion"`
	Command       string               `json:"command"`
	Organizations []model.Organization `json:"organizations"`
	GeneratedAt   time.Time            `json:"generatedAt"`
}

// Table renders matches for humans. Times are shown in loc; unknown
// kickoffs show "TBD". An empty list yields a one-line summary.
func Table(matches []model.Match, loc *time.Location) string {
	if len(matches) == 0 {
		return "No matches found.\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-16s  %-20s  %-20s  %s\n", "DATE", "HOME", "AWAY", "STATUS")
	for _, m := range matches {
		date := "TBD"
		if m.HasKnownStartTime() {
			date = m.StartTime.In(loc).Format("Jan 02 15:04")
		}
		fmt.Fprintf(&b, "%-16s  %-20s  %-20s  %s\n",
			date, truncate(m.Home.Name, 20), truncate(m.Away.Name, 20), m.Status)
	}
	return b.String()
}

// TableWithLeague renders matches from several leagues for humans,
// adding a LEAGUE column that carries the organization id. Times are
// shown in loc; unknown kickoffs show "TBD".
func TableWithLeague(matches []model.Match, loc *time.Location) string {
	if len(matches) == 0 {
		return "No matches found.\n"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%-16s  %-18s  %-20s  %-20s  %s\n", "DATE", "LEAGUE", "HOME", "AWAY", "STATUS")
	for _, m := range matches {
		date := "TBD"
		if m.HasKnownStartTime() {
			date = m.StartTime.In(loc).Format("Jan 02 15:04")
		}
		fmt.Fprintf(&b, "%-16s  %-18s  %-20s  %-20s  %s\n",
			date, truncate(string(m.Organization), 18), truncate(m.Home.Name, 20), truncate(m.Away.Name, 20), m.Status)
	}
	return b.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
