package investigation

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func absentRun(status string) OriginalRun {
	return OriginalRun{State: status, AttemptState: "unknown", Recovery: "unknown"}
}

func originalRun(in Input, op Operation, action *models.ConnectorAction) OriginalRun {
	if op.RunIncarnationID == nil {
		return absentRun("unsupported")
	}
	if in.RunState != ReadComplete {
		switch in.RunState {
		case ReadMissing:
			return absentRun("missing")
		case ReadUnsupported, ReadNotApplicable, ReadNotChecked:
			return absentRun(string(in.RunState))
		default:
			return absentRun("unavailable")
		}
	}
	run := in.Run
	if run == nil {
		return absentRun("unavailable")
	}
	if run.RunID != op.RunID || run.TenantID != in.TenantID || run.AgentID != op.AgentID || run.IncarnationID != *op.RunIncarnationID || action != nil && (run.ThreadID != action.ThreadID || !run.CreatedAt.Equal(action.RunCreatedAt)) {
		return absentRun("replaced")
	}
	result := OriginalRun{State: "matched", AttemptState: "unknown", Recovery: recovery(run, op.Generation)}
	switch run.Status {
	case models.RunStatusPending, models.RunStatusRunning, models.RunStatusError, models.RunStatusSuccess, models.RunStatusTimeout, models.RunStatusInterrupted:
		status := string(run.Status)
		result.Status = &status
	}
	var current int64
	valid := true
	if value, present := run.Metadata[state.AttemptGenerationKey]; present {
		current, valid = exactGeneration(value)
	}
	if valid {
		formatted := strconv.FormatInt(current, 10)
		result.CurrentGeneration = &formatted
		if formatted == op.Generation {
			result.AttemptState = "current"
		} else if requested, err := strconv.ParseInt(op.Generation, 10, 64); err == nil && current > requested {
			result.AttemptState = "superseded"
		}
	}
	return result
}

func recovery(run *models.Run, expectedGeneration string) string {
	raw, present := run.Metadata[state.CrashRecoveryKey]
	if !present {
		return "absent"
	}
	data, err := json.Marshal(raw)
	if err != nil || len(data) > 2048 {
		return "unknown"
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(data, &fields) != nil || len(fields) != 7 {
		return "unknown"
	}
	var marker struct {
		SchemaVersion     int    `json:"schema_version"`
		Mode              string `json:"mode"`
		Disposition       string `json:"disposition"`
		Outcome           string `json:"outcome"`
		AttemptGeneration string `json:"attempt_generation"`
		ObservedAt        string `json:"observed_at"`
		Reason            string `json:"reason"`
	}
	if json.Unmarshal(data, &marker) != nil || marker.SchemaVersion != 1 || marker.Mode != models.CrashRecoveryReconcile || marker.Disposition != "reconciliation_required" || marker.Outcome != "unknown" || marker.Reason != "prior_dispatch_may_have_executed" || run.Status != models.RunStatusError {
		return "unknown"
	}
	if _, ok := exactGeneration(marker.AttemptGeneration); !ok || marker.AttemptGeneration != expectedGeneration {
		return "unknown"
	}
	if _, err := time.Parse(time.RFC3339Nano, marker.ObservedAt); err != nil {
		return "unknown"
	}
	mode, err := state.RunCrashRecovery(run.Metadata)
	if err != nil || mode != models.CrashRecoveryReconcile {
		return "unknown"
	}
	generation, valid := exactGeneration(run.Metadata[state.CompletionGenerationKey])
	if !valid || strconv.FormatInt(generation, 10) != marker.AttemptGeneration {
		return "unknown"
	}
	current, valid := exactGeneration(run.Metadata[state.AttemptGenerationKey])
	if !valid || current != generation {
		return "unknown"
	}
	return "required"
}

func terminal(status string) bool {
	return state.TerminalRunStatus(models.RunStatus(status))
}

func pendingStatus(status string) string {
	switch status {
	case models.PendingStatusPending, models.PendingStatusApproved, models.PendingStatusConsumed, models.PendingStatusDenied:
		return status
	default:
		return "unsupported"
	}
}

func actionState(status string) string {
	switch status {
	case models.ConnectorActionReceived, models.ConnectorActionBlocked, models.ConnectorActionApprovalRequired, models.ConnectorActionReady, models.ConnectorActionNotDispatched, models.ConnectorActionDispatchIntent, models.ConnectorActionResponseObserved, models.ConnectorActionOutcomeUnknown:
		return status
	default:
		return "unsupported"
	}
}

func responseKind(kind string) *string {
	switch kind {
	case "jsonrpc_error", "tool_error_reported", "jsonrpc_result", "sdk_jsonrpc_error", "sdk_tool_error_reported", "sdk_jsonrpc_result", "unverified_response":
		return optional(kind)
	default:
		return nil
	}
}

func attemptEvidence(a *models.ConnectorAction, approval *Approval) string {
	switch a.State {
	case models.ConnectorActionApprovalRequired:
		if approval != nil && approval.EffectiveStatus == models.PendingStatusApproved {
			return "approved_awaiting_caller"
		}
		if approval != nil && approval.EffectiveStatus == models.PendingStatusPending {
			return "awaiting_review"
		}
		return "unsupported"
	case models.ConnectorActionDispatchIntent:
		return "dispatch_recorded"
	case models.ConnectorActionReceived, models.ConnectorActionBlocked, models.ConnectorActionReady, models.ConnectorActionNotDispatched, models.ConnectorActionResponseObserved, models.ConnectorActionOutcomeUnknown:
		return a.State
	default:
		return "unsupported"
	}
}

func attemptNextStep(a Attempt, approval *Approval) NextStep {
	switch a.EvidenceState {
	case "dispatch_recorded", "outcome_unknown":
		return NextStep{Owner: "operator", Code: "reconcile_external_outcome"}
	case "response_observed":
		return NextStep{Owner: "none", Code: "response_observed_effect_unverified"}
	case "unsupported":
		return NextStep{Owner: "operator", Code: "unsupported_continuation"}
	}
	if !continuable(a.OriginalRun) {
		return NextStep{Owner: "operator", Code: "investigate_original_run"}
	}
	switch a.EvidenceState {
	case "approved_awaiting_caller":
		if approval != nil && approval.Applicability.State == "recorded_bindings_match" {
			return NextStep{Owner: "managed_caller", Code: "caller_must_reinvoke_exact_operation"}
		}
		return NextStep{Owner: "operator", Code: "fresh_review_required"}
	case "awaiting_review":
		if approval == nil || approval.Applicability.State != "recorded_bindings_match" || approval.EffectiveStatus != models.PendingStatusPending {
			return NextStep{Owner: "operator", Code: "fresh_review_required"}
		}
		return NextStep{Owner: "operator", Code: "await_review"}
	case "blocked":
		return NextStep{Owner: "operator", Code: "review_recorded_denial"}
	case "not_dispatched", "ready", "received":
		return NextStep{Owner: "operator", Code: "inspect_caller_records"}
	default:
		return NextStep{Owner: "unknown", Code: "unsupported_continuation"}
	}
}

func continuable(run OriginalRun) bool {
	return run.State == "matched" && run.Status != nil && !terminal(*run.Status) && run.AttemptState == "current" && run.Recovery == "absent"
}

func summaryNextStep(s *Summary) NextStep {
	for _, attempt := range s.Attempts {
		if attempt.EvidenceState == "outcome_unknown" || attempt.EvidenceState == "dispatch_recorded" {
			return NextStep{Owner: "operator", Code: "reconcile_external_outcome"}
		}
	}
	for _, attempt := range s.Attempts {
		if attempt.EvidenceState == "response_observed" {
			return NextStep{Owner: "none", Code: "response_observed_effect_unverified"}
		}
	}
	if s.Ownership == "unsupported" {
		return NextStep{Owner: "operator", Code: "unsupported_continuation"}
	}
	if s.Ownership == "managed" && s.Coverage.Attempts != "complete" {
		return NextStep{Owner: "operator", Code: "inspect_recorded_attempts"}
	}
	a := s.Approval
	if a == nil {
		if len(s.Attempts) == 1 {
			return s.Attempts[0].NextStep
		}
		return NextStep{Owner: "operator", Code: "inspect_recorded_attempts"}
	}
	if a.EffectiveStatus == models.PendingStatusConsumed {
		return NextStep{Owner: "operator", Code: "inspect_recorded_attempts"}
	}
	if a.EffectiveStatus == models.PendingStatusDenied {
		return NextStep{Owner: "none", Code: "decision_denied"}
	}
	if a.Applicability.State != "recorded_bindings_match" || a.EffectiveStatus == "expired" {
		return NextStep{Owner: "operator", Code: "fresh_review_required"}
	}
	if s.Ownership == "managed" && !continuable(s.OriginalRun) {
		return NextStep{Owner: "operator", Code: "investigate_original_run"}
	}
	switch a.EffectiveStatus {
	case models.PendingStatusPending:
		return NextStep{Owner: "operator", Code: "await_review"}
	case models.PendingStatusApproved:
		if s.Ownership == "app_owned" {
			return NextStep{Owner: "application", Code: "application_owns_execution"}
		}
		return NextStep{Owner: "managed_caller", Code: "caller_must_reinvoke_exact_operation"}
	default:
		return NextStep{Owner: "unknown", Code: "unsupported_continuation"}
	}
}
