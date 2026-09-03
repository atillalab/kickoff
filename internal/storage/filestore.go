package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/atillalab/kickoff/internal/model"
)

// StaleThreshold marks cached data as stale when the last successful
// sync is older than this (TODO §4). Daily sync is the intended
// cadence, so 30h tolerates scheduling jitter while still flagging
// a missed run.
const StaleThreshold = 30 * time.Hour

// DefaultDir returns the per-user cache directory, overridable via
// KICKOFF_CACHE_DIR (used by tests). The directory is created on save.
func DefaultDir() (string, error) {
	if dir := os.Getenv("KICKOFF_CACHE_DIR"); dir != "" {
		return dir, nil
	}
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("storage: user cache dir: %w", err)
	}
	return filepath.Join(base, "kickoff"), nil
}

// DefaultPath returns the cache file for one organization/season.
// The season slug (e.g. "epl-2026") identifies the feed, so different
// organizations and seasons never share a file. Callers passing an
// empty slug get the legacy "<league>.json" path.
func DefaultPath(league model.OrganizationID, seasonSlug string) (string, error) {
	dir, err := DefaultDir()
	if err != nil {
		return "", err
	}
	name := string(league) + ".json"
	if seasonSlug != "" {
		name = seasonSlug + ".json"
	}
	return filepath.Join(dir, name), nil
}

// FileStore persists snapshots as JSON files with atomic writes.
type FileStore struct {
	path string
}

// NewFileStore returns a store backed by path.
func NewFileStore(path string) *FileStore { return &FileStore{path: path} }

// NewFileStoreForLeagueSeason returns a store at the default path
// for one organization/season.
func NewFileStoreForLeagueSeason(league model.OrganizationID, seasonSlug string) (*FileStore, error) {
	p, err := DefaultPath(league, seasonSlug)
	if err != nil {
		return nil, err
	}
	return NewFileStore(p), nil
}

// Path reports the backing file (for diagnostics).
func (s *FileStore) Path() string { return s.path }

// Load reads the snapshot. ok=false with nil error means no cache yet
// (missing file). A corrupt file returns an error and is never removed,
// so a later successful save can still overwrite it — failed reads
// preserve the last good bytes on disk.
func (s *FileStore) Load() (snap Snapshot, ok bool, err error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return Snapshot{}, false, nil
		}
		return Snapshot{}, false, fmt.Errorf("storage: read %s: %w", s.path, err)
	}
	var raw Snapshot
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&raw); err != nil {
		return Snapshot{}, false, fmt.Errorf("storage: parse %s: %w", s.path, err)
	}
	if raw.SchemaVersion != SnapshotSchemaVersion {
		return Snapshot{}, false, fmt.Errorf("storage: parse %s: unsupported schemaVersion %d", s.path, raw.SchemaVersion)
	}
	if raw.Matches == nil {
		raw.Matches = []model.Match{}
	}
	return raw, true, nil
}

// Save writes snap atomically: encode to a temp file in the same
// directory, fsync, then rename over the target. A crash mid-write
// never leaves a half-written cache behind (TODO §4).
func (s *FileStore) Save(snap Snapshot) error {
	snap.SchemaVersion = SnapshotSchemaVersion
	if snap.Matches == nil {
		snap.Matches = []model.Match{}
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("storage: mkdir %s: %w", dir, err)
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return fmt.Errorf("storage: encode: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".kickoff-*.tmp")
	if err != nil {
		return fmt.Errorf("storage: temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("storage: write temp: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("storage: fsync temp: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close temp: %w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("storage: chmod temp: %w", err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("storage: replace %s: %w", s.path, err)
	}
	return nil
}

// AgeSinceSuccess returns time since the snapshot's last good sync,
// or -1 when it never succeeded (=> "no data", TODO §4).
func AgeSinceSuccess(snap Snapshot, now time.Time) time.Duration {
	return model.AgeSinceSuccess(snap.Source, now)
}

// IsStale reports whether cached data is older than StaleThreshold
// or never successfully synced.
func IsStale(snap Snapshot, now time.Time) bool {
	age := AgeSinceSuccess(snap, now)
	return age < 0 || age > StaleThreshold
}
