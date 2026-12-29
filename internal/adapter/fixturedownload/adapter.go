// Package fixturedownload adapts fixturedownload.com season JSON
// into model.Match (TODO §3).
//
// Verified 2026-09-04:
//   - Premier League season page: https://fixturedownload.com/view/json/epl-2026
//   - Premier League raw feed: https://fixturedownload.com/feed/json/epl-2026
//     (380 records for 2026/27), e.g.
//     {"MatchNumber":1,"RoundNumber":1,"DateUtc":"2026-08-21 19:00:00Z",
//     "Location":"Emirates Stadium","HomeTeam":"Arsenal",
//     "AwayTeam":"Coventry","Group":null,
//     "HomeTeamScore":3,"AwayTeamScore":0,"Winner":"Arsenal"}
//   - Champions League raw feed: https://fixturedownload.com/feed/json/champions-league-2026
//     (144 records: league phase only, 8 rounds x 18, 2026-09-08..2027-01-27,
//     all Group null, all scores null), e.g.
//     {"MatchNumber":83,"RoundNumber":1,"DateUtc":"2026-09-09 19:00:00Z",
//     "Location":"Estádio José Alvalade","HomeTeam":"Sporting CP",
//     "AwayTeam":"Galatasaray","Group":null,
//     "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
//   - DateUtc layout is "2006-01-02 15:04:05Z" (always UTC).
//   - DateUtc at exactly 00:00:00Z means the kickoff is not set yet
//     (seen in la-liga-2026, 2026-12-29); mapped to a nil StartTime.
//   - Scores null + Winner "" means not yet played.
//   - Site notes: not live (updated ~daily), schema may change
//     without notice.
//
// Terms (https://fixturedownload.com/terms, 2026-09-04): personal,
// non-commercial use only; no redistribution/commercial exploit
// without written permission. Third-party data is outside the
// project license. Daily sync is the intended cadence.
//
// Limits documented from the observed schema (both feeds):
//   - No explicit postponed/cancelled flag; a reschedule appears as
//     a changed DateUtc under the same MatchNumber. Identity is
//     therefore derived from season slug + MatchNumber — never teams,
//     time or organization alone — so a time change never creates a
//     duplicate and identical MatchNumbers in different feeds
//     (both start at 1) never collide.
//   - Past date with null scores is still reported as scheduled:
//     the source gives no way to distinguish postponement.
//   - Unparseable/missing DateUtc yields nil StartTime + StatusUnknown;
//     nothing is invented (TODO §2).
//   - Group/Location/RoundNumber are not stored on model.Match.
package fixturedownload

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

// Defaults keep the source address and season configurable in one
// place (TODO §3); callers must not hard-code the URL elsewhere.
const (
	// DefaultSeasonSlug is the feed identifier inside the URL path.
	DefaultSeasonSlug = "epl-2026"
	// DefaultSeason is the normalized season label stored on matches.
	DefaultSeason = "2026-2027"
	// DefaultFeedURL is the exact upstream address for DefaultSeason.
	DefaultFeedURL = "https://fixturedownload.com/feed/json/" + DefaultSeasonSlug
	// DefaultTimeout bounds the upstream request (TODO §3).
	DefaultTimeout = 15 * time.Second
	// dateLayout matches "2026-08-21 19:00:00Z" (UTC).
	dateLayout = "2006-01-02 15:04:05Z"
)

// Config parameterizes the adapter; zero value uses Premier League defaults.
type Config struct {
	// Organization is stamped on every match, e.g. "champions-league".
	// Empty means premier-league (backwards compatible default).
	Organization model.OrganizationID
	// FeedURL is the exact JSON feed address.
	FeedURL string
	// SeasonSlug scopes stable IDs, e.g. "epl-2026".
	SeasonSlug string
	// Season is the normalized label stored on matches, e.g. "2026-2027".
	Season string
	// Client overrides the HTTP client (mainly for tests).
	Client *http.Client
	// Timeout bounds Fetch when Client has no timeout.
	Timeout time.Duration
}

// Adapter implements adapter.Adapter for fixturedownload.com.
type Adapter struct {
	organization model.OrganizationID
	feedURL      string
	seasonSlug   string
	season       string
	client       *http.Client
	timeout      time.Duration
}

// New returns an Adapter with defaults applied.
func New(cfg Config) *Adapter {
	org := cfg.Organization
	if org == "" {
		org = model.OrganizationPremierLeague
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	feedURL := cfg.FeedURL
	if feedURL == "" {
		feedURL = DefaultFeedURL
	}
	slug := cfg.SeasonSlug
	if slug == "" {
		slug = DefaultSeasonSlug
	}
	season := cfg.Season
	if season == "" {
		season = DefaultSeason
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	return &Adapter{organization: org, feedURL: feedURL, seasonSlug: slug, season: season, client: client, timeout: timeout}
}

// OrganizationID reports the configured organization.
func (a *Adapter) OrganizationID() model.OrganizationID {
	return a.organization
}

// SourceURL returns the configured feed address.
func (a *Adapter) SourceURL() string { return a.feedURL }

// Season returns the normalized season label.
func (a *Adapter) Season() string { return a.season }

// record mirrors one upstream JSON object. Scores and Winner are
// pointers/strings so null vs zero stays distinguishable.
type record struct {
	MatchNumber   int    `json:"MatchNumber"`
	RoundNumber   int    `json:"RoundNumber"`
	DateUtc       string `json:"DateUtc"`
	Location      string `json:"Location"`
	HomeTeam      string `json:"HomeTeam"`
	AwayTeam      string `json:"AwayTeam"`
	HomeTeamScore *int   `json:"HomeTeamScore"`
	AwayTeamScore *int   `json:"AwayTeamScore"`
	Winner        string `json:"Winner"`
}

// Fetch downloads, validates status/body and normalizes fixtures.
func (a *Adapter) Fetch(ctx context.Context) ([]model.Match, error) {
	if a.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.timeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("fixturedownload: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fixturedownload: fetch %s: %w", a.feedURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("fixturedownload: fetch %s: unexpected status %d: %s", a.feedURL, resp.StatusCode, bytes.TrimSpace(body))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, fmt.Errorf("fixturedownload: read body: %w", err)
	}
	return ParseRecords(body, a.organization, a.seasonSlug, a.season)
}

// ParseRecords validates raw feed bytes and maps them to model.Match.
// Exported for tests and for offline inspection of saved payloads.
func ParseRecords(data []byte, org model.OrganizationID, seasonSlug, season string) ([]model.Match, error) {
	var recs []record
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&recs); err != nil {
		return nil, fmt.Errorf("fixturedownload: decode JSON: %w", err)
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("fixturedownload: empty fixture list")
	}
	out := make([]model.Match, 0, len(recs))
	for i := range recs {
		m, err := convert(recs[i], org, seasonSlug, season)
		if err != nil {
			return nil, fmt.Errorf("fixturedownload: record %d: %w", i, err)
		}
		out = append(out, m)
	}
	return out, nil
}

func convert(r record, org model.OrganizationID, seasonSlug, season string) (model.Match, error) {
	if r.MatchNumber <= 0 {
		return model.Match{}, fmt.Errorf("missing/invalid MatchNumber")
	}
	if r.HomeTeam == "" || r.AwayTeam == "" {
		return model.Match{}, fmt.Errorf("missing team names")
	}
	sourceID := strconv.Itoa(r.MatchNumber)
	m := model.Match{
		// Stable across reschedules and unique across feeds: season
		// slug + MatchNumber only, never teams, time or org alone
		// (TODO §3, §7 duplicate check).
		ID:           fmt.Sprintf("fixturedownload-%s-%s", seasonSlug, sourceID),
		SourceID:     sourceID,
		Organization: org,
		Season:       season,
		Home:         model.NewTeam(r.HomeTeam),
		Away:         model.NewTeam(r.AwayTeam),
		Status:       model.StatusUnknown,
	}
	if r.DateUtc != "" {
		t, err := time.Parse(dateLayout, r.DateUtc)
		if err != nil {
			return model.Match{}, fmt.Errorf("invalid DateUtc %q", r.DateUtc)
		}
		// Exact midnight UTC is the feed's placeholder for "kickoff not
		// set yet"; keep StartTime nil instead of reporting a false time.
		if utc := t.UTC(); utc.Hour() != 0 || utc.Minute() != 0 || utc.Second() != 0 {
			m.StartTime = &utc
		}
	}
	// Status derivation from observed fields only:
	// scores present => completed; otherwise scheduled when a time
	// exists, unknown when it does not.
	switch {
	case r.HomeTeamScore != nil && r.AwayTeamScore != nil:
		m.Status = model.StatusCompleted
	case m.StartTime != nil:
		m.Status = model.StatusScheduled
	default:
		m.Status = model.StatusUnknown
	}
	if err := m.Validate(); err != nil {
		return model.Match{}, err
	}
	return m, nil
}
