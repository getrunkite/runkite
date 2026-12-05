package investigation

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/models"
)

// Build creates an immutable metadata projection of independent observations.
// A result is never execution authority or proof of an external business effect.
func Build(in Input) (*Summary, error) {
	if in.Now.IsZero() || !text(in.TenantID, 255) || !text(in.ID, 256) {
		return nil, errors.New("invalid investigation scope")
	}
	var op Operation
	var ownership string
	switch in.Kind {
	case PendingActions:
		if in.AnchorAction != nil || in.PendingState != ReadComplete || in.Pending == nil || in.Pending.ID != in.ID || !validPendingScope(in.Pending, in.TenantID) {
			return nil, errors.New("invalid pending investigation anchor")
		}
		op, ownership = pendingOperation(in.Pending), pendingOwnership(in.Pending)
	case ConnectorActions:
		if in.AnchorAction == nil || in.AnchorAction.ID != in.ID || !validActionScope(in.AnchorAction, in.TenantID) {
			return nil, errors.New("invalid connector investigation anchor")
		}
		op, ownership = actionOperation(in.AnchorAction), "managed"
		if in.AnchorAction.RunIncarnationID == "" {
			ownership = "unsupported"
		}
	default:
		return nil, errors.New("unsupported investigation kind")
	}
	s := &Summary{SchemaVersion: 1, EvaluatedAt: in.Now.UTC(), TenantID: in.TenantID,
		Subject: Subject{Kind: in.Kind, ID: in.ID}, Ownership: ownership, Operation: op,
		Attempts: []Attempt{}, Limitations: []string{"read_only_no_execution_authority", "nontransactional_snapshot", "bounded_recorded_evidence", "response_not_business_effect", "tool_schema_not_checked", "external_effects_not_verified"},
		Coverage: Coverage{Approval: coverage(in.PendingState), Attempts: coverage(in.ActionsState), OriginalRun: coverage(in.RunState), CurrentPolicy: coverage(in.Policy.State), CurrentTarget: coverage(in.Target.State), CurrentTool: "not_checked", CandidateLimit: CandidateLimit, AttemptLimit: AttemptLimit}}
	pending := in.Pending
	if in.PendingState != ReadComplete {
		pending = nil
	}
	if in.Kind == ConnectorActions {
		if in.AnchorAction.PendingActionID == "" {
			pending = nil
			s.Coverage.Approval = "not_applicable"
		} else if pending != nil && (!validPendingScope(pending, in.TenantID) || !matchesPending(in.AnchorAction, pending)) {
			pending = nil
			s.Coverage.Approval = "partial"
		} else if pending == nil && in.PendingState == ReadComplete {
			s.Coverage.Approval = "unavailable"
		}
	}
	appRecord := in.Kind == PendingActions && in.Pending.ExpiresAt != nil
	if appRecord {
		s.Coverage.Attempts, s.Coverage.OriginalRun, s.Coverage.CurrentTarget = "not_applicable", "not_applicable", "not_applicable"
		s.OriginalRun = absentRun("not_applicable")
	} else {
		s.OriginalRun = originalRun(in, op, in.AnchorAction)
		s.Coverage.OriginalRun = runCoverage(s.OriginalRun.State)
	}
	if pending != nil && in.PendingState == ReadComplete {
		s.Approval = approval(in, pending, s.OriginalRun)
	}
	if !appRecord {
		appendAttempts(in, s, pending)
	}
	s.NextStep = summaryNextStep(s)
	return s, nil
}

func appendAttempts(in Input, s *Summary, pending *models.PendingAction) {
	seen := map[string]bool{}
	add := func(a *models.ConnectorAction, anchor bool) {
		if a == nil || !validActionScope(a, in.TenantID) {
			s.Coverage.Attempts = "partial"
			return
		}
		if seen[a.ID] {
			if !anchor {
				s.Coverage.Attempts = "partial"
			}
			return
		}
		if !anchor && (pending == nil || !matchesPending(a, pending)) {
			s.Coverage.Attempts = "partial"
			return
		}
		seen[a.ID] = true
		if len(s.Attempts) == AttemptLimit {
			s.Coverage.Attempts = "partial"
			return
		}
		run := originalRun(in, actionOperation(a), a)
		attempt := Attempt{ActionID: a.ID, Version: strconv.FormatInt(a.Version, 10), Generation: strconv.FormatInt(a.Generation, 10), RecordedState: actionState(a.State), CreatedAt: a.CreatedAt.UTC(), UpdatedAt: a.UpdatedAt.UTC(), DispatchID: optional(a.DispatchID), ResponseKind: responseKind(a.ResponseKind), OriginalRun: run}
		attempt.EvidenceState = attemptEvidence(a, s.Approval)
		if a.HTTPStatus != nil && *a.HTTPStatus >= 100 && *a.HTTPStatus <= 599 {
			value := *a.HTTPStatus
			attempt.HTTPStatus = &value
		}
		if a.RPCErrorCode != nil {
			value := strconv.FormatInt(*a.RPCErrorCode, 10)
			attempt.RPCErrorCode = &value
		}
		attempt.NextStep = attemptNextStep(attempt, s.Approval)
		s.Attempts = append(s.Attempts, attempt)
	}
	if in.AnchorAction != nil {
		add(in.AnchorAction, true)
	}
	candidates := in.RelatedActions
	s.Coverage.CandidatesObserved = len(candidates)
	if len(candidates) > CandidateLimit {
		candidates = candidates[:CandidateLimit]
		s.Coverage.CandidatesObserved = CandidateLimit
		s.Coverage.Attempts = "partial"
	}
	if in.CandidatesTruncated {
		s.Coverage.Attempts = "partial"
	}
	for _, a := range candidates {
		if a != nil && in.AnchorAction != nil && a.ID == in.AnchorAction.ID {
			continue
		}
		add(a, false)
	}
	if s.Coverage.Attempts != "complete" {
		for i := range s.Attempts {
			if s.Attempts[i].NextStep.Owner == "managed_caller" {
				s.Attempts[i].NextStep = NextStep{Owner: "operator", Code: "inspect_recorded_attempts"}
			}
		}
	}
	s.Coverage.AttemptsReturned = len(s.Attempts)
}

func validPendingScope(p *models.PendingAction, tenant string) bool {
	return p != nil && p.TenantID == tenant && text(p.ID, 256) && text(p.AgentID, 255) && text(p.RunID, 255) && text(p.Connector, 255) && text(p.Tool, 255) && p.Generation >= 0
}

func validActionScope(a *models.ConnectorAction, tenant string) bool {
	return a != nil && a.TenantID == tenant && text(a.ID, 64) && text(a.AgentID, 255) && text(a.RunID, 255) && text(a.Connector, 255) && text(a.Tool, 255) && a.Generation >= 0 && a.Version > 0
}

func matchesPending(a *models.ConnectorAction, p *models.PendingAction) bool {
	return a != nil && p != nil && p.ExpiresAt == nil && p.RunIncarnationID != "" &&
		a.PendingActionID == p.ID && a.TenantID == p.TenantID && a.RunID == p.RunID && a.RunIncarnationID == p.RunIncarnationID && a.AgentID == p.AgentID && a.Generation == p.Generation && a.Connector == p.Connector && a.Tool == p.Tool && a.ArgsDigest == p.ArgsDigest &&
		value(a.PolicyRevision) == p.PolicyRevision && value(a.TargetRevision) == p.TargetRevision && value(a.ToolRevision) == p.ToolRevision
}

func pendingOwnership(p *models.PendingAction) string {
	if p.ExpiresAt != nil {
		if p.Generation != 0 || p.RunIncarnationID != "" || p.TargetRevision != "" || p.ToolRevision != "" {
			return "unsupported"
		}
		return "app_owned"
	}
	if p.RunIncarnationID == "" {
		return "unsupported"
	}
	return "managed"
}

func pendingOperation(p *models.PendingAction) Operation {
	return Operation{AgentID: p.AgentID, Connector: p.Connector, Tool: p.Tool, RunID: p.RunID, RunIncarnationID: optional(p.RunIncarnationID), Generation: strconv.FormatInt(p.Generation, 10), ArgsDigest: safeDigest(p.ArgsDigest), PolicyRevision: policyRevision(p.PolicyRevision), TargetRevision: targetRevision(p.TargetRevision), ToolRevision: toolRevision(p.ToolRevision)}
}

func actionOperation(a *models.ConnectorAction) Operation {
	return Operation{AgentID: a.AgentID, Connector: a.Connector, Tool: a.Tool, RunID: a.RunID, RunIncarnationID: optional(a.RunIncarnationID), Generation: strconv.FormatInt(a.Generation, 10), ArgsDigest: safeDigest(a.ArgsDigest), PolicyRevision: policyRevision(value(a.PolicyRevision)), TargetRevision: targetRevision(value(a.TargetRevision)), ToolRevision: toolRevision(value(a.ToolRevision))}
}

func approval(in Input, p *models.PendingAction, run OriginalRun) *Approval {
	a := &Approval{ID: p.ID, RecordedStatus: pendingStatus(p.Status), EffectiveStatus: pendingStatus(p.Status), RequiredApprovals: p.RequiredApprovals, ApprovalCount: p.ApprovalCount, ExcludeRequester: p.ExcludeRequester, CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(), Expiry: "not_applicable", Applicability: Applicability{State: "recorded_bindings_match", ReasonCodes: []string{}}}
	if p.ExpiresAt != nil {
		expiry := p.ExpiresAt.UTC()
		a.ExpiresAt = &expiry
		a.Expiry = "within_window"
		if !in.Now.Before(expiry) {
			a.Expiry = "elapsed"
			if p.Status == models.PendingStatusPending || p.Status == models.PendingStatusDenied && p.ReasonCode == models.PendingReasonExpired {
				a.EffectiveStatus = "expired"
			}
		}
	}
	reason := func(state, code string) {
		if applicabilityRank(state) > applicabilityRank(a.Applicability.State) {
			a.Applicability.State = state
		}
		a.Applicability.ReasonCodes = append(a.Applicability.ReasonCodes, code)
	}
	if !strings.HasPrefix(p.ID, "pending-v2-") || !digest(p.ArgsDigest) || !models.ValidPolicyRevision(p.PolicyRevision) || pendingOwnership(p) == "unsupported" || p.ExcludeRequester && strings.TrimSpace(p.RequesterIdentity) == "" || p.ExpiresAt == nil && (!models.ValidConnectorTargetRevision(p.TargetRevision) || !models.ValidToolRevision(p.ToolRevision)) {
		reason("unsupported", "unsupported_recorded_binding")
	}
	if p.RequiredApprovals < 1 || p.RequiredApprovals > models.MaxRequiredApprovals || p.ApprovalCount < 0 {
		reason("unsupported", "invalid_approval_quorum")
	} else if p.Status == models.PendingStatusPending && p.ApprovalCount >= p.RequiredApprovals || (p.Status == models.PendingStatusApproved || p.Status == models.PendingStatusConsumed) && p.ApprovalCount < p.RequiredApprovals {
		reason("unsupported", "inconsistent_approval_status")
	}
	if a.RecordedStatus == "unsupported" {
		reason("unsupported", "unsupported_approval_status")
	}
	if in.Policy.State != ReadComplete || !in.Policy.Enabled || !models.ValidPolicyRevision(in.Policy.Revision) {
		reason("unavailable", "policy_unavailable")
	} else {
		if in.Policy.Revision != p.PolicyRevision {
			reason("stale", "policy_revision_changed")
		}
		if in.Policy.RequiredApprovals != p.RequiredApprovals || in.Policy.ExcludeRequester != p.ExcludeRequester {
			reason("stale", "approval_requirements_changed")
		}
	}
	if p.ExpiresAt == nil {
		if in.Target.State != ReadComplete || !models.ValidConnectorTargetRevision(in.Target.Revision) {
			reason("unavailable", "target_unavailable")
		} else if in.Target.Revision != p.TargetRevision {
			reason("stale", "target_revision_changed")
		}
		if run.State != "matched" {
			if run.State == "missing" || run.State == "replaced" {
				reason("stale", "original_run_unavailable")
			} else {
				reason("unavailable", "original_run_unavailable")
			}
		} else if run.Status == nil || run.AttemptState != "current" || run.Recovery == "unknown" {
			reason("unavailable", "attempt_state_unavailable")
		} else if terminal(*run.Status) || run.Recovery == "required" {
			reason("stale", "original_run_not_continuable")
		}
		if run.AttemptState == "superseded" {
			reason("stale", "attempt_superseded")
		}
	}
	if a.EffectiveStatus == "expired" {
		reason("stale", "approval_expired")
	}
	return a
}

func applicabilityRank(state string) int {
	switch state {
	case "stale":
		return 1
	case "unavailable":
		return 2
	case "unsupported":
		return 3
	default:
		return 0
	}
}

func coverage(state ReadState) string {
	switch state {
	case ReadComplete, ReadMissing, ReadUnavailable, ReadUnsupported, ReadNotApplicable, ReadNotChecked:
		return string(state)
	default:
		return "unavailable"
	}
}

func runCoverage(state string) string {
	switch state {
	case "matched", "replaced":
		return "complete"
	case "missing":
		return "not_found"
	default:
		return coverage(ReadState(state))
	}
}

func text(s string, max int) bool {
	return s != "" && len(s) <= max && utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsFunc(s, unicode.IsControl)
}

func optional(s string) *string {
	if s == "" || !text(s, 256) {
		return nil
	}
	return &s
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func digest(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && s == strings.ToLower(s)
}

func safeDigest(s string) string {
	if digest(s) {
		return s
	}
	return ""
}

func policyRevision(s string) *string {
	if !models.ValidPolicyRevision(s) {
		return nil
	}
	return optional(s)
}

func targetRevision(s string) *string {
	if !models.ValidConnectorTargetRevision(s) {
		return nil
	}
	return optional(s)
}

func toolRevision(s string) *string {
	if !models.ValidToolRevision(s) {
		return nil
	}
	return optional(s)
}

func exactGeneration(v any) (int64, bool) {
	var n int64
	switch x := v.(type) {
	case int64:
		n = x
	case int:
		n = int64(x)
	case float64:
		if x < 0 || x > 1<<53-1 || math.Trunc(x) != x {
			return 0, false
		}
		n = int64(x)
	case json.Number:
		parsed, err := strconv.ParseInt(string(x), 10, 64)
		if err != nil || strconv.FormatInt(parsed, 10) != string(x) {
			return 0, false
		}
		n = parsed
	case string:
		parsed, err := strconv.ParseInt(x, 10, 64)
		if err != nil || strconv.FormatInt(parsed, 10) != x {
			return 0, false
		}
		n = parsed
	default:
		return 0, false
	}
	return n, n >= 0
}
