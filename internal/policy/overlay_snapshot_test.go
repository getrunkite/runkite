package policy

import (
	"context"
	"io"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func replaceOverlaySnapshot(engine *Engine, grants []Grant, mandatory []MandatoryHITLRule) {
	engine.ReplacePolicyOverlays(grants, mandatory)
}

func snapshotGrant(allowed ...string) []Grant {
	return []Grant{{ID: "grant", TenantID: "tenant", AgentID: "agent", Connector: "bank", Tools: &ToolFilter{Allow: allowed}}}
}

func snapshotApproval() []MandatoryHITLRule {
	return []MandatoryHITLRule{{ID: "review", TenantID: "tenant", Connector: "bank", Tools: []string{"write"}}}
}

func snapshotInput() PolicyInput {
	return PolicyInput{Stage: StageToolCall, TenantID: "tenant", AgentID: "agent", Connector: "bank", Tool: "write"}
}

// Pausing JSON marshaling models a scheduler pause while Revision holds its
// read lock. A waiting publisher must run before the following lock acquisition.
type revisionPause struct {
	armed   atomic.Bool
	once    sync.Once
	entered chan struct{}
	release chan struct{}
}

func (p *revisionPause) MarshalJSON() ([]byte, error) {
	if p.armed.Load() {
		p.once.Do(func() {
			close(p.entered)
			<-p.release
		})
	}
	return []byte(`"stable-fixture-value"`), nil
}

func TestDecisionCannotMixSnapshotsAcrossPolicyABA(t *testing.T) {
	pause := &revisionPause{entered: make(chan struct{}), release: make(chan struct{})}
	engine := New(Config{
		Grants:     snapshotGrant("read"),
		Predicates: []Predicate{{ID: "fixture", TenantID: "tenant", Connector: "bank", Path: "unused", Op: "eq", Value: pause, Effect: EffectDeny}},
		Webhook:    &WebhookConfig{URL: "https://policy.invalid/decide"},
	})
	webhookEntered, webhookRelease := make(chan struct{}), make(chan struct{})
	var releaseRevision, releaseWebhook sync.Once
	t.Cleanup(func() {
		releaseRevision.Do(func() { close(pause.release) })
		releaseWebhook.Do(func() { close(webhookRelease) })
	})
	engine.webhook.client.Transport = exactIdentityRoundTrip(func(request *http.Request) (*http.Response, error) {
		close(webhookEntered)
		select {
		case <-webhookRelease:
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"effect":"allow"}`))}, nil
		case <-request.Context().Done():
			return nil, request.Context().Err()
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan PolicyDecision, 1)
	pause.armed.Store(true)
	go func() { result <- engine.Decide(ctx, snapshotInput()) }()
	select {
	case <-pause.entered:
	case <-ctx.Done():
		t.Fatal("decision did not reach the revision read")
	}
	published := make(chan struct{})
	go func() {
		replaceOverlaySnapshot(engine, snapshotGrant("read", "write"), snapshotApproval())
		close(published)
	}()
	// A failed TryRLock while the revision reader still holds the lock means
	// the publisher is queued. Go's RWMutex gives that writer priority next.
	for engine.mu.TryRLock() {
		engine.mu.RUnlock()
		select {
		case <-ctx.Done():
			t.Fatal("publisher did not queue behind revision read")
		default:
			runtime.Gosched()
		}
	}
	releaseRevision.Do(func() { close(pause.release) })
	select {
	case <-published:
	case <-ctx.Done():
		t.Fatal("publisher could not replace the policy")
	}
	select {
	case <-webhookEntered:
		// Restore the starting content while an evaluation using the newer
		// grant is paused. A hash-only before/after guard cannot detect ABA.
		replaceOverlaySnapshot(engine, nil, nil)
		releaseWebhook.Do(func() { close(webhookRelease) })
	case decision := <-result:
		if decision.Effect != EffectDeny {
			t.Fatalf("starting snapshot denied write: %+v", decision)
		}
		return
	case <-ctx.Done():
		t.Fatal("decision did not finish or reach the webhook")
	}
	select {
	case decision := <-result:
		if decision.Effect == EffectAllow {
			t.Fatalf("mixed a later grant with the original approval rules: %+v", decision)
		}
	case <-ctx.Done():
		t.Fatal("decision did not finish after policy restoration")
	}
}

func TestPolicyOverlaySnapshotOwnsMutableInputs(t *testing.T) {
	baseline, baselineReview := snapshotGrant("read"), snapshotApproval()
	engine := New(Config{Grants: baseline, MandatoryHITL: baselineReview, CacheTTL: time.Hour})
	initial := engine.Revision()
	baseline[0].Tools.Allow[0] = "write"
	baselineReview[0].Tools[0] = "read"
	if engine.Revision() != initial {
		t.Fatal("caller mutation changed the configured baseline")
	}
	grants, mandatory := snapshotGrant("read", "write"), snapshotApproval()
	replaceOverlaySnapshot(engine, grants, mandatory)
	revision := engine.Revision()
	grants[0].Tools.Allow[1] = "other"
	mandatory[0].Tools[0] = "other"
	if engine.Revision() != revision {
		t.Fatal("caller mutation changed a published overlay")
	}
	matched := engine.MatchMandatoryHITL(snapshotInput())
	if matched == nil {
		t.Fatal("published approval rule disappeared")
	}
	matched.Tools[0] = "other"
	if engine.Revision() != revision {
		t.Fatal("inspection result exposed the active rule's mutable slice")
	}
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectPending {
		t.Fatalf("published snapshot no longer requires review: %+v", got)
	}
	replaceOverlaySnapshot(engine, nil, nil)
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectDeny {
		t.Fatalf("overlay removal did not restore original baseline: %+v", got)
	}
}

func TestPolicyOverlaySnapshotInvalidatesCachedDecision(t *testing.T) {
	engine := New(Config{Grants: snapshotGrant("read", "write"), CacheTTL: time.Hour})
	input := snapshotInput()
	if got := engine.Decide(context.Background(), input); got.Effect != EffectAllow {
		t.Fatalf("precondition: %+v", got)
	}
	if engine.cache.len() == 0 {
		t.Fatal("precondition: allow was not cached")
	}
	replaceOverlaySnapshot(engine, snapshotGrant("read", "write"), snapshotApproval())
	if engine.cache.len() != 0 {
		t.Fatal("combined publication retained cached old authority")
	}
	if got := engine.Decide(context.Background(), input); got.Effect != EffectPending {
		t.Fatalf("cached allow bypassed new review requirement: %+v", got)
	}
	replaceOverlaySnapshot(engine, snapshotGrant("read"), nil)
	if got := engine.Decide(context.Background(), input); got.Effect != EffectDeny {
		t.Fatalf("cached allow bypassed replacement grant: %+v", got)
	}
}

func TestPolicyOverlaySnapshotInitialReviewOnlyEnablesEngine(t *testing.T) {
	engine := New(Config{DefaultEffect: EffectAllow, MandatoryHITLOverlays: snapshotApproval()})
	if engine == nil {
		t.Fatal("mandatory review overlays alone must enable the policy engine")
	}
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectPending {
		t.Fatalf("review-only snapshot did not require approval: %+v", got)
	}
}

func TestPolicyOverlaySnapshotInitialOverlaysPreserveBaselines(t *testing.T) {
	engine := New(Config{
		Grants: snapshotGrant("read"),
		MandatoryHITL: []MandatoryHITLRule{{
			ID: "baseline-review", TenantID: "tenant", Connector: "bank", Tools: []string{"read"},
		}},
		Overlays:              snapshotGrant("read", "write"),
		MandatoryHITLOverlays: snapshotApproval(),
	})
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectPending {
		t.Fatalf("initial grant and review overlays were not applied together: %+v", got)
	}
	read := snapshotInput()
	read.Tool = "read"
	if got := engine.Decide(context.Background(), read); got.Effect != EffectAllow {
		t.Fatalf("initial review overlay did not replace its baseline key: %+v", got)
	}
	replaceOverlaySnapshot(engine, nil, nil)
	if got := engine.Decide(context.Background(), read); got.Effect != EffectPending || got.RuleID != "baseline-review" {
		t.Fatalf("deleting overlays did not restore baseline review: %+v", got)
	}
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectDeny {
		t.Fatalf("deleting overlays did not restore baseline grant: %+v", got)
	}
}

func TestPolicyOverlaySnapshotRejectsInflightOldDecision(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	engine := New(Config{
		Grants: snapshotGrant("read", "write"), CacheTTL: time.Hour,
		Webhook: &WebhookConfig{URL: "https://policy.invalid/decide"},
	})
	var first atomic.Bool
	engine.webhook.client.Transport = exactIdentityRoundTrip(func(request *http.Request) (*http.Response, error) {
		if first.CompareAndSwap(false, true) {
			close(entered)
			select {
			case <-release:
			case <-request.Context().Done():
				return nil, request.Context().Err()
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"effect":"allow"}`))}, nil
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var releaseOnce sync.Once
	t.Cleanup(func() { releaseOnce.Do(func() { close(release) }) })
	result := make(chan PolicyDecision, 1)
	go func() { result <- engine.Decide(ctx, snapshotInput()) }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("old decision did not reach webhook")
	}
	replaceOverlaySnapshot(engine, snapshotGrant("read", "write"), snapshotApproval())
	releaseOnce.Do(func() { close(release) })
	select {
	case got := <-result:
		if got.Effect != EffectDeny || got.ReasonCode != "policy_revision_changed" {
			t.Fatalf("in-flight old revision retained authority: %+v", got)
		}
	case <-ctx.Done():
		t.Fatal("old decision did not complete")
	}
	if got := engine.Decide(context.Background(), snapshotInput()); got.Effect != EffectPending {
		t.Fatalf("old cache entry bypassed the new review requirement: %+v", got)
	}
}

func TestPolicyOverlaySnapshotConcurrentTransitionsNeverAllow(t *testing.T) {
	engine := New(Config{Grants: snapshotGrant("read"), CacheTTL: time.Hour})
	var readers sync.WaitGroup
	var unsafe atomic.Int64
	for range 4 {
		readers.Go(func() {
			for range 512 {
				if engine.Decide(context.Background(), snapshotInput()).Effect == EffectAllow {
					unsafe.Add(1)
				}
			}
		})
	}
	for range 512 {
		replaceOverlaySnapshot(engine, snapshotGrant("read", "write"), snapshotApproval())
		replaceOverlaySnapshot(engine, nil, nil)
	}
	readers.Wait()
	if got := unsafe.Load(); got != 0 {
		t.Fatalf("observed %d allows between deny and pending snapshots", got)
	}
}
