package investigation

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func fixture() Input {
	now := time.Date(2026, 12, 6, 3, 4, 5, 0, time.UTC)
	policy := "policy-v1-" + strings.Repeat("a", 64)
	target := "target-v5-" + strings.Repeat("b", 64)
	tool := "tool-v1-" + strings.Repeat("c", 64)
	p := &models.PendingAction{ID: "pending-v2-" + strings.Repeat("d", 32), TenantID: "tenant-a", RunID: "run-a", AgentID: "agent-a", RunIncarnationID: "original-incarnation", Generation: 9, Connector: "connector-a", Tool: "send", ArgsDigest: strings.Repeat("e", 64), PolicyRevision: policy, TargetRevision: target, ToolRevision: tool, RequiredApprovals: 2, ApprovalCount: 2, ExcludeRequester: true, Status: models.PendingStatusApproved, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Minute), Args: map[string]any{"private_argument": "argument-secret"}, Reason: "private-reason", RequesterIdentity: "private-requester"}
	run := &models.Run{RunID: p.RunID, TenantID: p.TenantID, AgentID: p.AgentID, IncarnationID: p.RunIncarnationID, ThreadID: "private-thread", CreatedAt: now.Add(-time.Hour), Status: models.RunStatusRunning, Metadata: map[string]any{state.AttemptGenerationKey: int64(9), "private_metadata": "metadata-secret"}}
	return Input{Now: now, TenantID: p.TenantID, Kind: PendingActions, ID: p.ID, Pending: p, PendingState: ReadComplete, ActionsState: ReadComplete, Run: run, RunState: ReadComplete, Policy: PolicySnapshot{State: ReadComplete, Enabled: true, Revision: policy, RequiredApprovals: 2, ExcludeRequester: true}, Target: TargetSnapshot{State: ReadComplete, Revision: target}}
}

func action(in Input, id, status string) *models.ConnectorAction {
	p := in.Pending
	return &models.ConnectorAction{ID: id, TenantID: p.TenantID, RunID: p.RunID, AgentID: p.AgentID, RunIncarnationID: p.RunIncarnationID, ThreadID: in.Run.ThreadID, RunCreatedAt: in.Run.CreatedAt, Generation: p.Generation, Connector: p.Connector, Tool: p.Tool, ArgsDigest: p.ArgsDigest, PendingActionID: p.ID, PolicyRevision: optional(p.PolicyRevision), TargetRevision: optional(p.TargetRevision), ToolRevision: optional(p.ToolRevision), Version: 2, State: status, CreatedAt: in.Now.Add(-time.Minute), UpdatedAt: in.Now}
}

func build(t *testing.T, in Input) *Summary {
	t.Helper()
	result, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func has(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestApprovedIsNotDispatchEvidence(t *testing.T) {
	in := fixture()
	s := build(t, in)
	if s.Approval.RecordedStatus != "approved" || len(s.Attempts) != 0 || s.NextStep.Owner != "managed_caller" || s.NextStep.Code != "caller_must_reinvoke_exact_operation" || s.Approval.Applicability.State != "recorded_bindings_match" {
		t.Fatalf("approval was promoted to execution or lost its owner: %+v", s)
	}
	if s.Coverage.CurrentTool != "not_checked" || !has(s.Limitations, "nontransactional_snapshot") || !has(s.Limitations, "external_effects_not_verified") {
		t.Fatal("missing evidence limits")
	}
	in.Pending.Status = models.PendingStatusConsumed
	s = build(t, in)
	if len(s.Attempts) != 0 || s.NextStep.Code != "inspect_recorded_attempts" {
		t.Fatal("consumed approval implied dispatch")
	}
}

func TestAppDecisionHasNoManagedRun(t *testing.T) {
	in := fixture()
	expiry := in.Now.Add(-time.Hour)
	in.Pending.ExpiresAt, in.Pending.Generation, in.Pending.RunIncarnationID = &expiry, 0, ""
	in.Pending.TargetRevision, in.Pending.ToolRevision = "", ""
	// A coincident public run ID and unrelated action must not become app evidence.
	in.Run.Status = models.RunStatusError
	in.Run.Metadata[state.CrashRecoveryKey] = map[string]any{"private": "secret"}
	in.RelatedActions = []*models.ConnectorAction{{ID: "wrong-app-attempt", TenantID: in.TenantID}}
	s := build(t, in)
	if s.Ownership != "app_owned" || s.OriginalRun.State != "not_applicable" || s.OriginalRun.Status != nil || len(s.Attempts) != 0 || s.NextStep.Owner != "application" || s.Approval.EffectiveStatus != "approved" || s.Approval.Expiry != "elapsed" {
		t.Fatalf("app decision was joined to a managed run or retrospectively expired: %+v", s)
	}
	if s.Coverage.Attempts != "not_applicable" || s.Coverage.OriginalRun != "not_applicable" || s.Coverage.CurrentTarget != "not_applicable" {
		t.Fatal("app scope coverage claimed managed reads")
	}
}

func TestAttemptsRemainSeparateAndUnknownDominatesGuidance(t *testing.T) {
	in := fixture()
	in.RelatedActions = []*models.ConnectorAction{action(in, "first", models.ConnectorActionApprovalRequired), action(in, "second", models.ConnectorActionResponseObserved), action(in, "third", models.ConnectorActionOutcomeUnknown)}
	in.RelatedActions[1].ResponseKind = "jsonrpc_result"
	in.RelatedActions[2].DispatchID = "dispatch-unknown"
	s := build(t, in)
	if len(s.Attempts) != 3 || s.Attempts[0].EvidenceState != "approved_awaiting_caller" || s.Attempts[1].EvidenceState != "response_observed" || s.Attempts[2].EvidenceState != "outcome_unknown" || s.NextStep.Code != "reconcile_external_outcome" {
		t.Fatalf("independent attempts collapsed: %+v", s.Attempts)
	}
	in.RelatedActions = in.RelatedActions[:2]
	if got := build(t, in).NextStep.Code; got != "response_observed_effect_unverified" {
		t.Fatalf("nontransactional approved snapshot recommended repeating observed dispatch: %s", got)
	}
}

func TestPendingRelatedActionsRequireExactTuple(t *testing.T) {
	mutations := map[string]func(*models.ConnectorAction){
		"tenant":      func(a *models.ConnectorAction) { a.TenantID = "tenant-b" },
		"pending":     func(a *models.ConnectorAction) { a.PendingActionID = "another-pending" },
		"run":         func(a *models.ConnectorAction) { a.RunID = "another-run" },
		"incarnation": func(a *models.ConnectorAction) { a.RunIncarnationID = "replacement" },
		"agent":       func(a *models.ConnectorAction) { a.AgentID = "another-agent" },
		"generation":  func(a *models.ConnectorAction) { a.Generation++ },
		"connector":   func(a *models.ConnectorAction) { a.Connector = "another-connector" },
		"tool":        func(a *models.ConnectorAction) { a.Tool = "another-tool" },
		"arguments":   func(a *models.ConnectorAction) { a.ArgsDigest = strings.Repeat("f", 64) },
		"policy":      func(a *models.ConnectorAction) { a.PolicyRevision = optional("policy-v1-" + strings.Repeat("f", 64)) },
		"target":      func(a *models.ConnectorAction) { a.TargetRevision = optional("target-v5-" + strings.Repeat("f", 64)) },
		"schema":      func(a *models.ConnectorAction) { a.ToolRevision = nil },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			in := fixture()
			a := action(in, "related", models.ConnectorActionOutcomeUnknown)
			mutate(a)
			in.RelatedActions = []*models.ConnectorAction{a}
			s := build(t, in)
			if len(s.Attempts) != 0 || s.Coverage.Attempts != "partial" {
				t.Fatal("mismatching action was joined or completeness overstated")
			}
		})
	}
}

func TestOriginalRunIsFencedBeforeStatusAndRecovery(t *testing.T) {
	mutations := map[string]func(*models.Run){
		"tenant":      func(r *models.Run) { r.TenantID = "tenant-b" },
		"run":         func(r *models.Run) { r.RunID = "replacement-run" },
		"agent":       func(r *models.Run) { r.AgentID = "replacement-agent" },
		"incarnation": func(r *models.Run) { r.IncarnationID = "replacement-incarnation" },
		"thread":      func(r *models.Run) { r.ThreadID = "replacement-thread" },
		"created":     func(r *models.Run) { r.CreatedAt = r.CreatedAt.Add(time.Microsecond) },
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			in := fixture()
			a := action(in, "anchor", models.ConnectorActionOutcomeUnknown)
			in.Kind, in.ID, in.AnchorAction = ConnectorActions, a.ID, a
			mutate(in.Run)
			in.Run.Status = models.RunStatusSuccess
			s := build(t, in)
			r := s.Attempts[0].OriginalRun
			if r.State != "replaced" || r.Status != nil || r.CurrentGeneration != nil || r.Recovery != "unknown" || s.NextStep.Code != "reconcile_external_outcome" {
				t.Fatal("replacement details joined to original action or uncertainty lost")
			}
		})
	}
}

func TestTerminalSupersededAndUnknownRunNeverRecommendCaller(t *testing.T) {
	for _, name := range []string{"terminal", "superseded", "future", "unsafe-float", "malformed-marker", "unavailable", "missing"} {
		t.Run(name, func(t *testing.T) {
			in := fixture()
			switch name {
			case "terminal":
				in.Run.Status = models.RunStatusSuccess
			case "superseded":
				in.Run.Metadata[state.AttemptGenerationKey] = int64(10)
			case "future":
				in.Run.Metadata[state.AttemptGenerationKey] = int64(8)
			case "unsafe-float":
				in.Run.Metadata[state.AttemptGenerationKey] = float64(9007199254740992)
			case "malformed-marker":
				in.Run.Metadata[state.CrashRecoveryKey] = "private-malformed-marker"
			case "unavailable":
				in.RunState = ReadUnavailable
			case "missing":
				in.RunState = ReadMissing
			}
			in.RelatedActions = []*models.ConnectorAction{action(in, "awaiting", models.ConnectorActionApprovalRequired)}
			s := build(t, in)
			if s.NextStep.Owner == "managed_caller" || s.Attempts[0].NextStep.Owner == "managed_caller" || s.Approval.Applicability.State == "recorded_bindings_match" {
				t.Fatal("unsafe continuation was recommended")
			}
		})
	}
}

func TestLocalBindingObservationsAreSeparateFromToolChecks(t *testing.T) {
	for _, name := range []string{"policy", "requirements", "target", "policy-unavailable", "target-unavailable", "disabled"} {
		t.Run(name, func(t *testing.T) {
			in := fixture()
			want := "stale"
			switch name {
			case "policy":
				in.Policy.Revision = "policy-v1-" + strings.Repeat("f", 64)
			case "requirements":
				in.Policy.RequiredApprovals = 1
			case "target":
				in.Target.Revision = "target-v5-" + strings.Repeat("f", 64)
			case "policy-unavailable":
				in.Policy.State, want = ReadUnavailable, "unavailable"
			case "target-unavailable":
				in.Target.State, want = ReadUnavailable, "unavailable"
			case "disabled":
				in.Policy.Enabled, want = false, "unavailable"
			}
			s := build(t, in)
			if s.Approval.Applicability.State != want || s.Coverage.CurrentTool != "not_checked" || s.NextStep.Owner == "managed_caller" {
				t.Fatalf("incorrect applicability: %+v", s)
			}
		})
	}
}

func TestExpiryObservationPreservesAlreadyApprovedDecision(t *testing.T) {
	for _, status := range []string{"pending", "approved", "consumed", "denied"} {
		t.Run(status, func(t *testing.T) {
			in := fixture()
			expiry := in.Now
			in.Pending.ExpiresAt, in.Pending.Generation, in.Pending.RunIncarnationID = &expiry, 0, ""
			in.Pending.TargetRevision, in.Pending.ToolRevision, in.Pending.Status = "", "", status
			if status == "pending" {
				in.Pending.ApprovalCount = 1
			}
			if status == "denied" {
				in.Pending.ReasonCode = models.PendingReasonExpired
			}
			s := build(t, in)
			want := status
			if status == "pending" || status == "denied" {
				want = "expired"
			}
			if s.Approval.EffectiveStatus != want || s.Approval.RecordedStatus != status || s.Approval.Expiry != "elapsed" {
				t.Fatalf("incorrect expiry observation: %+v", s.Approval)
			}
		})
	}
}

func TestQuorumSnapshotNeverPromotesStatus(t *testing.T) {
	for _, tc := range []struct {
		status          string
		required, count int
	}{{"pending", 2, 2}, {"approved", 2, 1}, {"consumed", 2, 0}, {"approved", 0, 2}, {"approved", 6, 6}, {"approved", 2, -1}} {
		in := fixture()
		in.Pending.Status, in.Pending.RequiredApprovals, in.Pending.ApprovalCount = tc.status, tc.required, tc.count
		s := build(t, in)
		if s.Approval.Applicability.State != "unsupported" || s.NextStep.Owner == "managed_caller" || s.Approval.RecordedStatus != tc.status {
			t.Fatalf("quorum inconsistency was treated as authority: %+v", s.Approval)
		}
	}
}

func TestBoundedCandidatesKeepAnchorFirstAndRejectDuplicates(t *testing.T) {
	in := fixture()
	a := action(in, "anchor", models.ConnectorActionOutcomeUnknown)
	in.Kind, in.ID, in.AnchorAction = ConnectorActions, a.ID, a
	for i := 0; i < 101; i++ {
		in.RelatedActions = append(in.RelatedActions, action(in, "action-"+strconv.Itoa(i), models.ConnectorActionNotDispatched))
	}
	s := build(t, in)
	if len(s.Attempts) != 20 || s.Attempts[0].ActionID != "anchor" || s.Coverage.Attempts != "partial" || s.Coverage.CandidatesObserved != 100 || s.Coverage.AttemptsReturned != 20 {
		t.Fatalf("unbounded or uncorrelated attempt projection: %+v", s.Coverage)
	}
	in.RelatedActions = []*models.ConnectorAction{nil, a, action(in, "duplicate", models.ConnectorActionNotDispatched), action(in, "duplicate", models.ConnectorActionResponseObserved)}
	s = build(t, in)
	if len(s.Attempts) != 2 || s.Coverage.Attempts != "partial" {
		t.Fatal("malformed or duplicate candidates inflated evidence")
	}
}

func TestUnavailableSecondarySourcesPreserveRecordedUnknown(t *testing.T) {
	in := fixture()
	a := action(in, "anchor", models.ConnectorActionOutcomeUnknown)
	in.Kind, in.ID, in.AnchorAction = ConnectorActions, a.ID, a
	in.Pending, in.PendingState, in.ActionsState, in.RunState = nil, ReadUnavailable, ReadUnavailable, ReadUnavailable
	s := build(t, in)
	if len(s.Attempts) != 1 || s.Attempts[0].EvidenceState != "outcome_unknown" || s.NextStep.Code != "reconcile_external_outcome" || s.Coverage.Approval != "unavailable" || s.Coverage.Attempts != "unavailable" || s.Coverage.OriginalRun != "unavailable" {
		t.Fatal("secondary outage erased durable uncertainty")
	}
}

func TestExactDecimalGenerationsAndResponseCodes(t *testing.T) {
	for _, generation := range []int64{9007199254740993, math.MaxInt64} {
		in := fixture()
		in.Pending.Generation = generation
		in.Run.Metadata[state.AttemptGenerationKey] = generation
		a := action(in, "large", models.ConnectorActionResponseObserved)
		a.Version, a.RPCErrorCode = math.MaxInt64, &generation
		in.RelatedActions = []*models.ConnectorAction{a}
		s := build(t, in)
		want := strconv.FormatInt(generation, 10)
		if s.Operation.Generation != want || value(s.OriginalRun.CurrentGeneration) != want || s.Attempts[0].Generation != want || value(s.Attempts[0].RPCErrorCode) != want || s.Attempts[0].Version != strconv.FormatInt(math.MaxInt64, 10) {
			t.Fatal("exact integers lost precision")
		}
	}
}

func TestAllowlistAndCopiedOutput(t *testing.T) {
	in := fixture()
	a := action(in, "anchor", models.ConnectorActionResponseObserved)
	a.Principal, a.ReasonCode, a.ResponseKind = "private-principal", "private-action-reason", "jsonrpc_result"
	code, status := int64(-32000), 200
	a.RPCErrorCode, a.HTTPStatus = &code, &status
	in.RelatedActions = []*models.ConnectorAction{a}
	before, _ := json.Marshal(in)
	s := build(t, in)
	after, _ := json.Marshal(in)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("projection mutated input")
	}
	raw, _ := json.Marshal(s)
	for _, forbidden := range []string{"argument-secret", "private_argument", "private-reason", "private-requester", "metadata-secret", "private-thread", "private-principal", "private-action-reason", "\"args\":", "\"metadata\":"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("projection exposed forbidden field %q", forbidden)
		}
	}
	*a.HTTPStatus = 500
	*a.RPCErrorCode = 42
	in.Pending.Status = "changed"
	if *s.Attempts[0].HTTPStatus != 200 || *s.Attempts[0].RPCErrorCode != "-32000" || s.Approval.RecordedStatus != "approved" {
		t.Fatal("projection retained mutable source pointers")
	}
}

func TestInvalidAnchorsAndUnsupportedStates(t *testing.T) {
	for _, name := range []string{"tenant", "id", "nil", "kind", "mixed-anchor"} {
		in := fixture()
		switch name {
		case "tenant":
			in.Pending.TenantID = "foreign"
		case "id":
			in.ID = "other"
		case "nil":
			in.Pending = nil
		case "kind":
			in.Kind = "future"
		case "mixed-anchor":
			in.AnchorAction = action(in, "other", models.ConnectorActionReceived)
		}
		if _, err := Build(in); err == nil {
			t.Fatalf("accepted invalid %s anchor", name)
		}
	}
	in := fixture()
	a := action(in, "unsupported", "private-future-state")
	a.ResponseKind = "private-response"
	in.RelatedActions = []*models.ConnectorAction{a}
	s := build(t, in)
	if s.Attempts[0].RecordedState != "unsupported" || s.Attempts[0].EvidenceState != "unsupported" || s.Attempts[0].ResponseKind != nil {
		t.Fatal("future values were reflected or reinterpreted")
	}
}

func TestClosedApprovalDoesNotClaimAwaitingReview(t *testing.T) {
	for _, status := range []string{models.PendingStatusConsumed, models.PendingStatusDenied, "future-status"} {
		in := fixture()
		in.Pending.Status = status
		in.RelatedActions = []*models.ConnectorAction{action(in, "historical", models.ConnectorActionApprovalRequired)}
		s := build(t, in)
		if s.Attempts[0].EvidenceState != "unsupported" || s.Attempts[0].NextStep.Code != "unsupported_continuation" {
			t.Fatalf("historical attempt still awaits review for %s", status)
		}
	}
}

func TestIncompleteManagedEvidenceNeverRecommendsReinvocation(t *testing.T) {
	for _, source := range []ReadState{ReadUnavailable, ReadUnsupported, ReadMissing, ReadNotChecked} {
		in := fixture()
		in.ActionsState = source
		in.RelatedActions = []*models.ConnectorAction{action(in, "approved", models.ConnectorActionApprovalRequired)}
		s := build(t, in)
		if s.NextStep.Owner == "managed_caller" || s.Attempts[0].NextStep.Owner == "managed_caller" {
			t.Fatalf("missing evidence led to reinvocation guidance for %s", source)
		}
	}
	in := fixture()
	in.CandidatesTruncated = true
	if build(t, in).NextStep.Owner == "managed_caller" {
		t.Fatal("truncated evidence led to reinvocation guidance")
	}
}

func TestMalformedAppRecordNeverBorrowsManagedRun(t *testing.T) {
	in := fixture()
	expires := in.Now.Add(time.Hour)
	in.Pending.ExpiresAt = &expires
	// Preserve contradictory managed fields to model unsupported historical data.
	s := build(t, in)
	if s.Ownership != "unsupported" || s.OriginalRun.State != "not_applicable" || s.OriginalRun.Status != nil || s.Coverage.Attempts != "not_applicable" {
		t.Fatal("malformed app record borrowed coincident managed run")
	}
}
