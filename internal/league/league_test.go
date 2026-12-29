package league

import (
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

func TestSupportedHasAllLeagues(t *testing.T) {
	ls := Supported()
	if len(ls) != 7 {
		t.Fatalf("got %d leagues, want 7", len(ls))
	}
	nl, err := ByID(model.OrganizationNationsLeague)
	if err != nil {
		t.Fatal(err)
	}
	if nl.Name != "UEFA Nations League" || nl.Provider != "espn" || nl.SeasonSlug != "nations-league-2026" || nl.Season != "2026-2027" {
		t.Errorf("unexpected Nations League config: %+v", nl)
	}
	ucl, err := ByID(model.OrganizationChampionsLeague)
	if err != nil {
		t.Fatal(err)
	}
	if ucl.Name != "UEFA Champions League" || ucl.Season != "2026-2027" || ucl.SeasonSlug != "champions-league-2026" {
		t.Errorf("unexpected UCL config: %+v", ucl)
	}
	if ucl.FeedURL != "https://fixturedownload.com/feed/json/champions-league-2026" {
		t.Errorf("UCL feed: %q", ucl.FeedURL)
	}
	pl, err := ByID(model.OrganizationPremierLeague)
	if err != nil {
		t.Fatal(err)
	}
	if pl.SeasonSlug != "epl-2026" {
		t.Errorf("PL slug: %q", pl.SeasonSlug)
	}
	el, err := ByID(model.OrganizationEuropaLeague)
	if err != nil {
		t.Fatal(err)
	}
	if el.Name != "UEFA Europa League" || el.SeasonSlug != "europa-league-2026" || el.Season != "2026-2027" {
		t.Errorf("unexpected EL config: %+v", el)
	}
	if el.FeedURL != "https://fixturedownload.com/feed/json/europa-league-2026" {
		t.Errorf("EL feed: %q", el.FeedURL)
	}
	conf, err := ByID(model.OrganizationConferenceLeague)
	if err != nil {
		t.Fatal(err)
	}
	if conf.Name != "UEFA Conference League" || conf.SeasonSlug != "conference-league-2026" || conf.Season != "2026-2027" {
		t.Errorf("unexpected Conference config: %+v", conf)
	}
	if conf.FeedURL != "https://fixturedownload.com/feed/json/conference-league-2026" {
		t.Errorf("Conference feed: %q", conf.FeedURL)
	}
	sl, err := ByID(model.OrganizationSuperLig)
	if err != nil {
		t.Fatal(err)
	}
	if sl.Name != "Süper Lig" || sl.SeasonSlug != "super-lig-2026" || sl.Season != "2026-2027" {
		t.Errorf("unexpected Süper Lig config: %+v", sl)
	}
	if sl.FeedURL != "https://fixturedownload.com/feed/json/super-lig-2026" {
		t.Errorf("Süper Lig feed: %q", sl.FeedURL)
	}
	ll, err := ByID(model.OrganizationLaLiga)
	if err != nil {
		t.Fatal(err)
	}
	if ll.Name != "La Liga" || ll.SeasonSlug != "la-liga-2026" || ll.Season != "2026-2027" {
		t.Errorf("unexpected La Liga config: %+v", ll)
	}
	if ll.FeedURL != "https://fixturedownload.com/feed/json/la-liga-2026" {
		t.Errorf("La Liga feed: %q", ll.FeedURL)
	}
}

func TestByIDRejectsUnknown(t *testing.T) {
	if _, err := ByID("serie-a"); err == nil {
		t.Error("expected usage error for unknown league")
	}
}

func TestOrganizationsMatchesModel(t *testing.T) {
	orgs := Organizations()
	if len(orgs) != len(model.SupportedOrganizations()) {
		t.Errorf("registry/model org count mismatch: %d vs %d", len(orgs), len(model.SupportedOrganizations()))
	}
}
