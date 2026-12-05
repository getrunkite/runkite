package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
)

type postureSnapshotStore struct {
	state.Store
	mu       sync.Mutex
	snapshot *models.PolicyOverlaySnapshot
	err      error
	entered  chan struct{}
	release  chan struct{}
}

func (s *postureSnapshotStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	s.mu.Lock()
	snapshot, err, entered, release := s.snapshot, s.err, s.entered, s.release
	s.mu.Unlock()
	if entered != nil {
		close(entered)
	}
	if release != nil {
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return snapshot, err
}

func postureStateFixture() (*Server, *postureSnapshotStore, *policy.Engine, *atomic.Int64) {
	store := &postureSnapshotStore{snapshot: &models.PolicyOverlaySnapshot{}}
	engine := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny})
	server := NewServer(store, nil, nil, nil)
	server.SetPolicyEngine(engine)
	clock := &atomic.Int64{}
	clock.Store(time.Date(2026, 12, 4, 2, 0, 0, 0, time.UTC).UnixNano())
	server.postureStartedAt = time.Unix(0, clock.Load()).UTC()
	server.postureClock = func() time.Time { return time.Unix(0, clock.Load()).UTC() }
	return server, store, engine, clock
}

func postureSample(server *Server, clock *atomic.Int64) SecurityPostureStateSnapshot {
	return server.SecurityPostureState(time.Unix(0, clock.Load()).UTC())
}

func TestSecurityPostureObservationLifecycleAndFreshness(t *testing.T) {
	server, store, engine, clock := postureStateFixture()
	initial := postureSample(server, clock)
	if initial.InstanceID == "" || initial.StartedAt.IsZero() || initial.Policy.Revision != engine.Revision() || initial.Overlay.Status != "unknown" || initial.Overlay.Observation.Outcome != "never_observed" {
		t.Fatalf("initial process observation: %+v", initial)
	}
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || !changed {
		t.Fatalf("first actual store read: changed=%v err=%v", changed, err)
	}
	applied := postureSample(server, clock)
	observation := applied.Overlay.Observation
	if applied.Overlay.Status != "recent" || observation.Outcome != "applied" || observation.AppliedFingerprint == "" || observation.AppliedPolicyRevision != engine.Revision() || observation.LastSuccessfulCheckStartedAt == nil || observation.LastSuccessfulCheckCompletedAt == nil || observation.LastAppliedAt == nil {
		t.Fatalf("first apply observation: %+v", applied.Overlay)
	}
	applyTime := *observation.LastAppliedAt
	clock.Add(int64(30 * time.Second))
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || changed {
		t.Fatalf("unchanged actual store read: changed=%v err=%v", changed, err)
	}
	unchanged := postureSample(server, clock)
	if unchanged.Overlay.Status != "recent" || unchanged.Overlay.Observation.Outcome != "unchanged" || !unchanged.Overlay.Observation.LastAppliedAt.Equal(applyTime) || !unchanged.Overlay.Observation.LastSuccessfulCheckStartedAt.After(*observation.LastSuccessfulCheckStartedAt) {
		t.Fatalf("unchanged rows must advance checks only: %+v", unchanged.Overlay)
	}
	clock.Add(int64(60 * time.Second))
	if stale := postureSample(server, clock).Overlay; stale.Status != "stale" || stale.ReasonCode != "overlay_check_stale" {
		t.Fatalf("60 second freshness boundary: %+v", stale)
	}
	if err := server.ApplyPolicyOverlaySnapshot(store.snapshot); err != nil {
		t.Fatal(err)
	}
	manual := postureSample(server, clock).Overlay
	if manual.Status != "unknown" || manual.ReasonCode != "overlay_check_required" || manual.Observation.Outcome != "manual_applied" || manual.Observation.DatabaseCheckValid || !manual.Observation.LastSuccessfulCheckStartedAt.Equal(*unchanged.Overlay.Observation.LastSuccessfulCheckStartedAt) {
		t.Fatalf("manual apply manufactured database freshness: %+v", manual)
	}
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || changed {
		t.Fatalf("recheck manual same rows: changed=%v err=%v", changed, err)
	}
	if recovered := postureSample(server, clock).Overlay; recovered.Status != "recent" || !recovered.Observation.DatabaseCheckValid {
		t.Fatalf("real unchanged read did not validate manual rows: %+v", recovered)
	}
}

func TestSecurityPostureDoesNotBlockOnLoadOrRefreshFreshnessAtCompletion(t *testing.T) {
	server, store, _, clock := postureStateFixture()
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := postureSample(server, clock).Overlay.Observation
	clock.Add(int64(5 * time.Second))
	store.entered, store.release = make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- server.ReloadPolicyOverlays(t.Context()) }()
	<-store.entered
	read := make(chan SecurityPostureStateSnapshot, 1)
	go func() { read <- postureSample(server, clock) }()
	select {
	case view := <-read:
		if view.Overlay.Observation.Outcome != "checking" || view.Overlay.Observation.AttemptCompletedAt != nil || view.Overlay.Status != "recent" {
			t.Errorf("in-flight check lost prior observed state: %+v", view.Overlay)
		}
	case <-time.After(time.Second):
		t.Error("posture reader blocked behind database load/policyOverlayMu")
	}
	clock.Add(int64(70 * time.Second))
	close(store.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	after := postureSample(server, clock).Overlay
	if after.Status != "stale" || after.Observation.Outcome != "unchanged" || !after.Observation.LastAppliedAt.Equal(*before.LastAppliedAt) || after.Observation.LastSuccessfulCheckCompletedAt.Sub(*after.Observation.LastSuccessfulCheckStartedAt) != 70*time.Second {
		t.Fatalf("slow read incorrectly gained 60 seconds of freshness: %+v", after)
	}
}

func TestSecurityPostureFailedReadRetainsLastAppliedAndSuccessfulCheck(t *testing.T) {
	server, store, _, clock := postureStateFixture()
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := postureSample(server, clock).Overlay.Observation
	clock.Add(int64(time.Second))
	store.err = errors.New("postgres://sensitive-host/private-tenant secret-token")
	if err := server.ReloadPolicyOverlays(t.Context()); err == nil {
		t.Fatal("fault injection did not fail")
	}
	after := postureSample(server, clock)
	if after.Overlay.Status != "stale" || after.Overlay.ReasonCode != "overlay_load_failed" || after.Overlay.Observation.Outcome != "failed" || after.Overlay.Observation.AppliedFingerprint != before.AppliedFingerprint || !after.Overlay.Observation.LastSuccessfulCheckCompletedAt.Equal(*before.LastSuccessfulCheckCompletedAt) || !after.Overlay.Observation.LastAppliedAt.Equal(*before.LastAppliedAt) {
		t.Fatalf("failure changed prior application/check evidence: %+v", after.Overlay)
	}
	raw, err := json.Marshal(after)
	if err != nil || strings.Contains(string(raw), "sensitive-host") || strings.Contains(string(raw), "secret-token") || strings.Contains(string(raw), "private-tenant") {
		t.Fatalf("observation leaked raw error: %s (%v)", raw, err)
	}
	// Beginning a retry is not recovery. Keep the failure until its read succeeds.
	store.entered, store.release = make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- server.ReloadPolicyOverlays(t.Context()) }()
	<-store.entered
	if retrying := postureSample(server, clock).Overlay; retrying.Status != "stale" || retrying.ReasonCode != "overlay_load_failed" || retrying.Observation.Outcome != "checking" {
		t.Errorf("in-flight retry hid prior failed read: %+v", retrying)
	}
	close(store.release)
	<-done
	store.entered, store.release, store.err = nil, nil, nil
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	if recovered := postureSample(server, clock).Overlay; recovered.Status != "recent" || recovered.Observation.Outcome != "unchanged" {
		t.Fatalf("successful recheck did not recover: %+v", recovered)
	}
}

func TestSecurityPostureUnavailableDisabledUnsupportedAndRevisionMismatch(t *testing.T) {
	server, store, engine, clock := postureStateFixture()
	store.err = errors.New("read failed")
	if err := server.ReloadPolicyOverlays(t.Context()); err == nil {
		t.Fatal("first check should fail")
	}
	if first := postureSample(server, clock).Overlay; first.Status != "unavailable" || first.ReasonCode != "overlay_load_failed" || first.Observation.LastAppliedAt != nil {
		t.Fatalf("first read failure: %+v", first)
	}
	store.err = nil
	store.snapshot = nil
	if err := server.ReloadPolicyOverlays(t.Context()); err == nil {
		t.Fatal("nil snapshot should fail")
	}
	if missing := postureSample(server, clock).Overlay; missing.Status != "unavailable" || missing.ReasonCode != "overlay_snapshot_missing" {
		t.Fatalf("missing snapshot reason: %+v", missing)
	}
	store.snapshot = &models.PolicyOverlaySnapshot{}
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	beforeExternalEdit := engine.Revision()
	engine.ReplaceOverlays([]policy.Grant{{TenantID: "a", AgentID: "worker", Connector: "files"}})
	if mismatch := postureSample(server, clock).Overlay; mismatch.Status != "unknown" || mismatch.ReasonCode != "overlay_revision_unobserved" {
		t.Fatalf("external effective revision change was paired with stale metadata: %+v", mismatch)
	}
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A legacy setter invalidates the raw snapshot marker. The checked reload
	// must restore the stored pair even when its row fingerprint is unchanged.
	if repaired := postureSample(server, clock).Overlay; repaired.Status != "recent" || repaired.Observation.Outcome != "applied" || repaired.Observation.AppliedPolicyRevision != beforeExternalEdit || engine.Revision() != beforeExternalEdit {
		t.Fatalf("checked reload did not repair the externally edited engine: %+v", repaired)
	}
	server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	if replacement := postureSample(server, clock).Overlay; replacement.Status != "unknown" || replacement.Observation.AppliedFingerprint != "" {
		t.Fatalf("replacement inherited another engine's check: %+v", replacement)
	}
	server.store = noPolicySnapshotStore{Store: store}
	if unsupported := postureSample(server, clock).Overlay; unsupported.Status != "unsupported" || unsupported.Supported {
		t.Fatalf("unsupported backend: %+v", unsupported)
	}
	server.SetPolicyEngine(nil)
	if disabled := postureSample(server, clock); disabled.Overlay.Status != "disabled" || disabled.Policy.Enabled {
		t.Fatalf("disabled engine: %+v", disabled)
	}
}

func TestSecurityPostureClockAnomaliesAndImmutableRead(t *testing.T) {
	server, _, _, clock := postureStateFixture()
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	first := postureSample(server, clock)
	copy := first.Overlay.Observation
	*copy.AttemptStartedAt, *copy.LastSuccessfulCheckCompletedAt, *copy.LastAppliedAt = time.Time{}, time.Time{}, time.Time{}
	if next := postureSample(server, clock).Overlay; next.Status != "recent" || next.Observation.LastAppliedAt.IsZero() {
		t.Fatalf("caller mutated published observations: %+v", next)
	}
	clock.Add(-int64(time.Second))
	if future := postureSample(server, clock).Overlay; future.Status != "unknown" || future.ReasonCode != "overlay_clock_anomaly" {
		t.Fatalf("future observation did not become unknown: %+v", future)
	}
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	if backwards := postureSample(server, clock).Overlay; backwards.Status != "unknown" || backwards.ReasonCode != "overlay_clock_anomaly" {
		t.Fatalf("backward check clock was accepted as fresh: %+v", backwards)
	}
}

func TestSecurityPostureConcurrentPublishedEngineAndChecks(t *testing.T) {
	server, _, _, clock := postureStateFixture()
	var workers sync.WaitGroup
	workers.Go(func() {
		for range 50 {
			server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
			if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
				t.Error(err)
			}
		}
	})
	for range 4 {
		workers.Go(func() {
			for range 100 {
				view := postureSample(server, clock)
				if view.InstanceID == "" || view.Overlay.Status == "" || (view.Overlay.Status == "recent" && view.Overlay.Observation.AppliedPolicyRevision != view.Policy.Revision) {
					t.Errorf("mixed or incomplete published engine view: %+v", view)
				}
			}
		})
	}
	workers.Wait()
}

func TestSecurityPostureChangedAppliesCannotEraseClockRollback(t *testing.T) {
	server, store, _, clock := postureStateFixture()
	base := clock.Load()
	clock.Store(base + int64(10*time.Second))
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, second := range []int64{6, 7, 11} {
		clock.Store(base + second*int64(time.Second))
		store.snapshot = &models.PolicyOverlaySnapshot{Grants: []*models.PolicyGrant{{ID: "grant", TenantID: "a", AgentID: "worker", Connector: "files", UpdatedAt: time.Unix(second, 0)}}}
		if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
			t.Fatal(err)
		}
		view := postureSample(server, clock).Overlay
		want := "unknown"
		if second == 11 {
			want = "recent"
		}
		if view.Status != want {
			t.Fatalf("changed apply at second %d lost clock evidence: %+v", second, view)
		}
	}
}

func TestSecurityPostureSampleCannotPredateProcessStart(t *testing.T) {
	server, _, _, clock := postureStateFixture()
	clock.Add(-int64(time.Second))
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	if view := postureSample(server, clock).Overlay; view.Status != "unknown" || view.ReasonCode != "overlay_clock_anomaly" {
		t.Fatalf("successful check before process startup appeared recent: %+v", view)
	}
}
