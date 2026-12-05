package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

// These read-only interfaces intentionally exclude approval, dispatch, queue,
// provider and live tool-schema operations.
type investigationPendingReader interface {
	GetPendingAction(context.Context, string) (*models.PendingAction, error)
}
type investigationActionReader interface {
	GetConnectorAction(context.Context, string) (*models.ConnectorAction, error)
	SearchConnectorActions(context.Context, *models.ConnectorActionSearchRequest) ([]*models.ConnectorAction, error)
}

func (s *Server) handleAdminInvestigatePending(w http.ResponseWriter, r *http.Request) {
	s.handleOperationInvestigation(w, r, investigation.PendingActions, false)
}
func (s *Server) handleAdminInvestigateAction(w http.ResponseWriter, r *http.Request) {
	s.handleOperationInvestigation(w, r, investigation.ConnectorActions, false)
}
func (s *Server) handleReviewInvestigatePending(w http.ResponseWriter, r *http.Request) {
	s.handleOperationInvestigation(w, r, investigation.PendingActions, true)
}
func (s *Server) handleReviewInvestigateAction(w http.ResponseWriter, r *http.Request) {
	s.handleOperationInvestigation(w, r, investigation.ConnectorActions, true)
}

func investigationText(value string, limit int) bool {
	return value != "" && len(value) <= limit && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}
func validInvestigationID(id string) bool {
	return investigationText(id, 256) && id != "." && id != ".." && !strings.ContainsAny(id, "/\\")
}

func investigationTenant(r *http.Request, review bool) (string, int) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return "", http.StatusBadRequest
	}
	for key := range q {
		if key != "tenant_id" {
			return "", http.StatusBadRequest
		}
	}
	values, supplied := q["tenant_id"]
	if supplied && (len(values) != 1 || !investigationText(values[0], 255) || strings.TrimSpace(values[0]) == "") {
		return "", http.StatusBadRequest
	}
	if review {
		selected := auth.FromContext(r.Context()).TenantID
		if supplied && values[0] != selected {
			return "", http.StatusForbidden
		}
		return selected, 0
	}
	if !supplied {
		return "", http.StatusBadRequest
	}
	return values[0], 0
}

func (s *Server) handleOperationInvestigation(w http.ResponseWriter, r *http.Request, kind string, review bool) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "investigation is read-only")
		return
	}
	if review {
		if _, _, ok := reviewContext(w, r, false); !ok {
			return
		}
	} else {
		caller := auth.FromContext(r.Context())
		if !auth.AllowsAdminAccess(caller, true) || !auth.HasVerifiedIdentity(caller) {
			writeError(w, http.StatusForbidden, "verified Admin identity required")
			return
		}
	}
	selected, status := investigationTenant(r, review)
	if status != 0 {
		writeError(w, status, "invalid investigation tenant scope")
		return
	}
	id := r.PathValue("id")
	if !validInvestigationID(id) {
		writeError(w, http.StatusBadRequest, "invalid investigation identifier")
		return
	}
	ctx, cancel := context.WithTimeout(tenant.ScopedContext(r.Context(), selected), 5*time.Second)
	defer cancel()
	summary, err := s.loadOperationInvestigation(ctx, selected, kind, id)
	if err != nil {
		writeInvestigationError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

type investigationHTTPError struct {
	status  int
	message string
}

func (e *investigationHTTPError) Error() string { return e.message }
func writeInvestigationError(w http.ResponseWriter, err error) {
	var failure *investigationHTTPError
	if errors.As(err, &failure) {
		writeError(w, failure.status, failure.message)
		return
	}
	writeError(w, http.StatusServiceUnavailable, "investigation source unavailable")
}

// loadOperationInvestigation is shared only by independently authorized callers.
// The caller must supply the exact scoped context and a bounded deadline.
func (s *Server) loadOperationInvestigation(ctx context.Context, selected, kind, id string) (*investigation.Summary, error) {
	return s.loadOperationInvestigationCaptured(ctx, selected, kind, id, nil)
}

// Captured parent coordinates are private observations, never DTO fields. They
// fence event collection against replacements occurring after the summary read.
func (s *Server) loadOperationInvestigationCaptured(ctx context.Context, selected, kind, id string, captured map[string]evidenceParentIdentity) (*investigation.Summary, error) {
	capture := func(row *models.ConnectorAction) {
		if captured == nil || row == nil {
			return
		}
		if _, present := captured[row.ID]; !present {
			captured[row.ID] = evidenceParentSnapshot(row)
		}
	}

	in := investigation.Input{TenantID: selected, Kind: kind, ID: id, PendingState: investigation.ReadNotApplicable, ActionsState: investigation.ReadNotApplicable, RunState: investigation.ReadNotApplicable, Target: investigation.TargetSnapshot{State: investigation.ReadNotApplicable}}
	engine := s.activePolicyEngine()
	in.Policy = investigationPolicySnapshot(engine)
	pendingStore, pendingSupported := s.store.(investigationPendingReader)
	actionStore, actionsSupported := s.store.(investigationActionReader)
	var runID, incarnation, agentID, connector string
	if kind == investigation.PendingActions {
		if !pendingSupported {
			return nil, &investigationHTTPError{http.StatusNotImplemented, "approval evidence is unsupported by this store"}
		}
		row, err := pendingStore.GetPendingAction(ctx, id)
		if failure := investigationAnchorError(err, row != nil); failure != nil {
			return nil, failure
		}
		if row.ID != id || row.TenantID != selected {
			return nil, &investigationHTTPError{http.StatusNotFound, "investigation subject not found"}
		}
		in.Pending, in.PendingState = row, investigation.ReadComplete
		if row.ExpiresAt == nil {
			runID, incarnation, agentID, connector = row.RunID, row.RunIncarnationID, row.AgentID, row.Connector
		}
	} else {
		if !actionsSupported {
			return nil, &investigationHTTPError{http.StatusNotImplemented, "connector evidence is unsupported by this store"}
		}
		row, err := actionStore.GetConnectorAction(ctx, id)
		if failure := investigationAnchorError(err, row != nil); failure != nil {
			return nil, failure
		}
		if row.ID != id || row.TenantID != selected {
			return nil, &investigationHTTPError{http.StatusNotFound, "investigation subject not found"}
		}
		capture(row)
		in.AnchorAction, in.ActionsState = row, investigation.ReadComplete
		runID, incarnation, agentID, connector = row.RunID, row.RunIncarnationID, row.AgentID, row.Connector
		if row.PendingActionID != "" {
			in.PendingState = investigation.ReadUnsupported
			if pendingSupported {
				pending, err := pendingStore.GetPendingAction(ctx, row.PendingActionID)
				in.PendingState = investigationReadState(err, pending != nil)
				if in.PendingState == investigation.ReadComplete {
					if pending.ID == row.PendingActionID && pending.TenantID == selected {
						in.Pending = pending
					} else {
						in.PendingState = investigation.ReadMissing
					}
				}
			}
		}
	}
	// App-owned RunID is correlation only. It never selects managed history.
	if runID != "" {
		if !investigationText(runID, 256) || !investigationText(incarnation, 256) || !investigationText(agentID, 256) || !investigationText(connector, 256) {
			in.RunState, in.Target.State = investigation.ReadUnsupported, investigation.ReadUnsupported
			if in.AnchorAction == nil {
				in.ActionsState = investigation.ReadUnsupported
			}
		} else {
			in.Target = s.investigationTarget(connector)
			run, err := s.store.GetRun(ctx, runID)
			in.RunState = investigationReadState(err, run != nil)
			if in.RunState == investigation.ReadComplete {
				in.Run = run
			}
			// A broad, bounded source scan is narrowed by the pure full-tuple join.
			// Without a linked approval there is no invented related-operation group.
			if in.Pending != nil && in.Pending.ExpiresAt == nil {
				in.ActionsState = investigation.ReadUnsupported
				if actionsSupported {
					rows, err := actionStore.SearchConnectorActions(ctx, &models.ConnectorActionSearchRequest{TenantID: selected, RunID: runID, AgentID: agentID, Connector: connector, Limit: investigation.CandidateLimit + 1})
					in.ActionsState = investigationReadState(err, true)
					if err == nil {
						if len(rows) > investigation.CandidateLimit {
							rows, in.CandidatesTruncated = rows[:investigation.CandidateLimit], true
						}
						for _, row := range rows {
							capture(row)
						}
						in.RelatedActions = rows
					}
				}
			}
			if after := s.investigationTarget(connector); after != in.Target {
				in.Target = investigation.TargetSnapshot{State: investigation.ReadUnavailable}
			}
		}
	} else if in.Pending == nil || in.Pending.ExpiresAt == nil {
		in.RunState, in.Target.State = investigation.ReadUnsupported, investigation.ReadUnsupported
		if in.AnchorAction == nil {
			in.ActionsState = investigation.ReadUnsupported
		}
	}
	if afterEngine := s.activePolicyEngine(); afterEngine != engine || investigationPolicySnapshot(afterEngine) != in.Policy {
		in.Policy = investigation.PolicySnapshot{State: investigation.ReadUnavailable}
	}
	in.Now = time.Now().UTC()
	summary, err := investigation.Build(in)
	if err != nil {
		return nil, &investigationHTTPError{http.StatusServiceUnavailable, "investigation evidence cannot be projected safely"}
	}
	return summary, nil
}

func investigationAnchorError(err error, present bool) error {
	switch investigationReadState(err, present) {
	case investigation.ReadComplete:
		return nil
	case investigation.ReadMissing:
		return &investigationHTTPError{http.StatusNotFound, "investigation subject not found"}
	default:
		return &investigationHTTPError{http.StatusServiceUnavailable, "investigation source unavailable"}
	}
}

func investigationReadState(err error, present bool) investigation.ReadState {
	var missing *state.ErrNotFound
	if errors.As(err, &missing) {
		return investigation.ReadMissing
	}
	if err != nil || !present {
		return investigation.ReadUnavailable
	}
	return investigation.ReadComplete
}
func investigationPolicySnapshot(engine *policy.Engine) investigation.PolicySnapshot {
	if engine == nil {
		return investigation.PolicySnapshot{State: investigation.ReadComplete}
	}
	before := engine.Revision()
	requirements := engine.ApprovalRequirements()
	if before != engine.Revision() {
		return investigation.PolicySnapshot{State: investigation.ReadUnavailable}
	}
	return investigation.PolicySnapshot{State: investigation.ReadComplete, Enabled: engine.Enabled(), Revision: before, RequiredApprovals: requirements.RequiredApprovals, ExcludeRequester: requirements.ExcludeRequester}
}
func (s *Server) investigationTarget(connector string) investigation.TargetSnapshot {
	if s.connectors == nil {
		return investigation.TargetSnapshot{State: investigation.ReadUnavailable}
	}
	revision, err := s.connectors.TargetRevision(connector)
	if err != nil {
		return investigation.TargetSnapshot{State: investigation.ReadUnavailable}
	}
	return investigation.TargetSnapshot{State: investigation.ReadComplete, Revision: revision}
}
