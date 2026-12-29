package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atillalab/kickoff/internal/adapter"
	"github.com/atillalab/kickoff/internal/adapter/fixturedownload"
	"github.com/atillalab/kickoff/internal/model"
	"github.com/atillalab/kickoff/internal/storage"
)

const testFeed = `[
  {"MatchNumber":1,"RoundNumber":1,"DateUtc":"2026-09-04 16:00:00Z","Location":"A",
   "HomeTeam":"Arsenal","AwayTeam":"Chelsea","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""},
  {"MatchNumber":2,"RoundNumber":1,"DateUtc":"2026-09-05 16:00:00Z","Location":"B",
   "HomeTeam":"Hull","AwayTeam":"Arsenal","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""},
  {"MatchNumber":3,"RoundNumber":1,"DateUtc":"2026-08-21 19:00:00Z","Location":"C",
   "HomeTeam":"Leeds","AwayTeam":"Hull","Group":null,
   "HomeTeamScore":2,"AwayTeamScore":0,"Winner":"Leeds"}
]`

func testClock() time.Time { return time.Date(2026, 9, 4, 12, 0, 0, 0, time.UTC) }

func newTestCLI(t *testing.T, feed string) (*CLI, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	var srv *httptest.Server
	if feed != "" {
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(feed))
		}))
		t.Cleanup(srv.Close)
	}
	out, errBuf := &bytes.Buffer{}, &bytes.Buffer{}
	c := &CLI{
		Out: out, Err: errBuf, Now: testClock,
		CacheDir: t.TempDir(),
		NewAdapter: func(league model.OrganizationID) (adapter.Adapter, error) {
			if feed == "" {
				return nil, errTestNoFeed
			}
			return fixturedownload.New(fixturedownload.Config{FeedURL: srv.URL, SeasonSlug: "epl-2026", Season: "2026-2027"}), nil
		},
	}
	return c, out, errBuf
}

var errTestNoFeed = errString("test: no feed configured")

type errString string

func (e errString) Error() string { return string(e) }

func seedCache(t *testing.T, c *CLI) {
	t.Helper()
	if code := c.Run([]string{"sync"}); code != 0 {
		t.Fatalf("seed sync exit=%d err=%s", code, c.Err.(*bytes.Buffer).String())
	}
}

func decodeJSON(t *testing.T, out *bytes.Buffer) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out.String())
	}
	return doc
}

func TestSyncThenMatchesJSON(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	if code := c.Run([]string{"sync"}); code != 0 {
		t.Fatalf("sync exit=%d", code)
	}
	out.Reset()
	if code := c.Run([]string{"matches", "--days", "2", "--json"}); code != 0 {
		t.Fatalf("matches exit=%d", code)
	}
	doc := decodeJSON(t, out)
	if doc["schemaVersion"] != float64(1) || doc["command"] != "matches" {
		t.Errorf("envelope header: %v", doc)
	}
	matches, _ := doc["matches"].([]any)
	if len(matches) != 2 {
		t.Errorf("got %d matches, want 2 (Sep 4-5 in UTC window)", len(matches))
	}
	fresh, _ := doc["freshness"].(map[string]any)
	if fresh["hasCache"] != true || fresh["stale"] == true {
		t.Errorf("freshness: %v", fresh)
	}
}

func TestMatchesTodayTable(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	seedCache(t, c)
	out.Reset()
	// Now = Sep 4 12:00 UTC = 15:00 Istanbul; match 1 at 19:00 Istanbul is today.
	if code := c.Run([]string{"matches", "--today", "--timezone", "Europe/Istanbul"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	if !bytes.Contains(out.Bytes(), []byte("Arsenal")) {
		t.Errorf("table missing Arsenal:\n%s", out.String())
	}
}

func TestMatchesTomorrow(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	seedCache(t, c)
	out.Reset()
	// Clock: Sep 4 12:00 UTC. testFeed has matches Sep 4 (x1) and Sep 5 (x1).
	if code := c.Run([]string{"matches", "--tomorrow", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	doc := decodeJSON(t, out)
	matches, _ := doc["matches"].([]any)
	if len(matches) != 1 {
		t.Fatalf("want 1 tomorrow match, got %d", len(matches))
	}
	m := matches[0].(map[string]any)
	if m["home"].(map[string]any)["name"] != "Hull" {
		t.Errorf("tomorrow match should be Hull home game: %v", m)
	}
	if doc["filters"].(map[string]any)["tomorrow"] != true {
		t.Errorf("filters should mark tomorrow: %v", doc["filters"])
	}
}

func TestMatchesNoCacheExit1WithJSONEnvelope(t *testing.T) {
	c, out, errBuf := newTestCLI(t, testFeed)
	code := c.Run([]string{"matches", "--json"})
	if code != 1 {
		t.Fatalf("exit=%d, want 1", code)
	}
	doc := decodeJSON(t, out)
	if doc["freshness"].(map[string]any)["hasCache"] != false {
		t.Errorf("expected hasCache=false: %v", doc)
	}
	if !bytes.Contains(errBuf.Bytes(), []byte("no cached data")) {
		t.Errorf("stderr should explain sync: %s", errBuf.String())
	}
}

func TestNextSuccessAndUnknownTeam(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	seedCache(t, c)
	out.Reset()
	if code := c.Run([]string{"next", "--team", "Arsenal", "--json"}); code != 0 {
		t.Fatalf("next exit=%d", code)
	}
	doc := decodeJSON(t, out)
	matches, _ := doc["matches"].([]any)
	if len(matches) != 1 {
		t.Fatalf("want 1 next match, got %d", len(matches))
	}
	m := matches[0].(map[string]any)
	if m["home"].(map[string]any)["name"] != "Arsenal" {
		t.Errorf("next should be Arsenal home game: %v", m)
	}

	out.Reset()
	c.Err.(*bytes.Buffer).Reset()
	if code := c.Run([]string{"next", "--team", "Nonexistent"}); code != 1 {
		t.Fatalf("unknown team exit=%d, want 1", code)
	}
}

func TestUsageErrorsExit2(t *testing.T) {
	cases := [][]string{
		{"matches", "--league", "serie-a"},
		{"matches", "--days", "0"},
		{"matches", "--today", "--days", "3"},
		{"matches", "--tomorrow", "--days", "3"},
		{"matches", "--today", "--tomorrow"},
		{"matches", "--timezone", "Mars/Olympus"},
		{"next"},
		{"bogus"},
	}
	for _, args := range cases {
		c, _, _ := newTestCLI(t, testFeed)
		if code := c.Run(args); code != 2 {
			t.Errorf("%v: exit=%d, want 2", args, code)
		}
	}
}

func TestEmptyResultIsSuccess(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	seedCache(t, c)
	out.Reset()
	// Far-future window with no fixtures.
	c.Now = func() time.Time { return time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) }
	if code := c.Run([]string{"matches", "--days", "1", "--json"}); code != 0 {
		t.Fatalf("empty result exit=%d, want 0", code)
	}
	doc := decodeJSON(t, out)
	if len(doc["matches"].([]any)) != 0 {
		t.Errorf("expected empty matches: %v", doc)
	}
}

func TestSyncFailurePreservesCache(t *testing.T) {
	c, _, _ := newTestCLI(t, testFeed)
	seedCache(t, c)
	// Point the adapter at a failing server.
	c.NewAdapter = func(league model.OrganizationID) (adapter.Adapter, error) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		t.Cleanup(srv.Close)
		return fixturedownload.New(fixturedownload.Config{FeedURL: srv.URL}), nil
	}
	if code := c.Run([]string{"sync"}); code != 1 {
		t.Fatalf("failed sync exit=%d, want 1", code)
	}
	store, _ := storage.NewFileStoreForLeagueSeason(model.OrganizationPremierLeague, "epl-2026")
	_ = store
	// Cache file in test dir must still hold the 3 seeded matches.
	data, err := os.ReadFile(filepath.Join(c.CacheDir, "epl-2026.json"))
	if err != nil {
		t.Fatal(err)
	}
	var snap storage.Snapshot
	if err := json.Unmarshal(data, &snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Matches) != 3 {
		t.Errorf("last good cache lost: %d matches", len(snap.Matches))
	}
	if snap.Source.LastAttemptError == "" {
		t.Error("failed attempt should be recorded")
	}
	if snap.Source.LastSuccessfulCheck == nil {
		t.Error("last success must be preserved")
	}
}

func TestLeaguesJSON(t *testing.T) {
	c, out, _ := newTestCLI(t, testFeed)
	if code := c.Run([]string{"leagues", "--json"}); code != 0 {
		t.Fatalf("exit=%d", code)
	}
	doc := decodeJSON(t, out)
	orgs, _ := doc["organizations"].([]any)
	if len(orgs) != 7 {
		t.Errorf("want 7 organizations: %v", doc)
	}
}

const uclTestFeed = `[
  {"MatchNumber":83,"RoundNumber":1,"DateUtc":"2026-09-09 19:00:00Z","Location":"Estádio José Alvalade",
   "HomeTeam":"Sporting CP","AwayTeam":"Galatasaray","Group":null,
   "HomeTeamScore":null,"AwayTeamScore":null,"Winner":""}
]`

// multiLeagueCLI serves a different feed per league through NewAdapter.
func multiLeagueCLI(t *testing.T, feeds map[model.OrganizationID]string) (*CLI, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	servers := map[model.OrganizationID]*httptest.Server{}
	for league, feed := range feeds {
		servers[league] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(feed))
		}))
		t.Cleanup(servers[league].Close)
	}
	out, errBuf := &bytes.Buffer{}, &bytes.Buffer{}
	c := &CLI{
		Out: out, Err: errBuf, Now: testClock,
		CacheDir: t.TempDir(),
		NewAdapter: func(leagueID model.OrganizationID) (adapter.Adapter, error) {
			srv, ok := servers[leagueID]
			if !ok {
				return nil, errString("test: no feed for " + string(leagueID))
			}
			slug := "epl-2026"
			if leagueID == model.OrganizationChampionsLeague {
				slug = "champions-league-2026"
			}
			return fixturedownload.New(fixturedownload.Config{
				Organization: leagueID, FeedURL: srv.URL, SeasonSlug: slug, Season: "2026-2027",
			}), nil
		},
	}
	return c, out, errBuf
}

func TestChampionsLeagueSyncAndQuery(t *testing.T) {
	feeds := map[model.OrganizationID]string{
		model.OrganizationPremierLeague:   testFeed,
		model.OrganizationChampionsLeague: uclTestFeed,
	}
	c, out, _ := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--league", "champions-league"}); code != 0 {
		t.Fatalf("ucl sync exit=%d", code)
	}
	out.Reset()
	if code := c.Run([]string{"matches", "--league", "champions-league", "--days", "7", "--json"}); code != 0 {
		t.Fatalf("ucl matches exit=%d", code)
	}
	doc := decodeJSON(t, out)
	matches, _ := doc["matches"].([]any)
	if len(matches) != 1 {
		t.Fatalf("want 1 UCL match in window, got %d", len(matches))
	}
	m := matches[0].(map[string]any)
	if m["organization"] != "champions-league" || m["id"] != "fixturedownload-champions-league-2026-83" {
		t.Errorf("unexpected match identity: %v", m)
	}
	if doc["source"].(map[string]any)["season"] != "2026-2027" {
		t.Errorf("source season missing: %v", doc["source"])
	}
	out.Reset()
	if code := c.Run([]string{"next", "--league", "champions-league", "--team", "Galatasaray", "--json"}); code != 0 {
		t.Fatalf("ucl next exit=%d", code)
	}
	nextDoc := decodeJSON(t, out)
	if len(nextDoc["matches"].([]any)) != 1 {
		t.Errorf("want Galatasaray next match: %v", nextDoc)
	}
}

func TestCachesAreSeparatedByLeague(t *testing.T) {
	feeds := map[model.OrganizationID]string{
		model.OrganizationPremierLeague:   testFeed,
		model.OrganizationChampionsLeague: uclTestFeed,
	}
	c, _, _ := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--league", "premier-league"}); code != 0 {
		t.Fatal("pl sync")
	}
	if code := c.Run([]string{"sync", "--league", "champions-league"}); code != 0 {
		t.Fatal("ucl sync")
	}
	entries, err := os.ReadDir(c.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 cache files, got %v", entries)
	}
	wantOrg := map[string]model.OrganizationID{
		"epl-2026.json":              model.OrganizationPremierLeague,
		"champions-league-2026.json": model.OrganizationChampionsLeague,
	}
	for name, org := range wantOrg {
		data, err := os.ReadFile(filepath.Join(c.CacheDir, name))
		if err != nil {
			t.Fatalf("missing cache file %s", name)
		}
		var snap storage.Snapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			t.Fatal(err)
		}
		if len(snap.Matches) == 0 {
			t.Errorf("%s is empty", name)
		}
		for _, mm := range snap.Matches {
			if mm.Organization != org {
				t.Errorf("%s holds foreign match %+v", name, mm)
			}
		}
	}
}

func allFeeds() map[model.OrganizationID]string {
	return map[model.OrganizationID]string{
		model.OrganizationPremierLeague:    testFeed,
		model.OrganizationChampionsLeague:  uclTestFeed,
		model.OrganizationEuropaLeague:     uclTestFeed,
		model.OrganizationConferenceLeague: uclTestFeed,
		model.OrganizationSuperLig:         testFeed,
		model.OrganizationNationsLeague:    testFeed,
		model.OrganizationLaLiga:           testFeed,
	}
}

func TestMatchesDefaultAllLeagues(t *testing.T) {
	feeds := map[model.OrganizationID]string{
		model.OrganizationPremierLeague:   testFeed,
		model.OrganizationChampionsLeague: uclTestFeed,
	}
	c, out, _ := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--league", "premier-league"}); code != 0 {
		t.Fatal("pl sync")
	}
	if code := c.Run([]string{"sync", "--league", "champions-league"}); code != 0 {
		t.Fatal("ucl sync")
	}
	out.Reset()
	// No --league: premier Sep 4-5 (x2) plus UCL Sep 9 (x1) in a 7-day window.
	if code := c.Run([]string{"matches", "--days", "7", "--json"}); code != 0 {
		t.Fatalf("matches exit=%d", code)
	}
	doc := decodeJSON(t, out)
	matches, _ := doc["matches"].([]any)
	if len(matches) != 3 {
		t.Fatalf("want 3 merged matches, got %d", len(matches))
	}
	if doc["filters"].(map[string]any)["league"] != "all" {
		t.Errorf("filters.league should be all: %v", doc["filters"])
	}
	orgs, _ := doc["organizations"].([]any)
	if len(orgs) != 2 {
		t.Errorf("organizations should list the 2 loaded leagues: %v", doc)
	}
	seen := map[string]bool{}
	for _, m := range matches {
		seen[m.(map[string]any)["organization"].(string)] = true
	}
	if !seen["premier-league"] || !seen["champions-league"] {
		t.Errorf("merged matches should span both leagues: %v", seen)
	}
	// Global kickoff order across leagues.
	first := matches[0].(map[string]any)["startTime"].(string)
	last := matches[2].(map[string]any)["startTime"].(string)
	if first > last {
		t.Errorf("matches not in kickoff order: %s > %s", first, last)
	}
}

func TestMatchesSkipsMissingCacheWithHint(t *testing.T) {
	feeds := map[model.OrganizationID]string{
		model.OrganizationPremierLeague:   testFeed,
		model.OrganizationChampionsLeague: uclTestFeed,
	}
	c, out, errBuf := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--league", "premier-league"}); code != 0 {
		t.Fatal("pl sync")
	}
	out.Reset()
	// Only premier cached: exit 0 with premier rows plus a hint per
	// missing league telling exactly what to run.
	if code := c.Run([]string{"matches", "--today"}); code != 0 {
		t.Fatalf("matches exit=%d, want 0", code)
	}
	if !bytes.Contains(out.Bytes(), []byte("LEAGUE")) || !bytes.Contains(out.Bytes(), []byte("Arsenal")) {
		t.Errorf("multi table should label leagues and list Arsenal:\n%s", out.String())
	}
	err := errBuf.String()
	if !bytes.Contains([]byte(err), []byte("skipping")) ||
		!bytes.Contains([]byte(err), []byte("kickoff sync --league champions-league")) {
		t.Errorf("stderr should hint the missing league sync:\n%s", err)
	}
}

func TestMatchesNoCacheHint(t *testing.T) {
	c, _, errBuf := newTestCLI(t, testFeed)
	if code := c.Run([]string{"matches", "--today"}); code != 1 {
		t.Fatalf("exit=%d, want 1", code)
	}
	if !bytes.Contains(errBuf.Bytes(), []byte("run 'kickoff sync'")) {
		t.Errorf("stderr should name the fix:\n%s", errBuf.String())
	}
}

func TestSyncAllDefaults(t *testing.T) {
	c, out, _ := multiLeagueCLI(t, allFeeds())
	if code := c.Run([]string{"sync"}); code != 0 {
		t.Fatalf("bare sync exit=%d", code)
	}
	entries, err := os.ReadDir(c.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 7 {
		t.Fatalf("want 7 cache files, got %v", entries)
	}
	if !bytes.Contains(out.Bytes(), []byte("Synced")) {
		t.Errorf("sync should report per league:\n%s", out.String())
	}
}

func TestSyncAllPartialFailure(t *testing.T) {
	// Only premier has a feed; the other five leagues fail.
	feeds := map[model.OrganizationID]string{model.OrganizationPremierLeague: testFeed}
	c, _, errBuf := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync"}); code != 1 {
		t.Fatalf("partial sync exit=%d, want 1", code)
	}
	if _, err := os.Stat(filepath.Join(c.CacheDir, "epl-2026.json")); err != nil {
		t.Errorf("premier cache should still be written: %v", err)
	}
	if !bytes.Contains(errBuf.Bytes(), []byte("champions-league")) {
		t.Errorf("stderr should name failed leagues:\n%s", errBuf.String())
	}
}

func TestSyncAllJSON(t *testing.T) {
	feeds := map[model.OrganizationID]string{model.OrganizationPremierLeague: testFeed}
	c, out, _ := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--json"}); code != 1 {
		t.Fatalf("partial sync exit=%d, want 1", code)
	}
	doc := decodeJSON(t, out)
	if doc["command"] != "sync" || doc["league"] != "all" || doc["ok"] != false {
		t.Errorf("sync summary header: %v", doc)
	}
	leagues, _ := doc["leagues"].([]any)
	if len(leagues) != 7 {
		t.Fatalf("want per-league entries for all 7, got %v", doc)
	}
}

func TestNextAcrossLeagues(t *testing.T) {
	feeds := map[model.OrganizationID]string{
		model.OrganizationPremierLeague:   testFeed,
		model.OrganizationChampionsLeague: uclTestFeed,
	}
	c, out, _ := multiLeagueCLI(t, feeds)
	if code := c.Run([]string{"sync", "--league", "premier-league"}); code != 0 {
		t.Fatal("pl sync")
	}
	if code := c.Run([]string{"sync", "--league", "champions-league"}); code != 0 {
		t.Fatal("ucl sync")
	}
	out.Reset()
	// No --league: Galatasaray's UCL game is found without naming the league.
	if code := c.Run([]string{"next", "--team", "Galatasaray", "--json"}); code != 0 {
		t.Fatalf("next exit=%d", code)
	}
	doc := decodeJSON(t, out)
	matches, _ := doc["matches"].([]any)
	if len(matches) != 1 {
		t.Fatalf("want 1 match, got %v", doc)
	}
	if matches[0].(map[string]any)["organization"] != "champions-league" {
		t.Errorf("cross-league next should find the UCL game: %v", matches[0])
	}
	if doc["filters"].(map[string]any)["league"] != "all" {
		t.Errorf("filters.league should be all: %v", doc["filters"])
	}
}
