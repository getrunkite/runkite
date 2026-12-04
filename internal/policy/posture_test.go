package policy

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type postureAuditFunc func(context.Context, PolicyInput, PolicyDecision) error

func (f postureAuditFunc) WritePolicyDecision(ctx context.Context, in PolicyInput, dec PolicyDecision) error {
	return f(ctx, in, dec)
}

func TestPostureReportsConfiguredFactsWithoutAuditProbe(t *testing.T) {
	var writes atomic.Int64
	engine := New(Config{ActionEvidence: true, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
		writes.Add(1)
		return nil
	})})
	view := engine.Posture()
	if !view.Enabled || !view.AuditRequired || !view.ActionEvidence || !view.AuditorAttached || view.Revision != engine.Revision() || view.Revision == "" {
		t.Fatalf("configured facts: %+v", view)
	}
	if view.Audit.Outcome != "never_observed" || view.Audit.CompletedAt != nil || writes.Load() != 0 {
		t.Fatalf("posture manufactured an audit observation: %+v, writes=%d", view.Audit, writes.Load())
	}
	var disabled *Engine
	if view := disabled.Posture(); view.Enabled || view.Revision != "" || view.Audit.Outcome != "never_observed" {
		t.Fatalf("disabled engine: %+v", view)
	}
}

func TestPostureTracksActualAuditFailureAndRecovery(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	engine := New(Config{DefaultEffect: EffectAllow, AuditRequired: true, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
		if fail.Load() {
			return errors.New("sensitive database endpoint must not enter observations")
		}
		return nil
	})})
	now := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	engine.postureClock = func() time.Time { return now }
	failed := engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate, TenantID: "private-tenant", AgentID: "worker", RunID: "private-run"})
	view := engine.Posture()
	if !failed.AuditFailed || failed.Effect != EffectDeny || view.Audit.Outcome != "failure" || view.Audit.ReasonCode != "audit_write_failed" || view.Audit.LastSuccessAt != nil {
		t.Fatalf("audit failure: %+v, decision=%+v", view.Audit, failed)
	}
	if view.Audit.LastFailureAt == nil || !view.Audit.LastFailureAt.Equal(now) || view.Audit.PolicyRevision != failed.PolicyRevision {
		t.Fatalf("failure observation lacks actual write identity/time: %+v", view.Audit)
	}
	failureAt := now
	fail.Store(false)
	now = now.Add(time.Second)
	allowed := engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate, TenantID: "a", AgentID: "worker"})
	view = engine.Posture()
	if allowed.AuditFailed || allowed.Effect != EffectAllow || view.Audit.Outcome != "success" || view.Audit.ReasonCode != "" || view.Audit.LastSuccessAt == nil || !view.Audit.LastSuccessAt.Equal(now) || !view.Audit.LastFailureAt.Equal(failureAt) {
		t.Fatalf("audit recovery lost result/history: %+v, decision=%+v", view.Audit, allowed)
	}
	// Returned timestamp pointers must not let a caller corrupt published state.
	*view.Audit.CompletedAt = time.Time{}
	*view.Audit.LastFailureAt = time.Time{}
	next := engine.Posture().Audit
	if next.CompletedAt.IsZero() || !next.LastFailureAt.Equal(failureAt) {
		t.Fatal("caller mutated published audit observations")
	}
}

func TestPostureRemainsReadableDuringActualAuditIO(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	engine := New(Config{AuditRequired: true, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
		close(started)
		<-release
		return nil
	})})
	done := make(chan struct{})
	go func() {
		engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
		close(done)
	}()
	<-started
	read := make(chan PostureSnapshot, 1)
	go func() { read <- engine.Posture() }()
	select {
	case view := <-read:
		if view.Audit.Outcome != "never_observed" {
			t.Errorf("unfinished write reported as completed: %+v", view.Audit)
		}
	case <-time.After(time.Second):
		t.Error("posture blocked on auditor I/O")
	}
	close(release)
	<-done
	if engine.Posture().Audit.Outcome != "success" {
		t.Fatal("completed write was not observed")
	}
}

func TestPostureMissingAuditorAndClockAnomaly(t *testing.T) {
	missing := New(Config{AuditRequired: true, DefaultEffect: EffectAllow})
	if decision := missing.Decide(t.Context(), PolicyInput{Stage: StageRunCreate}); !decision.AuditFailed {
		t.Fatal("missing required auditor did not retain denial behavior")
	}
	if view := missing.Posture(); view.AuditorAttached || view.Audit.Outcome != "never_observed" {
		t.Fatalf("no actual write occurred: %+v", view)
	}
	engine := New(Config{ForceEnable: true, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error { return nil })})
	now := time.Now().UTC()
	engine.postureClock = func() time.Time {
		result := now
		now = now.Add(-time.Second)
		return result
	}
	engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
	if !engine.Posture().Audit.ClockAnomaly {
		t.Fatal("completion before write start was not marked unknown to consumers")
	}
}

func TestPostureAuditHistoryDetectsRollbackUntilClockCatchesUp(t *testing.T) {
	var fail atomic.Bool
	engine := New(Config{ForceEnable: true, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
		if fail.Load() {
			return errors.New("injected failure")
		}
		return nil
	})})
	base := time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC)
	now := base.Add(10 * time.Second)
	engine.postureClock = func() time.Time { return now }
	engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
	fail.Store(true)
	now = base.Add(6 * time.Second)
	engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
	failed := engine.Posture().Audit
	if !failed.ClockAnomaly || failed.Outcome != "failure" || failed.LastSuccessAt == nil || !failed.LastSuccessAt.Equal(base.Add(10*time.Second)) {
		t.Fatalf("retained success later than failed write did not detect rollback: %+v", failed)
	}
	// Repeated rolled-back successes must not erase the previous high timestamp.
	fail.Store(false)
	now = base.Add(7 * time.Second)
	engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
	rolledBack := engine.Posture().Audit
	if !rolledBack.ClockAnomaly || !rolledBack.LastSuccessAt.Equal(base.Add(10*time.Second)) {
		t.Fatalf("rolled-back success hid known future observation: %+v", rolledBack)
	}
	now = base.Add(11 * time.Second)
	engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
	recovered := engine.Posture().Audit
	if recovered.ClockAnomaly || !recovered.LastSuccessAt.Equal(now) || recovered.LastFailureAt == nil || !recovered.LastFailureAt.Equal(base.Add(6*time.Second)) {
		t.Fatalf("clock catchup did not recover with retained failure history: %+v", recovered)
	}
}

func TestPostureConcurrentAuditAndEffectivePolicySnapshots(t *testing.T) {
	engine := New(Config{ForceEnable: true, DefaultEffect: EffectAllow, Auditor: postureAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error { return nil })})
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for range 40 {
				engine.Decide(t.Context(), PolicyInput{Stage: StageRunCreate})
				view := engine.Posture()
				if !view.Enabled || view.Revision == "" || view.Audit.Outcome == "" {
					t.Errorf("incomplete concurrent view: %+v", view)
				}
			}
		})
	}
	workers.Go(func() {
		for range 40 {
			engine.ReplacePolicyOverlays(nil, nil)
		}
	})
	workers.Wait()
	if view := engine.Posture(); view.Audit.Outcome != "success" || view.Audit.LastSuccessAt == nil {
		t.Fatalf("lost concurrent successful writes: %+v", view.Audit)
	}
}
