package fixturedownload

import (
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

const uclSampleFeed = `[
  {"MatchNumber":83,"RoundNumber":1,"DateUtc":"2026-09-09 19:00:00Z","Location":"Estádio José Alvalade",
   "HomeTeam":"Sporting CP","AwayTeam":"Galatasaray","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""},
  {"MatchNumber":118,"RoundNumber":3,"DateUtc":"2026-10-21 16:45:00Z","Location":"Stade Pierre Mauroy",
   "HomeTeam":"Lille","AwayTeam":"Galatasaray","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
]`

func TestParseRecordsChampionsLeague(t *testing.T) {
	matches, err := ParseRecords([]byte(uclSampleFeed), model.OrganizationChampionsLeague, "champions-league-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(matches) != 2 {
		t.Fatalf("got %d matches, want 2", len(matches))
	}
	m := matches[0]
	if m.Organization != model.OrganizationChampionsLeague {
		t.Errorf("org = %q, want champions-league", m.Organization)
	}
	if m.Season != "2026-2027" {
		t.Errorf("season = %q", m.Season)
	}
	if m.Status != model.StatusScheduled {
		t.Errorf("status = %q, want scheduled (null scores are not 0-0)", m.Status)
	}
	if m.Home.ID != "sporting cp" || m.Away.ID != "galatasaray" {
		t.Errorf("team IDs = %q/%q", m.Home.ID, m.Away.ID)
	}
	// 16:45 kickoff parses with the shared UTC layout.
	late := matches[1]
	if !late.HasKnownStartTime() || late.StartTime.Hour() != 16 || late.StartTime.Minute() != 45 {
		t.Errorf("16:45 kickoff not parsed: %v", late.StartTime)
	}
	for _, mm := range matches {
		if err := mm.Validate(); err != nil {
			t.Errorf("Validate(%s): %v", mm.ID, err)
		}
	}
}

func TestIDsDoNotCollideAcrossFeeds(t *testing.T) {
	// Both feeds number matches from 1; the season slug in the ID
	// keeps identical MatchNumbers apart.
	feed := `[{"MatchNumber":1,"RoundNumber":1,"DateUtc":"2026-09-08 16:45:00Z","Location":"X","HomeTeam":"A","AwayTeam":"B","Group":null,"HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	pl, err := ParseRecords([]byte(feed), model.OrganizationPremierLeague, "epl-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	ucl, err := ParseRecords([]byte(feed), model.OrganizationChampionsLeague, "champions-league-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	if pl[0].ID == ucl[0].ID {
		t.Errorf("ID collision across feeds: %q", pl[0].ID)
	}
	if pl[0].Organization == ucl[0].Organization {
		t.Error("organizations must differ")
	}
}

func TestParseRecordsEuropaLeague(t *testing.T) {
	feed := `[{"MatchNumber":73,"RoundNumber":1,"DateUtc":"2026-09-16 16:45:00Z","Location":"GSP",
   "HomeTeam":"Omonia","AwayTeam":"Celta","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	matches, err := ParseRecords([]byte(feed), model.OrganizationEuropaLeague, "europa-league-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	m := matches[0]
	if m.Organization != model.OrganizationEuropaLeague {
		t.Errorf("org = %q", m.Organization)
	}
	if m.ID != "fixturedownload-europa-league-2026-73" {
		t.Errorf("id = %q", m.ID)
	}
	if m.Status != model.StatusScheduled {
		t.Errorf("status = %q, want scheduled", m.Status)
	}
}

func TestParseRecordsConferenceLeague(t *testing.T) {
	feed := `[{"MatchNumber":55,"RoundNumber":1,"DateUtc":"2026-10-15 16:45:00Z","Location":"KAA Gent Arena",
   "HomeTeam":"Gent","AwayTeam":"Aarhus","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	matches, err := ParseRecords([]byte(feed), model.OrganizationConferenceLeague, "conference-league-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	m := matches[0]
	if m.Organization != model.OrganizationConferenceLeague {
		t.Errorf("org = %q", m.Organization)
	}
	if m.ID != "fixturedownload-conference-league-2026-55" {
		t.Errorf("id = %q", m.ID)
	}
	if m.Status != model.StatusScheduled {
		t.Errorf("status = %q, want scheduled", m.Status)
	}
}

func TestParseRecordsSuperLig(t *testing.T) {
	feed := `[
  {"MatchNumber":7,"RoundNumber":1,"DateUtc":"2026-08-14 18:30:00Z","Location":"Ali Sami Yen Spor Kompleksi",
   "HomeTeam":"Galatasaray","AwayTeam":"Çorum","Group":null,
   "HomeTeamScore":2,"AwayTeamScore":2,"Winner":"Draw"},
  {"MatchNumber":28,"RoundNumber":4,"DateUtc":"2026-09-05 18:00:00Z","Location":"Şükrü Saracoğlu",
   "HomeTeam":"Fenerbahçe","AwayTeam":"Trabzonspor","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
]`
	matches, err := ParseRecords([]byte(feed), model.OrganizationSuperLig, "super-lig-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if matches[0].Status != model.StatusCompleted {
		t.Errorf("draw status = %q, want completed", matches[0].Status)
	}
	if matches[0].Organization != model.OrganizationSuperLig || matches[0].ID != "fixturedownload-super-lig-2026-7" {
		t.Errorf("identity: %+v", matches[0])
	}
	if matches[1].Status != model.StatusScheduled {
		t.Errorf("future status = %q, want scheduled", matches[1].Status)
	}
	if matches[1].Away.ID != "trabzonspor" {
		t.Errorf("away ID = %q", matches[1].Away.ID)
	}
}

func TestNewDefaultsToPremierLeague(t *testing.T) {
	a := New(Config{})
	if a.OrganizationID() != model.OrganizationPremierLeague {
		t.Errorf("default org = %q", a.OrganizationID())
	}
	if a.SourceURL() != DefaultFeedURL {
		t.Errorf("default URL = %q", a.SourceURL())
	}
	ucl := New(Config{
		Organization: model.OrganizationChampionsLeague,
		FeedURL:      "https://fixturedownload.com/feed/json/champions-league-2026",
		SeasonSlug:   "champions-league-2026",
		Season:       "2026-2027",
	})
	if ucl.OrganizationID() != model.OrganizationChampionsLeague {
		t.Errorf("org = %q", ucl.OrganizationID())
	}
}
