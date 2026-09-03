// Package query filters normalized fixtures for the CLI and,
// later, HTTP/API consumers (TODO §5). All range logic works on
// calendar days in the requested timezone; matches with unknown
// start time never match a date filter.
package query

import (
	"sort"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

// InRange returns matches whose known start falls within [start, end).
func InRange(matches []model.Match, start, end time.Time) []model.Match {
	var out []model.Match
	for _, m := range matches {
		if !m.HasKnownStartTime() {
			continue
		}
		t := *m.StartTime
		if !t.Before(start) && t.Before(end) {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].StartTime.Before(*out[j].StartTime)
	})
	return out
}

// DayWindow returns [start, end) UTC instants covering days calendar
// days in loc, starting at local midnight of now. days must be >= 1.
// --today equals days=1; --days 7 covers today plus six days.
func DayWindow(now time.Time, loc *time.Location, days int) (start, end time.Time) {
	if days < 1 {
		days = 1
	}
	midnight := localMidnight(now, loc)
	return midnight.UTC(), midnight.AddDate(0, 0, days).UTC()
}

// SingleDayWindow returns [start, end) UTC instants covering the single
// calendar day offset days after today in loc. --tomorrow is offset=1.
func SingleDayWindow(now time.Time, loc *time.Location, offset int) (start, end time.Time) {
	midnight := localMidnight(now, loc).AddDate(0, 0, offset)
	return midnight.UTC(), midnight.AddDate(0, 0, 1).UTC()
}

func localMidnight(now time.Time, loc *time.Location) time.Time {
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
}

// ForLeague returns matches belonging to the organization.
func ForLeague(matches []model.Match, league model.OrganizationID) []model.Match {
	var out []model.Match
	for _, m := range matches {
		if m.Organization == league {
			out = append(out, m)
		}
	}
	return out
}

// ForTeam returns matches involving teamName (normalized comparison).
func ForTeam(matches []model.Match, teamName string) []model.Match {
	want := model.NormalizeTeamName(teamName)
	var out []model.Match
	for _, m := range matches {
		if model.NormalizeTeamName(m.Home.Name) == want ||
			model.NormalizeTeamName(m.Away.Name) == want {
			out = append(out, m)
		}
	}
	return out
}

// NextForTeam returns the earliest scheduled match at or after now.
func NextForTeam(matches []model.Match, teamName string, now time.Time) *model.Match {
	var best *model.Match
	for _, m := range ForTeam(matches, teamName) {
		if !m.HasKnownStartTime() || m.StartTime.Before(now) {
			continue
		}
		if m.Status != model.StatusScheduled && m.Status != model.StatusUnknown {
			continue
		}
		c := m
		if best == nil || c.StartTime.Before(*best.StartTime) {
			best = &c
		}
	}
	return best
}
