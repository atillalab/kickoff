package espn

import (
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

func TestParseNationsLeagueScoreboard(t *testing.T) {
	data := []byte(`{"events":[{"id":"401999001","date":"2026-09-24T18:45:00Z","status":{"type":{"state":"pre","name":"STATUS_SCHEDULED","completed":false}},"competitions":[{"competitors":[{"homeAway":"home","team":{"displayName":"Portugal"}},{"homeAway":"away","team":{"displayName":"Wales"}}]}]},{"id":"401999002","date":"2026-09-26T18:45:00Z","status":{"type":{"state":"post","name":"STATUS_FINAL","completed":true}},"competitions":[{"competitors":[{"homeAway":"home","team":{"displayName":"Türkiye"}},{"homeAway":"away","team":{"displayName":"France"}}]}]}]}`)
	matches, err := Parse(data, model.OrganizationNationsLeague, "nations-league-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 {
		t.Fatalf("got %d matches, want 2", len(matches))
	}
	if matches[0].ID != "espn-nations-league-2026-401999001" || matches[0].Status != model.StatusScheduled {
		t.Errorf("first match: %+v", matches[0])
	}
	if matches[0].Home.ID != "portugal" || matches[0].Away.ID != "wales" {
		t.Errorf("teams: %+v", matches[0])
	}
	if matches[0].StartTime == nil || matches[0].StartTime.Minute() != 45 {
		t.Errorf("seconds-free ESPN date was not parsed: %v", matches[0].StartTime)
	}
	if matches[1].Status != model.StatusCompleted {
		t.Errorf("final status = %q", matches[1].Status)
	}
	for _, m := range matches {
		if err := m.Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestParseRejectsEmptyEvents(t *testing.T) {
	if _, err := Parse([]byte(`{"events":[]}`), model.OrganizationNationsLeague, "nations-league-2026", "2026-2027"); err == nil {
		t.Fatal("expected empty event error")
	}
}
