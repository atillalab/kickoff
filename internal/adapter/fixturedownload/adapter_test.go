package fixturedownload

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

const sampleFeed = `[
  {"MatchNumber":1,"RoundNumber":1,"DateUtc":"2026-08-21 19:00:00Z","Location":"Emirates Stadium",
   "HomeTeam":"Arsenal","AwayTeam":"Coventry","Group":null,
   "HomeTeamScore":3,"AwayTeamScore":0,"Winner":"Arsenal"},
  {"MatchNumber":16,"RoundNumber":2,"DateUtc":"2026-08-30 13:00:00Z","Location":"Elland Road",
   "HomeTeam":"Leeds","AwayTeam":"Brentford","Group":null,
   "HomeTeamScore":1,"AwayTeamScore":1,"Winner":"Draw"},
  {"MatchNumber":27,"RoundNumber":3,"DateUtc":"2026-09-04 19:00:00Z","Location":"Portman Road",
   "HomeTeam":"Ipswich","AwayTeam":"Liverpool","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
]`

func TestParseRecordsMapping(t *testing.T) {
	matches, err := ParseRecords([]byte(sampleFeed), model.OrganizationPremierLeague, "epl-2026", "2026-2027")
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(matches) != 3 {
		t.Fatalf("got %d matches, want 3", len(matches))
	}
	done := matches[0]
	if done.Status != model.StatusCompleted {
		t.Errorf("completed status = %q, want completed", done.Status)
	}
	if !done.HasKnownStartTime() {
		t.Error("completed match should have known start")
	}
	if done.ID != "fixturedownload-epl-2026-1" || done.SourceID != "1" {
		t.Errorf("identity = %q/%q, want stable MatchNumber key", done.ID, done.SourceID)
	}
	draw := matches[1]
	if draw.Status != model.StatusCompleted {
		t.Errorf("draw status = %q, want completed", draw.Status)
	}
	future := matches[2]
	if future.Status != model.StatusScheduled {
		t.Errorf("future status = %q, want scheduled", future.Status)
	}
	if future.Home.ID != "ipswich" || future.Away.ID != "liverpool" {
		t.Errorf("normalized IDs = %q/%q", future.Home.ID, future.Away.ID)
	}
	for _, m := range matches {
		if err := m.Validate(); err != nil {
			t.Errorf("Validate(%s): %v", m.ID, err)
		}
	}
}

func TestParseRecordsIDStableAcrossReschedule(t *testing.T) {
	before := `[{"MatchNumber":27,"RoundNumber":3,"DateUtc":"2026-09-04 19:00:00Z","Location":"Portman Road","HomeTeam":"Ipswich","AwayTeam":"Liverpool","Group":null,"HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	after := `[{"MatchNumber":27,"RoundNumber":3,"DateUtc":"2026-09-06 15:00:00Z","Location":"Portman Road","HomeTeam":"Ipswich","AwayTeam":"Liverpool","Group":null,"HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	b, err := ParseRecords([]byte(before), model.OrganizationPremierLeague, "epl-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	a, err := ParseRecords([]byte(after), model.OrganizationPremierLeague, "epl-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	if b[0].ID != a[0].ID {
		t.Errorf("ID changed across reschedule: %q vs %q", b[0].ID, a[0].ID)
	}
	if !b[0].StartTime.Before(*a[0].StartTime) {
		t.Error("expected changed kickoff time with same ID")
	}
}

func TestParseRecordsUnknownTime(t *testing.T) {
	feed := `[{"MatchNumber":99,"RoundNumber":9,"DateUtc":"","Location":"TBD","HomeTeam":"Hull","AwayTeam":"Arsenal","Group":null,"HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	matches, err := ParseRecords([]byte(feed), model.OrganizationPremierLeague, "epl-2026", "2026-2027")
	if err != nil {
		t.Fatal(err)
	}
	if matches[0].HasKnownStartTime() {
		t.Error("empty DateUtc must yield unknown start time")
	}
	if matches[0].Status != model.StatusUnknown {
		t.Errorf("status = %q, want unknown", matches[0].Status)
	}
}

func TestParseRecordsRejectsBadJSON(t *testing.T) {
	if _, err := ParseRecords([]byte(`not json`), model.OrganizationPremierLeague, "epl-2026", "2026-2027"); err == nil {
		t.Error("expected error for malformed JSON")
	}
	if _, err := ParseRecords([]byte(`[]`), model.OrganizationPremierLeague, "epl-2026", "2026-2027"); err == nil {
		t.Error("expected error for empty list")
	}
	badDate := `[{"MatchNumber":1,"RoundNumber":1,"DateUtc":"tomorrow","HomeTeam":"A","AwayTeam":"B","HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}]`
	if _, err := ParseRecords([]byte(badDate), model.OrganizationPremierLeague, "epl-2026", "2026-2027"); err == nil {
		t.Error("expected error for invalid DateUtc")
	}
}

func TestFetchChecksStatusCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	defer srv.Close()
	a := New(Config{FeedURL: srv.URL, SeasonSlug: "epl-2026", Season: "2026-2027"})
	if _, err := a.Fetch(context.Background()); err == nil {
		t.Error("expected error on non-200 status")
	}
}

func TestFetchRoundTrip(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(sampleFeed))
	}))
	defer srv.Close()
	a := New(Config{FeedURL: srv.URL, SeasonSlug: "epl-2026", Season: "2026-2027"})
	if got := a.SourceURL(); got != srv.URL {
		t.Errorf("SourceURL = %q", got)
	}
	if got := a.OrganizationID(); got != model.OrganizationPremierLeague {
		t.Errorf("org = %q", got)
	}
	matches, err := a.Fetch(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 3 {
		t.Fatalf("got %d matches", len(matches))
	}
}
