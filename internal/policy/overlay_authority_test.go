package policy

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/google/uuid"
)

func TestContentOnlyRevisionRetainsLegacyGolden(t *testing.T) {
	const expected = "policy-v1-efbe7c907df6c9ec421b09409fffb11749c12a13544a376ea2104f6550c4989d"
	engine := New(Config{ForceEnable: true, DefaultEffect: EffectAllow})
	if got := engine.Revision(); got != expected {
		t.Fatalf("content-only policy revision changed: got %s", got)
	}
}

func authoritySnapshotFixture(t *testing.T, generation int64, allowed ...string) *models.PolicyOverlaySnapshot {
	t.Helper()
	stamp := time.Date(2026, 12, 5, 8, 0, 0, 123456000, time.UTC)
	snapshot := &models.PolicyOverlaySnapshot{Grants: []*models.PolicyGrant{{ID: "grant", TenantID: "tenant", AgentID: "agent", Connector: "bank", Tools: &models.PolicyToolFilter{Allow: allowed}, CreatedAt: stamp, UpdatedAt: stamp}}, MandatoryHITLRules: []*models.MandatoryHITLRule{}}
	content, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := models.PolicyOverlayContentDigest(content)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Head = &models.PolicyPublicationHead{LineageID: "11111111-1111-4111-8111-111111111111", Generation: generation, PublicationID: uuid.NewString(), ContentDigest: digest, RowsFingerprint: models.PolicyOverlaySnapshotFingerprint(snapshot), CommittedAt: stamp}
	return snapshot
}

func applyAuthorityFixture(t *testing.T, engine *Engine, snapshot *models.PolicyOverlaySnapshot) string {
	t.Helper()
	revision, changed, err := engine.ApplyPolicyOverlaySnapshot(snapshot)
	if err != nil || !changed || !models.ValidPolicyRevision(revision) {
		t.Fatalf("snapshot was not applied with valid revision: %q %v %v", revision, changed, err)
	}
	return revision
}

func TestSQLPublicationRevisionFencesSameContentAndABA(t *testing.T) {
	engine := New(Config{ForceEnable: true, CacheTTL: time.Hour})
	a := authoritySnapshotFixture(t, 1, "write")
	a1 := applyAuthorityFixture(t, engine, a)
	b := authoritySnapshotFixture(t, 2, "read")
	b2 := applyAuthorityFixture(t, engine, b)
	restored := authoritySnapshotFixture(t, 3, "write")
	a3 := applyAuthorityFixture(t, engine, restored)
	if a1 == b2 || a1 == a3 || b2 == a3 || a.Head.RowsFingerprint != restored.Head.RowsFingerprint || a.Head.ContentDigest != restored.Head.ContentDigest {
		t.Fatal("fresh SQL publication restored old authority or changed content identity")
	}
	identicalRows := authoritySnapshotFixture(t, 4, "write")
	if next := applyAuthorityFixture(t, engine, identicalRows); next == a3 {
		t.Fatal("same-row publication did not advance authority")
	}
	if got, changed, err := engine.ApplyPolicyOverlaySnapshot(identicalRows); err != nil || changed || got != engine.Revision() {
		t.Fatal("exact publication repeat was not idempotent", err)
	}
	restarted := New(Config{ForceEnable: true})
	if got := applyAuthorityFixture(t, restarted, identicalRows); got != engine.Revision() {
		t.Fatal("same durable snapshot changed revision across engine restart")
	}
}

func TestSQLPublicationRejectsRegressionConflictAndDriftWithoutMutation(t *testing.T) {
	engine := New(Config{ForceEnable: true, CacheTTL: time.Hour})
	current := authoritySnapshotFixture(t, 2, "write")
	revision := applyAuthorityFixture(t, engine, current)
	input := snapshotInput()
	input.PolicyRevision = revision
	engine.cache.put(input, PolicyDecision{Effect: EffectAllow})
	beforeAuthority := engine.OverlayAuthority()
	for name, mutate := range map[string]func(*models.PolicyOverlaySnapshot){
		"nil head":                       func(s *models.PolicyOverlaySnapshot) { s.Head = nil },
		"older generation":               func(s *models.PolicyOverlaySnapshot) { s.Head.Generation = 1; s.Head.PublicationID = uuid.NewString() },
		"equal generation other id":      func(s *models.PolicyOverlaySnapshot) { s.Head.PublicationID = uuid.NewString() },
		"equal generation other instant": func(s *models.PolicyOverlaySnapshot) { s.Head.CommittedAt = s.Head.CommittedAt.Add(time.Second) },
		"different lineage": func(s *models.PolicyOverlaySnapshot) {
			s.Head.LineageID = uuid.NewString()
			s.Head.Generation = 3
			s.Head.PublicationID = uuid.NewString()
		},
		"reused publication id":  func(s *models.PolicyOverlaySnapshot) { s.Head.Generation = 3 },
		"rows fingerprint drift": func(s *models.PolicyOverlaySnapshot) { s.Grants[0].Tools.Allow[0] = "read" },
		"content digest mismatch": func(s *models.PolicyOverlaySnapshot) {
			s.Head.ContentDigest = "policy-content-v1-" + strings.Repeat("0", 64)
		},
		"invalid generation":  func(s *models.PolicyOverlaySnapshot) { s.Head.Generation = 0 },
		"invalid uuid":        func(s *models.PolicyOverlaySnapshot) { s.Head.PublicationID = "unverified" },
		"missing commit time": func(s *models.PolicyOverlaySnapshot) { s.Head.CommittedAt = time.Time{} },
		"nil row":             func(s *models.PolicyOverlaySnapshot) { s.Grants[0] = nil },
	} {
		t.Run(name, func(t *testing.T) {
			candidate, err := freezeOverlaySnapshot(current)
			if err != nil {
				t.Fatal(err)
			}
			mutate(candidate)
			if got, changed, err := engine.ApplyPolicyOverlaySnapshot(candidate); err == nil || changed || got != "" {
				t.Fatalf("invalid replacement was acknowledged: %q %v %v", got, changed, err)
			}
			if engine.Revision() != revision || !reflect.DeepEqual(engine.OverlayAuthority(), beforeAuthority) || engine.cache.len() != 1 {
				t.Fatal("rejected replacement changed authority or cache")
			}
			if got := engine.Decide(t.Context(), snapshotInput()); got.Effect != EffectAllow {
				t.Fatal("rejected replacement changed active grant")
			}
		})
	}
	if _, _, err := engine.ApplyPolicyOverlaySnapshot(nil); !errors.Is(err, ErrOverlaySnapshotInvalid) {
		t.Fatal("nil snapshot accepted")
	}
}

func TestBoundPublicationRejectsEveryUnversionedMutator(t *testing.T) {
	engine := New(Config{ForceEnable: true})
	revision := applyAuthorityFixture(t, engine, authoritySnapshotFixture(t, 1, "write"))
	for _, mutate := range []func() error{
		func() error { return engine.ReplaceOverlays(snapshotGrant("read")) },
		func() error { return engine.ReplaceMandatoryHITL(snapshotApproval()) },
		func() error { return engine.ReplacePolicyOverlays(nil, nil) },
	} {
		if !errors.Is(mutate(), ErrOverlayAuthorityRequired) || engine.Revision() != revision {
			t.Fatal("unversioned mutator stripped SQL authority")
		}
	}
	if engine.ReplacePolicyOverlaysWithRevision(nil, nil) != "" || engine.Revision() != revision {
		t.Fatal("legacy revision helper accepted a bound replacement")
	}
}

func TestContentOnlyCheckedApplyAndLegacyMutationRepair(t *testing.T) {
	engine := New(Config{ForceEnable: true, DefaultEffect: EffectAllow})
	empty := &models.PolicyOverlaySnapshot{}
	initial := engine.Revision()
	if got, changed, err := engine.ApplyPolicyOverlaySnapshot(empty); err != nil || !changed || got != initial {
		t.Fatal("first empty snapshot was not observed without changing legacy hash", err)
	}
	if _, changed, err := engine.ApplyPolicyOverlaySnapshot(empty); err != nil || changed {
		t.Fatal("same empty snapshot was reapplied", err)
	}
	if err := engine.ReplaceOverlays(snapshotGrant("read")); err != nil {
		t.Fatal(err)
	}
	if got, changed, err := engine.ApplyPolicyOverlaySnapshot(empty); err != nil || !changed || got != initial {
		t.Fatal("legacy mutation was hidden by raw snapshot marker", err)
	}
	if mode := engine.OverlayAuthority(); mode.Mode != "content_only" || mode.Head != nil {
		t.Fatal("headless engine invented durable authority")
	}
}

func TestPublicationSnapshotAndMetadataOwnCallerInputs(t *testing.T) {
	const generation = int64(9007199254740993)
	engine := New(Config{ForceEnable: true})
	snapshot := authoritySnapshotFixture(t, generation, "write")
	revision := applyAuthorityFixture(t, engine, snapshot)
	snapshot.Head.Generation = 1
	snapshot.Grants[0].Tools.Allow[0] = "read"
	public := engine.OverlayAuthority()
	if public.Head == nil || public.Head.Generation != strconv.FormatInt(generation, 10) {
		t.Fatal("generation lost exact decimal identity")
	}
	public.Head.PublicationID = "mutated"
	posture := engine.Posture()
	posture.OverlayAuthority.Head.Generation = "mutated"
	if engine.Revision() != revision || engine.OverlayAuthority().Head.Generation != strconv.FormatInt(generation, 10) || engine.OverlayAuthority().Head.PublicationID == "mutated" {
		t.Fatal("caller-owned snapshot or exported metadata mutated active authority")
	}
}

func TestPublishedSnapshotIncludesImmutableMandatoryReviewLayer(t *testing.T) {
	engine := New(Config{ForceEnable: true})
	snapshot := authoritySnapshotFixture(t, 1, "write")
	snapshot.MandatoryHITLRules = []*models.MandatoryHITLRule{{ID: "review", TenantID: "tenant", Connector: "bank", Tools: []string{"write"}}}
	content, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Head.ContentDigest, err = models.PolicyOverlayContentDigest(content)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Head.RowsFingerprint = models.PolicyOverlaySnapshotFingerprint(snapshot)
	revision := applyAuthorityFixture(t, engine, snapshot)
	snapshot.MandatoryHITLRules[0].Tools[0] = "read"
	if got := engine.Decide(t.Context(), snapshotInput()); got.Effect != EffectPending || got.PolicyRevision != revision {
		t.Fatalf("published grant lost its paired immutable review layer: %+v", got)
	}
}

func TestInflightSQLPublicationABACannotReviveDecisionOrCache(t *testing.T) {
	engine := New(Config{ForceEnable: true, CacheTTL: time.Hour, Webhook: &WebhookConfig{URL: "https://policy.invalid/decide"}})
	oldRevision := applyAuthorityFixture(t, engine, authoritySnapshotFixture(t, 1, "write"))
	entered, release := make(chan struct{}), make(chan struct{}, 1)
	var calls atomic.Int32
	engine.webhook.client.Transport = exactIdentityRoundTrip(func(request *http.Request) (*http.Response, error) {
		if calls.Add(1) == 1 {
			close(entered)
			select {
			case <-release:
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"effect":"allow"}`))}, nil
	})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	defer close(release)
	result := make(chan PolicyDecision, 1)
	go func() { result <- engine.Decide(ctx, snapshotInput()) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("old evaluation did not reach webhook")
	}
	applyAuthorityFixture(t, engine, authoritySnapshotFixture(t, 2, "read"))
	newRevision := applyAuthorityFixture(t, engine, authoritySnapshotFixture(t, 3, "write"))
	// Release without closing so deferred cleanup remains safe on a failed assertion.
	release <- struct{}{}
	select {
	case decision := <-result:
		if decision.Effect != EffectDeny || decision.ReasonCode != "policy_revision_changed" || decision.PolicyRevision != oldRevision {
			t.Fatalf("old in-flight authority revived after SQL ABA: %+v", decision)
		}
	case <-ctx.Done():
		t.Fatal("old evaluation did not complete")
	}
	if decision := engine.Decide(ctx, snapshotInput()); decision.Effect != EffectAllow || decision.PolicyRevision != newRevision || calls.Load() != 2 {
		t.Fatalf("current revision reused stale cache namespace: %+v calls=%d", decision, calls.Load())
	}
}

func TestPreviewCapturesBoundBaselineAndLabelsHypotheticalCandidate(t *testing.T) {
	engine := New(Config{ForceEnable: true})
	first := authoritySnapshotFixture(t, 1, "write")
	baselineRevision := applyAuthorityFixture(t, engine, first)
	source, err := engine.CapturePreviewSource()
	if err != nil {
		t.Fatal(err)
	}
	if source.PolicyRevision != baselineRevision || source.OverlayAuthority == nil || !reflect.DeepEqual(*source.OverlayAuthority, engine.OverlayAuthority()) {
		t.Fatal("preview baseline lost exact active publication binding")
	}
	request := &PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision, Candidate: PreviewOverlaySet{Grants: snapshotGrant("read"), MandatoryHITL: []MandatoryHITLRule{}}, Cases: []PreviewCase{{ID: "write", Input: PreviewInput{Stage: StageToolCall, Principal: "operator", TenantID: "tenant", AgentID: "agent", Connector: "bank", Tool: "write", Args: json.RawMessage(`{}`)}}}}
	// Public editing/display values are not the frozen source identity.
	source.OverlayAuthority.Head.Generation = "mutated"
	source.OverlayAuthority.Mode = "mutated"
	report, err := source.Preview(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if report.BaselinePolicyRevision != baselineRevision || report.BaselineOverlayAuthority == nil || report.BaselineOverlayAuthority.Mode != "sql_publication" || report.BaselineOverlayAuthority.Head.Generation != "1" || report.CandidateRevisionScope != "hypothetical_from_baseline" || !report.PreviewOnly || report.Applied || report.AuthorizesExecution {
		t.Fatalf("preview blurred actual baseline and hypothetical candidate authority: %+v", report)
	}
	if report.Cases[0].Baseline.Effect != EffectAllow || report.Cases[0].Candidate.Effect != EffectDeny || report.CandidatePolicyRevision == baselineRevision {
		t.Fatal("preview evaluation or candidate identity lost changed overlays")
	}
	applyAuthorityFixture(t, engine, authoritySnapshotFixture(t, 2, "write"))
	current, err := engine.CapturePreviewSource()
	if err != nil || current.SourceDigest == source.SourceDigest || current.OverlayDigest != source.OverlayDigest || current.PolicyRevision == baselineRevision {
		t.Fatal("new same-content SQL publication did not invalidate preview source", err)
	}
	if matches, err := engine.PreviewSourceMatches(source.SourceDigest); err != nil || matches {
		t.Fatal("old bound preview source remained current", err)
	}
	report.BaselineOverlayAuthority.Head.Generation = "tampered report"
	again, err := source.Preview(t.Context(), request)
	if err != nil || again.BaselineOverlayAuthority.Head.Generation != "1" {
		t.Fatal("report metadata aliases private frozen source", err)
	}
	legacy := New(Config{ForceEnable: true})
	legacySource, legacyRequest := previewRequest(t, legacy, PreviewOverlaySet{}, PreviewCase{ID: "legacy", Input: PreviewInput{Stage: StageRunCreate, Principal: "operator", TenantID: "tenant", AgentID: "agent"}})
	legacyReport, err := legacySource.Preview(t.Context(), legacyRequest)
	if err != nil || legacySource.OverlayAuthority == nil || legacySource.OverlayAuthority.Mode != "content_only" || legacySource.OverlayAuthority.Head != nil || legacyReport.BaselineOverlayAuthority == nil || legacyReport.BaselineOverlayAuthority.Mode != "content_only" || legacyReport.BaselineOverlayAuthority.Head != nil {
		t.Fatal("headless preview invented or omitted authority mode", err)
	}
}
