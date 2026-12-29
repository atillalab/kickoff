package fixturedownload

import (
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

const laLigaSampleFeed = `[
  {"MatchNumber":1,"RoundNumber":18,"DateUtc":"2027-01-03 15:15:00Z","Location":"X",
   "HomeTeam":"Real Madrid","AwayTeam":"Getafe CF","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""},
  {"MatchNumber":2,"RoundNumber":20,"DateUtc":"2027-01-17 00:00:00Z","Location":"X",
   "HomeTeam":"Málaga CF","AwayTeam":"Real Madrid","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
]`

func TestParseRecordsLaLigaMidnightIsUnknown(t *testing.T) {
	matches, err := ParseRecords([]byte(laLigaSampleFeed), model.OrganizationLaLiga, "la-liga-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("got %d matches, want 2", len(matches))
	}
	known, placeholder := matches[0], matches[1]
	if !known.HasKnownStartTime() || known.Status != model.StatusScheduled {
		t.Errorf("real kickoff lost: %+v", known)
	}
	if known.Organization != model.OrganizationLaLiga || known.ID != "fixturedownload-la-liga-2026-1" {
		t.Errorf("unexpected identity: %+v", known)
	}
	// 00:00:00Z is "kickoff not set", never a real 03:00 Istanbul start.
	if placeholder.StartTime != nil || placeholder.Status != model.StatusUnknown {
		t.Errorf("placeholder kept a time: %+v", placeholder)
	}
}
