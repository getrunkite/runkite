package policy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func previewToolCase(id, tool, args string) PreviewCase {
	return PreviewCase{ID: id, Input: PreviewInput{Stage: StageToolCall, TenantID: "a", Principal: "operator", AgentID: "worker", Connector: "bank", Tool: tool, Args: json.RawMessage(args)}}
}

func previewGrant(id string, tools ...string) Grant {
	return Grant{ID: id, TenantID: "a", AgentID: "worker", Connector: "bank", Tools: &ToolFilter{Allow: tools}}
}

func previewRequest(t *testing.T, engine *Engine, candidate PreviewOverlaySet, cases ...PreviewCase) (*PreviewSource, *PreviewRequest) {
	t.Helper()
	source, err := engine.CapturePreviewSource()
	if err != nil {
		t.Fatal(err)
	}
	return source, &PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision, Candidate: clonePreviewOverlays(candidate), Cases: cases}
}

func TestPreviewUsesExistingGrantPredicateHITLAndRunSemantics(t *testing.T) {
	engine := New(Config{Grants: []Grant{previewGrant("base", "read", "write")}, MandatoryHITL: []MandatoryHITLRule{{ID: "base-review", TenantID: "a", Connector: "bank", Tools: []string{"write"}}}, Predicates: []Predicate{{ID: "limit", TenantID: "a", Connector: "bank", Path: "amount", Op: "gt", Value: json.Number("9007199254740992"), Effect: EffectDeny}}})
	cases := []PreviewCase{
		previewToolCase("read", "read", `{}`),
		previewToolCase("write", "write", `{}`),
		previewToolCase("amount", "read", `{"amount":9007199254740993}`),
		previewToolCase("missing-path", "read", `{"other":9007199254740993}`),
		{ID: "run", Input: PreviewInput{Stage: StageRunCreate, TenantID: "a", Principal: "operator", AgentID: "worker"}},
	}
	candidate := PreviewOverlaySet{Grants: []Grant{previewGrant("overlay", "read")}, MandatoryHITL: []MandatoryHITLRule{{ID: "candidate-review", TenantID: "a", Connector: "bank", Tools: []string{"read"}}}}
	source, request := previewRequest(t, engine, candidate, cases...)
	report, err := source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	wantBaseline := []string{EffectAllow, EffectPending, EffectDeny, EffectAllow, EffectAllow}
	wantCandidate := []string{EffectPending, EffectDeny, EffectDeny, EffectPending, EffectAllow}
	for i, result := range report.Cases {
		if result.Baseline.Status != "determinate" || result.Baseline.Effect != wantBaseline[i] || result.Candidate.Effect != wantCandidate[i] {
			t.Errorf("case %s: %+v", result.ID, result)
		}
		input := request.Cases[i].Input
		liveInput := PolicyInput{Stage: input.Stage, TenantID: input.TenantID, Principal: input.Principal, AgentID: input.AgentID, Connector: input.Connector, Tool: input.Tool}
		if len(input.Args) > 0 {
			liveInput.Args, _ = decodePreviewTestValue(input.Args)
		}
		live := engine.Decide(t.Context(), liveInput)
		if result.Baseline.Effect != live.Effect || result.Baseline.ReasonCode != live.ReasonCode || result.Baseline.RuleID != live.RuleID {
			t.Errorf("preview diverged from existing evaluator for %s: %+v vs %+v", result.ID, result.Baseline, live)
		}
	}
	if !report.PreviewOnly || report.Applied || report.AuthorizesExecution || report.EvaluationScope != "active_policy_evaluator" || report.BaselinePolicyRevision != source.PolicyRevision || report.CandidatePolicyRevision == report.BaselinePolicyRevision || !reflect.DeepEqual(report.Diff.Grants.Added, []string{"overlay"}) || !reflect.DeepEqual(report.Diff.MandatoryHITL.Added, []string{"candidate-review"}) {
		t.Fatalf("report identity/scope/diff: %+v", report)
	}
}

func decodePreviewTestValue(raw []byte) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

func TestPreviewSourceBindsShadowedBaselinesAndFullOverlayReplacement(t *testing.T) {
	overlay := []Grant{previewGrant("overlay", "write")}
	first := New(Config{Grants: []Grant{previewGrant("base", "read")}, Overlays: overlay})
	second := New(Config{Grants: []Grant{previewGrant("base", "delete")}, Overlays: overlay})
	sourceA, requestA := previewRequest(t, first, PreviewOverlaySet{}, previewToolCase("remove-overlay", "read", `{}`))
	sourceB, requestB := previewRequest(t, second, PreviewOverlaySet{}, previewToolCase("remove-overlay", "read", `{}`))
	if sourceA.PolicyRevision != sourceB.PolicyRevision || sourceA.OverlayDigest != sourceB.OverlayDigest || sourceA.SourceDigest == sourceB.SourceDigest {
		t.Fatal("raw configured baseline was not bound independently of current effective policy")
	}
	reportA, err := sourceA.Preview(t.Context(), requestA)
	if err != nil {
		t.Fatal(err)
	}
	reportB, err := sourceB.Preview(t.Context(), requestB)
	if err != nil {
		t.Fatal(err)
	}
	if reportA.Cases[0].Baseline.Effect != EffectDeny || reportA.Cases[0].Candidate.Effect != EffectAllow || reportB.Cases[0].Candidate.Effect != EffectDeny || !reflect.DeepEqual(reportA.Diff.Grants.Removed, []string{"overlay"}) {
		t.Fatalf("candidate did not replace the active overlay set: %+v / %+v", reportA.Cases, reportB.Cases)
	}
	requestA.ExpectedSourceDigest = sourceB.SourceDigest
	if _, err := sourceA.Preview(t.Context(), requestA); !errors.Is(err, ErrPreviewConflict) {
		t.Fatalf("shadowed-baseline mismatch was not rejected: %v", err)
	}
	first.ReplacePolicyOverlays(nil, nil)
	if matches, err := first.PreviewSourceMatches(sourceA.SourceDigest); err != nil || matches {
		t.Fatalf("changed active overlay recheck: matches=%v err=%v", matches, err)
	}
}

func TestPreviewSourceAndReportDoNotAuthorizeOrTouchLiveEffects(t *testing.T) {
	var audits, exports, network atomic.Int64
	engine := New(Config{DefaultEffect: EffectAllow, AuditRequired: true, ForceEnable: true, CacheTTL: time.Hour,
		Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
			audits.Add(1)
			return errors.New("must not write")
		}),
		Exporter: previewExporterFunc(func(context.Context, PolicyInput, PolicyDecision) { exports.Add(1) }),
		Webhook:  &WebhookConfig{URL: "https://private-pdp.invalid/endpoint", Revision: "contract-1", Secret: "private-signing-material"},
	})
	engine.webhook.client.Transport = exactIdentityRoundTrip(func(*http.Request) (*http.Response, error) {
		network.Add(1)
		return nil, errors.New("must not request PDP")
	})
	input := PolicyInput{Stage: StageToolCall, TenantID: "a", AgentID: "worker", Principal: "operator", Connector: "bank", Tool: "read", PolicyRevision: engine.Revision()}
	engine.cache.put(input, PolicyDecision{Effect: EffectAllow, RuleID: "old-cached-live-authority"})
	otherInput := input
	otherInput.Principal, otherInput.ArgsDigest = "other-operator", "other-argument-digest"
	engine.cache.put(otherInput, PolicyDecision{Effect: EffectDeny, ReasonCode: ReasonPolicyWebhookDeny, RuleID: "unrelated-cached-denial"})
	beforeDecision, beforeFound := engine.cache.get(input)
	beforeOther, beforeOtherFound := engine.cache.get(otherInput)
	before, beforeCache := engine.Posture(), engine.CacheLen()
	source, request := previewRequest(t, engine, PreviewOverlaySet{}, previewToolCase("remote", "read", `{"secret":"do-not-echo-arguments"}`))
	spanRecorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRecorder))
	defer provider.Shutdown(t.Context())
	ctx, span := provider.Tracer("preview-test").Start(t.Context(), "preview")
	report, err := source.Preview(ctx, request)
	span.End()
	if err != nil {
		t.Fatal(err)
	}
	if report.Cases[0].Baseline.Status != "indeterminate" || report.Cases[0].Baseline.Effect != "" || report.Cases[0].Baseline.RemoteFixture || audits.Load() != 0 || exports.Load() != 0 || network.Load() != 0 || engine.CacheLen() != beforeCache || !reflect.DeepEqual(engine.Posture(), before) {
		t.Fatalf("preview read/reused authority or produced live effects: %+v audits=%d exports=%d network=%d", report, audits.Load(), exports.Load(), network.Load())
	}
	afterDecision, afterFound := engine.cache.get(input)
	afterOther, afterOtherFound := engine.cache.get(otherInput)
	if !beforeFound || !beforeOtherFound || !afterFound || !afterOtherFound || afterDecision != beforeDecision || afterOther != beforeOther {
		t.Fatal("preview changed an exact live cache identity or stored decision")
	}
	if len(spanRecorder.Ended()) != 1 || len(spanRecorder.Ended()[0].Events()) != 0 {
		t.Fatal("preview emitted policy tracing events")
	}
	rawSource, _ := json.Marshal(source)
	rawReport, _ := json.Marshal(report)
	for _, secret := range []string{"private-pdp", "private-signing-material", "do-not-echo-arguments", "old-cached-live-authority"} {
		if strings.Contains(string(rawSource), secret) || strings.Contains(string(rawReport), secret) {
			t.Errorf("preview output leaked %q", secret)
		}
	}
	if !reflect.DeepEqual(report.OmittedLiveGates, []string{"admission", "audit_persistence", "credentials", "tool_execution", "fleet_rollout"}) {
		t.Fatalf("missing omitted-gate contract: %v", report.OmittedLiveGates)
	}
}

type previewExporterFunc func(context.Context, PolicyInput, PolicyDecision)

func (f previewExporterFunc) ExportPolicyDecision(ctx context.Context, input PolicyInput, decision PolicyDecision) {
	f(ctx, input, decision)
}

func TestPreviewRemoteFixturesAndLocalShortCircuits(t *testing.T) {
	engine := New(Config{DefaultEffect: EffectAllow, Grants: []Grant{previewGrant("grant", "read")}, Webhook: &WebhookConfig{URL: "https://pdp.invalid", Revision: "r1"}, Predicates: []Predicate{{ID: "local-review", TenantID: "a", Connector: "bank", Path: "review", Op: "exists", Effect: EffectPending}}})
	cases := []PreviewCase{previewToolCase("allowed-tool", "read", `{}`), previewToolCase("denied-tool", "write", `{}`), previewToolCase("predicate", "read", `{"review":true}`), previewToolCase("unmatched", "read", `{}`)}
	cases[3].Input.Connector = "other"
	source, request := previewRequest(t, engine, PreviewOverlaySet{}, cases...)
	report, err := source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"indeterminate", "determinate", "determinate", "determinate"}
	for i, result := range report.Cases {
		if result.Baseline.Status != want[i] {
			t.Errorf("remote reachability for case %s: %+v", result.ID, result.Baseline)
		}
	}
	if report.Cases[1].Baseline.Effect != EffectDeny || report.Cases[2].Baseline.Effect != EffectPending || report.Cases[3].Baseline.ReasonCode != ReasonPolicyNoGrant {
		t.Fatalf("local denial/predicate/default semantics changed: %+v", report.Cases)
	}
	request.Cases = request.Cases[:1]
	request.Cases[0].BaselineRemote = &PreviewRemoteFixture{ContractRevision: "r1", Effect: EffectAllow}
	request.Cases[0].CandidateRemote = &PreviewRemoteFixture{ContractRevision: "r1", Effect: EffectDeny}
	report, err = source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if report.Cases[0].Baseline.Effect != EffectAllow || report.Cases[0].Candidate.Effect != EffectDeny || !report.Cases[0].Baseline.RemoteFixture || !report.Cases[0].Candidate.RemoteFixture {
		t.Fatalf("per-side fixture assumptions: %+v", report.Cases[0])
	}
	request.Cases[0].CandidateRemote.ContractRevision = "wrong-contract"
	if _, err := source.Preview(t.Context(), request); !errors.Is(err, ErrPreviewInvalid) {
		t.Fatalf("wrong remote contract accepted: %v", err)
	}
	legacy := New(Config{ForceEnable: true, Webhook: &WebhookConfig{URL: "https://legacy.invalid"}})
	source, request = previewRequest(t, legacy, PreviewOverlaySet{}, PreviewCase{ID: "run", Input: PreviewInput{Stage: StageRunCreate, TenantID: "a", Principal: "operator", AgentID: "worker"}, BaselineRemote: &PreviewRemoteFixture{ContractRevision: "", Effect: EffectPending}})
	report, err = source.Preview(t.Context(), request)
	if err != nil || report.Cases[0].Baseline.Effect != EffectDeny || report.Cases[0].Baseline.ReasonCode != ReasonPolicyAdmissionDeny || !report.Cases[0].Baseline.RemoteFixture || report.Cases[0].Candidate.Status != "indeterminate" {
		t.Fatalf("unversioned fixture/run.create pending semantics: %+v err=%v", report, err)
	}
}

func TestPreviewFrozenLayersOwnMutableInputsAndExportedFields(t *testing.T) {
	value := map[string]any{"nested": []any{json.Number("9007199254740993")}}
	engine := New(Config{Grants: []Grant{previewGrant("base", "read")}, Overlays: []Grant{previewGrant("overlay", "read")}, Predicates: []Predicate{{ID: "nested", TenantID: "a", Connector: "bank", Path: "value", Op: "eq", Value: value, Effect: EffectDeny}}})
	source, request := previewRequest(t, engine, PreviewOverlaySet{}, previewToolCase("number", "read", `{"value":{"nested":[9007199254740993]}}`))
	identity := source.SourceDigest
	source.SourceDigest, source.PolicyRevision, source.OverlayDigest = "modified", "modified", "modified"
	source.Overlays.Grants[0].Tools.Allow[0] = "write"
	value["nested"].([]any)[0] = json.Number("0")
	report, err := source.Preview(t.Context(), request)
	if err != nil || report.SourceDigest != identity || report.Cases[0].Baseline.Effect != EffectDeny || report.Cases[0].Candidate.Effect != EffectDeny {
		t.Fatalf("external mutation changed the frozen evaluator: %+v err=%v", report, err)
	}
	if matches, err := engine.PreviewSourceMatches(identity); err != nil || matches {
		t.Fatalf("changed configured JSON value not detected: %v %v", matches, err)
	}
}

func TestPreviewPreservesExactPositiveAndRestrictiveIdentitySemantics(t *testing.T) {
	engine := New(Config{Grants: []Grant{{ID: "padded", TenantID: " a ", AgentID: "worker", Connector: "bank", Tools: &ToolFilter{Deny: []string{"write"}}}, previewGrant("exact", "read", "write")}})
	cases := []PreviewCase{previewToolCase("restrictive", "write", `{}`), previewToolCase("case", "read", `{}`), previewToolCase("padded-positive", "read", `{}`)}
	cases[1].Input.TenantID = "A"
	cases[2].Input.TenantID = " a "
	source, request := previewRequest(t, engine, PreviewOverlaySet{}, cases...)
	report, err := source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if report.Cases[0].Baseline.ReasonCode != ReasonPolicyToolDenied || report.Cases[1].Baseline.Effect != EffectDeny || report.Cases[2].Baseline.Effect != EffectAllow {
		t.Fatalf("identity bytes were normalized or restrictive matching lost: %+v", report.Cases)
	}
}

func TestPreviewConcurrentCaptureNeverMixesOverlayPairs(t *testing.T) {
	engine := New(Config{Grants: []Grant{previewGrant("base", "read")}})
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 80 {
			engine.ReplacePolicyOverlays([]Grant{previewGrant("overlay", "read")}, nil)
			engine.ReplacePolicyOverlays([]Grant{previewGrant("overlay", "read", "write")}, []MandatoryHITLRule{{ID: "review", TenantID: "a", Connector: "bank", Tools: []string{"write"}}})
		}
	})
	for range 3 {
		workers.Go(func() {
			for range 30 {
				source, err := engine.CapturePreviewSource()
				if err != nil {
					t.Error(err)
					return
				}
				request := &PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision, Candidate: source.Overlays, Cases: []PreviewCase{previewToolCase("write", "write", `{}`)}}
				report, err := source.Preview(t.Context(), request)
				if err != nil || report.Cases[0].Baseline.Effect == EffectAllow || report.Cases[0].Baseline != report.Cases[0].Candidate {
					t.Errorf("capture mixed paired authority: %+v err=%v", report, err)
					return
				}
			}
		})
	}
	workers.Wait()
}

type previewForbiddenMarshaler struct{ called *atomic.Bool }

func (m previewForbiddenMarshaler) MarshalJSON() ([]byte, error) {
	m.called.Store(true)
	return []byte(`"must-not-run"`), nil
}

func TestPreviewRejectsUnsupportedSourceWithoutRunningCustomMarshalers(t *testing.T) {
	var called atomic.Bool
	engine := New(Config{ForceEnable: true, Predicates: []Predicate{{ID: "custom", TenantID: "a", Connector: "bank", Path: "value", Op: "eq", Value: previewForbiddenMarshaler{&called}, Effect: EffectDeny}}})
	if _, err := engine.CapturePreviewSource(); !errors.Is(err, ErrPreviewUnavailable) || called.Load() {
		t.Fatalf("source capture executed custom value code: err=%v called=%v", err, called.Load())
	}
	invalidApproval := New(Config{ForceEnable: true, ApprovalRequirements: ApprovalRequirements{RequiredApprovals: 6}})
	if _, err := invalidApproval.CapturePreviewSource(); !errors.Is(err, ErrPreviewUnavailable) {
		t.Fatalf("invalid review config received preview allow: %v", err)
	}
	var disabled *Engine
	if _, err := disabled.CapturePreviewSource(); !errors.Is(err, ErrPreviewUnavailable) {
		t.Fatalf("disabled source accepted: %v", err)
	}
}

func TestPreviewCancellationAndRevisionConflicts(t *testing.T) {
	engine := New(Config{ForceEnable: true})
	source, request := previewRequest(t, engine, PreviewOverlaySet{}, previewToolCase("read", "read", `{}`))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := source.Preview(ctx, request); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation ignored: %v", err)
	}
	request.ExpectedPolicyRevision = "policy-v1-" + strings.Repeat("0", 64)
	if _, err := source.Preview(t.Context(), request); !errors.Is(err, ErrPreviewConflict) {
		t.Fatalf("effective-revision conflict ignored: %v", err)
	}
}

func TestPreviewFrozenJSONValuesPreserveExistingRevision(t *testing.T) {
	for _, value := range []any{nil, true, "literal", json.Number("9007199254740993"), int64(12), float64(1.5), []any(nil), map[string]any(nil), []any{json.Number("1e2"), nil}, map[string]any{"nested": []any{json.Number("9007199254740993")}}} {
		engine := New(Config{ForceEnable: true, Predicates: []Predicate{{ID: "value", TenantID: "a", Connector: "bank", Path: "value", Op: "eq", Value: value, Effect: EffectDeny}}})
		source, err := engine.CapturePreviewSource()
		if err != nil || source.PolicyRevision != engine.Revision() {
			t.Fatalf("copied JSON value %T changed active revision: source=%+v err=%v", value, source, err)
		}
	}
}

func TestPreviewDiffShowsSortedExactRowContentChanges(t *testing.T) {
	before := PreviewOverlaySet{Grants: []Grant{previewGrant("changed", "read"), {ID: "removed-z", TenantID: "z", AgentID: "worker", Connector: "bank"}, {ID: "removed-a", TenantID: "b", AgentID: "worker", Connector: "bank"}}, MandatoryHITL: []MandatoryHITLRule{{ID: "review", TenantID: "a", Connector: "bank", Tools: []string{"read"}}}}
	engine := New(Config{Overlays: before.Grants, MandatoryHITLOverlays: before.MandatoryHITL})
	after := PreviewOverlaySet{Grants: []Grant{previewGrant("changed", "write"), {ID: "added-z", TenantID: "z", AgentID: "worker", Connector: "bank"}, {ID: "added-a", TenantID: "b", AgentID: "worker", Connector: "bank"}}, MandatoryHITL: []MandatoryHITLRule{{ID: "review", TenantID: "a", Connector: "bank", Tools: []string{"write"}}}}
	source, request := previewRequest(t, engine, after, previewToolCase("read", "read", `{}`))
	report, err := source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	want := PreviewDiff{Grants: PreviewRowDiff{Added: []string{"added-a", "added-z"}, Removed: []string{"removed-a", "removed-z"}, Changed: []string{"changed"}}, MandatoryHITL: PreviewRowDiff{Added: []string{}, Removed: []string{}, Changed: []string{"review"}}}
	if !reflect.DeepEqual(report.Diff, want) {
		t.Fatalf("row-level diff lost or reordered content changes: %+v", report.Diff)
	}
}
