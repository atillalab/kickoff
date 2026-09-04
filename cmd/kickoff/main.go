// Command kickoff queries football fixtures from a local cache
// synced from fixturedownload.com (Premier League, first release).
//
// Exit codes (stable, TODO §6):
//
//	0  success, including a valid empty result ("no matches")
//	1  data/runtime error: no cache, sync fetch failed, team not found
//	2  usage error: unknown command, bad flag, unsupported league/timezone
//
// In --json mode stdout carries only the JSON document; diagnostics
// always go to stderr.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/atillalab/kickoff/internal/adapter"
	"github.com/atillalab/kickoff/internal/adapter/espn"
	"github.com/atillalab/kickoff/internal/adapter/fixturedownload"
	"github.com/atillalab/kickoff/internal/calendar"
	"github.com/atillalab/kickoff/internal/league"
	"github.com/atillalab/kickoff/internal/model"
	"github.com/atillalab/kickoff/internal/output"
	"github.com/atillalab/kickoff/internal/query"
	"github.com/atillalab/kickoff/internal/storage"
)

const (
	exitOK    = 0
	exitData  = 1
	exitUsage = 2
)

// Version is the release version, set at build time via
// -ldflags "-X main.Version=...". It defaults to a dev placeholder;
// version() below also picks up the module version stamped by
// `go install pkg@version` when no ldflags value was given.
var Version = "v0.0.0-dev"

// version reports the build version: the -ldflags value when set,
// else the module version from the build info, else the dev placeholder.
func version() string {
	if Version != "v0.0.0-dev" {
		return Version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		if v := info.Main.Version; v != "" && v != "(devel)" {
			return v
		}
	}
	return Version
}

const usage = `kickoff - football fixtures from multiple sources

Usage:
  kickoff <command> [options]
  kickoff --help | --version

Commands:
  sync       fetch the source and update the local cache
  matches    list matches in a date range (default: today)
  calendar   export matches as an Apple Calendar .ics file
  next       show a team's next match
  leagues    list supported organizations

Common options:
  --league NAME      organization id (default: all leagues, e.g. --league super-lig)
  --timezone TZ      IANA timezone for date ranges and display (default Europe/Istanbul)
  --json             machine-readable output on stdout (schemaVersion 1)
  --cache-dir DIR    override the cache directory (default per-user cache/kickoff)

matches options:
  --today            today's matches in --timezone (same as --days 1)
  --tomorrow         tomorrow's matches in --timezone
  --days N           N calendar days starting today in --timezone (default 1)

next options:
  --team NAME        team name (required, case-insensitive)

Exit codes: 0 success (empty result included), 1 data/runtime error,
2 usage error. In --json mode stdout holds only JSON; logs go to stderr.

Date ranges: --days N covers N local calendar days, today included.
Data: third-party fixturedownload.com feed, personal non-commercial use;
refreshed by 'kickoff sync' (daily cadence intended). Stale data is
flagged, never silently served as fresh.
`

// CLI runs the command with injectable I/O, clock and cache location.
type CLI struct {
	Out        io.Writer
	Err        io.Writer
	In         io.Reader
	Now        func() time.Time
	CacheDir   string
	NewAdapter func(league model.OrganizationID) (adapter.Adapter, error)
}

func main() {
	cli := &CLI{Out: os.Stdout, Err: os.Stderr, Now: time.Now}
	os.Exit(cli.Run(os.Args[1:]))
}

// Run executes args and returns the process exit code.
func (c *CLI) Run(args []string) int {
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Out == nil {
		c.Out = os.Stdout
	}
	if c.Err == nil {
		c.Err = os.Stderr
	}
	if c.In == nil {
		c.In = os.Stdin
	}
	if c.NewAdapter == nil {
		c.NewAdapter = defaultAdapter
	}
	if len(args) == 0 {
		fmt.Fprint(c.Out, usage)
		return exitOK
	}
	switch args[0] {
	case "-h", "--help", "help":
		if len(args) > 1 {
			return c.commandUsage(args[1])
		}
		fmt.Fprint(c.Out, usage)
		return exitOK
	case "-V", "--version", "version":
		fmt.Fprintln(c.Out, "kickoff "+version())
		return exitOK
	case "sync":
		return c.runSync(args[1:])
	case "matches":
		return c.runMatches(args[1:])
	case "calendar":
		return c.runCalendar(args[1:])
	case "next":
		return c.runNext(args[1:])
	case "leagues":
		return c.runLeagues(args[1:])
	default:
		fmt.Fprintf(c.Err, "kickoff: unknown command %q\n\n%s", args[0], usage)
		return exitUsage
	}
}

func (c *CLI) commandUsage(cmd string) int {
	help := map[string]string{
		"sync":     "kickoff sync [--league premier-league]\n\nFetch the source feed and update the local JSON cache atomically.\nOn failure the last good cache is preserved.\n",
		"matches":  "kickoff matches [--today|--days N] [--league L] [--timezone TZ] [--json]\n\nList matches in N local calendar days starting today (default 1).\n",
		"calendar": "kickoff calendar [--today|--days N] [--all-leagues|--league L] [--timezone TZ] [--select] [--output FILE] [--open]\n\nExport matches with known kickoff times as an Apple Calendar .ics file.\n",
		"next":     "kickoff next --team NAME [--league L] [--timezone TZ] [--json]\n\nShow the team's next scheduled match at or after now.\n",
		"leagues":  "kickoff leagues [--json]\n\nList supported organizations.\n",
	}
	if h, ok := help[cmd]; ok {
		fmt.Fprint(c.Out, h)
		return exitOK
	}
	fmt.Fprintf(c.Err, "kickoff: unknown command %q\n\n%s", cmd, usage)
	return exitUsage
}

func defaultAdapter(leagueID model.OrganizationID) (adapter.Adapter, error) {
	l, err := league.ByID(leagueID)
	if err != nil {
		return nil, err
	}
	if l.Provider == "espn" {
		return espn.New(espn.Config{
			Organization: l.ID,
			FeedURL:      l.FeedURL,
			SeasonSlug:   l.SeasonSlug,
			Season:       l.Season,
		}), nil
	}
	return fixturedownload.New(fixturedownload.Config{
		Organization: l.ID,
		FeedURL:      l.FeedURL,
		SeasonSlug:   l.SeasonSlug,
		Season:       l.Season,
	}), nil
}

func (c *CLI) storeFor(leagueID model.OrganizationID) (*storage.FileStore, error) {
	l, err := league.ByID(leagueID)
	if err != nil {
		return nil, err
	}
	if c.CacheDir != "" {
		return storage.NewFileStore(filepath.Join(c.CacheDir, l.SeasonSlug+".json")), nil
	}
	return storage.NewFileStoreForLeagueSeason(l.ID, l.SeasonSlug)
}

func parseLeague(s string) (model.OrganizationID, error) {
	if s == "" {
		return model.DefaultOrganization, nil
	}
	l, err := league.ByID(model.OrganizationID(s))
	if err != nil {
		return "", err
	}
	return l.ID, nil
}

// resolveLeagues maps --league to the leagues a command operates on.
// An empty flag means every supported league (no config file: leagues
// without a readable cache are skipped later with a hint); otherwise
// the single named league. Unknown names are usage errors.
func resolveLeagues(leagueFlag string) ([]league.League, error) {
	if leagueFlag == "" {
		return league.Supported(), nil
	}
	l, err := league.ByID(model.OrganizationID(leagueFlag))
	if err != nil {
		return nil, err
	}
	return []league.League{l}, nil
}

// leagueFilterName is the filters.league value for an envelope:
// the single league id, or "all" for multi-league queries.
func leagueFilterName(leagues []league.League) string {
	if len(leagues) == 1 {
		return string(leagues[0].ID)
	}
	return "all"
}

// loadedLeague pairs a league config with its readable cache snapshot.
type loadedLeague struct {
	cfg  league.League
	snap storage.Snapshot
}

// loadLeagueCaches loads one cache per league. Leagues without a
// readable cache are skipped with a stderr warning that names the
// exact sync command fetching them, so `--today` output always tells
// the user what to run next.
func (c *CLI) loadLeagueCaches(cfgs []league.League) (loaded []loadedLeague) {
	for _, cfg := range cfgs {
		store, err := c.storeFor(cfg.ID)
		if err != nil {
			fmt.Fprintf(c.Err, "warning: skipping %s (%v)\n", cfg.Name, err)
			continue
		}
		snap, ok, err := store.Load()
		if err != nil {
			fmt.Fprintf(c.Err, "warning: skipping %s (cache unreadable: %v; run 'kickoff sync --league %s')\n",
				cfg.Name, err, cfg.ID)
			continue
		}
		if !ok {
			fmt.Fprintf(c.Err, "warning: skipping %s (no cache; run 'kickoff sync --league %s')\n",
				cfg.Name, cfg.ID)
			continue
		}
		loaded = append(loaded, loadedLeague{cfg: cfg, snap: snap})
	}
	return loaded
}

// leagueMatches concatenates the matches of every loaded league,
// keeping each league's own organization tag.
func leagueMatches(loaded []loadedLeague) []model.Match {
	var all []model.Match
	for _, l := range loaded {
		all = append(all, query.ForLeague(l.snap.Matches, l.cfg.ID)...)
	}
	return all
}

// leagueOrganizations lists the loaded leagues for multi-league envelopes.
func leagueOrganizations(loaded []loadedLeague) []model.Organization {
	var out []model.Organization
	for _, l := range loaded {
		out = append(out, model.Organization{ID: l.cfg.ID, Name: l.cfg.Name, DefaultTimezone: model.DefaultTimezone})
	}
	return out
}

func parseLocation(s string) (*time.Location, error) {
	if s == "" {
		s = model.DefaultTimezone
	}
	loc, err := time.LoadLocation(s)
	if err != nil {
		return nil, fmt.Errorf("invalid --timezone %q", s)
	}
	return loc, nil
}

// --- sync ---

func (c *CLI) runSync(args []string) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	leagueFlag := fs.String("league", "", "organization id (default: all leagues)")
	jsonFlag := fs.Bool("json", false, "JSON output")
	cacheDir := fs.String("cache-dir", c.CacheDir, "cache directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff sync: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	leagues, err := resolveLeagues(*leagueFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitUsage
	}
	c.CacheDir = *cacheDir
	now := c.Now().UTC()
	if len(leagues) == 1 {
		return c.syncOne(leagues[0], *jsonFlag, now)
	}
	return c.syncAll(leagues, *jsonFlag, now)
}

// fetchAndSave fetches one league and swaps its cache atomically,
// preserving the last good snapshot on failure. It returns how many
// matches were stored.
func (c *CLI) fetchAndSave(store *storage.FileStore, a adapter.Adapter, leagueID model.OrganizationID, now time.Time) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	matches, err := a.Fetch(ctx)
	if err != nil {
		c.recordFailedSync(store, a, leagueID, now, err)
		return 0, err
	}
	snap := storage.Snapshot{Matches: matches, Source: model.SourceState{
		SourceURL: a.SourceURL(), Organization: leagueID, Season: adapterSeason(a),
		LastSuccessfulCheck: &now, LastAttemptAt: &now,
	}}
	if err := store.Save(snap); err != nil {
		return 0, fmt.Errorf("save: %w", err)
	}
	return len(matches), nil
}

// syncOne syncs a single explicitly named league, preserving the
// long-standing output and exit codes.
func (c *CLI) syncOne(cfg league.League, asJSON bool, now time.Time) int {
	store, err := c.storeFor(cfg.ID)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitData
	}
	a, err := c.NewAdapter(cfg.ID)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitUsage
	}
	n, fetchErr := c.fetchAndSave(store, a, cfg.ID, now)
	if fetchErr != nil {
		if asJSON {
			c.printSyncJSON(cfg.ID, a, 0, now, fetchErr)
		} else {
			fmt.Fprintf(c.Err, "kickoff sync: fetch failed: %v (last good cache preserved)\n", fetchErr)
		}
		return exitData
	}
	if asJSON {
		c.printSyncJSON(cfg.ID, a, n, now, nil)
	} else {
		fmt.Fprintf(c.Out, "Synced %d matches (%s).\n", n, cfg.ID)
	}
	return exitOK
}

// syncResult summarizes one league inside a multi-league sync.
type syncResult struct {
	league  model.OrganizationID
	synced  int
	ok      bool
	errText string
}

// syncAll syncs every supported league. Per-league outcomes are
// reported individually; the exit code is 1 when any league failed.
// In --json mode stdout holds only the summary document.
func (c *CLI) syncAll(leagues []league.League, asJSON bool, now time.Time) int {
	results := make([]syncResult, 0, len(leagues))
	failed := false
	total := 0
	for _, cfg := range leagues {
		store, err := c.storeFor(cfg.ID)
		var a adapter.Adapter
		if err == nil {
			a, err = c.NewAdapter(cfg.ID)
		}
		var n int
		if err == nil {
			n, err = c.fetchAndSave(store, a, cfg.ID, now)
		}
		r := syncResult{league: cfg.ID, synced: n, ok: err == nil}
		if err != nil {
			failed = true
			r.errText = err.Error()
			fmt.Fprintf(c.Err, "kickoff sync: %s: %v (last good cache preserved)\n", cfg.ID, err)
		} else {
			total += n
			if !asJSON {
				fmt.Fprintf(c.Out, "Synced %d matches (%s).\n", n, cfg.ID)
			}
		}
		results = append(results, r)
	}
	if asJSON {
		c.printSyncAllJSON(results, total, !failed, now)
	}
	if failed {
		return exitData
	}
	return exitOK
}

// printSyncAllJSON reports a multi-league sync as one document.
func (c *CLI) printSyncAllJSON(results []syncResult, total int, ok bool, now time.Time) {
	leagues := make([]map[string]any, 0, len(results))
	for _, r := range results {
		entry := map[string]any{
			"league": string(r.league), "synced": r.synced, "ok": r.ok,
		}
		if !r.ok {
			entry["error"] = r.errText
		}
		leagues = append(leagues, entry)
	}
	doc := map[string]any{
		"schemaVersion": output.SchemaVersion,
		"command":       "sync",
		"league":        "all",
		"synced":        total,
		"ok":            ok,
		"leagues":       leagues,
		"generatedAt":   now.Format(time.RFC3339),
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
}

func adapterSeason(a adapter.Adapter) string {
	type seasoner interface{ Season() string }
	if s, ok := a.(seasoner); ok {
		return s.Season()
	}
	return ""
}

// recordFailedSync preserves existing matches while recording the
// failed attempt; with no prior cache it writes a failure snapshot
// so "failed" stays distinguishable from "missing".
func (c *CLI) recordFailedSync(store *storage.FileStore, a adapter.Adapter, league model.OrganizationID, now time.Time, fetchErr error) {
	prev, ok, err := store.Load()
	if err != nil || !ok {
		_ = store.Save(storage.Snapshot{Matches: []model.Match{}, Source: model.SourceState{
			SourceURL: a.SourceURL(), Organization: league, Season: adapterSeason(a),
			LastAttemptAt: &now, LastAttemptError: fetchErr.Error(),
		}})
		return
	}
	prev.Source.LastAttemptAt = &now
	prev.Source.LastAttemptError = fetchErr.Error()
	_ = store.Save(prev)
}

func (c *CLI) printSyncJSON(league model.OrganizationID, a adapter.Adapter, n int, now time.Time, fetchErr error) {
	doc := map[string]any{
		"schemaVersion": output.SchemaVersion,
		"command":       "sync",
		"league":        string(league),
		"synced":        n,
		"ok":            fetchErr == nil,
		"source": map[string]any{
			"url": a.SourceURL(), "season": adapterSeason(a),
			"lastAttemptAt": now.Format(time.RFC3339),
		},
		"generatedAt": now.Format(time.RFC3339),
	}
	if fetchErr != nil {
		doc["error"] = fetchErr.Error()
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(doc)
}

// --- matches ---

func (c *CLI) runMatches(args []string) int {
	fs := flag.NewFlagSet("matches", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	leagueFlag := fs.String("league", "", "organization id (default: all leagues)")
	tzFlag := fs.String("timezone", model.DefaultTimezone, "IANA timezone")
	todayFlag := fs.Bool("today", false, "today's matches")
	tomorrowFlag := fs.Bool("tomorrow", false, "tomorrow's matches")
	daysFlag := fs.Int("days", -1, "calendar days starting today")
	jsonFlag := fs.Bool("json", false, "JSON output")
	cacheDir := fs.String("cache-dir", c.CacheDir, "cache directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff matches: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	leagues, err := resolveLeagues(*leagueFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff matches: %v\n", err)
		return exitUsage
	}
	loc, err := parseLocation(*tzFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff matches: %v\n", err)
		return exitUsage
	}
	days := 1
	tomorrow := false
	set := 0
	if *todayFlag {
		set++
	}
	if *tomorrowFlag {
		set++
	}
	if *daysFlag >= 0 {
		set++
	}
	if set > 1 {
		fmt.Fprintf(c.Err, "kickoff matches: --today, --tomorrow and --days are mutually exclusive\n")
		return exitUsage
	}
	if *tomorrowFlag {
		tomorrow = true
	} else if *daysFlag >= 0 {
		days = *daysFlag
	}
	if days < 1 {
		fmt.Fprintf(c.Err, "kickoff matches: --days must be >= 1\n")
		return exitUsage
	}
	c.CacheDir = *cacheDir
	now := c.Now()
	loaded := c.loadLeagueCaches(leagues)
	if len(loaded) == 0 {
		return c.noCache("matches", leagues, *tzFlag, *jsonFlag, nil)
	}
	var start, end time.Time
	if tomorrow {
		start, end = query.SingleDayWindow(now, loc, 1)
		days = 1
	} else {
		start, end = query.DayWindow(now, loc, days)
	}
	// One InRange call over the merged leagues keeps global kickoff order.
	filtered := query.InRange(leagueMatches(loaded), start, end)
	filters := output.Filters{League: leagueFilterName(leagues), Timezone: *tzFlag, Days: &days, Tomorrow: tomorrow}
	if *jsonFlag {
		if len(leagues) == 1 {
			c.printEnvelope("matches", filtered, filters, loaded[0].snap, *tzFlag, now)
		} else {
			c.printMultiEnvelope("matches", filtered, filters, loaded, *tzFlag, now)
		}
		return exitOK
	}
	if len(leagues) == 1 {
		fmt.Fprint(c.Out, output.Table(withLocation(filtered, loc), loc))
	} else {
		fmt.Fprint(c.Out, output.TableWithLeague(filtered, loc))
	}
	for _, l := range loaded {
		c.warnIfStale(l.snap, now)
	}
	return exitOK
}

// runCalendar exports the selected date range as an iCalendar file suitable
// for opening in Apple Calendar (or importing into another calendar app).
func (c *CLI) runCalendar(args []string) int {
	fs := flag.NewFlagSet("calendar", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	leagueFlag := fs.String("league", string(model.DefaultOrganization), "organization id")
	tzFlag := fs.String("timezone", model.DefaultTimezone, "IANA timezone")
	todayFlag := fs.Bool("today", false, "today's matches")
	tomorrowFlag := fs.Bool("tomorrow", false, "tomorrow's matches")
	daysFlag := fs.Int("days", -1, "calendar days starting today")
	outputFlag := fs.String("output", "", "output .ics file")
	openFlag := fs.Bool("open", false, "open the file in the default calendar app")
	allFlag := fs.Bool("all-leagues", false, "include all supported leagues")
	selectFlag := fs.Bool("select", false, "interactively select matches")
	cacheDir := fs.String("cache-dir", c.CacheDir, "cache directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff calendar: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	leagueExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "league" {
			leagueExplicit = true
		}
	})
	leagueID, err := parseLeague(*leagueFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff calendar: %v\n", err)
		return exitUsage
	}
	if *allFlag && leagueExplicit {
		fmt.Fprintln(c.Err, "kickoff calendar: --all-leagues and --league are mutually exclusive")
		return exitUsage
	}
	loc, err := parseLocation(*tzFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff calendar: %v\n", err)
		return exitUsage
	}
	set := 0
	if *todayFlag {
		set++
	}
	if *tomorrowFlag {
		set++
	}
	if *daysFlag >= 0 {
		set++
	}
	if set > 1 {
		fmt.Fprintln(c.Err, "kickoff calendar: --today, --tomorrow and --days are mutually exclusive")
		return exitUsage
	}
	days := 1
	var start, end time.Time
	now := c.Now()
	if *tomorrowFlag {
		start, end = query.SingleDayWindow(now, loc, 1)
	} else {
		if *daysFlag >= 0 {
			days = *daysFlag
		}
		if days < 1 {
			fmt.Fprintln(c.Err, "kickoff calendar: --days must be >= 1")
			return exitUsage
		}
		start, end = query.DayWindow(now, loc, days)
	}
	c.CacheDir = *cacheDir
	var matches []model.Match
	var snapshots []storage.Snapshot
	if *allFlag {
		for _, cfg := range league.Supported() {
			store, storeErr := c.storeFor(cfg.ID)
			if storeErr != nil {
				continue
			}
			snap, exists, loadErr := store.Load()
			if loadErr != nil || !exists {
				fmt.Fprintf(c.Err, "warning: skipping %s (run 'kickoff sync --league %s')\n", cfg.Name, cfg.ID)
				continue
			}
			matches = append(matches, query.InRange(query.ForLeague(snap.Matches, cfg.ID), start, end)...)
			snapshots = append(snapshots, snap)
		}
		if len(snapshots) == 0 {
			fmt.Fprintln(c.Err, "kickoff calendar: no league caches available")
			return exitData
		}
	} else {
		snap, ok, loadErr := c.loadStore(leagueID)
		if loadErr != nil || !ok {
			cfg, cfgErr := league.ByID(leagueID)
			if cfgErr != nil {
				cfg = league.League{ID: leagueID}
			}
			return c.noCache("calendar", []league.League{cfg}, *tzFlag, false, loadErr)
		}
		matches = query.InRange(query.ForLeague(snap.Matches, leagueID), start, end)
		snapshots = append(snapshots, snap)
	}
	if *selectFlag && len(matches) > 0 {
		for i, m := range matches {
			fmt.Fprintf(c.Out, "[%d] %s — %s — %s\n", i+1, m.Organization, m.StartTime.In(loc).Format("15:04"), m.Home.Name+" - "+m.Away.Name)
		}
		fmt.Fprint(c.Out, "Seçilecek maçlar (örn. 1,3): ")
		line, scanErr := bufio.NewReader(c.In).ReadString('\n')
		if scanErr != nil && strings.TrimSpace(line) == "" {
			fmt.Fprintln(c.Err, "kickoff calendar: selection input failed")
			return exitUsage
		}
		chosen, parseErr := calendar.ParseSelection(line, len(matches))
		if parseErr != nil {
			fmt.Fprintf(c.Err, "kickoff calendar: %v\n", parseErr)
			return exitUsage
		}
		selected := make([]model.Match, 0, len(chosen))
		for _, n := range chosen {
			selected = append(selected, matches[n-1])
		}
		matches = selected
	}
	path := *outputFlag
	if path == "" {
		path = "kickoff-matches-" + now.In(loc).Format("2006-01-02") + ".ics"
	}
	if err := os.WriteFile(path, []byte(calendar.Render(matches, now)), 0644); err != nil {
		fmt.Fprintf(c.Err, "kickoff calendar: write %s: %v\n", path, err)
		return exitData
	}
	if *openFlag {
		if err := exec.Command("open", path).Run(); err != nil {
			fmt.Fprintf(c.Err, "kickoff calendar: open %s: %v\n", path, err)
			return exitData
		}
	}
	fmt.Fprintf(c.Out, "Exported %d matches to %s\n", len(matches), path)
	for _, snap := range snapshots {
		c.warnIfStale(snap, now)
	}
	return exitOK
}

// --- next ---

func (c *CLI) runNext(args []string) int {
	fs := flag.NewFlagSet("next", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	leagueFlag := fs.String("league", "", "organization id (default: all leagues)")
	tzFlag := fs.String("timezone", model.DefaultTimezone, "IANA timezone")
	teamFlag := fs.String("team", "", "team name")
	jsonFlag := fs.Bool("json", false, "JSON output")
	cacheDir := fs.String("cache-dir", c.CacheDir, "cache directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff next: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	if strings.TrimSpace(*teamFlag) == "" {
		fmt.Fprintf(c.Err, "kickoff next: --team is required\n")
		return exitUsage
	}
	leagues, err := resolveLeagues(*leagueFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff next: %v\n", err)
		return exitUsage
	}
	loc, err := parseLocation(*tzFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff next: %v\n", err)
		return exitUsage
	}
	c.CacheDir = *cacheDir
	now := c.Now()
	loaded := c.loadLeagueCaches(leagues)
	if len(loaded) == 0 {
		return c.noCache("next", leagues, *tzFlag, *jsonFlag, nil)
	}
	all := leagueMatches(loaded)
	filters := output.Filters{League: leagueFilterName(leagues), Timezone: *tzFlag, Team: *teamFlag}
	teamMatches := query.ForTeam(all, *teamFlag)
	if len(teamMatches) == 0 {
		msg := fmt.Sprintf("kickoff next: team %q not found", *teamFlag)
		if sug := suggestTeams(all, *teamFlag); len(sug) > 0 {
			msg += fmt.Sprintf(" (did you mean: %s?)", strings.Join(sug, ", "))
		}
		if *jsonFlag {
			if len(leagues) == 1 {
				c.printEnvelope("next", []model.Match{}, filters, loaded[0].snap, *tzFlag, now)
			} else {
				c.printMultiEnvelope("next", []model.Match{}, filters, loaded, *tzFlag, now)
			}
		}
		fmt.Fprintln(c.Err, msg)
		return exitData
	}
	next := query.NextForTeam(all, *teamFlag, now.UTC())
	var out []model.Match
	if next != nil {
		out = []model.Match{*next}
	}
	if *jsonFlag {
		if len(leagues) == 1 {
			c.printEnvelope("next", out, filters, loaded[0].snap, *tzFlag, now)
		} else {
			c.printMultiEnvelope("next", out, filters, loaded, *tzFlag, now)
		}
		return exitOK
	}
	if next == nil {
		fmt.Fprintf(c.Out, "No upcoming match for %s.\n", *teamFlag)
	} else if len(leagues) == 1 {
		fmt.Fprint(c.Out, output.Table(withLocation(out, loc), loc))
	} else {
		fmt.Fprint(c.Out, output.TableWithLeague(out, loc))
	}
	for _, l := range loaded {
		c.warnIfStale(l.snap, now)
	}
	return exitOK
}

// --- leagues ---

func (c *CLI) runLeagues(args []string) int {
	fs := flag.NewFlagSet("leagues", flag.ContinueOnError)
	fs.SetOutput(c.Err)
	jsonFlag := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff leagues: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	orgs := league.Organizations()
	if *jsonFlag {
		doc := output.LeaguesEnvelope{SchemaVersion: output.SchemaVersion, Command: "leagues", Organizations: orgs, GeneratedAt: c.Now().UTC()}
		enc := json.NewEncoder(c.Out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(doc)
		return exitOK
	}
	fmt.Fprintf(c.Out, "%-18s  %s\n", "ID", "NAME")
	for _, o := range orgs {
		fmt.Fprintf(c.Out, "%-18s  %s\n", o.ID, o.Name)
	}
	return exitOK
}

// --- shared helpers ---

func (c *CLI) loadStore(league model.OrganizationID) (storage.Snapshot, bool, error) {
	store, err := c.storeFor(league)
	if err != nil {
		return storage.Snapshot{}, false, err
	}
	return store.Load()
}

// noCache handles missing/unreadable caches: text hint on stderr
// (exit 1), or a parseable hasCache=false envelope in --json mode
// (exit 1). The hint always names the exact sync command that fixes it.
func (c *CLI) noCache(command string, leagues []league.League, tz string, asJSON bool, loadErr error) int {
	if asJSON {
		snap := storage.Snapshot{}
		c.printEnvelope(command, []model.Match{}, output.Filters{League: leagueFilterName(leagues), Timezone: tz}, snap, tz, c.Now())
	}
	if len(leagues) == 1 {
		if loadErr != nil {
			fmt.Fprintf(c.Err, "kickoff %s: cache unreadable (%v); run 'kickoff sync --league %s' to refresh\n",
				command, loadErr, leagues[0].ID)
		} else {
			fmt.Fprintf(c.Err, "kickoff %s: no cached data; run 'kickoff sync --league %s' first\n",
				command, leagues[0].ID)
		}
		return exitData
	}
	fmt.Fprintf(c.Err, "kickoff %s: no cached data; run 'kickoff sync' to fetch all leagues\n", command)
	return exitData
}

func (c *CLI) printEnvelope(command string, matches []model.Match, filters output.Filters, snap storage.Snapshot, tz string, now time.Time) {
	if matches == nil {
		matches = []model.Match{}
	}
	var age *int64
	if snap.Source.LastSuccessfulCheck != nil {
		s := int64(now.UTC().Sub(*snap.Source.LastSuccessfulCheck) / time.Second)
		age = &s
	}
	env := output.Envelope{
		SchemaVersion: output.SchemaVersion,
		Command:       command,
		Matches:       matches,
		Filters:       filters,
		Timezone:      tz,
		Source: output.SourceInfo{
			URL: aURL(snap, filters.League), Season: snap.Source.Season,
			LastSuccessfulCheck: snap.Source.LastSuccessfulCheck,
			LastAttemptAt:       snap.Source.LastAttemptAt,
			LastAttemptError:    snap.Source.LastAttemptError,
		},
		Freshness: output.Freshness{
			HasCache: snap.Source.LastSuccessfulCheck != nil || len(matches) > 0 || snap.Source.LastAttemptAt != nil,
			Stale:    storage.IsStale(snap, now.UTC()),
		},
		GeneratedAt: now.UTC(),
	}
	env.Freshness.AgeSeconds = age
	if env.Source.URL == "" {
		env.Source.URL = leagueFeedURL(filters.League)
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(env)
}

func aURL(snap storage.Snapshot, leagueID string) string {
	if snap.Source.SourceURL != "" {
		return snap.Source.SourceURL
	}
	return leagueFeedURL(leagueID)
}

// printMultiEnvelope prints a query envelope merged from several league
// caches (filters.league is "all"). Freshness is an OR-aggregate:
// hasCache when any cache loaded, stale when any loaded cache is stale,
// ageSeconds tracking the stalest success. Source carries the stalest
// snapshot's provenance — the weakest link, never the freshest — and
// organizations lists exactly the leagues included, so agents can tell
// partial coverage (some leagues skipped, see stderr) from full.
func (c *CLI) printMultiEnvelope(command string, matches []model.Match, filters output.Filters, loaded []loadedLeague, tz string, now time.Time) {
	if matches == nil {
		matches = []model.Match{}
	}
	snaps := make([]storage.Snapshot, 0, len(loaded))
	for _, l := range loaded {
		snaps = append(snaps, l.snap)
	}
	var (
		hasCache  bool
		stale     bool
		pick      *storage.Snapshot
		pickKnown bool
		pickAge   time.Duration
		maxAge    *int64
	)
	for i := range snaps {
		s := &snaps[i]
		if s.Source.LastSuccessfulCheck != nil || len(matches) > 0 || s.Source.LastAttemptAt != nil {
			hasCache = true
		}
		if storage.IsStale(*s, now.UTC()) {
			stale = true
		}
		age := model.AgeSinceSuccess(s.Source, now.UTC())
		if s.Source.LastSuccessfulCheck != nil {
			secs := int64(now.UTC().Sub(*s.Source.LastSuccessfulCheck) / time.Second)
			if maxAge == nil || secs > *maxAge {
				v := secs
				maxAge = &v
			}
		}
		// Stalest wins; never-synced (age < 0) beats every success.
		if !pickKnown || (age < 0 && pickAge >= 0) || (age >= 0 && pickAge >= 0 && age > pickAge) {
			pick, pickKnown, pickAge = s, true, age
		}
	}
	src := output.SourceInfo{}
	if pick != nil {
		src = output.SourceInfo{
			URL: pick.Source.SourceURL, Season: pick.Source.Season,
			LastSuccessfulCheck: pick.Source.LastSuccessfulCheck,
			LastAttemptAt:       pick.Source.LastAttemptAt,
			LastAttemptError:    pick.Source.LastAttemptError,
		}
	}
	env := output.Envelope{
		SchemaVersion: output.SchemaVersion,
		Command:       command,
		Matches:       matches,
		Filters:       filters,
		Timezone:      tz,
		Source:        src,
		Freshness:     output.Freshness{HasCache: hasCache, AgeSeconds: maxAge, Stale: stale},
		Organizations: leagueOrganizations(loaded),
		GeneratedAt:   now.UTC(),
	}
	enc := json.NewEncoder(c.Out)
	enc.SetIndent("", "  ")
	_ = enc.Encode(env)
}

// leagueFeedURL resolves the feed address for an envelope whose snapshot
// carries no URL (e.g. no cache yet); unknown IDs fall back to "".
func leagueFeedURL(leagueID string) string {
	if l, err := league.ByID(model.OrganizationID(leagueID)); err == nil {
		return l.FeedURL
	}
	return ""
}

func (c *CLI) warnIfStale(snap storage.Snapshot, now time.Time) {
	age := storage.AgeSinceSuccess(snap, now.UTC())
	if age < 0 {
		fmt.Fprintf(c.Err, "warning: no successful sync recorded\n")
		return
	}
	if age > storage.StaleThreshold {
		fmt.Fprintf(c.Err, "warning: data is %s old (last sync %s)\n",
			age.Round(time.Hour), snap.Source.LastSuccessfulCheck.Format(time.RFC3339))
	}
}

// withLocation is a no-op anchor: match instants are UTC; display
// converts to loc inside output.Table.
func withLocation(in []model.Match, _ *time.Location) []model.Match { return in }

// suggestTeams offers substring candidates for a misspelled team.
func suggestTeams(matches []model.Match, want string) []string {
	w := model.NormalizeTeamName(want)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		for _, t := range []model.Team{m.Home, m.Away} {
			norm := model.NormalizeTeamName(t.Name)
			if seen[norm] {
				continue
			}
			seen[norm] = true
			if strings.Contains(norm, w) || (w != "" && strings.Contains(w, norm)) {
				out = append(out, t.Name)
			}
		}
	}
	sort.Strings(out)
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}
