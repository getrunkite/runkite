package conformance

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

type policyLedgerFixtureStore interface {
	state.PolicyLedgerStore
	state.PolicyOverlayStore
	UpsertPolicyGrant(context.Context, *models.PolicyGrant) error
	GetPolicyGrant(context.Context, string) (*models.PolicyGrant, error)
	DeletePolicyGrant(context.Context, string) error
	UpsertMandatoryHITLRule(context.Context, *models.MandatoryHITLRule) error
	DeleteMandatoryHITLRule(context.Context, string) error
}

// RunPolicyLedger qualifies the global SQL storage transaction, without claiming
// that its generation is already an effective policy or dispatch authority.
// The caller supplies an empty migrated store and real database fault fixtures.
func RunPolicyLedger(t *testing.T, store state.Store, mutateRows func(context.Context, string) error, failHistory func(bool) error) *models.PolicyPublicationHead {
	t.Helper()
	s, ok := store.(policyLedgerFixtureStore)
	if !ok {
		t.Fatal("policy ledger SQL contract unavailable")
	}
	system := tenant.SystemContext(t.Context())
	actor := models.PolicyPublicationActor{Identity: "ledger-operator", Verified: true, Source: "verified_principal"}
	ctx := state.WithPolicyPublicationActor(system, actor)
	load := func() *models.PolicyPublicationState {
		t.Helper()
		view, err := s.LoadPolicyPublicationState(system)
		if err != nil {
			t.Fatal(err)
		}
		return view
	}
	if view := load(); view.Head != nil || view.Drift {
		t.Fatalf("read initialized a ledger: %+v", view)
	}
	if head, err := s.LoadPolicyPublicationHead(system); err != nil || head != nil {
		t.Fatalf("head read initialized state: %+v %v", head, err)
	}
	page, err := s.ListPolicyPublications(system, state.PolicyPublicationListRequest{Limit: 10})
	if err != nil || len(page.Items) != 0 || page.State.Head != nil {
		t.Fatalf("history read initialized state: %+v %v", page, err)
	}
	if err := s.DeletePolicyGrant(system, "missing"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMandatoryHITLRule(system, "missing"); err != nil {
		t.Fatal(err)
	}
	if view := load(); view.Head != nil {
		t.Fatal("missing-delete no-op bootstrapped history")
	}
	grant := &models.PolicyGrant{ID: "legacy-grant", TenantID: "Tenant-A", AgentID: " agent ", Connector: "files", Tools: &models.PolicyToolFilter{Allow: []string{"Read"}}}
	if err := s.UpsertPolicyGrant(system, grant); err != nil {
		t.Fatal(err)
	}
	first := load()
	if first.Head == nil || first.Head.Generation <= 0 || first.Head.LineageID == "" || first.Head.PublicationID == "" || first.Drift {
		t.Fatalf("first legacy write lacks durable lineage: %+v", first)
	}
	publication, err := s.GetPolicyPublication(system, first.Head.PublicationID)
	if err != nil || publication.Actor.Identity != "" || publication.Actor.Verified {
		t.Fatalf("legacy author was invented: %+v %v", publication, err)
	}
	// A blank legacy row ID and values larger than the preview cap remain valid
	// legacy SQL content. Archive limits must never truncate active rows.
	blank := &models.PolicyGrant{TenantID: "legacy-blank", AgentID: "agent", Connector: "files"}
	if err := s.UpsertPolicyGrant(system, blank); err != nil {
		t.Fatalf("legacy blank ID compatibility changed: %v", err)
	}
	largeTool := strings.Repeat("x", models.MaxPolicyArchiveBytes+1)
	large := &models.PolicyGrant{ID: "legacy-large", TenantID: "legacy-large", AgentID: "agent", Connector: "files", Tools: &models.PolicyToolFilter{Allow: []string{largeTool}}}
	if err := s.UpsertPolicyGrant(system, large); err != nil {
		t.Fatalf("legacy value was subjected to preview caps: %v", err)
	}
	readLarge, err := s.GetPolicyGrant(system, large.ID)
	if err != nil || readLarge.Tools == nil || len(readLarge.Tools.Allow) != 1 || readLarge.Tools.Allow[0] != largeTool {
		t.Fatal("legacy data was truncated by archive limits")
	}
	largeSnapshot, err := s.LoadPolicyOverlaySnapshot(system)
	if err != nil {
		t.Fatalf("active oversized legacy row prevented policy snapshot loading: %v", err)
	}
	var snapshotLarge *models.PolicyGrant
	for _, row := range largeSnapshot.Grants {
		if row.ID == large.ID {
			snapshotLarge = row
		}
	}
	if snapshotLarge == nil || snapshotLarge.Tools == nil || len(snapshotLarge.Tools.Allow) != 1 || snapshotLarge.Tools.Allow[0] != largeTool {
		t.Fatal("policy snapshot discarded or truncated the active oversized legacy row")
	}
	largeHead := load().Head
	publication, err = s.GetPolicyPublication(system, largeHead.PublicationID)
	if err != nil || !publication.SnapshotMetadataOnly || publication.SnapshotReason != "size_limit" {
		t.Fatalf("oversize legacy archive was not explicitly metadata-only: %+v %v", publication, err)
	}
	if err := s.UpsertMandatoryHITLRule(system, &models.MandatoryHITLRule{ID: "legacy-review", TenantID: "Tenant-A", Connector: "files", Tools: []string{"Write"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMandatoryHITLRule(system, "legacy-review"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePolicyGrant(system, large.ID); err != nil {
		t.Fatal(err)
	}
	base := load()
	if base.Head.Generation <= first.Head.Generation || base.Head.LineageID != first.Head.LineageID {
		t.Fatal("legacy writers did not share a monotonically increasing head")
	}
	requestFor := func(head *models.PolicyPublicationHead, id string) state.PolicyCommitRequest {
		return state.PolicyCommitRequest{PolicyLedgerPrecondition: ledgerPrecondition(head), OperationID: uuid.NewString(), Reason: "replace the complete overlay pair",
			Candidate: models.PolicyOverlayContent{
				Grants:        []models.PolicyGrantContent{{ID: id, TenantID: "Tenant-A", AgentID: " agent ", Connector: "files", Tools: &models.PolicyToolFilter{Allow: []string{"Read"}}}},
				MandatoryHITL: []models.PolicyHITLContent{{ID: id + "-review", TenantID: "Tenant-A", Connector: "files", Tools: []string{"Write"}}},
			}}
	}
	request := requestFor(base.Head, "conditional")
	receipt, err := s.CommitPolicyOverlaySet(ctx, request)
	if err != nil || receipt.Replayed || receipt.Head.Generation <= base.Head.Generation {
		t.Fatalf("conditional pair commit failed: %+v %v", receipt, err)
	}
	snapshot, err := s.LoadPolicyOverlaySnapshot(system)
	if err != nil || snapshot.Head == nil || snapshot.Head.PublicationID != receipt.Head.PublicationID || len(snapshot.Grants) != 1 || len(snapshot.MandatoryHITLRules) != 1 || snapshot.Grants[0].ID != "conditional" || snapshot.MandatoryHITLRules[0].ID != "conditional-review" {
		t.Fatalf("head and pair were not read consistently: %+v %v", snapshot, err)
	}
	publication, err = s.GetPolicyPublication(system, receipt.Head.PublicationID)
	if err != nil || publication.Actor != actor || publication.ParentPublicationID != base.Head.PublicationID || publication.Before == nil || publication.After == nil || publication.After.Content == nil {
		t.Fatalf("commit history lost source, actor or complete pair: %+v %v", publication, err)
	}
	if stale, err := s.CommitPolicyOverlaySet(ctx, requestFor(base.Head, "stale")); err == nil || stale != nil {
		t.Fatal("stale CAS was accepted")
	}
	// A real history-table INSERT failure occurs after row work. The database
	// must roll back both collections and head, not only return an error.
	beforeFailure, err := s.LoadPolicyOverlaySnapshot(system)
	if err != nil {
		t.Fatal(err)
	}
	if err := failHistory(true); err != nil {
		t.Fatal(err)
	}
	_, commitErr := s.CommitPolicyOverlaySet(ctx, requestFor(&receipt.Head, "must-rollback"))
	if err := failHistory(false); err != nil {
		t.Fatal(err)
	}
	if commitErr == nil {
		t.Fatal("history insert fault did not fail the transaction")
	}
	afterFailure, err := s.LoadPolicyOverlaySnapshot(system)
	if err != nil || !reflect.DeepEqual(beforeFailure, afterFailure) {
		t.Fatalf("failed history insert changed head or rows: %v", err)
	}
	// A later legacy write must not stop an exact operation retry returning its
	// original immutable receipt. The retry must not apply its older contents.
	later := &models.PolicyGrant{ID: "later-legacy", TenantID: "later-tenant", AgentID: "agent", Connector: "files"}
	if err := s.UpsertPolicyGrant(system, later); err != nil {
		t.Fatal(err)
	}
	beforeReplay := load()
	replayed, err := s.CommitPolicyOverlaySet(ctx, request)
	if err != nil || !replayed.Replayed || replayed.Head != receipt.Head || !reflect.DeepEqual(beforeReplay, load()) {
		t.Fatalf("exact replay changed newer head or receipt: %+v %v", replayed, err)
	}
	altered := request
	altered.Reason = "different request"
	if _, err := s.CommitPolicyOverlaySet(ctx, altered); err == nil {
		t.Fatal("operation identifier was reused for a different payload")
	}
	otherActor := state.WithPolicyPublicationActor(system, models.PolicyPublicationActor{Identity: "other-operator", Verified: true, Source: "verified_principal"})
	if _, err := s.CommitPolicyOverlaySet(otherActor, request); err == nil {
		t.Fatal("operation identifier was reused by a different actor")
	}
	// Independent transactions with the same head have exactly one winner.
	raceHead := load().Head
	requests := []state.PolicyCommitRequest{requestFor(raceHead, "race-one"), requestFor(raceHead, "race-two")}
	var wg sync.WaitGroup
	results := make(chan error, len(requests))
	for _, candidate := range requests {
		wg.Go(func() { _, err := s.CommitPolicyOverlaySet(ctx, candidate); results <- err })
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("concurrent CAS winners = %d", winners)
	}
	// Immediate CRUD cannot slip between the conditional writer's read and
	// replacement. Whichever commits first determines the CAS outcome.
	raceHead = load().Head
	cas := requestFor(raceHead, "crud-race-cas")
	legacyRace := &models.PolicyGrant{ID: "crud-race-legacy", TenantID: "crud-race", AgentID: "agent", Connector: "files"}
	var casErr, legacyErr error
	wg.Go(func() { _, casErr = s.CommitPolicyOverlaySet(ctx, cas) })
	wg.Go(func() { legacyErr = s.UpsertPolicyGrant(system, legacyRace) })
	wg.Wait()
	if legacyErr != nil {
		t.Fatalf("legacy writer failed during CAS race: %v", legacyErr)
	}
	snapshot, err = s.LoadPolicyOverlaySnapshot(system)
	if err != nil {
		t.Fatal(err)
	}
	hasLegacy, hasCAS := false, false
	for _, row := range snapshot.Grants {
		hasLegacy = hasLegacy || row.ID == legacyRace.ID
		hasCAS = hasCAS || row.ID == "crud-race-cas"
	}
	if !hasLegacy || hasCAS != (casErr == nil) {
		t.Fatal("CRUD/CAS race lost or silently rebased a write")
	}
	// Direct SQL is outside the cooperative writer protocol. Observe drift,
	// refuse ordinary writes, and acknowledge its unknown origin explicitly.
	if err := mutateRows(system, legacyRace.ID); err != nil {
		t.Fatal(err)
	}
	drift := load()
	if !drift.Drift || drift.CurrentRowsFingerprint == drift.Head.RowsFingerprint {
		t.Fatal("untracked SQL write was hidden")
	}
	if _, err := s.CommitPolicyOverlaySet(ctx, requestFor(drift.Head, "drift-cas")); err == nil {
		t.Fatal("conditional commit ignored untracked SQL drift")
	}
	if err := s.UpsertPolicyGrant(system, &models.PolicyGrant{ID: "drift-legacy", TenantID: "drift", AgentID: "agent", Connector: "files"}); err == nil {
		t.Fatal("legacy writer silently attributed untracked SQL drift")
	}
	reconcile := state.PolicyReconcileRequest{PolicyLedgerPrecondition: ledgerPrecondition(drift.Head), OperationID: uuid.NewString(), Reason: "acknowledge rows with unknown SQL origin"}
	reconcile.ExpectedRowsFingerprint = drift.CurrentRowsFingerprint
	ack, err := s.ReconcilePolicyOverlaySet(ctx, reconcile)
	if err != nil || ack.Head.Generation <= drift.Head.Generation || load().Drift {
		t.Fatalf("explicit reconciliation failed: %+v %v", ack, err)
	}
	page, err = s.ListPolicyPublications(system, state.PolicyPublicationListRequest{Limit: 2})
	if err != nil || page.State.Head == nil || page.State.Drift || len(page.Items) != 2 || !page.HasMore || page.NextBeforeGeneration == nil {
		t.Fatalf("bounded history/state read failed: %+v %v", page, err)
	}
	next, err := s.ListPolicyPublications(system, state.PolicyPublicationListRequest{LineageID: page.LineageID, UpperGeneration: &page.UpperGeneration, BeforeGeneration: page.NextBeforeGeneration, Limit: 2})
	if err != nil || len(next.Items) == 0 || next.Items[0].Head.Generation >= page.Items[len(page.Items)-1].Head.Generation {
		t.Fatalf("history cursor repeated or advanced: %+v %v", next, err)
	}
	// Global metadata never inherits a tenant context, even one that owns a row.
	scoped := tenant.ScopedContext(system, "Tenant-A")
	checks := []func() error{
		func() error { _, err := s.LoadPolicyPublicationHead(scoped); return err },
		func() error { _, err := s.LoadPolicyPublicationState(scoped); return err },
		func() error {
			_, err := s.ListPolicyPublications(scoped, state.PolicyPublicationListRequest{})
			return err
		},
		func() error { _, err := s.GetPolicyPublication(scoped, receipt.Head.PublicationID); return err },
		func() error { _, err := s.CommitPolicyOverlaySet(scoped, request); return err },
		func() error { _, err := s.ReconcilePolicyOverlaySet(scoped, reconcile); return err },
	}
	for _, check := range checks {
		if err := check(); !errors.Is(err, state.ErrPolicyLedgerAccess) {
			t.Fatalf("scoped caller reached global metadata: %v", err)
		}
	}
	return load().Head
}

func ledgerPrecondition(head *models.PolicyPublicationHead) state.PolicyLedgerPrecondition {
	return state.PolicyLedgerPrecondition{ExpectedLineageID: head.LineageID, ExpectedGeneration: head.Generation, ExpectedPublicationID: head.PublicationID, ExpectedRowsFingerprint: head.RowsFingerprint}
}
