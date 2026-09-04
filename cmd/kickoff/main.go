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
  --league NAME      organization id: premier-league (default) or champions-league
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
	leagueFlag := fs.String("league", string(model.DefaultOrganization), "organization id")
	jsonFlag := fs.Bool("json", false, "JSON output")
	cacheDir := fs.String("cache-dir", c.CacheDir, "cache directory")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Err, "kickoff sync: unexpected argument %q\n", fs.Arg(0))
		return exitUsage
	}
	league, err := parseLeague(*leagueFlag)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitUsage
	}
	c.CacheDir = *cacheDir
	store, err := c.storeFor(league)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitData
	}
	a, err := c.NewAdapter(league)
	if err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: %v\n", err)
		return exitUsage
	}
	now := c.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	matches, err := a.Fetch(ctx)
	if err != nil {
		c.recordFailedSync(store, a, league, now, err)
		if *jsonFlag {
			c.printSyncJSON(league, a, 0, now, err)
		} else {
			fmt.Fprintf(c.Err, "kickoff sync: fetch failed: %v (last good cache preserved)\n", err)
		}
		return exitData
	}
	season := adapterSeason(a)
	snap := storage.Snapshot{Matches: matches, Source: model.SourceState{
		SourceURL: a.SourceURL(), Organization: league, Season: season,
		LastSuccessfulCheck: &now, LastAttemptAt: &now,
	}}
	if err := store.Save(snap); err != nil {
		fmt.Fprintf(c.Err, "kickoff sync: save: %v\n", err)
		return exitData
	}
	if *jsonFlag {
		c.printSyncJSON(league, a, len(matches), now, nil)
	} else {
		fmt.Fprintf(c.Out, "Synced %d matches (%s).\n", len(matches), league)
	}
	return exitOK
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
	leagueFlag := fs.String("league", string(model.DefaultOrganization), "organization id")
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
	league, err := parseLeague(*leagueFlag)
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
	snap, ok, err := c.loadStore(league)
	if err != nil || !ok {
		return c.noCache("matches", league, *tzFlag, *jsonFlag, err)
	}
	var start, end time.Time
	if tomorrow {
		start, end = query.SingleDayWindow(now, loc, 1)
		days = 1
	} else {
		start, end = query.DayWindow(now, loc, days)
	}
	filtered := query.InRange(query.ForLeague(snap.Matches, league), start, end)
	filters := output.Filters{League: string(league), Timezone: *tzFlag, Days: &days, Tomorrow: tomorrow}
	if *jsonFlag {
		c.printEnvelope("matches", filtered, filters, snap, *tzFlag, now)
		return exitOK
	}
	fmt.Fprint(c.Out, output.Table(withLocation(filtered, loc), loc))
	c.warnIfStale(snap, now)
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
			return c.noCache("calendar", leagueID, *tzFlag, false, loadErr)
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
	leagueFlag := fs.String("league", string(model.DefaultOrganization), "organization id")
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
	league, err := parseLeague(*leagueFlag)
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
	snap, ok, err := c.loadStore(league)
	if err != nil || !ok {
		return c.noCache("next", league, *tzFlag, *jsonFlag, err)
	}
	leagueMatches := query.ForLeague(snap.Matches, league)
	teamMatches := query.ForTeam(leagueMatches, *teamFlag)
	if len(teamMatches) == 0 {
		msg := fmt.Sprintf("kickoff next: team %q not found", *teamFlag)
		if sug := suggestTeams(leagueMatches, *teamFlag); len(sug) > 0 {
			msg += fmt.Sprintf(" (did you mean: %s?)", strings.Join(sug, ", "))
		}
		if *jsonFlag {
			c.printEnvelope("next", []model.Match{}, output.Filters{League: string(league), Timezone: *tzFlag, Team: *teamFlag}, snap, *tzFlag, now)
		}
		fmt.Fprintln(c.Err, msg)
		return exitData
	}
	next := query.NextForTeam(leagueMatches, *teamFlag, now.UTC())
	var out []model.Match
	if next != nil {
		out = []model.Match{*next}
	}
	if *jsonFlag {
		c.printEnvelope("next", out, output.Filters{League: string(league), Timezone: *tzFlag, Team: *teamFlag}, snap, *tzFlag, now)
		return exitOK
	}
	if next == nil {
		fmt.Fprintf(c.Out, "No upcoming match for %s.\n", *teamFlag)
	} else {
		fmt.Fprint(c.Out, output.Table(withLocation(out, loc), loc))
	}
	c.warnIfStale(snap, now)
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

// noCache handles missing/corrupt cache: text error on stderr (exit 1),
// or a parseable hasCache=false envelope in --json mode (exit 1).
func (c *CLI) noCache(command string, league model.OrganizationID, tz string, asJSON bool, loadErr error) int {
	if asJSON {
		snap := storage.Snapshot{}
		c.printEnvelope(command, []model.Match{}, output.Filters{League: string(league), Timezone: tz}, snap, tz, c.Now())
	}
	if loadErr != nil {
		fmt.Fprintf(c.Err, "kickoff %s: cache unreadable (%v); run 'kickoff sync' to refresh\n", command, loadErr)
	} else {
		fmt.Fprintf(c.Err, "kickoff %s: no cached data; run 'kickoff sync' first\n", command)
	}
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
