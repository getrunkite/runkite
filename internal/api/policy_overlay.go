package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

// ApplyPolicyOverlaySnapshot installs the exact rows that the caller loaded.
// Grants and review rules are published together, without another database read.
func (s *Server) ApplyPolicyOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) error {
	s.policyOverlayMu.Lock()
	defer s.policyOverlayMu.Unlock()
	next := s.beginOverlayObservation()
	if !s.policy.Enabled() {
		s.finishOverlayObservation(next, "disabled", "policy_disabled")
		return nil
	}
	revision, changed, err := s.applyPolicyOverlaySnapshot(snapshot)
	if err != nil {
		s.finishOverlayObservation(next, "failed", overlayApplyReason(err))
		return err
	}
	if changed {
		appliedAt := s.policyPostureTime()
		next.observeClock(appliedAt)
		next.observation.LastAppliedAt = overlayTimePointer(appliedAt)
	}
	next.observation.AppliedFingerprint = s.policyOverlayID
	next.observation.AppliedPolicyRevision = revision
	// An externally supplied snapshot proves application, not a successful
	// read of the current database state. Retain check history as history only.
	next.observation.DatabaseCheckValid = false
	next.checkFailureReason = ""
	s.finishOverlayObservation(next, "manual_applied", "overlay_check_required")
	return nil
}

// Caller holds policyOverlayMu, including while advancing the applied identity.
func (s *Server) applyPolicyOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) (string, bool, error) {
	if !s.policy.Enabled() {
		return "", false, nil
	}
	revision, changed, err := s.policy.ApplyPolicyOverlaySnapshot(snapshot)
	if err != nil {
		return "", false, err
	}
	s.policyOverlayID = models.PolicyOverlaySnapshotFingerprint(snapshot)
	return revision, changed, nil
}

func overlayApplyReason(err error) string {
	switch {
	case errors.Is(err, policy.ErrOverlayAuthorityConflict):
		return "overlay_authority_conflict"
	case errors.Is(err, policy.ErrOverlayAuthorityRequired):
		return "overlay_authority_required"
	case errors.Is(err, policy.ErrOverlaySnapshotInvalid):
		return "overlay_snapshot_invalid"
	default:
		return "overlay_apply_failed"
	}
}

// RefreshPolicyOverlays serializes the complete read and publication with Admin
// reloads. Its skip decision uses the snapshot actually installed on this server,
// rather than a poller's private marker that another refresh could invalidate.
func (s *Server) RefreshPolicyOverlays(ctx context.Context) (fingerprint string, changed bool, err error) {
	s.policyOverlayMu.Lock()
	defer s.policyOverlayMu.Unlock()
	next := s.beginOverlayObservation()
	if !s.policy.Enabled() {
		s.finishOverlayObservation(next, "disabled", "policy_disabled")
		return "", false, nil
	}
	store, ok := s.store.(state.PolicyOverlayStore)
	if !ok {
		s.finishOverlayObservation(next, "unsupported", "overlay_backend_unsupported")
		return "", false, errors.New("state backend does not support consistent policy overlay snapshots")
	}
	snapshot, err := store.LoadPolicyOverlaySnapshot(tenant.SystemContext(ctx))
	if err != nil {
		s.finishOverlayObservation(next, "failed", "overlay_load_failed")
		return "", false, fmt.Errorf("load policy overlays: %w", err)
	}
	if snapshot == nil {
		s.finishOverlayObservation(next, "failed", "overlay_snapshot_missing")
		return "", false, errors.New("policy overlay snapshot is nil")
	}
	fingerprint = models.PolicyOverlaySnapshotFingerprint(snapshot)
	if fingerprint == "" {
		s.finishOverlayObservation(next, "failed", "overlay_snapshot_invalid")
		return "", false, errors.New("cannot fingerprint policy overlay snapshot")
	}
	revision, changed, err := s.applyPolicyOverlaySnapshot(snapshot)
	if err != nil {
		s.finishOverlayObservation(next, "failed", overlayApplyReason(err))
		return "", false, err
	}

	// A checked engine may already hold the startup snapshot. Record the
	// confirmed identity without inventing a new local application time.
	if !changed {
		next.observation.AppliedFingerprint = fingerprint
		next.observation.AppliedPolicyRevision = revision
		s.finishOverlayObservation(next, "unchanged", "")
		return fingerprint, false, nil
	}
	appliedAt := s.policyPostureTime()
	next.observeClock(appliedAt)
	next.observation.LastAppliedAt = overlayTimePointer(appliedAt)

	next.observation.AppliedFingerprint = fingerprint
	next.observation.AppliedPolicyRevision = revision
	s.finishOverlayObservation(next, "applied", "")
	return fingerprint, true, nil
}

// ReloadPolicyOverlays loads and atomically installs one consistent SQL snapshot.
// Failure leaves the last successfully applied snapshot in place for later retry.
// Disabled policy is a no-op. An enabled SQL policy requires snapshot support.
func (s *Server) ReloadPolicyOverlays(ctx context.Context) error {
	_, _, err := s.RefreshPolicyOverlays(ctx)
	return err
}

// ReloadMandatoryHITL refreshes the combined snapshot so a decision cannot see
// a new grant layer paired with an old mandatory review layer.
func (s *Server) ReloadMandatoryHITL(ctx context.Context) error {
	return s.ReloadPolicyOverlays(ctx)
}

// The mutation has already committed. Report reload status separately instead
// of suggesting that a failed refresh rolled back the durable Admin change.
func (s *Server) reloadPolicyAfterWrite(ctx context.Context, w http.ResponseWriter) {
	if !s.policy.Enabled() {
		w.Header().Set("X-Runkite-Policy-Reload", "disabled")
		return
	}
	if err := s.ReloadPolicyOverlays(ctx); err != nil {
		w.Header().Set("X-Runkite-Policy-Reload", "pending")
		slog.Warn("policy: Admin change saved but local overlay reload failed; retry pending", "error", err)
		return
	}
	w.Header().Set("X-Runkite-Policy-Reload", "applied")
}
