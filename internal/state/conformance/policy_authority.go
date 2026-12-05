package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

type policyAuthorityStore interface {
	state.PolicyOverlayStore
	state.PolicyLedgerStore
	UpsertPolicyGrant(context.Context, *models.PolicyGrant) error
	DeletePolicyGrant(context.Context, string) error
}

// RunPolicyAuthority qualifies runtime binding of actual SQL head-and-row pairs.
// The caller owns an empty migrated backend and supplies a new connection for
// restart qualification. No read initializes history or publishes a policy.
func RunPolicyAuthority(t *testing.T, base state.Store, reopen func(context.Context) (state.Store, error)) {
	t.Helper()
	store, ok := base.(policyAuthorityStore)
	if !ok {
		t.Fatal("policy authority SQL contract unavailable")
	}
	ctx := tenant.SystemContext(t.Context())
	load := func(source state.PolicyOverlayStore) *models.PolicyOverlaySnapshot {
		t.Helper()
		snapshot, err := source.LoadPolicyOverlaySnapshot(ctx)
		if err != nil || snapshot == nil || snapshot.Head == nil {
			t.Fatalf("load initialized SQL authority snapshot: %+v err=%v", snapshot, err)
		}
		return snapshot
	}
	// A real participating write followed by a delete leaves an initialized
	// empty pair. Further empty commits change only durable publication metadata.
	seed := &models.PolicyGrant{ID: "authority-seed", TenantID: "authority-tenant", AgentID: "agent", Connector: "files"}
	if err := store.UpsertPolicyGrant(ctx, seed); err != nil {
		t.Fatal(err)
	}
	if err := store.DeletePolicyGrant(ctx, seed.ID); err != nil {
		t.Fatal(err)
	}
	initial := load(store)
	if len(initial.Grants) != 0 || len(initial.MandatoryHITLRules) != 0 {
		t.Fatal("authority fixture must begin with an empty initialized pair")
	}
	config := policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}
	engine := policy.New(config)
	firstRevision, changed, err := engine.ApplyPolicyOverlaySnapshot(initial)
	if err != nil || !changed || engine.OverlayAuthority().Mode != "sql_publication" {
		t.Fatalf("bind initial SQL snapshot: changed=%v err=%v", changed, err)
	}
	content, err := models.PolicyOverlayContentFromSnapshot(initial)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := store.CommitPolicyOverlaySet(ctx, state.PolicyCommitRequest{
		PolicyLedgerPrecondition: ledgerPrecondition(initial.Head), OperationID: uuid.NewString(),
		Reason: "Qualify generation-only runtime authority", Candidate: content,
	})
	if err != nil {
		t.Fatal(err)
	}
	next := load(store)
	if next.Head.PublicationID != receipt.Head.PublicationID || next.Head.Generation <= initial.Head.Generation || models.PolicyOverlaySnapshotFingerprint(initial) != models.PolicyOverlaySnapshotFingerprint(next) || next.Head.ContentDigest != initial.Head.ContentDigest {
		t.Fatal("generation-only commit did not preserve rows while advancing the consistent head")
	}
	nextRevision, changed, err := engine.ApplyPolicyOverlaySnapshot(next)
	if err != nil || !changed || nextRevision == firstRevision {
		t.Fatalf("unchanged SQL rows reused old runtime authority: changed=%v err=%v", changed, err)
	}
	grant := &models.PolicyGrant{ID: "authority-grant", TenantID: "authority-tenant", AgentID: "agent", Connector: "files", Tools: &models.PolicyToolFilter{Allow: []string{"write"}}}
	if err := store.UpsertPolicyGrant(ctx, grant); err != nil {
		t.Fatal(err)
	}
	policyA := load(store)
	revisionA, _, err := engine.ApplyPolicyOverlaySnapshot(policyA)
	if err != nil {
		t.Fatal(err)
	}
	// This engine observes only the final A, as a replica can miss B between
	// polls. Equal content must not recreate A's old approval/cache namespace.
	for _, tool := range []string{"read", "write"} {
		grant.Tools.Allow = []string{tool}
		if err := store.UpsertPolicyGrant(ctx, grant); err != nil {
			t.Fatal(err)
		}
	}
	final := load(store)
	if final.Head.ContentDigest != policyA.Head.ContentDigest || final.Head.Generation <= policyA.Head.Generation {
		t.Fatal("ABA fixture did not restore equal content with a fresh generation")
	}
	finalRevision, changed, err := engine.ApplyPolicyOverlaySnapshot(final)
	if err != nil || !changed || finalRevision == revisionA {
		t.Fatalf("SQL ABA restored old runtime authority: changed=%v err=%v", changed, err)
	}
	if _, _, err := engine.ApplyPolicyOverlaySnapshot(policyA); !errors.Is(err, policy.ErrOverlayAuthorityConflict) {
		t.Fatalf("older saved SQL snapshot was not refused: %v", err)
	}
	headless := *final
	headless.Head = nil
	if _, _, err := engine.ApplyPolicyOverlaySnapshot(&headless); !errors.Is(err, policy.ErrOverlayAuthorityRequired) {
		t.Fatalf("headless snapshot downgraded initialized authority: %v", err)
	}
	if engine.Revision() != finalRevision {
		t.Fatal("refused snapshots altered retained runtime authority")
	}
	input := policy.PolicyInput{Stage: policy.StageToolCall, TenantID: grant.TenantID, AgentID: grant.AgentID, Connector: grant.Connector, Tool: "write"}
	if decision := engine.Decide(ctx, input); decision.Effect != policy.EffectAllow || decision.PolicyRevision != finalRevision {
		t.Fatalf("retained head and rows disagreed at evaluation: %+v", decision)
	}
	restarted, err := reopen(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restarted.Close() })
	if err := restarted.Init(ctx); err != nil {
		t.Fatal(err)
	}
	restartedSource, ok := restarted.(state.PolicyOverlayStore)
	if !ok {
		t.Fatal("reopened backend lost snapshot support")
	}
	restartedSnapshot := load(restartedSource)
	if restartedSnapshot.Head.LineageID != final.Head.LineageID || restartedSnapshot.Head.Generation != final.Head.Generation || restartedSnapshot.Head.PublicationID != final.Head.PublicationID || !restartedSnapshot.Head.CommittedAt.Equal(final.Head.CommittedAt) {
		t.Fatal("reopening the backend changed the exact durable publication")
	}
	restartedEngine := policy.New(config)
	if revision, changed, err := restartedEngine.ApplyPolicyOverlaySnapshot(restartedSnapshot); err != nil || !changed || revision != finalRevision {
		t.Fatalf("same durable head changed runtime identity after restart: changed=%v err=%v", changed, err)
	}
}
