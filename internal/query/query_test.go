package query

import (
	"testing"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

func mkMatch(home, away, utc string, status model.MatchStatus) model.Match {
	var st *time.Time
	if utc != "" {
		t, err := time.Parse(time.RFC3339, utc)
		if err != nil {
			panic(err)
		}
		st = &t
	}
	return model.Match{
		ID: home + "-v-" + away + "-" + utc, SourceID: "x",
		Organization: model.OrganizationPremierLeague, Season: "2026-2027",
		Home: model.NewTeam(home), Away: model.NewTeam(away),
		StartTime: st, Status: status,
	}
}

func TestDayWindowTodayIstanbul(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Skip("tzdata missing")
	}
	// 2026-09-04 00:30 +03:00 == 2026-09-03 21:30Z: local day is Sep 4.
	now := time.Date(2026, 9, 4, 0, 30, 0, 0, loc)
	start, end := DayWindow(now, loc, 1)
	wantStart := time.Date(2026, 9, 3, 21, 0, 0, 0, time.UTC)
	if !start.Equal(wantStart) || !end.Equal(wantStart.Add(24*time.Hour)) {
		t.Errorf("window = %v..%v, want %v..+24h", start, end, wantStart)
	}
}

func TestSingleDayWindowTomorrow(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Skip("tzdata missing")
	}
	// 2026-09-04 15:00 +03:00; tomorrow is Sep 5 local.
	now := time.Date(2026, 9, 4, 15, 0, 0, 0, loc)
	start, end := SingleDayWindow(now, loc, 1)
	wantStart := time.Date(2026, 9, 4, 21, 0, 0, 0, time.UTC)
	if !start.Equal(wantStart) || !end.Equal(wantStart.Add(24*time.Hour)) {
		t.Errorf("tomorrow window = %v..%v, want %v..+24h", start, end, wantStart)
	}
	// Consistency: offset 0 equals DayWindow(..., 1).
	s0, e0 := SingleDayWindow(now, loc, 0)
	s1, e1 := DayWindow(now, loc, 1)
	if !s0.Equal(s1) || !e0.Equal(e1) {
		t.Errorf("offset 0 (%v..%v) != today (%v..%v)", s0, e0, s1, e1)
	}
}

func TestInRangeExcludesUnknownTime(t *testing.T) {
	start := time.Date(2026, 9, 4, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	matches := []model.Match{
		mkMatch("Arsenal", "Chelsea", "2026-09-04T16:00:00Z", model.StatusScheduled),
		mkMatch("Hull", "Arsenal", "", model.StatusUnknown),
		mkMatch("Leeds", "Hull", "2026-09-05T16:00:00Z", model.StatusScheduled),
	}
	got := InRange(matches, start, end)
	if len(got) != 1 || got[0].Home.Name != "Arsenal" {
		t.Errorf("got %d matches, want 1 Arsenal home game", len(got))
	}
}

func TestEmptyList(t *testing.T) {
	start := time.Now().UTC()
	if got := InRange(nil, start, start.Add(24*time.Hour)); len(got) != 0 {
		t.Errorf("empty input must yield empty output, got %d", len(got))
	}
	if got := ForTeam(nil, "Arsenal"); len(got) != 0 {
		t.Error("ForTeam on empty must be empty")
	}
	if got := NextForTeam(nil, "Arsenal", start); got != nil {
		t.Error("NextForTeam on empty must be nil")
	}
}

func TestNextForTeamSkipsPastAndCompleted(t *testing.T) {
	now := time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC)
	matches := []model.Match{
		mkMatch("Arsenal", "Chelsea", "2026-09-01T16:00:00Z", model.StatusCompleted),
		mkMatch("Arsenal", "Hull", "2026-09-06T16:00:00Z", model.StatusScheduled),
		mkMatch("Leeds", "Arsenal", "2026-09-05T16:00:00Z", model.StatusScheduled),
	}
	next := NextForTeam(matches, "arsenal ", now)
	if next == nil || next.Away.Name != "Arsenal" {
		t.Fatalf("wrong next: %+v", next)
	}
	if next.StartTime.Format(time.RFC3339) != "2026-09-05T16:00:00Z" {
		t.Errorf("next time = %v", next.StartTime)
	}
}
