package sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/state/migrate"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestPolicyPublicationReplaySQLite(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "publication-replay.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(tenant.SystemContext(t.Context())); err != nil {
		t.Fatal(err)
	}
	conformance.RunPolicyPublicationReplay(t, store)
}

func TestPolicyAuthoritySQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "authority.db")
	store, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(tenant.SystemContext(t.Context())); err != nil {
		t.Fatal(err)
	}
	conformance.RunPolicyAuthority(t, store, func(context.Context) (state.Store, error) { return New(path) })
}

func TestPolicyLedgerSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	s, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	// Multiple actual connections qualify DB serialization rather than relying
	// on the normal SQLite pool's single-connection scheduling.
	s.db.SetMaxOpenConns(4)
	ctx := tenant.SystemContext(t.Context())
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	fault := func(enabled bool) error {
		if _, err := s.db.ExecContext(ctx, `DROP TRIGGER IF EXISTS policy_ledger_fixture_fail`); err != nil {
			return err
		}
		if enabled {
			_, err := s.db.ExecContext(ctx, `CREATE TRIGGER policy_ledger_fixture_fail BEFORE INSERT ON policy_overlay_commits BEGIN SELECT RAISE(ABORT,'policy ledger fixture'); END`)
			return err
		}
		return nil
	}
	t.Cleanup(func() { _ = fault(false) })
	head := conformance.RunPolicyLedger(t, s, func(ctx context.Context, id string) error {
		_, err := s.db.ExecContext(ctx, `UPDATE policy_grants SET tools='{"deny":["manual"]}' WHERE id=?`, id)
		return err
	}, fault)
	reopened, err := New(path)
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

func TestPolicyLedgerMigrationPreservesLegacyWithoutInventingHead(t *testing.T) {
	s, err := New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := tenant.SystemContext(t.Context())
	if err := migrate.Upgrade(ctx, migrate.NewSQL(s.db, migrate.SQLite), s.migrations()[:23], nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO policy_grants(id,tenant_id,agent_id,connector,tools,created_at,updated_at) VALUES('','legacy','agent','files','{}','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if head, err := s.LoadPolicyPublicationHead(ctx); err != nil || head != nil {
		t.Fatalf("migration invented historical authority: %+v %v", head, err)
	}
	if err := s.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "new", TenantID: "new", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	before, err := s.LoadPolicyPublicationHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	after, err := s.LoadPolicyPublicationHead(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("repeat migration changed ledger history")
	}
	if err := s.Downgrade(ctx); err == nil {
		t.Fatal("destructive history downgrade was permitted")
	}
	legacy, err := s.GetPolicyGrant(ctx, "")
	if err != nil || legacy.TenantID != "legacy" {
		t.Fatalf("upgrade discarded legacy blank-ID row: %+v %v", legacy, err)
	}
}
