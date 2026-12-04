package mysql

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestLoadPolicyOverlaySnapshotMySQLStrictDecoding(t *testing.T) {
	dsn := os.Getenv("MYSQL_DSN")
	if dsn == "" {
		t.Skip("MYSQL_DSN is not configured")
	}
	ctx := tenant.SystemContext(t.Context())
	s, err := New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.db.SetMaxOpenConns(1)
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	// Connection-local copies preserve the migrated column types without
	// exposing malformed fixtures to other tests using the shared database.
	for _, table := range []string{"policy_grants", "mandatory_hitl_rules", "policy_overlay_head", "policy_overlay_commits"} {
		var name, ddl string
		if err := s.db.QueryRowContext(ctx, "SHOW CREATE TABLE "+table).Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		if name != table || !strings.HasPrefix(ddl, "CREATE TABLE ") {
			t.Fatal("unexpected migrated table definition")
		}
		ddl = strings.Replace(ddl, "CREATE TABLE ", "CREATE TEMPORARY TABLE ", 1)
		if _, err := s.db.ExecContext(ctx, ddl); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO policy_overlay_head(singleton,lineage_id,generation,publication_id,content_digest,rows_fingerprint) VALUES(1,'',0,'','','')`); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPolicyGrant(ctx, &models.PolicyGrant{
		ID: "grant", TenantID: "Acme", AgentID: "agent", Connector: "workspace",
		Tools: &models.PolicyToolFilter{Allow: []string{"read"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{
		ID: "review", TenantID: "Acme", AgentID: "agent", Connector: "workspace", Tools: []string{"write"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grants) != 1 || len(got.MandatoryHITLRules) != 1 || got.Grants[0].TenantID != "Acme" ||
		got.Grants[0].Tools == nil || !reflect.DeepEqual(got.Grants[0].Tools.Allow, []string{"read"}) ||
		!reflect.DeepEqual(got.MandatoryHITLRules[0].Tools, []string{"write"}) {
		t.Fatalf("snapshot changed durable policy: %+v", got)
	}
	for _, tc := range []struct{ name, table, raw, repair string }{
		{"grant array", "policy_grants", `[]`, `{"allow":["read"]}`},
		{"grant nonstring tool", "policy_grants", `{"allow":[42]}`, `{"allow":["read"]}`},
		{"review object", "mandatory_hitl_rules", `{}`, `["write"]`},
		{"review nonstring tool", "mandatory_hitl_rules", `[42]`, `["write"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.db.ExecContext(ctx, "UPDATE "+tc.table+" SET tools = ?", tc.raw); err != nil {
				t.Fatal(err)
			}
			if got, err := s.LoadPolicyOverlaySnapshot(ctx); err == nil || got != nil {
				t.Fatalf("invalid tools published a snapshot: snapshot=%+v err=%v", got, err)
			}
			if _, err := s.db.ExecContext(ctx, "UPDATE "+tc.table+" SET tools = ?", tc.repair); err != nil {
				t.Fatal(err)
			}
			if _, err := s.LoadPolicyOverlaySnapshot(ctx); err != nil {
				t.Fatalf("snapshot did not recover after repair: %v", err)
			}
		})
	}
	for _, value := range []string{"NULL", "'null'"} {
		for _, table := range []string{"policy_grants", "mandatory_hitl_rules"} {
			if _, err := s.db.ExecContext(ctx, "UPDATE "+table+" SET tools = "+value); err != nil {
				t.Fatal(err)
			}
		}
		got, err := s.LoadPolicyOverlaySnapshot(ctx)
		if err != nil {
			t.Fatalf("schema-valid %s tools rejected: %v", value, err)
		}
		if got.Grants[0].Tools != nil || got.MandatoryHITLRules[0].Tools == nil || len(got.MandatoryHITLRules[0].Tools) != 0 {
			t.Fatalf("empty tools semantics changed: %+v", got)
		}
	}
}
