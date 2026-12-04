package state

import (
	"context"

	"github.com/getrunkite/runkite/internal/models"
)

// PolicyOverlayStore loads grants and mandatory review rules from one database
// snapshot. The control plane uses all tenants' rows to build its policy engine;
// this is not a tenant-facing search or pagination interface.
// Implementations must return no snapshot if either read or commit fails.
type PolicyOverlayStore interface {
	LoadPolicyOverlaySnapshot(context.Context) (*models.PolicyOverlaySnapshot, error)
}
