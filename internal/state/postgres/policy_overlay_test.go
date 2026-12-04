package postgres

import (
	"os"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestLoadPolicyOverlaySnapshotPostgresStrictDecoding(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not configured")
	}
	ctx := tenant.SystemContext(t.Context())
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("could not parse POSTGRES_DSN")
	}
	config.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s := &Store{pool: pool}
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	// A single connection keeps temporary copies private while exercising
	// native JSONB and timestamp decoding against the migrated table types.
	for _, table := range []string{"policy_grants", "mandatory_hitl_rules", "policy_overlay_head", "policy_overlay_commits"} {
		if _, err := pool.Exec(ctx, "CREATE TEMP TABLE "+table+" (LIKE "+table+" INCLUDING ALL)"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO policy_overlay_head(singleton,lineage_id,generation,publication_id,content_digest,rows_fingerprint) VALUES(1,'',0,'','','')`); err != nil {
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
			if _, err := pool.Exec(ctx, "UPDATE "+tc.table+" SET tools = $1::jsonb", tc.raw); err != nil {
				t.Fatal(err)
			}
			if got, err := s.LoadPolicyOverlaySnapshot(ctx); err == nil || got != nil {
				t.Fatalf("invalid tools published a snapshot: snapshot=%+v err=%v", got, err)
			}
			if _, err := pool.Exec(ctx, "UPDATE "+tc.table+" SET tools = $1::jsonb", tc.repair); err != nil {
				t.Fatal(err)
			}
			if _, err := s.LoadPolicyOverlaySnapshot(ctx); err != nil {
				t.Fatalf("snapshot did not recover after repair: %v", err)
			}
		})
	}
	for _, table := range []string{"policy_grants", "mandatory_hitl_rules"} {
		if _, err := pool.Exec(ctx, "UPDATE "+table+" SET tools = 'null'::jsonb"); err != nil {
			t.Fatal(err)
		}
	}
	got, err = s.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatalf("JSON null tools rejected: %v", err)
	}
	if got.Grants[0].Tools != nil || got.MandatoryHITLRules[0].Tools == nil || len(got.MandatoryHITLRules[0].Tools) != 0 {
		t.Fatalf("empty tools semantics changed: %+v", got)
	}
}
