// Package league is the single registry mapping CLI organization IDs
// to their upstream feed addresses and season labels. Adapter parsing
// code is shared (all fixturedownload.com season feeds use one schema);
// only these addresses differ per organization/season, so they must not
// be hard-coded anywhere else.
package league

import (
	"fmt"
	"sort"
	"strings"

	"github.com/atillalab/kickoff/internal/model"
)

// League configures one supported organization/season.
type League struct {
	ID   model.OrganizationID
	Name string
	// FeedURL is the exact upstream JSON address.
	FeedURL string
	// SeasonSlug scopes cache files and stable match IDs, e.g. "epl-2026".
	SeasonSlug string
	// Season is the normalized label stored on matches, e.g. "2026-2027".
	Season string
	// Provider selects the adapter for this organization.
	Provider string
}

// Supported lists every queryable organization/season, sorted by ID.
func Supported() []League {
	out := []League{
		{
			ID:   model.OrganizationNationsLeague,
			Name: "UEFA Nations League",
			// ESPN's public scoreboard API exposes the UEFA Nations League
			// under the uefa.nations slug; no API key is required. The adapter
			// adds one season-year `dates` query per request because ESPN
			// rejects multi-day ranges for this endpoint.
			FeedURL:    "https://site.api.espn.com/apis/site/v2/sports/soccer/uefa.nations/scoreboard?limit=1000",
			SeasonSlug: "nations-league-2026",
			Season:     "2026-2027",
			Provider:   "espn",
		},
		{
			ID:   model.OrganizationChampionsLeague,
			Name: "UEFA Champions League",
			// Verified 2026-09-04: 144 records, league phase only
			// (8 rounds x 18, 2026-09-08..2027-01-27), all Group null.
			FeedURL:    "https://fixturedownload.com/feed/json/champions-league-2026",
			SeasonSlug: "champions-league-2026",
			Season:     "2026-2027",
		},
		{
			ID:   model.OrganizationEuropaLeague,
			Name: "UEFA Europa League",
			// Verified 2026-09-04: 144 records, league phase only
			// (8 rounds x 18, 2026-09-16..2027-01-28), all Group null.
			FeedURL:    "https://fixturedownload.com/feed/json/europa-league-2026",
			SeasonSlug: "europa-league-2026",
			Season:     "2026-2027",
		},
		{
			ID:   model.OrganizationConferenceLeague,
			Name: "UEFA Conference League",
			// Verified 2026-09-04: 108 records, league phase only
			// (6 rounds x 18, 2026-10-15..2026-12-17), all Group null.
			FeedURL:    "https://fixturedownload.com/feed/json/conference-league-2026",
			SeasonSlug: "conference-league-2026",
			Season:     "2026-2027",
		},
		{
			ID:   model.OrganizationSuperLig,
			Name: "Süper Lig",
			// Verified 2026-09-04: 306 records, 34 rounds x 9,
			// 2026-08-14..2027-05-22, all Group null.
			FeedURL:    "https://fixturedownload.com/feed/json/super-lig-2026",
			SeasonSlug: "super-lig-2026",
			Season:     "2026-2027",
		},
		{
			ID:   model.OrganizationLaLiga,
			Name: "La Liga",
			// Verified 2026-12-29: 380 records, 38 rounds x 10,
			// 2026-08-15..2027-05-30, all Group null. 188 later rounds
			// carry a 00:00:00Z placeholder until kickoffs are set.
			FeedURL:    "https://fixturedownload.com/feed/json/la-liga-2026",
			SeasonSlug: "la-liga-2026",
			Season:     "2026-2027",
		},
		{
			ID:         model.OrganizationPremierLeague,
			Name:       "Premier League",
			FeedURL:    "https://fixturedownload.com/feed/json/epl-2026",
			SeasonSlug: "epl-2026",
			Season:     "2026-2027",
		},
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ByID returns the league config for a CLI --league value, or a usage
// error naming the supported IDs.
func ByID(id model.OrganizationID) (League, error) {
	for _, l := range Supported() {
		if l.ID == id {
			return l, nil
		}
	}
	var ids []string
	for _, l := range Supported() {
		ids = append(ids, string(l.ID))
	}
	return League{}, fmt.Errorf("unsupported league %q (supported: %s)", id, strings.Join(ids, ", "))
}

// Organizations maps the registry to model.Organization for output.
func Organizations() []model.Organization {
	var out []model.Organization
	for _, l := range Supported() {
		out = append(out, model.Organization{ID: l.ID, Name: l.Name, DefaultTimezone: model.DefaultTimezone})
	}
	return out
}
