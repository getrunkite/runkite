package api

import (
	"net/http"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
)

// This is an explicit projection. Raw policy rows, errors, destinations and
// authentication claims must never enter the process-wide Admin report.
type securityPostureResponse struct {
	SchemaVersion     int                     `json:"schema_version"`
	Scope             string                  `json:"scope"`
	InstanceID        string                  `json:"instance_id"`
	InstanceStartedAt time.Time               `json:"instance_started_at"`
	SampledAt         time.Time               `json:"sampled_at"`
	Caller            securityPostureCaller   `json:"caller"`
	Backend           securityPostureBackend  `json:"backend"`
	Policy            securityPosturePolicy   `json:"policy"`
	Overlays          securityPostureOverlays `json:"overlays"`
	Audit             securityPostureAudit    `json:"audit"`
	ActionEvidence    securityPostureEvidence `json:"action_evidence"`
	Workers           securityPostureWorkers  `json:"workers"`
	Qualification     securityPostureUnknown  `json:"qualification"`
}

type securityPostureCaller struct {
	Authenticated       bool   `json:"authenticated"`
	StrictPermissions   bool   `json:"strict_permissions"`
	ManagementAccess    string `json:"management_access"`
	CanManageGovernance bool   `json:"can_manage_governance"`
}

type securityPostureBackend struct {
	OverlaySnapshots bool `json:"overlay_snapshots"`
	DecisionAudit    bool `json:"decision_audit"`
	ProtectedActions bool `json:"protected_actions"`
	ActionDeliveries bool `json:"action_deliveries"`
}

type securityPosturePolicy struct {
	Configured       bool                             `json:"configured"`
	State            string                           `json:"state"`
	ReasonCode       string                           `json:"reason_code"`
	Source           string                           `json:"source"`
	Revision         string                           `json:"revision,omitempty"`
	OverlayAuthority *policy.OverlayAuthoritySnapshot `json:"overlay_authority,omitempty"`
}

type securityPostureOverlays struct {
	Supported                    bool       `json:"supported"`
	State                        string     `json:"state"`
	ReasonCode                   string     `json:"reason_code"`
	Source                       string     `json:"source"`
	FreshnessWindowSeconds       int        `json:"freshness_window_seconds"`
	AppliedFingerprint           string     `json:"applied_fingerprint,omitempty"`
	AppliedPolicyRevision        string     `json:"applied_policy_revision,omitempty"`
	LastAttemptStartedAt         *time.Time `json:"last_attempt_started_at,omitempty"`
	LastAttemptCompletedAt       *time.Time `json:"last_attempt_completed_at,omitempty"`
	LastAttemptOutcome           string     `json:"last_attempt_outcome"`
	LastSuccessfulCheckStartedAt *time.Time `json:"last_successful_check_started_at,omitempty"`
	LastSuccessfulCheckAt        *time.Time `json:"last_successful_check_at,omitempty"`
	LastAppliedAt                *time.Time `json:"last_applied_at,omitempty"`
}

type securityPostureAudit struct {
	Required        bool                      `json:"required"`
	AuditorAttached bool                      `json:"auditor_attached"`
	Enforcement     string                    `json:"enforcement"`
	LastWrite       securityPostureAuditWrite `json:"last_write"`
}

type securityPostureAuditWrite struct {
	Result         string     `json:"result"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	ObservedAt     *time.Time `json:"observed_at,omitempty"`
	LastSuccessAt  *time.Time `json:"last_success_at,omitempty"`
	LastFailureAt  *time.Time `json:"last_failure_at,omitempty"`
	PolicyRevision string     `json:"policy_revision,omitempty"`
	ClockAnomaly   bool       `json:"clock_anomaly"`
}

type securityPostureEvidence struct {
	Configured     bool   `json:"configured"`
	StoreSupported bool   `json:"store_supported"`
	State          string `json:"state"`
	ReasonCode     string `json:"reason_code"`
}

type securityPostureUnknown struct {
	State      string `json:"state"`
	ReasonCode string `json:"reason_code"`
}

type securityPostureWorkers struct {
	State                             string `json:"state"`
	ReasonCode                        string `json:"reason_code"`
	RequiredAssignmentIdentityVersion int    `json:"required_assignment_identity_version"`
}

func (s *Server) handleAdminSecurityPosture(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	caller := auth.FromContext(r.Context())
	if !auth.AllowsAdminAccess(caller, s.strictPermissions) {
		writeError(w, http.StatusForbidden, "security posture requires Admin access")
		return
	}
	writeJSON(w, http.StatusOK, s.securityPostureAt(time.Now().UTC(), caller))
}

func (s *Server) securityPostureBackend() securityPostureBackend {
	_, overlays := s.store.(state.PolicyOverlayStore)
	_, audit := s.store.(policy.AuditStore)
	_, actions := s.store.(state.ProtectedActionStore)
	_, delivery := s.store.(state.ActionDeliveryStore)
	return securityPostureBackend{overlays, audit, actions, delivery}
}

func securityPostureCallerFor(caller *auth.AuthResult, strict bool) securityPostureCaller {
	mode := "explicit_admin"
	if caller == nil {
		mode = "open"
	} else if len(caller.Permissions) == 0 {
		mode = "legacy_unrestricted"
	}
	return securityPostureCaller{caller != nil, strict, mode, auth.AllowsAdminAccess(caller, strict)}
}

func postureTime(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func postureOptionalTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	return postureTime(*value)
}

func (s *Server) securityPostureAt(now time.Time, caller *auth.AuthResult) securityPostureResponse {
	view := s.SecurityPostureState(now)
	backend := s.securityPostureBackend()
	engine := view.Policy
	observation := view.Overlay.Observation
	response := securityPostureResponse{
		SchemaVersion: 1, Scope: "http_process", InstanceID: view.InstanceID,
		InstanceStartedAt: view.StartedAt, SampledAt: view.SampledAt,
		Caller: securityPostureCallerFor(caller, s.strictPermissions), Backend: backend,
		Policy: securityPosturePolicy{Configured: engine.Enabled, State: "disabled", ReasonCode: "policy_not_configured", Source: "local_policy_engine"},
		Overlays: securityPostureOverlays{
			Supported: view.Overlay.Supported, State: view.Overlay.Status, ReasonCode: view.Overlay.ReasonCode,
			Source: "http_process_policy_loader", FreshnessWindowSeconds: int(view.Overlay.StaleAfterSeconds),
			AppliedFingerprint: observation.AppliedFingerprint, AppliedPolicyRevision: observation.AppliedPolicyRevision,
			LastAttemptStartedAt:         postureOptionalTime(observation.AttemptStartedAt),
			LastAttemptCompletedAt:       postureOptionalTime(observation.AttemptCompletedAt),
			LastAttemptOutcome:           observation.Outcome,
			LastSuccessfulCheckStartedAt: postureOptionalTime(observation.LastSuccessfulCheckStartedAt),
			LastSuccessfulCheckAt:        postureOptionalTime(observation.LastSuccessfulCheckCompletedAt),
			LastAppliedAt:                postureOptionalTime(observation.LastAppliedAt),
		},
		Audit:          securityPostureAudit{Required: engine.AuditRequired, AuditorAttached: engine.AuditorAttached, Enforcement: "disabled"},
		ActionEvidence: securityPostureEvidence{Configured: engine.ActionEvidence, StoreSupported: backend.ProtectedActions, State: "disabled", ReasonCode: "not_configured"},
		Workers:        securityPostureWorkers{State: "unknown", ReasonCode: "no_worker_observation_feed", RequiredAssignmentIdentityVersion: 1},
		Qualification:  securityPostureUnknown{State: "unknown", ReasonCode: "no_live_qualification_feed"},
	}
	if engine.Enabled {
		authority := engine.OverlayAuthority
		response.Policy.OverlayAuthority = &authority
		response.Policy.State, response.Policy.ReasonCode = "unknown", "invalid_policy_revision"
		if models.ValidPolicyRevision(engine.Revision) {
			response.Policy.State, response.Policy.ReasonCode, response.Policy.Revision = "active", "active_local_engine", engine.Revision
		}
	}
	if engine.AuditRequired {
		response.Audit.Enforcement = "required"
	} else if engine.AuditorAttached {
		response.Audit.Enforcement = "best_effort"
	}
	response.Audit.LastWrite = securityPostureAuditWriteFor(engine.Audit, now)
	if engine.ActionEvidence {
		response.ActionEvidence.State, response.ActionEvidence.ReasonCode = "unavailable", "required_wiring_unavailable"
		if backend.ProtectedActions && engine.AuditRequired && engine.AuditorAttached {
			response.ActionEvidence.State, response.ActionEvidence.ReasonCode = "configured", "wiring_present_unverified_persistence"
		}
	}
	return response
}

func securityPostureAuditWriteFor(write policy.AuditWriteObservation, now time.Time) securityPostureAuditWrite {
	result := "unknown"
	switch write.Outcome {
	case "never_observed":
		result = "not_observed"
	case "success":
		result = "succeeded"
	case "failure":
		result = "failed"
	}
	clockAnomaly := write.ClockAnomaly || now.IsZero()
	for _, stamp := range []*time.Time{write.StartedAt, write.CompletedAt, write.LastSuccessAt, write.LastFailureAt} {
		if stamp != nil && (stamp.IsZero() || stamp.After(now)) {
			clockAnomaly = true
		}
	}
	if write.CompletedAt != nil {
		if write.StartedAt == nil || write.CompletedAt.Before(*write.StartedAt) {
			clockAnomaly = true
		}
		for _, retained := range []*time.Time{write.LastSuccessAt, write.LastFailureAt} {
			if retained != nil && retained.After(*write.CompletedAt) {
				clockAnomaly = true
			}
		}
	}
	if (write.Outcome == "success" || write.Outcome == "failure") && (write.StartedAt == nil || write.CompletedAt == nil) {
		result = "unknown"
	}
	if clockAnomaly {
		result = "unknown"
	}
	response := securityPostureAuditWrite{
		Result: result, StartedAt: postureOptionalTime(write.StartedAt), ObservedAt: postureOptionalTime(write.CompletedAt),
		LastSuccessAt: postureOptionalTime(write.LastSuccessAt), LastFailureAt: postureOptionalTime(write.LastFailureAt), ClockAnomaly: clockAnomaly,
	}
	if models.ValidPolicyRevision(write.PolicyRevision) {
		response.PolicyRevision = write.PolicyRevision
	}
	return response
}
