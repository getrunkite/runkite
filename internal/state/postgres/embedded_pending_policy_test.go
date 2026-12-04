package postgres

import (
	"context"
	"os"
	"testing"

	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestEmbeddedPendingPolicyRevisionLive(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not configured")
	}
	ctx := tenant.SystemContext(t.Context())
	s, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	conformance.RunEmbeddedPendingPolicyRevision(t, s, func(ctx context.Context, id, revision, key string) error {
		_, err := s.pool.Exec(ctx, `UPDATE pending_actions SET policy_revision=$1,pending_key=$2 WHERE id=$3`, revision, key, id)
		return err
	})
}
