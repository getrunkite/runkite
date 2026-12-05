package postgres

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestPolicyPublicationReplayPostgresLive(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not configured")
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

func TestPolicyAuthorityPostgresLive(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not configured")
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

func TestPolicyLedgerPostgresLive(t *testing.T) {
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
	if err := s.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	fault := func(enabled bool) error {
		if _, err := s.pool.Exec(ctx, `DROP TRIGGER IF EXISTS policy_ledger_fixture_fail ON policy_overlay_commits; DROP FUNCTION IF EXISTS policy_ledger_fixture_fail()`); err != nil {
			return err
		}
		if enabled {
			_, err := s.pool.Exec(ctx, `CREATE FUNCTION policy_ledger_fixture_fail() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'policy ledger fixture'; END $$; CREATE TRIGGER policy_ledger_fixture_fail BEFORE INSERT ON policy_overlay_commits FOR EACH ROW EXECUTE FUNCTION policy_ledger_fixture_fail()`)
			return err
		}
		return nil
	}
	t.Cleanup(func() { _ = fault(false) })
	head := conformance.RunPolicyLedger(t, s, func(ctx context.Context, id string) error {
		_, err := s.pool.Exec(ctx, `UPDATE policy_grants SET tools='{"deny":["manual"]}'::jsonb WHERE id=$1`, id)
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

func TestPolicyLedgerPostgresMigrationRetryLive(t *testing.T) {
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
	if err := s.TruncateAll(ctx); err != nil {
		t.Fatal(err)
	}
	// Reproduce a retry after only the first additive DDL statement completed.
	if _, err := s.pool.Exec(ctx, `DROP TABLE policy_overlay_commits; DROP TABLE policy_overlay_head; DELETE FROM schema_migrations WHERE version=24; `+sqlcompletion.PolicyLedgerSchema("postgres")[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO policy_grants(id,tenant_id,agent_id,connector,tools,created_at,updated_at) VALUES('','legacy-migration','agent','files','{}',now(),now())`); err != nil {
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
