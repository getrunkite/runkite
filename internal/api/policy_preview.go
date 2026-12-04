package api

import (
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/policy"
)

// This projection deliberately excludes the source's private frozen bundle and
// any future internal configuration fields. It is an active local snapshot,
// not a read of the latest database contents or a publication receipt.
type policyPreviewSourceResponse struct {
	SchemaVersion        int                              `json:"schema_version"`
	Source               string                           `json:"source"`
	InstanceID           string                           `json:"instance_id"`
	SampledAt            time.Time                        `json:"sampled_at"`
	PreviewOnly          bool                             `json:"preview_only"`
	AuthorizesExecution  bool                             `json:"authorizes_execution"`
	SourceDigest         string                           `json:"source_digest"`
	PolicyRevision       string                           `json:"policy_revision"`
	OverlayDigest        string                           `json:"overlay_digest"`
	Overlays             policy.PreviewOverlaySet         `json:"overlays"`
	RemotePolicy         bool                             `json:"remote_policy"`
	RemotePolicyRevision string                           `json:"remote_policy_revision"`
	OverlayAuthority     *policy.OverlayAuthoritySnapshot `json:"overlay_authority,omitempty"`
}

type policyPreviewResponse struct {
	SchemaVersion int                   `json:"schema_version"`
	Source        string                `json:"source"`
	InstanceID    string                `json:"instance_id"`
	SampledAt     time.Time             `json:"sampled_at"`
	Preview       *policy.PreviewReport `json:"preview"`
}

type policyPreviewError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func policyPreviewAccess(w http.ResponseWriter, r *http.Request, strict bool) bool {
	w.Header().Set("Cache-Control", "no-store")
	if !auth.AllowsAdminAccess(auth.FromContext(r.Context()), strict) {
		writeJSON(w, http.StatusForbidden, policyPreviewError{"admin_required", "Policy preview requires Admin access."})
		return false
	}
	return true
}

func writePolicyPreviewError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	response := policyPreviewError{"preview_failed", "The policy preview could not be completed."}
	switch {
	case errors.Is(err, policy.ErrPreviewInvalid):
		status, response = http.StatusUnprocessableEntity, policyPreviewError{"preview_invalid", "Invalid policy preview. Check the supported schema, exact fields and input limits."}
	case errors.Is(err, policy.ErrPreviewConflict):
		status, response = http.StatusConflict, policyPreviewError{"preview_source_changed", "The active policy source changed. Load it again and review the draft before retrying."}
	case errors.Is(err, policy.ErrPreviewUnavailable):
		status, response = http.StatusConflict, policyPreviewError{"preview_source_unavailable", "An enabled, supported and bounded policy source is required for preview."}
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		status, response = http.StatusServiceUnavailable, policyPreviewError{"preview_interrupted", "The policy preview was interrupted. No changes were applied."}
	}
	writeJSON(w, status, response)
}

func (s *Server) handleAdminPolicyPreviewSource(w http.ResponseWriter, r *http.Request) {
	if !policyPreviewAccess(w, r, s.strictPermissions) {
		return
	}
	engine := s.activePolicyEngine()
	if engine == nil {
		writePolicyPreviewError(w, policy.ErrPreviewUnavailable)
		return
	}
	source, err := engine.CapturePreviewSource()
	if err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, policyPreviewSourceResponse{
		SchemaVersion: 1, Source: "active_http_process_policy", InstanceID: s.postureInstanceID, SampledAt: time.Now().UTC(),
		PreviewOnly: true, AuthorizesExecution: false,
		SourceDigest: source.SourceDigest, PolicyRevision: source.PolicyRevision, OverlayDigest: source.OverlayDigest,
		Overlays: source.Overlays, RemotePolicy: source.RemotePolicy, RemotePolicyRevision: source.RemotePolicyRevision, OverlayAuthority: source.OverlayAuthority,
	})
}

// POST is an offline computation. Normal Admin cookie CSRF still applies even
// though this operation does not publish, audit, approve or execute anything.
func (s *Server) handleAdminPolicyPreview(w http.ResponseWriter, r *http.Request) {
	if !policyPreviewAccess(w, r, s.strictPermissions) {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeJSON(w, http.StatusUnsupportedMediaType, policyPreviewError{"preview_json_required", "Policy preview requires application/json."})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, policy.MaxPreviewBytes))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			writeJSON(w, http.StatusRequestEntityTooLarge, policyPreviewError{"preview_too_large", "Policy preview is limited to one MiB."})
		} else {
			writePolicyPreviewError(w, policy.ErrPreviewInvalid)
		}
		return
	}
	request, err := policy.ParsePreviewRequest(raw)
	if err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	engine := s.activePolicyEngine()
	if engine == nil {
		writePolicyPreviewError(w, policy.ErrPreviewUnavailable)
		return
	}
	source, err := engine.CapturePreviewSource()
	if err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	report, err := source.Preview(ctx, request)
	if err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	if s.activePolicyEngine() != engine {
		writePolicyPreviewError(w, policy.ErrPreviewConflict)
		return
	}
	matches, err := engine.PreviewSourceMatches(source.SourceDigest)
	if err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	if !matches {
		writePolicyPreviewError(w, policy.ErrPreviewConflict)
		return
	}
	if err := ctx.Err(); err != nil {
		writePolicyPreviewError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, policyPreviewResponse{
		SchemaVersion: 1, Source: "active_http_process_policy", InstanceID: s.postureInstanceID,
		SampledAt: time.Now().UTC(), Preview: report,
	})
}
