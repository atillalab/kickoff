// Package adapter defines the source interface.
//
// Each upstream (Fixture Download JSON first, then ICS/API per
// TODO §3 and "Daha sonra") implements Adapter and converts raw
// records into model.Match without inventing missing fields.
package adapter

import (
	"context"

	"github.com/atillalab/kickoff/internal/model"
)

// Adapter fetches fixtures for one organization/season.
type Adapter interface {
	// OrganizationID is e.g. "premier-league".
	OrganizationID() model.OrganizationID
	// SourceURL is the exact upstream address; configurable, never
	// hard-coded in multiple places (TODO §3).
	SourceURL() string
	// Fetch downloads, validates and normalizes fixtures.
	Fetch(ctx context.Context) ([]model.Match, error)
}
