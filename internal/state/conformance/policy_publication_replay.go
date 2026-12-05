package conformance

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

// RunPolicyPublicationReplay qualifies lookup-only reconciliation using the
// actual backend. The caller owns an empty migrated store.
func RunPolicyPublicationReplay(t *testing.T, base state.Store) {
	t.Helper()
	store, ok := base.(policyLedgerFixtureStore)
	if !ok {
		t.Fatal("policy publication replay contract unavailable")
	}
	system := tenant.SystemContext(t.Context())
	actor := models.PolicyPublicationActor{Identity: "publication-operator", Verified: true, Source: "verified_principal"}
	ctx := state.WithPolicyPublicationActor(system, actor)
	request := state.PolicyCommitRequest{
		PolicyLedgerPrecondition: state.PolicyLedgerPrecondition{ExpectedRowsFingerprint: "g:0|m:0"},
		OperationID:              uuid.NewString(), Reason: "record a reviewed full policy pair",
		Candidate:          models.PolicyOverlayContent{Grants: []models.PolicyGrantContent{{ID: "publication", TenantID: "tenant", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []models.PolicyHITLContent{}},
		PublicationBinding: &state.PolicyPublicationBinding{SourceDigest: "preview-source-v1-" + strings.Repeat("a", 64), PolicyRevision: "policy-v1-" + strings.Repeat("b", 64), IntentDigest: "policy-publication-intent-v1-" + strings.Repeat("c", 64)},
	}
	if receipt, err := store.FindPolicyCommitReceipt(ctx, request); err != nil || receipt != nil {
		t.Fatal("missing receipt lookup failed", receipt, err)
	}
	if head, err := store.LoadPolicyPublicationHead(system); err != nil || head != nil {
		t.Fatal("receipt lookup bootstrapped history", head, err)
	}
	receipt, err := store.CommitPolicyOverlaySet(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	publication, err := store.GetPolicyPublication(system, receipt.Head.PublicationID)
	if err != nil || publication.PublicationBinding == nil || *publication.PublicationBinding != *request.PublicationBinding || publication.Actor != actor {
		t.Fatal("trusted intent or actor missing from immutable record", publication, err)
	}
	if err := store.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "later", TenantID: "later-tenant", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	before, err := store.LoadPolicyOverlaySnapshot(system)
	if err != nil {
		t.Fatal(err)
	}
	found, err := store.FindPolicyCommitReceipt(ctx, request)
	if err != nil || found == nil || !found.Replayed || found.Head != receipt.Head {
		t.Fatal("lookup lost the original receipt after a later write", found, err)
	}
	clone := func() state.PolicyCommitRequest {
		copy := request
		binding := *request.PublicationBinding
		copy.PublicationBinding = &binding
		copy.Candidate = models.CanonicalPolicyOverlayContent(request.Candidate)
		return copy
	}
	changes := map[string]func(*state.PolicyCommitRequest){
		"reason":    func(r *state.PolicyCommitRequest) { r.Reason = "another operation reason" },
		"candidate": func(r *state.PolicyCommitRequest) { r.Candidate.Grants[0].AgentID = "another-agent" },
		"expected rows": func(r *state.PolicyCommitRequest) {
			r.ExpectedRowsFingerprint = "g:" + strings.Repeat("d", 64) + "|m:0"
		},
		"source": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.SourceDigest = "preview-source-v1-" + strings.Repeat("d", 64)
		},
		"policy revision": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.PolicyRevision = "policy-v1-" + strings.Repeat("d", 64)
		},
		"complete intent": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.IntentDigest = "policy-publication-intent-v1-" + strings.Repeat("d", 64)
		},
		"restore source": func(r *state.PolicyCommitRequest) { r.PublicationBinding.RestorePublicationID = uuid.NewString() },
	}
	for name, change := range changes {
		candidate := clone()
		change(&candidate)
		var conflict *state.ErrConflict
		if found, err := store.FindPolicyCommitReceipt(ctx, candidate); found != nil || !errors.As(err, &conflict) {
			t.Fatalf("changed %s reconciled original intent: %+v %v", name, found, err)
		}
		if found, err := store.CommitPolicyOverlaySet(ctx, candidate); found != nil || !errors.As(err, &conflict) {
			t.Fatalf("changed %s replayed through writer: %+v %v", name, found, err)
		}
	}
	other := state.WithPolicyPublicationActor(system, models.PolicyPublicationActor{Identity: "another-operator", Verified: true, Source: "verified_principal"})
	var conflict *state.ErrConflict
	if found, err := store.FindPolicyCommitReceipt(other, request); found != nil || !errors.As(err, &conflict) {
		t.Fatal("another actor reconciled the operation", found, err)
	}
	missing := clone()
	missing.OperationID = uuid.NewString()
	if found, err := store.FindPolicyCommitReceipt(ctx, missing); err != nil || found != nil {
		t.Fatal("lookup miss compared current mutable head", found, err)
	}
	after, err := store.LoadPolicyOverlaySnapshot(system)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("replay lookup or mismatch modified current policy", err)
	}
	if _, err := store.FindPolicyCommitReceipt(tenant.ScopedContext(ctx, "tenant"), request); !errors.Is(err, state.ErrPolicyLedgerAccess) {
		t.Fatal("scoped caller accessed global operation receipt", err)
	}
}
