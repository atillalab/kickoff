// Package storage persists normalized fixtures in a per-user JSON
// cache (TODO §4). Writes must be atomic; network/parse failures must
// keep the last good snapshot. Empty-valid, missing and failed-update
// states stay distinguishable.
package storage

import (
	"github.com/atillalab/kickoff/internal/model"
)

// SnapshotSchemaVersion versions the on-disk cache format.
const SnapshotSchemaVersion = 1

// Snapshot is the unit persisted to disk.
type Snapshot struct {
	SchemaVersion int               `json:"schemaVersion"`
	Matches       []model.Match     `json:"matches"`
	Source        model.SourceState `json:"source"`
}

// Store loads and saves snapshots.
type Store interface {
	Load() (Snapshot, bool, error)
	Save(s Snapshot) error
}
