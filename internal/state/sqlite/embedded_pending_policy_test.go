package sqlite

import (
	"context"
	"testing"

	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestEmbeddedPendingPolicyRevision(t *testing.T) {
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Init(tenant.SystemContext(t.Context())); err != nil {
		t.Fatal(err)
	}
	conformance.RunEmbeddedPendingPolicyRevision(t, s, func(ctx context.Context, id, revision, key string) error {
		_, err := s.db.ExecContext(ctx, `UPDATE pending_actions SET policy_revision=?,pending_key=? WHERE id=?`, revision, key, id)
		return err
	})
}
