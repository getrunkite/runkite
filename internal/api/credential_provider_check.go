package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/credentials"
	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

type credentialProviderCheckAvailable struct {
	credentials.ProviderCheckAvailability
	CanCheck bool `json:"can_check"`
}

type credentialProviderCheckRequest struct {
	SchemaVersion           int    `json:"schema_version"`
	ExpectedBindingRevision string `json:"expected_binding_revision"`
	ExpectedProfileRevision string `json:"expected_profile_revision"`
}

type credentialProviderCheckResponse struct {
	SchemaVersion  int                               `json:"schema_version"`
	Receipt        *credentials.ProviderCheckReceipt `json:"receipt"`
	AuditState     string                            `json:"audit_state"`
	ServingContext string                            `json:"serving_context"`
	ReasonCode     *string                           `json:"reason_code"`
	Message        string                            `json:"message,omitempty"`
}

func (s *Server) handleAdminCredentialProviderCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller := auth.FromContext(r.Context())
	if !auth.AllowsAdminAccess(caller, true) || !auth.HasVerifiedIdentity(caller) {
		writeError(w, http.StatusForbidden, "provider checks require an explicit verified Admin identity")
		return
	}
	manager := s.credentialManager.Load()
	ctx, selected, ok := s.credentialReadTenant(w, r, false, manager)
	if !ok {
		return
	}
	var input credentialProviderCheckRequest
	raw, err := io.ReadAll(io.LimitReader(r.Body, 4097))
	if err != nil || len(raw) > 4096 {
		writeError(w, http.StatusBadRequest, "invalid provider check request")
		return
	}
	decoded, err := jsonvalue.DecodeUnique(raw)
	fields, object := decoded.(map[string]any)
	if err != nil || !object || len(fields) != 3 {
		writeError(w, http.StatusBadRequest, "provider check requires only schema_version and expected binding/profile revisions")
		return
	}
	for name := range fields {
		if name != "schema_version" && name != "expected_binding_revision" && name != "expected_profile_revision" {
			writeError(w, http.StatusBadRequest, "unsupported provider check field")
			return
		}
	}
	if json.Unmarshal(raw, &input) != nil || input.SchemaVersion != 1 || input.ExpectedBindingRevision == "" || len(input.ExpectedBindingRevision) > 128 || input.ExpectedProfileRevision == "" || len(input.ExpectedProfileRevision) > 128 {
		writeError(w, http.StatusBadRequest, "unsupported provider check schema or revisions")
		return
	}
	writer, ok := s.auditWriter()
	if !ok {
		reason := "required_audit_unavailable"
		writeJSON(w, http.StatusServiceUnavailable, credentialProviderCheckResponse{SchemaVersion: 1, AuditState: "not_started", ServingContext: "unchanged", ReasonCode: &reason, Message: "required provider check audit unavailable; no check started"})
		return
	}
	row, err := manager.Get(ctx, selected, r.PathValue("id"))
	if err != nil {
		status := http.StatusServiceUnavailable
		if errors.Is(err, credentials.ErrNotFound) {
			status = http.StatusNotFound
		}
		if status == http.StatusServiceUnavailable {
			reason := "metadata_unavailable"
			writeJSON(w, status, credentialProviderCheckResponse{SchemaVersion: 1, AuditState: "not_started", ServingContext: "unchanged", ReasonCode: &reason, Message: "credential lease metadata unavailable; no check started"})
		} else {
			writeError(w, status, "credential lease metadata unavailable")
		}
		return
	}
	auditor := func(auditCtx context.Context, phase string, receipt credentials.ProviderCheckReceipt) error {
		if phase != "start" && phase != "result" {
			return credentials.ErrAuditUnconfirmed
		}
		if receipt.TenantID != selected || receipt.LeaseRef != row.ID || receipt.BindingRevision != row.BindingRevision {
			return credentials.ErrAuditUnconfirmed
		}
		if phase == "start" && s.credentialManager.Load() != manager {
			return credentials.ErrAuditUnconfirmed
		}
		return writer.WriteAuditEvent(tenant.ScopedContext(auditCtx, selected), &models.AuditEvent{
			ID: "provider-check-" + receipt.CheckID + "-" + phase, TS: time.Now().UTC(),
			TenantID: selected, Actor: caller.Identity, Action: "credential.provider_check." + phase,
			ResourceType: "credential_lease", ResourceID: row.ID, Decision: "allow",
			ReasonCode: "provider_check_" + phase, RunID: row.Owner.RunID, Generation: row.Owner.Generation,
			Connector: row.Owner.ConsumerID,
			Attrs: map[string]interface{}{
				"check_id": receipt.CheckID, "snapshot_id": receipt.SnapshotID,
				"binding_revision": receipt.BindingRevision, "profile_revision": receipt.ProfileRevision,
				"scope": receipt.Scope, "started_at": receipt.StartedAt, "completed_at": receipt.CompletedAt,
				"evidence_expires_at": receipt.EvidenceExpiresAt, "self_lookup": receipt.SelfLookup,
				"reported_capabilities": receipt.Capabilities, "database_access": receipt.DatabaseAccess,
				"applicability": receipt.Applicability, "check_reason_code": receipt.ReasonCode,
			},
		})
	}
	receipt, err := manager.CheckProvider(ctx, selected, row.ID, input.ExpectedBindingRevision, input.ExpectedProfileRevision, auditor)
	response := credentialProviderCheckResponse{SchemaVersion: 1, Receipt: receipt, AuditState: "not_started", ServingContext: "unchanged"}
	if receipt != nil {
		response.AuditState = "recorded"
	}
	if s.credentialManager.Load() != manager {
		response.ServingContext = "superseded"
	}
	status := http.StatusOK
	if err != nil {
		reason, message := "provider_check_unavailable", "provider check unavailable; do not assume it ran"
		switch {
		case errors.Is(err, credentials.ErrAuditUnconfirmed):
			status, reason, response.AuditState = http.StatusServiceUnavailable, "audit_unconfirmed", "unconfirmed"
			message = "required audit was not confirmed; a returned receipt can describe a check that already ran"
		case errors.Is(err, credentials.ErrProviderCheckRateLimited):
			status, reason, message = http.StatusTooManyRequests, "cooldown", "provider check cooldown is active; no automatic retry"
			w.Header().Set("Retry-After", "60")
		case errors.Is(err, credentials.ErrProviderCheckBusy):
			status, reason, message = http.StatusConflict, "busy", "provider check concurrency limit reached; no check started"
		case errors.Is(err, credentials.ErrProviderCheckPrecondition):
			status, reason, message = http.StatusConflict, "configuration_changed", "registered binding or verification profile changed; refresh metadata"
		default:
			status = http.StatusServiceUnavailable
		}
		response.ReasonCode, response.Message = &reason, message
	}
	writeJSON(w, status, response)
}
