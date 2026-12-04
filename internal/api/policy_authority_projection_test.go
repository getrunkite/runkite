package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/tenant"
)

func TestPublishedPolicySnapshotRefusesLateHeadAndUntrackedRows(t *testing.T) {
	server, store, engine := policySnapshotAPI(t)
	ctx := tenant.SystemContext(t.Context())
	commitCurrentOverlayPair(t, store.SQLiteStore, "first durable authority")
	if err := server.ReloadPolicyOverlays(ctx); err != nil {
		t.Fatal(err)
	}
	older, err := store.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	commitCurrentOverlayPair(t, store.SQLiteStore, "fresh durable authority")
	if err := server.ReloadPolicyOverlays(ctx); err != nil {
		t.Fatal(err)
	}
	current := engine.Revision()
	if err := server.ApplyPolicyOverlaySnapshot(older); !errors.Is(err, policy.ErrOverlayAuthorityConflict) {
		t.Fatal("older publication accepted", err)
	}
	if engine.Revision() != current {
		t.Fatal("older publication changed active authority")
	}
	if err := server.ApplyPolicyOverlaySnapshot(&models.PolicyOverlaySnapshot{}); !errors.Is(err, policy.ErrOverlayAuthorityRequired) {
		t.Fatal("unversioned publication accepted", err)
	}
	snapshot, err := store.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Grants = append(snapshot.Grants, &models.PolicyGrant{ID: "untracked", TenantID: "a", AgentID: "agent", Connector: "files"})
	if err := server.ApplyPolicyOverlaySnapshot(snapshot); !errors.Is(err, policy.ErrOverlaySnapshotInvalid) {
		t.Fatal("untracked row pairing accepted", err)
	}
	if engine.Revision() != current {
		t.Fatal("invalid source changed active authority")
	}
}

func TestActiveAuthorityMetadataIsLocalAndPreviewBaselineBound(t *testing.T) {
	server, store, engine := policySnapshotAPI(t)
	_, _, err := server.RefreshPolicyOverlays(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	initial := server.securityPostureAt(server.policyPostureTime(), nil)
	if initial.Policy.OverlayAuthority == nil || initial.Policy.OverlayAuthority.Mode != "content_only" || initial.Policy.OverlayAuthority.Head != nil {
		t.Fatal("headless mode overstated", initial.Policy)
	}
	first := commitCurrentOverlayPair(t, store.SQLiteStore, "first metadata source")
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	view := server.securityPostureAt(server.policyPostureTime(), nil)
	authority := view.Policy.OverlayAuthority
	if authority == nil || authority.Mode != "sql_publication" || authority.Head == nil || authority.Head.PublicationID != first.Head.PublicationID || authority.Head.Generation != "1" || view.Policy.Revision != engine.Revision() {
		t.Fatal("active authority not captured with revision", view.Policy)
	}
	// The projection owns its data and cannot mutate the engine's applied head.
	authority.Head.Generation = "edited"
	if engine.OverlayAuthority().Head.Generation != "1" {
		t.Fatal("posture metadata aliases engine authority")
	}
	handler := previewAPIHandler(server, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, handler, "synthetic-preview-admin")
	if source.OverlayAuthority == nil || !reflect.DeepEqual(*source.OverlayAuthority, engine.OverlayAuthority()) || source.PolicyRevision != engine.Revision() {
		t.Fatal("preview source detached from active publication", source)
	}
	body := previewAPIBody(t, source)
	response := previewAPIRequest(handler, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", body)
	report := previewAPIReport(t, response)
	if report.CandidateRevisionScope != "hypothetical_from_baseline" || !reflect.DeepEqual(report.BaselineOverlayAuthority, source.OverlayAuthority) || report.BaselinePolicyRevision != source.PolicyRevision {
		t.Fatal("preview claimed a durable candidate", report)
	}
	commitCurrentOverlayPair(t, store.SQLiteStore, "generation-only source invalidation")
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	response = previewAPIRequest(handler, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", body)
	if response.Code != http.StatusConflict {
		t.Fatal("old generation preview was accepted", response.Code, response.Body.String())
	}
	history := historyRequest(historyHandler(store, true), http.MethodGet, "/admin-api/policy-history", "history-admin", "")
	var result policyHistoryResponse
	if err := json.Unmarshal(history.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if history.Code != 200 || result.RuntimeAuthorityBound || result.AuthorizesExecution {
		t.Fatal("storage history pretended process authority", history.Code, history.Body.String())
	}
}
