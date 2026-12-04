package mysql

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state/conformance"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/getrunkite/runkite/internal/tenant"
)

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
		if _, err := s.db.ExecContext(ctx, `DROP TRIGGER IF EXISTS policy_ledger_fixture_fail`); err != nil {
			return err
		}
		if enabled {
			_, err := s.db.ExecContext(ctx, `CREATE TRIGGER policy_ledger_fixture_fail BEFORE INSERT ON policy_overlay_commits FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='policy ledger fixture'`)
			return err
		}
		return nil
	}
	t.Cleanup(func() { _ = fault(false) })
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
