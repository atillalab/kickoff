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
	"strings"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

const DefaultFeedURL = "https://site.api.espn.com/apis/site/v2/sports/soccer/uefa.nations/scoreboard?dates=20260901-20270731&limit=1000"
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
	Status       eventStatus   `json:"status"`
	Competitions []competition `json:"competitions"`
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.feedURL, nil)
	if err != nil {
		return nil, fmt.Errorf("espn: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("espn: fetch %s: %w", a.feedURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return nil, fmt.Errorf("espn: fetch %s: unexpected status %d: %s", a.feedURL, resp.StatusCode, bytes.TrimSpace(body))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, fmt.Errorf("espn: read body: %w", err)
	}
	return Parse(body, a.organization, a.seasonSlug, a.season)
}

func Parse(data []byte, org model.OrganizationID, seasonSlug, season string) ([]model.Match, error) {
	var feed response
	if err := json.Unmarshal(data, &feed); err != nil {
		return nil, fmt.Errorf("espn: decode JSON: %w", err)
	}
	if len(feed.Events) == 0 {
		return nil, fmt.Errorf("espn: empty event list")
	}
	out := make([]model.Match, 0, len(feed.Events))
	for i, e := range feed.Events {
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
