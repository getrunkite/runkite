package mysql

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestPolicyPublicationReplayMySQLLive(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is not configured")
	}
	ctx := tenant.SystemContext(t.Context())
	store, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	conformance.RunPolicyPublicationReplay(t, store)
}

func TestPolicyAuthorityMySQLLive(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is not configured")
	}
	ctx := tenant.SystemContext(t.Context())
	store, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	conformance.RunPolicyAuthority(t, store, func(ctx context.Context) (state.Store, error) { return New(ctx, dsn) })
}

func TestPolicyLedgerMySQLLive(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is not configured")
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
	if err := s.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	fault := func(enabled bool) error {
		// Cleanup must remain possible after the test context is canceled. A
		// CHECK constraint needs only database-scoped ALTER, including with
		// binary logging enabled; a trigger can require server-wide SUPER.
		fixtureCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		var existing int
		if err := s.db.QueryRowContext(fixtureCtx, `SELECT COUNT(*) FROM information_schema.table_constraints WHERE constraint_schema=DATABASE() AND table_name='policy_overlay_commits' AND constraint_name='policy_ledger_fixture_fail' AND constraint_type='CHECK'`).Scan(&existing); err != nil {
			return err
		}
		if existing != 0 {
			if _, err := s.db.ExecContext(fixtureCtx, `ALTER TABLE policy_overlay_commits DROP CHECK policy_ledger_fixture_fail`); err != nil {
				return err
			}
		}
		if enabled {
			var maximum int64
			if err := s.db.QueryRowContext(fixtureCtx, `SELECT COALESCE(MAX(generation),0) FROM policy_overlay_commits`).Scan(&maximum); err != nil {
				return err
			}
			// The captured integer keeps every existing history row valid while
			// making the next generation's INSERT fail after policy row work.
			_, err := s.db.ExecContext(fixtureCtx, fmt.Sprintf(`ALTER TABLE policy_overlay_commits ADD CONSTRAINT policy_ledger_fixture_fail CHECK (generation <= %d)`, maximum))
			return err
		}
		return nil
	}
	t.Cleanup(func() {
		if err := fault(false); err != nil {
			t.Errorf("remove policy ledger fault constraint: %v", err)
		}
	})
	head := conformance.RunPolicyLedger(t, s, func(ctx context.Context, id string) error {
		_, err := s.db.ExecContext(ctx, `UPDATE policy_grants SET tools='{"deny":["manual"]}' WHERE id=?`, id)
		return err
	}, fault)
	reopened, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	if err := reopened.Init(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := reopened.LoadPolicyPublicationHead(ctx)
	if err != nil || !reflect.DeepEqual(head, got) {
		t.Fatalf("restart changed durable head: %+v %v", got, err)
	}
}

func TestPolicyLedgerMySQLMigrationRetryLive(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is not configured")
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
	if err := s.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	// MySQL DDL autocommits. The missing migration stamp and partial first
	// table must be resumable without replacing legacy rows or adding history.
	for _, statement := range []string{`DROP TABLE policy_overlay_commits`, `DROP TABLE policy_overlay_head`, `DELETE FROM schema_migrations WHERE version=25`, sqlcompletion.PolicyLedgerSchema("mysql")[0]} {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO policy_grants(id,tenant_id,agent_id,connector,tools,created_at,updated_at) VALUES('','legacy-migration','agent','files','{}',now(6),now(6))`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Init(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if head, err := s.LoadPolicyPublicationHead(ctx); err != nil || head != nil {
		t.Fatalf("migration retry invented authority: %+v %v", head, err)
	}
	if err := s.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "after-migration", TenantID: "new", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	legacy, err := s.GetPolicyGrant(ctx, "")
	if err != nil || legacy.TenantID != "legacy-migration" {
		t.Fatalf("migration retry discarded legacy row: %+v %v", legacy, err)
	}
	if err := s.Downgrade(ctx); err == nil {
		t.Fatal("destructive policy history downgrade was allowed")
	}
}
