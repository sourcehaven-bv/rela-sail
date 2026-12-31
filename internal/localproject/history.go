//go:build sailapple

package localproject

import (
	"context"

	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

// History provides version tags for the embedded personal workspace.
func (p *Project) History() relaapp.LocalHistory { return p.project }

// Replica exposes only rela's owner-scoped document sync operations.
func (p *Project) Replica() interface {
	ReplicaRows(context.Context) (relaapp.ReplicaSnapshot, error)
	ApplyReplicaRow(context.Context, string, relaapp.ReplicaRow, bool) error
} {
	return p.project
}
