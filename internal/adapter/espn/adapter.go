// Package espn adapts ESPN's public soccer scoreboard JSON into model.Match.
// The endpoint is public and does not require an API key. It is used for the
// UEFA Nations League because it is not available in the existing
// fixturedownload.com feed format.
package espn

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

const DefaultFeedURL = "https://site.api.espn.com/apis/site/v2/sports/soccer/uefa.nations/scoreboard?limit=1000"
const DefaultTimeout = 15 * time.Second

type Config struct {
	Organization model.OrganizationID
	FeedURL      string
	SeasonSlug   string
	Season       string
	Client       *http.Client
	Timeout      time.Duration
}

type Adapter struct {
	organization model.OrganizationID
	feedURL      string
	seasonSlug   string
	season       string
	client       *http.Client
	timeout      time.Duration
}

func New(cfg Config) *Adapter {
	org := cfg.Organization
	if org == "" {
		org = model.OrganizationNationsLeague
	}
	url := cfg.FeedURL
	if url == "" {
		url = DefaultFeedURL
	}
	slug := cfg.SeasonSlug
	if slug == "" {
		slug = "nations-league-2026"
	}
	season := cfg.Season
	if season == "" {
		season = "2026-2027"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	return &Adapter{org, url, slug, season, client, timeout}
}

func (a *Adapter) OrganizationID() model.OrganizationID { return a.organization }
func (a *Adapter) SourceURL() string                    { return a.feedURL }
func (a *Adapter) Season() string                       { return a.season }

type response struct {
	Events []event `json:"events"`
}
type event struct {
	ID           string        `json:"id"`
	Date         string        `json:"date"`
	Name         string        `json:"name"`
	Season       eventSeason   `json:"season"`
	Status       eventStatus   `json:"status"`
	Competitions []competition `json:"competitions"`
}
type eventSeason struct {
	Year int `json:"year"`
}
type eventStatus struct {
	Type struct {
		State     string `json:"state"`
		Completed bool   `json:"completed"`
		Name      string `json:"name"`
	} `json:"type"`
}
type competition struct {
	Competitors []competitor `json:"competitors"`
}
type competitor struct {
	HomeAway string `json:"homeAway"`
	Team     struct {
		DisplayName string `json:"displayName"`
	} `json:"team"`
}

func (a *Adapter) Fetch(ctx context.Context) ([]model.Match, error) {
	ctx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	// ESPN's soccer scoreboard endpoint accepts a single year in `dates`
	// (for example, `dates=2026`), but rejects date ranges such as
	// `20260901-20270731` with HTTP 400. Fetch each calendar year in the
	// configured season and merge the results.
	years := seasonYears(a.season)
	all := make([]model.Match, 0)
	seen := make(map[string]struct{})
	for _, year := range years {
		matches, err := a.fetchYear(ctx, year)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			if _, ok := seen[match.ID]; ok {
				continue
			}
			seen[match.ID] = struct{}{}
			all = append(all, match)
		}
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("espn: empty event list")
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].StartTime == nil || all[j].StartTime == nil {
			return all[i].StartTime != nil
		}
		return all[i].StartTime.Before(*all[j].StartTime)
	})
	return all, nil
}

func (a *Adapter) fetchYear(ctx context.Context, year int) ([]model.Match, error) {
	feedURL, err := url.Parse(a.feedURL)
	if err != nil {
		return nil, fmt.Errorf("espn: build request: %w", err)
	}
	query := feedURL.Query()
	query.Set("dates", strconv.Itoa(year))
	feedURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, feedURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("espn: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("espn: fetch %s: %w", feedURL.String(), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("espn: fetch %s: unexpected status %d: %s", feedURL.String(), resp.StatusCode, bytes.TrimSpace(body))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("espn: read body: %w", err)
	}
	var feed response
	if err := json.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("espn: decode JSON: %w", err)
	}
	if len(feed.Events) == 0 {
		// A season year with no published fixtures is a valid partial result;
		// the other year may still contain the season's events.
		return nil, nil
	}
	return Parse(body, a.organization, a.seasonSlug, a.season)
}

func seasonYears(season string) []int {
	parts := strings.SplitN(season, "-", 2)
	if len(parts) == 2 {
		start, startErr := strconv.Atoi(parts[0])
		end, endErr := strconv.Atoi(parts[1])
		if startErr == nil && endErr == nil && end >= start && end-start <= 10 {
			years := make([]int, 0, end-start+1)
			for year := start; year <= end; year++ {
				years = append(years, year)
			}
			return years
		}
	}
	return []int{time.Now().UTC().Year()}
}

func seasonStartYear(season string) int {
	parts := strings.SplitN(season, "-", 2)
	if len(parts) != 2 {
		return 0
	}
	year, err := strconv.Atoi(parts[0])
	if err != nil || year < 1 {
		return 0
	}
	return year
}

func Parse(data []byte, org model.OrganizationID, seasonSlug, season string) ([]model.Match, error) {
	var feed response
	if err := json.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("espn: decode JSON: %w", err)
	}
	if len(feed.Events) == 0 {
		return nil, fmt.Errorf("espn: empty event list")
	}
	expectedYear := seasonStartYear(season)
	out := make([]model.Match, 0, len(feed.Events))
	for i, e := range feed.Events {
		// A calendar-year scoreboard query can include the tail of the
		// previous Nations League season (for example, March 2026). ESPN
		// supplies the competition season on each event, so use it when
		// present and keep fixtures from the configured season only.
		if expectedYear != 0 && e.Season.Year != 0 && e.Season.Year != expectedYear {
			continue
		}
		if e.ID == "" {
			return nil, fmt.Errorf("espn: event %d: missing id", i)
		}
		if len(e.Competitions) == 0 || len(e.Competitions[0].Competitors) < 2 {
			return nil, fmt.Errorf("espn: event %s: missing competitors", e.ID)
		}
		var home, away string
		for _, c := range e.Competitions[0].Competitors {
			if c.HomeAway == "home" {
				home = c.Team.DisplayName
			}
			if c.HomeAway == "away" {
				away = c.Team.DisplayName
			}
		}
		if home == "" || away == "" {
			return nil, fmt.Errorf("espn: event %s: missing home/away team", e.ID)
		}
		m := model.Match{
			ID:           "espn-" + seasonSlug + "-" + e.ID,
			SourceID:     e.ID,
			Organization: org,
			Season:       season,
			Home:         model.NewTeam(home),
			Away:         model.NewTeam(away),
			Status:       model.StatusUnknown,
		}
		if e.Date != "" {
			t, err := parseDate(e.Date)
			if err != nil {
				return nil, fmt.Errorf("espn: event %s: invalid date %q", e.ID, e.Date)
			}
			utc := t.UTC()
			m.StartTime = &utc
		}
		state := strings.ToLower(e.Status.Type.State + " " + e.Status.Type.Name)
		switch {
		case strings.Contains(state, "cancel"):
			m.Status = model.StatusCancelled
		case strings.Contains(state, "delay") || strings.Contains(state, "postpon"):
			m.Status = model.StatusPostponed
		case e.Status.Type.Completed || strings.Contains(state, "post"):
			m.Status = model.StatusCompleted
		case m.StartTime != nil:
			m.Status = model.StatusScheduled
		}
		out = append(out, m)
	}
	return out, nil
}

func parseDate(value string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, nil
	}
	// ESPN commonly omits seconds for soccer kickoffs, e.g.
	// 2026-09-24T16:00Z.
	return time.Parse("2006-01-02T15:04Z07:00", value)
}

var _ interface {
	OrganizationID() model.OrganizationID
	SourceURL() string
	Fetch(context.Context) ([]model.Match, error)
} = (*Adapter)(nil)
