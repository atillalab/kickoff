package league

import (
	"testing"

	"github.com/atillalab/kickoff/internal/model"
)

func TestSupportedHasBothLeagues(t *testing.T) {
	ls := Supported()
	if len(ls) != 2 {
		t.Fatalf("got %d leagues, want 2", len(ls))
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
}

func TestByIDRejectsUnknown(t *testing.T) {
	if _, err := ByID("super-lig"); err == nil {
		t.Error("expected usage error for unknown league")
	}
}

func TestOrganizationsMatchesModel(t *testing.T) {
	orgs := Organizations()
	if len(orgs) != len(model.SupportedOrganizations()) {
		t.Errorf("registry/model org count mismatch: %d vs %d", len(orgs), len(model.SupportedOrganizations()))
	}
}
