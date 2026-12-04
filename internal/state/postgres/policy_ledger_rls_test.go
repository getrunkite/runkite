package postgres

import (
	"os"
	"reflect"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestRLS_PolicyLedgerGlobalMetadataAndLegacyScope(t *testing.T) {
	dsn := os.Getenv("POSTGRES_DSN")
	if dsn == "" {
		t.Skip("POSTGRES_DSN is not configured")
	}
	system := tenant.SystemContext(t.Context())
	s, err := New(system, dsn, WithRLS(true))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if err := s.Init(system); err != nil {
		t.Fatal(err)
	}
	if err := s.TruncateAll(system); err != nil {
		t.Fatal(err)
	}
	a, b := tenant.ScopedContext(system, "ledger-A"), tenant.ScopedContext(system, "ledger-B")
	if err := s.UpsertPolicyGrant(a, &models.PolicyGrant{ID: "forbidden-first", TenantID: "ledger-B", AgentID: "agent", Connector: "files"}); err == nil {
		t.Fatal("scoped writer supplied a different new tenant")
	}
	if head, err := s.LoadPolicyPublicationHead(system); err != nil || head != nil {
		t.Fatalf("rejected writer bootstrapped global history: %+v %v", head, err)
	}
	grant := &models.PolicyGrant{ID: "rls-ledger-grant", TenantID: "ledger-A", AgentID: "agent", Connector: "files"}
	if err := s.UpsertPolicyGrant(a, grant); err != nil {
		t.Fatalf("own-tenant legacy writer lost access: %v", err)
	}
	head, err := s.LoadPolicyPublicationHead(system)
	if err != nil || head == nil {
		t.Fatalf("own-tenant write did not update global ledger: %+v %v", head, err)
	}
	for _, table := range policyLedgerRLSTables {
		var scopedCount, systemCount int
		if err := s.pool.QueryRow(a, "SELECT COUNT(*) FROM "+table).Scan(&scopedCount); err != nil || scopedCount != 0 {
			t.Fatalf("unfiltered tenant query saw global %s: %d %v", table, scopedCount, err)
		}
		if err := s.pool.QueryRow(system, "SELECT COUNT(*) FROM "+table).Scan(&systemCount); err != nil || systemCount == 0 {
			t.Fatalf("system query could not see %s: %d %v", table, systemCount, err)
		}
	}
	if _, err := s.pool.Exec(a, `UPDATE policy_overlay_head SET generation=generation+1`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(a, `DELETE FROM policy_overlay_commits`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(a, `INSERT INTO policy_overlay_commits(publication_id,lineage_id,generation,parent_publication_id,operation_id,request_digest,committed_at,summary,before_archive,after_archive) VALUES('forbidden','forbidden',999,'','forbidden','forbidden',now(),'{}',NULL,'{}')`); err == nil {
		t.Fatal("unfiltered tenant INSERT created global history")
	}
	if err := s.UpsertPolicyGrant(b, &models.PolicyGrant{ID: grant.ID, TenantID: "ledger-B", AgentID: "agent", Connector: "files"}); err == nil {
		t.Fatal("legacy upsert transferred a foreign existing ID")
	}
	if err := s.UpsertPolicyGrant(a, &models.PolicyGrant{ID: grant.ID, TenantID: "ledger-B", AgentID: "agent", Connector: "files"}); err == nil {
		t.Fatal("legacy upsert transferred an owned row to a foreign tenant")
	}
	if err := s.DeletePolicyGrant(b, grant.ID); err != nil {
		t.Fatalf("foreign delete no-op compatibility changed: %v", err)
	}
	unchanged, err := s.LoadPolicyPublicationHead(system)
	if err != nil || !reflect.DeepEqual(head, unchanged) {
		t.Fatalf("denied or foreign no-op write changed global metadata: %+v %v", unchanged, err)
	}
	stored, err := s.GetPolicyGrant(system, grant.ID)
	if err != nil || stored.TenantID != "ledger-A" {
		t.Fatalf("denied write changed stored ownership: %+v %v", stored, err)
	}
	grant.Tools = &models.PolicyToolFilter{Deny: []string{"write"}}
	if err := s.UpsertPolicyGrant(a, grant); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePolicyGrant(a, grant.ID); err != nil {
		t.Fatal(err)
	}
	rule := &models.MandatoryHITLRule{ID: "rls-ledger-review", TenantID: "ledger-A", Connector: "files"}
	if err := s.UpsertMandatoryHITLRule(a, rule); err != nil {
		t.Fatal(err)
	}
	head, err = s.LoadPolicyPublicationHead(system)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMandatoryHITLRule(b, &models.MandatoryHITLRule{ID: rule.ID, TenantID: "ledger-B", Connector: "files"}); err == nil {
		t.Fatal("review-rule upsert transferred a foreign existing ID")
	}
	if err := s.DeleteMandatoryHITLRule(b, rule.ID); err != nil {
		t.Fatal(err)
	}
	unchanged, err = s.LoadPolicyPublicationHead(system)
	if err != nil || !reflect.DeepEqual(head, unchanged) {
		t.Fatal("foreign review-rule no-op changed global metadata")
	}
	if err := s.DeleteMandatoryHITLRule(a, rule.ID); err != nil {
		t.Fatal(err)
	}
	// Disabling the optional RLS mode removes its global-table policies too.
	off, err := New(system, dsn, WithRLS(false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = off.Close() })
	if err := off.Init(system); err != nil {
		t.Fatal(err)
	}
	var policies int
	if err := off.pool.QueryRow(system, `SELECT COUNT(*) FROM pg_policies WHERE policyname='runkite_policy_system_only'`).Scan(&policies); err != nil || policies != 0 {
		t.Fatalf("global RLS policy remained after disable: %d %v", policies, err)
	}
}
