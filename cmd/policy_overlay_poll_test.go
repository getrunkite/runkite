package main

import (
	"context"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	sqlitestore "github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

func TestPolicyGrantsFingerprint_EmptyAndOrderIndependent(t *testing.T) {
	if got := policyGrantTestFingerprint(nil); got != "g:0|m:0" {
		t.Fatalf("nil: want empty snapshot marker, got %q", got)
	}
	a := &models.PolicyGrant{ID: "a", UpdatedAt: time.Unix(1, 0).UTC()}
	b := &models.PolicyGrant{ID: "b", UpdatedAt: time.Unix(2, 0).UTC()}
	if policyGrantTestFingerprint([]*models.PolicyGrant{a, b}) != policyGrantTestFingerprint([]*models.PolicyGrant{b, a}) {
		t.Fatal("fingerprint must be order-independent")
	}
	b2 := &models.PolicyGrant{ID: "b", UpdatedAt: time.Unix(3, 0).UTC()}
	if policyGrantTestFingerprint([]*models.PolicyGrant{a, b}) == policyGrantTestFingerprint([]*models.PolicyGrant{a, b2}) {
		t.Fatal("updated_at change must alter fingerprint")
	}
}

func TestPolicyOverlayFingerprints_ChangedToolsWithSameTimestamp(t *testing.T) {
	stamp := time.Unix(10, 20).UTC()
	grant := &models.PolicyGrant{
		ID: "same", TenantID: "acme", AgentID: "sales", Connector: "tickets", UpdatedAt: stamp,
		Tools: &models.PolicyToolFilter{Allow: []string{"read_ticket"}},
	}
	changedGrant := *grant
	changedGrant.Tools = &models.PolicyToolFilter{Allow: []string{"delete_ticket"}}
	if policyGrantTestFingerprint([]*models.PolicyGrant{grant}) == policyGrantTestFingerprint([]*models.PolicyGrant{&changedGrant}) {
		t.Fatal("changed grant tools were hidden by identical ID/timestamp")
	}
	rule := &models.MandatoryHITLRule{ID: "same", TenantID: "acme", Connector: "tickets", Tools: []string{"read_ticket"}, UpdatedAt: stamp}
	changedRule := *rule
	changedRule.Tools = []string{"delete_ticket"}
	if mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{rule}) == mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{&changedRule}) {
		t.Fatal("changed mandatory review tools were hidden by identical ID/timestamp")
	}
}

func TestPolicyOverlayFingerprints_SameIDAcrossTenantsDoesNotOverwriteRows(t *testing.T) {
	a := &models.PolicyGrant{ID: "shared", TenantID: "acme", UpdatedAt: time.Unix(10, 0)}
	b := &models.PolicyGrant{ID: "shared", TenantID: "other", UpdatedAt: time.Unix(20, 0)}
	before := policyGrantTestFingerprint([]*models.PolicyGrant{a, b})
	if before != policyGrantTestFingerprint([]*models.PolicyGrant{b, a}) {
		t.Fatal("same-ID grants in different tenants made the marker order dependent")
	}
	changed := *a
	changed.Tools = &models.PolicyToolFilter{Deny: []string{"delete_ticket"}}
	if before == policyGrantTestFingerprint([]*models.PolicyGrant{&changed, b}) {
		t.Fatal("another tenant's same-ID row hid a grant restriction")
	}
	ma := &models.MandatoryHITLRule{ID: "shared", TenantID: "acme", UpdatedAt: a.UpdatedAt}
	mb := &models.MandatoryHITLRule{ID: "shared", TenantID: "other", UpdatedAt: b.UpdatedAt}
	mandatoryBefore := mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{ma, mb})
	if mandatoryBefore != mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{mb, ma}) {
		t.Fatal("same-ID review rules in different tenants made the marker order dependent")
	}
	changedMandatory := *ma
	changedMandatory.Tools = []string{"delete_ticket"}
	if mandatoryBefore == mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{&changedMandatory, mb}) {
		t.Fatal("another tenant's same-ID row hid a mandatory review restriction")
	}
}

func TestPolicyOverlayFingerprints_TimestampEncodingIsBoundedToPrimitives(t *testing.T) {
	stamp := time.Date(12000, time.January, 1, 0, 0, 0, 0, time.UTC)
	grant := &models.PolicyGrant{ID: "grant", UpdatedAt: stamp}
	rule := &models.MandatoryHITLRule{ID: "rule", UpdatedAt: stamp}
	if got := policyGrantTestFingerprint([]*models.PolicyGrant{grant}); got == "" || got == combinedOverlayFingerprint(nil, nil) {
		t.Fatalf("timestamp outside JSON Time range broke the grant marker: %q", got)
	}
	if got := mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{rule}); got == "" || got == combinedOverlayFingerprint(nil, nil) {
		t.Fatalf("timestamp outside JSON Time range broke the review marker: %q", got)
	}
}

func TestPolicyOverlayFingerprints_EmptyIDsStillIncludePolicyContents(t *testing.T) {
	grant := &models.PolicyGrant{TenantID: "acme", AgentID: "sales", Connector: "tickets"}
	changedGrant := *grant
	changedGrant.Tools = &models.PolicyToolFilter{Deny: []string{"delete_ticket"}}
	if policyGrantTestFingerprint([]*models.PolicyGrant{grant}) == policyGrantTestFingerprint([]*models.PolicyGrant{&changedGrant}) {
		t.Fatal("empty grant ID concealed a policy-bearing row change")
	}
	rule := &models.MandatoryHITLRule{TenantID: "acme", Connector: "tickets", Tools: []string{"read_ticket"}}
	changedRule := *rule
	changedRule.Tools = []string{"delete_ticket"}
	if mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{rule}) == mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{&changedRule}) {
		t.Fatal("empty review-rule ID concealed a policy-bearing row change")
	}
}

func TestPolicyOverlayFingerprints_KeepToolShapesAndFieldBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b *models.PolicyGrant
	}{
		{name: "absent versus empty filter", a: &models.PolicyGrant{ID: "g"}, b: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{}}},
		{name: "nil versus empty allow", a: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{}}, b: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{Allow: []string{}}}},
		{name: "nil versus empty deny", a: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{}}, b: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{Deny: []string{}}}},
		{name: "scope separators", a: &models.PolicyGrant{ID: "g", TenantID: "a|b", AgentID: "c"}, b: &models.PolicyGrant{ID: "g", TenantID: "a", AgentID: "b|c"}},
		{name: "tool separators", a: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{Allow: []string{"a|b", "c"}}}, b: &models.PolicyGrant{ID: "g", Tools: &models.PolicyToolFilter{Allow: []string{"a", "b|c"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if policyGrantTestFingerprint([]*models.PolicyGrant{tc.a}) == policyGrantTestFingerprint([]*models.PolicyGrant{tc.b}) {
				t.Fatal("distinct stored policy fields have the same synchronization marker")
			}
		})
	}
	ma := &models.MandatoryHITLRule{ID: "m"}
	mb := &models.MandatoryHITLRule{ID: "m", Tools: []string{}}
	if mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{ma}) == mandatoryHITLTestFingerprint([]*models.MandatoryHITLRule{mb}) {
		t.Fatal("nil and empty stored review tool lists were conflated")
	}
}

func TestSyncPolicyOverlaysIfChanged_SiblingSeesAdminWrite(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitestore.New("")
	if err != nil {
		t.Fatalf("sqlite.New: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Init(ctx); err != nil {
		t.Fatalf("Init: %v", err)
	}

	// Simulate replica B: engine started with no overlays.
	eng := policy.New(policy.Config{ForceEnable: true, DefaultEffect: "deny"})
	apiServer := api.NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	apiServer.SetPolicyEngine(eng)

	fp, err := syncPolicyOverlaysIfChanged(ctx, apiServer, "")
	if err != nil {
		t.Fatalf("seed sync: %v", err)
	}
	in := policy.PolicyInput{
		Stage: policy.StageConnectorSession, TenantID: "acme", AgentID: "sales", Connector: "sf",
	}
	if dec := eng.Decide(ctx, in); dec.Effect != policy.EffectDeny {
		t.Fatalf("precondition: want deny, got %q", dec.Effect)
	}

	// Simulate replica A writing a grant (no local Reload on B).
	if err := store.UpsertPolicyGrant(ctx, &models.PolicyGrant{
		ID: "g1", TenantID: "acme", AgentID: "sales", Connector: "sf",
	}); err != nil {
		t.Fatalf("UpsertPolicyGrant: %v", err)
	}

	next, err := syncPolicyOverlaysIfChanged(ctx, apiServer, fp)
	if err != nil {
		t.Fatalf("sync after write: %v", err)
	}
	if next == fp {
		t.Fatal("expected fingerprint change after upsert")
	}
	if dec := eng.Decide(ctx, in); dec.Effect != policy.EffectAllow {
		t.Fatalf("after poll reload: want allow, got %q reason=%s", dec.Effect, dec.ReasonCode)
	}

	// No-op tick: fingerprint stable, decision unchanged.
	stable, err := syncPolicyOverlaysIfChanged(ctx, apiServer, next)
	if err != nil {
		t.Fatalf("stable sync: %v", err)
	}
	if stable != next {
		t.Fatalf("stable tick changed fingerprint: %q -> %q", next, stable)
	}

	if err := store.DeletePolicyGrant(ctx, "g1"); err != nil {
		t.Fatalf("DeletePolicyGrant: %v", err)
	}
	afterDel, err := syncPolicyOverlaysIfChanged(ctx, apiServer, stable)
	if err != nil {
		t.Fatalf("sync after delete: %v", err)
	}
	if afterDel == stable {
		t.Fatal("expected fingerprint change after delete")
	}
	if dec := eng.Decide(ctx, in); dec.Effect != policy.EffectDeny {
		t.Fatalf("after delete poll: want deny, got %q", dec.Effect)
	}
}

func TestSyncPolicyOverlaysIfChanged_MandatoryHITL(t *testing.T) {
	ctx := context.Background()
	store, err := sqlitestore.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if err := store.Init(ctx); err != nil {
		t.Fatal(err)
	}

	eng := policy.New(policy.Config{
		ForceEnable:   true,
		DefaultEffect: "deny",
		Grants: []policy.Grant{{
			ID: "g1", TenantID: "acme", AgentID: "sales", Connector: "gh",
		}},
	})
	apiServer := api.NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	apiServer.SetPolicyEngine(eng)

	fp, err := syncPolicyOverlaysIfChanged(ctx, apiServer, "")
	if err != nil {
		t.Fatal(err)
	}
	in := policy.PolicyInput{
		Stage: policy.StageToolCall, TenantID: "acme", AgentID: "sales",
		Connector: "gh", Tool: "delete_repo",
	}
	if dec := eng.Decide(ctx, in); dec.Effect != policy.EffectAllow {
		t.Fatalf("precondition allow: %#v", dec)
	}

	if err := store.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{
		ID: "m1", TenantID: "acme", Connector: "gh", Tools: []string{"delete_repo"},
	}); err != nil {
		t.Fatal(err)
	}
	next, err := syncPolicyOverlaysIfChanged(ctx, apiServer, fp)
	if err != nil {
		t.Fatal(err)
	}
	if next == fp {
		t.Fatal("expected fingerprint change after mandatory_hitl upsert")
	}
	if dec := eng.Decide(ctx, in); dec.Effect != policy.EffectPending || dec.ReasonCode != policy.ReasonMandatoryHITL {
		t.Fatalf("after poll: want mandatory pending, got %#v", dec)
	}
}

func combinedOverlayFingerprint(grants []*models.PolicyGrant, mandatory []*models.MandatoryHITLRule) string {
	return models.PolicyOverlaySnapshotFingerprint(&models.PolicyOverlaySnapshot{Grants: grants, MandatoryHITLRules: mandatory})
}

func policyGrantTestFingerprint(grants []*models.PolicyGrant) string {
	return combinedOverlayFingerprint(grants, nil)
}

func mandatoryHITLTestFingerprint(mandatory []*models.MandatoryHITLRule) string {
	return combinedOverlayFingerprint(nil, mandatory)
}
