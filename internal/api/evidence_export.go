package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/evidenceexport"
	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

const evidenceExportMaxQueryBytes = 1024

type investigationEventReader interface {
	GetConnectorAction(context.Context, string) (*models.ConnectorAction, error)
	ListConnectorActionEvents(context.Context, string, int64, int) ([]*models.ConnectorActionEvent, error)
}

func (s *Server) handleAdminExportPending(w http.ResponseWriter, r *http.Request) {
	s.handleEvidenceExport(w, r, investigation.PendingActions)
}
func (s *Server) handleAdminExportAction(w http.ResponseWriter, r *http.Request) {
	s.handleEvidenceExport(w, r, investigation.ConnectorActions)
}

// A download is a single bounded collection, not a reusable authorization grant
// or a resumable stream. Every request goes through fresh Admin authentication.
func (s *Server) handleEvidenceExport(w http.ResponseWriter, r *http.Request, kind string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	caller := auth.FromContext(r.Context())
	if !auth.AllowsAdminAccess(caller, true) || !auth.HasVerifiedIdentity(caller) {
		writeError(w, http.StatusForbidden, "verified Admin identity required")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "evidence export is read-only")
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) > 0 {
		writeError(w, http.StatusBadRequest, "evidence export does not accept a request body")
		return
	}
	if len(r.URL.RawQuery) > evidenceExportMaxQueryBytes {
		writeError(w, http.StatusBadRequest, "evidence export query is too large")
		return
	}
	selected, status := investigationTenant(r, false)
	if status != 0 {
		writeError(w, status, "invalid evidence export tenant or query")
		return
	}
	id := r.PathValue("id")
	if !validInvestigationID(id) {
		writeError(w, http.StatusBadRequest, "invalid investigation identifier")
		return
	}
	started := time.Now().UTC()
	ctx, cancel := context.WithTimeout(tenant.ScopedContext(r.Context(), selected), time.Duration(evidenceexport.DeadlineSeconds)*time.Second)
	defer cancel()
	captured := map[string]evidenceParentIdentity{}
	summary, err := s.loadOperationInvestigationCaptured(ctx, selected, kind, id, captured)
	if err != nil {
		writeInvestigationError(w, err)
		return
	}
	sources := s.collectEvidenceSources(ctx, summary, captured)
	if ctx.Err() != nil {
		writeError(w, http.StatusServiceUnavailable, "bounded evidence collection unavailable")
		return
	}
	bundle, err := evidenceexport.Build(evidenceexport.Input{ExportID: uuid.NewString(), StartedAt: started, CompletedAt: time.Now().UTC(), Summary: summary, Sources: sources})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "evidence cannot be projected safely")
		return
	}
	if r.Context().Err() != nil {
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Content-Disposition", `attachment; filename="runkite-evidence.ndjson"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(bundle.Bytes)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	// A failed/partial write cannot carry a valid terminal and matching length.
	// No delivery or durable completeness receipt is recorded for this read.
	_, _ = w.Write(bundle.Bytes)
}

func (s *Server) collectEvidenceSources(ctx context.Context, summary *investigation.Summary, captured map[string]evidenceParentIdentity) []evidenceexport.SourceInput {
	sources := make([]evidenceexport.SourceInput, 0, len(summary.Attempts))
	reader, supported := s.store.(investigationEventReader)
	remaining := evidenceexport.MaxEvents
	for _, attempt := range summary.Attempts {
		version, err := strconv.ParseInt(attempt.Version, 10, 64)
		source := evidenceexport.SourceInput{ActionID: attempt.ActionID, Version: version, State: "unsupported"}
		if err != nil || version < 1 {
			sources = append(sources, source)
			continue
		}
		if remaining <= 0 || ctx.Err() != nil {
			source.State = "not_collected"
			sources = append(sources, source)
			continue
		}
		if !supported {
			sources = append(sources, source)
			continue
		}
		before, err := reader.GetConnectorAction(ctx, attempt.ActionID)
		source.State = string(investigationReadState(err, before != nil))
		if source.State != "complete" {
			sources = append(sources, source)
			continue
		}
		expected, capturedParent := captured[attempt.ActionID]
		if !capturedParent || expected != evidenceParentSnapshot(before) || !evidenceParentMatches(summary, attempt, before) {
			source.State = "changed"
			sources = append(sources, source)
			continue
		}
		snapshot := evidenceParentSnapshot(before)
		limit := min(evidenceexport.PerActionEvents, remaining)
		events, err := reader.ListConnectorActionEvents(ctx, attempt.ActionID, 0, limit+1)
		source.RowsRead = min(len(events), evidenceexport.PerActionEvents+1)
		if err != nil {
			source.State = "unavailable"
			sources = append(sources, source)
			continue
		}
		after, err := reader.GetConnectorAction(ctx, attempt.ActionID)
		if err != nil || after == nil {
			source.State = string(investigationReadState(err, after != nil))
			sources = append(sources, source)
			continue
		}
		// Buffering alone is insufficient: never emit rows selected under a replaced
		// or changed parent, even when the public action ID was retained or reused.
		if !evidenceParentMatches(summary, attempt, after) || snapshot != evidenceParentSnapshot(after) {
			source.State = "changed"
			sources = append(sources, source)
			continue
		}
		source.Events = events
		remaining -= min(len(events), limit)
		sources = append(sources, source)
	}
	return sources
}

func evidenceParentMatches(summary *investigation.Summary, attempt investigation.Attempt, row *models.ConnectorAction) bool {
	if row == nil || summary.Operation.RunIncarnationID == nil || *summary.Operation.RunIncarnationID == "" {
		return false
	}
	op := summary.Operation
	match := row.ID == attempt.ActionID && row.TenantID == summary.TenantID && row.RunID == op.RunID && row.RunIncarnationID == *op.RunIncarnationID && row.AgentID == op.AgentID && row.Connector == op.Connector && row.Tool == op.Tool && row.ArgsDigest == op.ArgsDigest && strconv.FormatInt(row.Generation, 10) == attempt.Generation && strconv.FormatInt(row.Version, 10) == attempt.Version && row.CreatedAt.Equal(attempt.CreatedAt) && row.UpdatedAt.Equal(attempt.UpdatedAt) && evidenceRevision(row.PolicyRevision) == evidenceRevision(op.PolicyRevision) && evidenceRevision(row.TargetRevision) == evidenceRevision(op.TargetRevision) && evidenceRevision(row.ToolRevision) == evidenceRevision(op.ToolRevision)
	if summary.Approval != nil {
		match = match && row.PendingActionID == summary.Approval.ID
	}
	return match
}
func evidenceRevision(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// Copy all original binding coordinates by value before a store call can change
// a shared row object. No raw parent model is serialized into the export.
type evidenceParentIdentity struct {
	ID, Tenant, Run, Incarnation, Thread, Agent, Connector, Tool, Digest, Pending, Policy, Target, Schema, State string
	Generation, Version                                                                                          int64
	RunCreatedAt, CreatedAt, UpdatedAt                                                                           time.Time
}

func evidenceParentSnapshot(row *models.ConnectorAction) evidenceParentIdentity {
	return evidenceParentIdentity{row.ID, row.TenantID, row.RunID, row.RunIncarnationID, row.ThreadID, row.AgentID, row.Connector, row.Tool, row.ArgsDigest, row.PendingActionID, evidenceRevision(row.PolicyRevision), evidenceRevision(row.TargetRevision), evidenceRevision(row.ToolRevision), row.State, row.Generation, row.Version, row.RunCreatedAt.UTC(), row.CreatedAt.UTC(), row.UpdatedAt.UTC()}
}
