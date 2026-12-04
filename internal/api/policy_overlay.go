package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

// ApplyPolicyOverlaySnapshot installs the exact rows that the caller loaded.
// Grants and review rules are published together, without another database read.
func (s *Server) ApplyPolicyOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) error {
	s.policyOverlayMu.Lock()
	defer s.policyOverlayMu.Unlock()
	return s.applyPolicyOverlaySnapshot(snapshot)
}

// Caller holds policyOverlayMu, including while advancing the applied identity.
func (s *Server) applyPolicyOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) error {
	if !s.policy.Enabled() {
		return nil
	}
	if snapshot == nil {
		return errors.New("policy overlay snapshot is nil")
	}
	s.policy.ReplacePolicyOverlays(modelGrantsToPolicy(snapshot.Grants), modelMandatoryHITLToPolicy(snapshot.MandatoryHITLRules))
	s.policyOverlayID = models.PolicyOverlaySnapshotFingerprint(snapshot)
	return nil
}

// RefreshPolicyOverlays serializes the complete read and publication with Admin
// reloads. Its skip decision uses the snapshot actually installed on this server,
// rather than a poller's private marker that another refresh could invalidate.
func (s *Server) RefreshPolicyOverlays(ctx context.Context) (fingerprint string, changed bool, err error) {
	s.policyOverlayMu.Lock()
	defer s.policyOverlayMu.Unlock()
	if !s.policy.Enabled() {
		return "", false, nil
	}
	store, ok := s.store.(state.PolicyOverlayStore)
	if !ok {
		return "", false, errors.New("state backend does not support consistent policy overlay snapshots")
	}
	snapshot, err := store.LoadPolicyOverlaySnapshot(tenant.SystemContext(ctx))
	if err != nil {
		return "", false, fmt.Errorf("load policy overlays: %w", err)
	}
	if snapshot == nil {
		return "", false, errors.New("policy overlay snapshot is nil")
	}
	fingerprint = models.PolicyOverlaySnapshotFingerprint(snapshot)
	if fingerprint == "" {
		return "", false, errors.New("cannot fingerprint policy overlay snapshot")
	}
	if fingerprint == s.policyOverlayID {
		return fingerprint, false, nil
	}
	if err := s.applyPolicyOverlaySnapshot(snapshot); err != nil {
		return "", false, err
	}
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
