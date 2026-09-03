package storage

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

func testMatch(id string) model.Match {
	return model.Match{
		ID: id, SourceID: id, Organization: model.OrganizationPremierLeague,
		Season: "2026-2027", Home: model.NewTeam("Arsenal"), Away: model.NewTeam("Chelsea"),
		Status: model.StatusScheduled,
	}
}

func TestDefaultPathSeparatesOrgAndSeason(t *testing.T) {
	t.Setenv("KICKOFF_CACHE_DIR", t.TempDir())
	pl, err := DefaultPath(model.OrganizationPremierLeague, "epl-2026")
	if err != nil {
		t.Fatal(err)
	}
	ucl, err := DefaultPath(model.OrganizationChampionsLeague, "champions-league-2026")
	if err != nil {
		t.Fatal(err)
	}
	if pl == ucl {
		t.Errorf("cache paths collide: %q", pl)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(filepath.Join(dir, "premier-league.json"))
	now := time.Now().UTC().Truncate(time.Second)
	snap := Snapshot{Matches: []model.Match{testMatch("a")}, Source: model.SourceState{
		SourceURL: "https://example.invalid/feed", Organization: model.OrganizationPremierLeague,
		LastSuccessfulCheck: &now, LastAttemptAt: &now,
	}}
	if err := s.Save(snap); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Load()
	if err != nil || !ok {
		t.Fatalf("Load = ok=%v err=%v", ok, err)
	}
	if got.SchemaVersion != SnapshotSchemaVersion || len(got.Matches) != 1 || got.Matches[0].ID != "a" {
		t.Errorf("unexpected snapshot: %+v", got)
	}
}

func TestLoadMissingIsNotError(t *testing.T) {
	s := NewFileStore(filepath.Join(t.TempDir(), "nope.json"))
	_, ok, err := s.Load()
	if err != nil || ok {
		t.Errorf("missing = ok=%v err=%v, want ok=false err=nil", ok, err)
	}
}

func TestLoadCorruptKeepsBytes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "premier-league.json")
	s := NewFileStore(p)
	if err := s.Save(Snapshot{Matches: []model.Match{testMatch("good")}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(p)
	if err := os.WriteFile(p, []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Load(); err == nil {
		t.Fatal("expected parse error")
	}
	// Failed read must not delete or repair the file by itself.
	after, _ := os.ReadFile(p)
	if string(after) != "{broken" {
		t.Error("corrupt file was modified by failed load")
	}
	_ = before
	// A later successful save recovers.
	if err := s.Save(Snapshot{Matches: []model.Match{testMatch("recovered")}}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Load()
	if err != nil || !ok || got.Matches[0].ID != "recovered" {
		t.Errorf("recovery failed: ok=%v err=%v %+v", ok, err, got)
	}
}

func TestEmptyVsMissingDistinguishable(t *testing.T) {
	dir := t.TempDir()
	missing := NewFileStore(filepath.Join(dir, "missing.json"))
	if _, ok, _ := missing.Load(); ok {
		t.Error("missing should report ok=false")
	}
	empty := NewFileStore(filepath.Join(dir, "empty.json"))
	now := time.Now().UTC()
	if err := empty.Save(Snapshot{Matches: []model.Match{}, Source: model.SourceState{LastSuccessfulCheck: &now, LastAttemptAt: &now}}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := empty.Load()
	if err != nil || !ok {
		t.Fatalf("empty Load = ok=%v err=%v", ok, err)
	}
	if got.Matches == nil || len(got.Matches) != 0 {
		t.Error("valid empty data must load as empty non-nil list")
	}
}

func TestStaleLogic(t *testing.T) {
	now := time.Now().UTC()
	old := now.Add(-48 * time.Hour)
	if !IsStale(Snapshot{Source: model.SourceState{LastSuccessfulCheck: &old}}, now) {
		t.Error("48h old data should be stale")
	}
	fresh := now.Add(-time.Hour)
	if IsStale(Snapshot{Source: model.SourceState{LastSuccessfulCheck: &fresh}}, now) {
		t.Error("1h old data should not be stale")
	}
	if !IsStale(Snapshot{}, now) {
		t.Error("never-synced data should be stale")
	}
	if got := AgeSinceSuccess(Snapshot{}, now); got != -1 {
		t.Errorf("never-synced age = %v, want -1", got)
	}
}
