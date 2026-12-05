package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	sqlitestore "github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

// A second read used to fail after the poll had already observed the new rows.
// The marker must never acknowledge a restriction that the engine did not apply.
type failSecondMandatoryOverlayReadStore struct {
	*sqlitestore.SQLiteStore
	mandatoryReads int
}

func (s *failSecondMandatoryOverlayReadStore) ListMandatoryHITLRules(ctx context.Context) ([]*models.MandatoryHITLRule, error) {
	s.mandatoryReads++
	if s.mandatoryReads == 2 {
		return nil, errors.New("synthetic mandatory overlay read failure")
	}
	return s.SQLiteStore.ListMandatoryHITLRules(ctx)
}

func TestSyncPolicyOverlaysIfChanged_FailedReloadCannotAcknowledgeRestriction(t *testing.T) {
	ctx := context.Background()
	base, err := sqlitestore.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Close() })
	if err := base.Init(ctx); err != nil {
		t.Fatal(err)
	}
	store := &failSecondMandatoryOverlayReadStore{SQLiteStore: base}
	eng := policy.New(policy.Config{
		ForceEnable: true, DefaultEffect: "deny",
		Grants: []policy.Grant{{ID: "static-allow", TenantID: "acme", AgentID: "sales", Connector: "tickets"}},
	})
	server := api.NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetPolicyEngine(eng)
	input := policy.PolicyInput{
		Stage: policy.StageToolCall, TenantID: "acme", AgentID: "sales", Connector: "tickets", Tool: "delete_ticket",
	}
	if got := eng.Decide(ctx, input).Effect; got != policy.EffectAllow {
		t.Fatalf("precondition: want allow, got %q", got)
	}
	previous := combinedOverlayFingerprint(nil, nil)
	if err := base.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{
		ID: "review-deletion", TenantID: "acme", Connector: "tickets", Tools: []string{"delete_ticket"},
	}); err != nil {
		t.Fatal(err)
	}

	next, syncErr := syncPolicyOverlaysIfChanged(ctx, server, previous)
	if store.mandatoryReads != 0 {
		t.Fatalf("snapshot refresh used %d independent legacy reads", store.mandatoryReads)
	}
	if syncErr != nil && next != previous {
		t.Fatalf("failed synchronization advanced marker: %q -> %q", previous, next)
	}
	if got := eng.Decide(ctx, input).Effect; got != policy.EffectPending && next != previous {
		t.Fatalf("restriction was acknowledged but not applied: effect=%q marker_advanced=true mandatory_reads=%d sync_error=%v", got, store.mandatoryReads, syncErr)
	}

	// Retry with exactly the marker returned to the real poll loop. No new write
	// or timestamp change may be needed to recover the missed restriction.
	recovered, err := syncPolicyOverlaysIfChanged(ctx, server, next)
	if err != nil {
		t.Fatalf("recovery sync: %v", err)
	}
	if recovered == previous {
		t.Fatal("successful recovery did not acknowledge the restriction")
	}
	if got := eng.Decide(ctx, input).Effect; got != policy.EffectPending {
		t.Fatalf("unchanged database did not recover restriction: got %q", got)
	}
}

type controlledPolicySnapshotStore struct {
	*sqlitestore.SQLiteStore
	loads            int
	failFirst        bool
	returnNil        bool
	headless         bool
	sawSystemContext bool
}

func (s *controlledPolicySnapshotStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	s.loads++
	s.sawSystemContext = tenant.IsSystem(ctx)
	if s.failFirst && s.loads == 1 {
		return nil, errors.New("synthetic snapshot read failure")
	}
	if s.returnNil {
		return nil, nil
	}
	snapshot, err := s.SQLiteStore.LoadPolicyOverlaySnapshot(ctx)
	if snapshot != nil && s.headless {
		snapshot.Head = nil
	}
	return snapshot, err
}

func newPolicySnapshotStore(t *testing.T) *sqlitestore.SQLiteStore {
	t.Helper()
	store, err := sqlitestore.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return store
}

func addPolicySnapshotReview(t *testing.T, store *sqlitestore.SQLiteStore) {
	t.Helper()
	if err := store.UpsertMandatoryHITLRule(context.Background(), &models.MandatoryHITLRule{
		ID: "review-deletion", TenantID: "acme", Connector: "tickets", Tools: []string{"delete_ticket"},
	}); err != nil {
		t.Fatal(err)
	}
}

func newPolicySnapshotServer(store state.Store) (*api.Server, *policy.Engine) {
	engine := policy.New(policy.Config{
		ForceEnable: true, DefaultEffect: "deny",
		Grants: []policy.Grant{{ID: "static-allow", TenantID: "acme", AgentID: "sales", Connector: "tickets"}},
	})
	server := api.NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetPolicyEngine(engine)
	return server, engine
}

func policySnapshotEffect(engine *policy.Engine) string {
	return engine.Decide(context.Background(), policy.PolicyInput{
		Stage: policy.StageToolCall, TenantID: "acme", AgentID: "sales", Connector: "tickets", Tool: "delete_ticket",
	}).Effect
}

func TestRunPolicyOverlayPoll_InitialSnapshotIsAppliedBeforeWaiting(t *testing.T) {
	base := newPolicySnapshotStore(t)
	addPolicySnapshotReview(t, base)
	store := &controlledPolicySnapshotStore{SQLiteStore: base}
	server, engine := newPolicySnapshotServer(store)
	ticks := make(chan time.Time)
	close(ticks)

	runPolicyOverlayPollWithTicks(context.Background(), server, ticks)

	if store.loads != 1 || !store.sawSystemContext {
		t.Fatalf("initial synchronization loads=%d system=%v", store.loads, store.sawSystemContext)
	}
	if got := policySnapshotEffect(engine); got != policy.EffectPending {
		t.Fatalf("initial snapshot was seeded without application: got %q", got)
	}
}

func TestRunPolicyOverlayPoll_FailedInitialLoadRetriesUnchangedRows(t *testing.T) {
	base := newPolicySnapshotStore(t)
	addPolicySnapshotReview(t, base)
	store := &controlledPolicySnapshotStore{SQLiteStore: base, failFirst: true}
	server, engine := newPolicySnapshotServer(store)
	// A buffered tick supplies exactly one retry. Closing the channel stops the
	// loop after that retry without a wall-clock delay or a test goroutine.
	ticks := make(chan time.Time, 1)
	ticks <- time.Unix(1, 0)
	close(ticks)

	runPolicyOverlayPollWithTicks(context.Background(), server, ticks)

	if store.loads != 2 {
		t.Fatalf("want initial failed load and one retry, got %d loads", store.loads)
	}
	if got := policySnapshotEffect(engine); got != policy.EffectPending {
		t.Fatalf("unchanged rows were not applied after failed initial load: got %q", got)
	}
}

func TestSyncPolicyOverlaysIfChanged_LoadFailureKeepsAppliedMarker(t *testing.T) {
	for _, tc := range []struct {
		name        string
		failed      bool
		nilSnapshot bool
	}{
		{name: "store error", failed: true},
		{name: "nil snapshot", nilSnapshot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newPolicySnapshotStore(t)
			addPolicySnapshotReview(t, base)
			store := &controlledPolicySnapshotStore{SQLiteStore: base, failFirst: tc.failed, returnNil: tc.nilSnapshot}
			server, engine := newPolicySnapshotServer(store)
			previous := combinedOverlayFingerprint(nil, nil)

			next, err := syncPolicyOverlaysIfChanged(context.Background(), server, previous)
			if err == nil || next != previous {
				t.Fatalf("failed load acknowledged: marker_unchanged=%v err=%v", next == previous, err)
			}
			if got := policySnapshotEffect(engine); got != policy.EffectAllow {
				t.Fatalf("failed load replaced the prior snapshot: got %q", got)
			}
			store.returnNil = false
			recovered, err := syncPolicyOverlaysIfChanged(context.Background(), server, next)
			if err != nil || recovered == previous || policySnapshotEffect(engine) != policy.EffectPending {
				t.Fatalf("unchanged database did not recover: marker_changed=%v err=%v", recovered != previous, err)
			}
		})
	}
}

func TestRunPolicyOverlayPoll_CancelledContextDoesNotLoad(t *testing.T) {
	base := newPolicySnapshotStore(t)
	store := &controlledPolicySnapshotStore{SQLiteStore: base}
	server, _ := newPolicySnapshotServer(store)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runPolicyOverlayPollWithTicks(ctx, server, nil)
	if store.loads != 0 {
		t.Fatalf("cancelled poll loaded %d snapshots", store.loads)
	}
}

func TestSyncPolicyOverlaysIfChanged_RepairsHeadlessLegacyLateApplication(t *testing.T) {
	ctx := context.Background()
	base := newPolicySnapshotStore(t)
	// Keep the content-only compatibility scenario separate from the checked
	// SQL-head path, which now refuses a late older publication.
	legacy := &controlledPolicySnapshotStore{SQLiteStore: base, headless: true}
	server, engine := newPolicySnapshotServer(legacy)
	older, err := base.LoadPolicyOverlaySnapshot(tenant.SystemContext(ctx))
	if err != nil {
		t.Fatal(err)
	}
	addPolicySnapshotReview(t, base)
	current, err := syncPolicyOverlaysIfChanged(ctx, server, "")
	if err != nil || policySnapshotEffect(engine) != policy.EffectPending {
		t.Fatalf("new restrictive snapshot was not applied: err=%v", err)
	}
	// Reproduce the publication order of a slow reload that read A before the
	// poll applied B, then published A late. The next poll still observes B.
	if err := server.ApplyPolicyOverlaySnapshot(older); err != nil {
		t.Fatal(err)
	}
	if got := policySnapshotEffect(engine); got != policy.EffectAllow {
		t.Fatalf("precondition: older snapshot should restore allow, got %q", got)
	}
	next, err := syncPolicyOverlaysIfChanged(ctx, server, current)
	if err != nil || next != current {
		t.Fatalf("unchanged durable snapshot refresh failed: marker_unchanged=%v err=%v", next == current, err)
	}
	if got := policySnapshotEffect(engine); got != policy.EffectPending {
		t.Fatalf("private poll marker hid a late older application: got %q", got)
	}
}

func TestInitPolicy_SnapshotFailureStopsStartup(t *testing.T) {
	for _, tc := range []struct {
		name        string
		failed      bool
		nilSnapshot bool
	}{
		{name: "store error", failed: true},
		{name: "nil snapshot", nilSnapshot: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newPolicySnapshotStore(t)
			store := &controlledPolicySnapshotStore{SQLiteStore: base, failFirst: tc.failed, returnNil: tc.nilSnapshot}
			path := writeLangGraphJSON(t, t.TempDir(), `{"graphs":{"echo":"graph.py:graph"},"policy":{"audit":false}}`)
			engine, runEvents, err := initPolicy(path, store, nil)
			if err == nil || engine != nil || runEvents {
				t.Fatalf("startup published an incomplete policy: engine=%v run_events=%v err=%v", engine, runEvents, err)
			}
			if store.loads != 1 || !store.sawSystemContext {
				t.Fatalf("startup snapshot loads=%d system=%v", store.loads, store.sawSystemContext)
			}
		})
	}
}

type legacyGrantOnlyPolicyStore struct{ state.Store }

func (s legacyGrantOnlyPolicyStore) ListPolicyGrants(context.Context) ([]*models.PolicyGrant, error) {
	return nil, nil
}

type legacyMandatoryOnlyPolicyStore struct{ state.Store }

func (s legacyMandatoryOnlyPolicyStore) ListMandatoryHITLRules(context.Context) ([]*models.MandatoryHITLRule, error) {
	return nil, nil
}

func TestInitPolicy_LegacyOverlayReadersRequireSnapshotSupport(t *testing.T) {
	base := newPolicySnapshotStore(t)
	for _, tc := range []struct {
		name  string
		store state.Store
	}{
		{name: "grant reader", store: legacyGrantOnlyPolicyStore{base}},
		{name: "mandatory review reader", store: legacyMandatoryOnlyPolicyStore{base}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := writeLangGraphJSON(t, t.TempDir(), `{"graphs":{"echo":"graph.py:graph"},"policy":{"audit":false}}`)
			engine, _, err := initPolicy(path, tc.store, nil)
			if err == nil || !strings.Contains(err.Error(), "coherent policy snapshot") || engine != nil {
				t.Fatalf("legacy separate reads were silently accepted: engine=%v err=%v", engine, err)
			}
		})
	}
}

func TestInitPolicy_CoherentSnapshotAlreadyGovernsReturnedEngine(t *testing.T) {
	base := newPolicySnapshotStore(t)
	addPolicySnapshotReview(t, base)
	if err := base.UpsertPolicyGrant(context.Background(), &models.PolicyGrant{
		ID: "grant", TenantID: "acme", AgentID: "sales", Connector: "tickets",
	}); err != nil {
		t.Fatal(err)
	}
	store := &controlledPolicySnapshotStore{SQLiteStore: base}
	path := writeLangGraphJSON(t, t.TempDir(), `{"graphs":{"echo":"graph.py:graph"},"policy":{"audit":false}}`)
	engine, _, err := initPolicy(path, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	if store.loads != 1 || !store.sawSystemContext {
		t.Fatalf("startup snapshot loads=%d system=%v", store.loads, store.sawSystemContext)
	}
	if got := policySnapshotEffect(engine); got != policy.EffectPending {
		t.Fatalf("returned engine lacks the paired restriction: got %q", got)
	}
}
