//go:build sailapple

package localproject

import (
	"context"

	"github.com/Sourcehaven-BV/rela/pkg/relaapp"
)

// Replica exposes only rela's owner-scoped document sync operations.
func (p *Project) Replica() interface {
	ReplicaDefinition(context.Context) (relaapp.ReplicaDefinition, error)
	ReplicaRows(context.Context) (relaapp.ReplicaSnapshot, error)
	ApplyReplicaRow(context.Context, string, relaapp.ReplicaRow, bool) error
} {
	return p.project
}
