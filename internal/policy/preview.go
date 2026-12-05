package policy

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"

	"github.com/getrunkite/runkite/internal/jsonvalue"
)

// Preview evaluates only the private frozen source. Publicly exported editing
// fields are independent copies and are never trusted as authority or identity.
// The caller must recheck the current engine and source digest before returning.
func (source *PreviewSource) Preview(ctx context.Context, request *PreviewRequest) (*PreviewReport, error) {
	if source == nil || source.bundle == nil {
		return nil, ErrPreviewUnavailable
	}
	if ctx == nil || validatePreviewRequest(request) != nil {
		return nil, ErrPreviewInvalid
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bundle := source.bundle
	if request.ExpectedSourceDigest != bundle.sourceDigest || request.ExpectedPolicyRevision != bundle.policyRevision {
		return nil, ErrPreviewConflict
	}
	// Freeze the programmatic entry point too. JSON request parsers alone do
	// not protect against mutation of a caller-owned slice or RawMessage.
	raw, err := json.Marshal(request)
	if err != nil {
		return nil, ErrPreviewInvalid
	}
	request, err = ParsePreviewRequest(raw)
	if err != nil {
		return nil, err
	}
	for _, c := range request.Cases {
		for _, fixture := range []*PreviewRemoteFixture{c.BaselineRemote, c.CandidateRemote} {
			if fixture != nil && (bundle.Webhook == nil || fixture.ContractRevision != bundle.Webhook.Revision) {
				return nil, ErrPreviewInvalid
			}
		}
	}
	baseline, candidate := bundle.detached(bundle.Overlays), bundle.detached(request.Candidate)
	candidateDigest, err := previewHash("preview-overlays-v1-", request.Candidate)
	if err != nil {
		return nil, err
	}
	report := &PreviewReport{
		SchemaVersion: 1, PreviewOnly: true, Applied: false, AuthorizesExecution: false,
		EvaluationScope:  "active_policy_evaluator",
		OmittedLiveGates: []string{"admission", "audit_persistence", "credentials", "tool_execution", "fleet_rollout"},
		SourceDigest:     bundle.sourceDigest, BaselinePolicyRevision: bundle.policyRevision,
		CandidateRevisionScope:  "hypothetical_from_baseline",
		CandidatePolicyRevision: candidate.Revision(), BaselineOverlayDigest: bundle.overlayDigest,
		CandidateOverlayDigest: candidateDigest, Diff: previewOverlayDiff(bundle.Overlays, request.Candidate),
		Cases: make([]PreviewCaseResult, 0, len(request.Cases)),
	}
	baselineAuthority := authoritySnapshot(bundle.Authority)
	report.BaselineOverlayAuthority = &baselineAuthority
	for _, c := range request.Cases {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		input := PolicyInput{Stage: c.Input.Stage, TenantID: c.Input.TenantID, Principal: c.Input.Principal, AgentID: c.Input.AgentID, Connector: c.Input.Connector, Tool: c.Input.Tool}
		if len(c.Input.Args) != 0 {
			input.Args, err = jsonvalue.DecodeUnique(c.Input.Args)
			if err != nil {
				return nil, ErrPreviewInvalid
			}
		}
		report.Cases = append(report.Cases, PreviewCaseResult{
			ID:        c.ID,
			Baseline:  previewEvaluate(ctx, baseline, input, c.BaselineRemote),
			Candidate: previewEvaluate(ctx, candidate, input, c.CandidateRemote),
		})
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if raw, err := json.Marshal(report); err != nil || len(raw) > MaxPreviewBytes {
		return nil, ErrPreviewInvalid
	}
	return report, nil
}

func previewEvaluate(ctx context.Context, engine *Engine, input PolicyInput, fixture *PreviewRemoteFixture) PreviewOutcome {
	snapshot := engine.snapshotForDecision()
	if !snapshot.approvalRequirements.Valid() || snapshot.revision == "" {
		return PreviewOutcome{Status: "determinate", Effect: EffectDeny, ReasonCode: "policy_revision_changed"}
	}
	input.PolicyRevision = snapshot.revision
	remoteReached := false
	resolve := func(context.Context, PolicyInput, bool) PolicyDecision {
		remoteReached = true
		if fixture == nil {
			// This is an internal placeholder, never a reported PDP denial.
			return PolicyDecision{Effect: EffectDeny}
		}
		code := fixture.ReasonCode
		if code == "" {
			switch fixture.Effect {
			case EffectDeny:
				code = ReasonPolicyWebhookDeny
			case EffectPending:
				code = ReasonPolicyPending
			}
		}
		return PolicyDecision{Effect: fixture.Effect, ReasonCode: code, RuleID: fixture.RuleID}
	}
	decision := engine.decideWithWebhook(ctx, input, snapshot, resolve)
	if remoteReached && fixture == nil {
		return PreviewOutcome{Status: "indeterminate", ReasonCode: "remote_policy_not_fixtured"}
	}
	decision = applyMandatoryHITLRules(input, decision, snapshot.mandatoryHITL)
	return PreviewOutcome{Status: "determinate", Effect: decision.Effect, ReasonCode: decision.ReasonCode, RuleID: decision.RuleID, RemoteFixture: remoteReached && fixture != nil}
}

func previewOverlayDiff(before, after PreviewOverlaySet) PreviewDiff {
	grantsBefore, grantsAfter := map[string][]byte{}, map[string][]byte{}
	for _, row := range before.Grants {
		grantsBefore[row.ID], _ = json.Marshal(row)
	}
	for _, row := range after.Grants {
		grantsAfter[row.ID], _ = json.Marshal(row)
	}
	rulesBefore, rulesAfter := map[string][]byte{}, map[string][]byte{}
	for _, row := range before.MandatoryHITL {
		rulesBefore[row.ID], _ = json.Marshal(row)
	}
	for _, row := range after.MandatoryHITL {
		rulesAfter[row.ID], _ = json.Marshal(row)
	}
	return PreviewDiff{Grants: previewRowDiff(grantsBefore, grantsAfter), MandatoryHITL: previewRowDiff(rulesBefore, rulesAfter)}
}

func previewRowDiff(before, after map[string][]byte) PreviewRowDiff {
	result := PreviewRowDiff{Added: []string{}, Removed: []string{}, Changed: []string{}}
	for id, content := range before {
		if candidate, exists := after[id]; !exists {
			result.Removed = append(result.Removed, id)
		} else if !bytes.Equal(content, candidate) {
			result.Changed = append(result.Changed, id)
		}
	}
	for id := range after {
		if _, exists := before[id]; !exists {
			result.Added = append(result.Added, id)
		}
	}
	slices.Sort(result.Added)
	slices.Sort(result.Removed)
	slices.Sort(result.Changed)
	return result
}
