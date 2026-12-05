package api

import (
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

func commitCurrentOverlayPair(t *testing.T, db *sqlite.SQLiteStore, reason string) *models.PolicyCommitReceipt {
	t.Helper()
	ctx := tenant.SystemContext(t.Context())
	observed, err := db.LoadPolicyPublicationState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	expected := state.PolicyLedgerPrecondition{ExpectedRowsFingerprint: observed.CurrentRowsFingerprint}
	if h := observed.Head; h != nil {
		expected.ExpectedLineageID = h.LineageID
		expected.ExpectedGeneration = h.Generation
		expected.ExpectedPublicationID = h.PublicationID
	}
	receipt, err := db.CommitPolicyOverlaySet(ctx, state.PolicyCommitRequest{PolicyLedgerPrecondition: expected, OperationID: uuid.NewString(), Reason: reason, Candidate: candidate})
	if err != nil {
		t.Fatal(err)
	}
	return receipt
}

func TestGenerationOnlyPublicationRefreshesRuntimeAuthority(t *testing.T) {
	server, store, engine := policySnapshotAPI(t)
	fingerprint, changed, err := server.RefreshPolicyOverlays(t.Context())
	if err != nil || !changed {
		t.Fatal(fingerprint, changed, err)
	}
	previous := engine.Revision()
	for _, reason := range []string{"initialize empty SQL pair", "record same empty SQL pair again"} {
		receipt := commitCurrentOverlayPair(t, store.SQLiteStore, reason)
		next, changed, err := server.RefreshPolicyOverlays(t.Context())
		if err != nil || !changed || next != fingerprint || engine.Revision() == previous {
			t.Fatalf("fresh generation %d was skipped: same_rows=%v changed=%v revision_changed=%v err=%v", receipt.Head.Generation, next == fingerprint, changed, engine.Revision() != previous, err)
		}
		previous = engine.Revision()
	}
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || changed {
		t.Fatal("identical publication was not idempotent", changed, err)
	}
}
