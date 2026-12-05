package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/bridge"
	pb "github.com/getrunkite/runkite/internal/bridge/runnerpb"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/transport"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func recoveryPolicyMetadata(mode string) map[string]interface{} {
	return map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 1, "crash_recovery": mode}}
}
func recoveryGet(t *testing.T, rpc *bridge.Server, want bool) {
	t.Helper()
	r, err := rpc.GetJob(context.Background(), &pb.GetJobRequest{RunnerKind: "kind", TimeoutSeconds: 1, AssignmentIdentityVersion: 1})
	if err != nil || r.HasJob != want {
		t.Fatalf("GetJob: %+v %v, want executable=%v", r, err, want)
	}
}
func assertReconciliation(t *testing.T, store state.Store) {
	t.Helper()
	ctx := context.Background()
	run, err := store.GetRun(ctx, "run")
	if err != nil || run.Status != models.RunStatusError || state.MetadataGeneration(run.Metadata, state.AttemptGenerationKey) != 1 {
		t.Fatal(run, err)
	}
	evidence, ok := run.Metadata[state.CrashRecoveryKey].(map[string]interface{})
	if !ok || evidence["disposition"] != "reconciliation_required" || evidence["outcome"] != "unknown" || evidence["attempt_generation"] != "1" {
		t.Fatal("missing durable uncertainty", run.Metadata)
	}
	thread, err := store.GetThread(ctx, "thread")
	if err != nil || thread.Status != models.ThreadStatusIdle || len(thread.Values) != 0 {
		t.Fatal("unknown output became conversation", thread, err)
	}
	cps, err := store.ListCheckpoints(ctx, "thread", 10, "")
	if err != nil || len(cps) != 0 {
		t.Fatal("unknown output created a checkpoint", cps, err)
	}
}
func TestCrashRecoverySameAndNewGenerationNeverRedeliverConservativeWork(t *testing.T) {
	for _, same := range []bool{true, false} {
		t.Run(map[bool]string{true: "same_generation", false: "reclaimed_generation"}[same], func(t *testing.T) {
			store, q, b, c := completionFixture(t, recoveryPolicyMetadata(models.CrashRecoveryReconcile))
			plane := api.NewServer(store, q, b, c)
			rpc := bridge.NewServer(q, b, c, nil)
			rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
			recoveryGet(t, rpc, true)
			if err := b.Publish(context.Background(), "run", originalRunIdentity(t, store, "run"), withOriginalRunEvent(originalRunIdentity(t, store, "run"), &transport.RunEvent{Generation: 1, Seq: 1, Method: "values", EventID: "unfinished", Data: json.RawMessage(`{"answer":"not a committed outcome"}`)})); err != nil {
				t.Fatal(err)
			}
			if same {
				if err := q.Nack(context.Background(), "run", originalRunIdentity(t, store, "run"), 1); err != nil {
					t.Fatal(err)
				}
			} else {
				if n, _, err := q.ReclaimStale(context.Background(), -time.Second, 3); err != nil || n != 1 {
					t.Fatal(n, err)
				}
			}
			recoveryGet(t, rpc, false)
			assertReconciliation(t, store)
			if lease, err := q.LookupInflight(context.Background(), "run"); err != nil || lease != nil {
				t.Fatal("settled unknown retained executable lease", lease, err)
			}
		})
	}
}
func TestCrashRecoveryReclaimCompatibilityAndBeforeDispatchDeath(t *testing.T) {
	for _, mode := range []string{models.CrashRecoveryReclaim, models.CrashRecoveryReconcile} {
		t.Run(mode, func(t *testing.T) {
			store, q, b, c := completionFixture(t, recoveryPolicyMetadata(mode))
			ctx := context.Background()
			job, err := q.Dequeue(ctx, "kind", time.Second)
			if err != nil || job == nil {
				t.Fatal(job, err)
			}
			if err := q.Nack(ctx, "run", originalRunIdentity(t, store, "run"), 1); err != nil {
				t.Fatal(err)
			}
			plane := api.NewServer(store, q, b, c)
			rpc := bridge.NewServer(q, b, c, nil)
			rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
			recoveryGet(t, rpc, true)
			if mode == models.CrashRecoveryReclaim {
				if err := q.Nack(ctx, "run", originalRunIdentity(t, store, "run"), 1); err != nil {
					t.Fatal(err)
				}
				recoveryGet(t, rpc, true)
			}
		})
	}
}
func TestCrashRecoveryDeliveredTerminalPrecedesSameGenerationAndCeiling(t *testing.T) {
	for _, mode := range []string{models.CrashRecoveryReclaim, models.CrashRecoveryReconcile} {
		for _, ceiling := range []bool{false, true} {
			t.Run(mode+map[bool]string{true: "_ceiling", false: "_same_generation"}[ceiling], func(t *testing.T) {
				store, q, b, c := completionFixture(t, recoveryPolicyMetadata(mode))
				plane := api.NewServer(store, q, b, c)
				rpc := bridge.NewServer(q, b, c, nil)
				rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
				recoveryGet(t, rpc, true)
				publishPoisonOrderingSuccess(t, store, b)
				if ceiling {
					pill := retainedPoisonOrderingPill(t, q)
					if ok, err := plane.CompleteReclaimedRun(context.Background(), pill, "ceiling"); err != nil || !ok {
						t.Fatal(ok, err)
					}
				} else {
					if err := q.Nack(context.Background(), "run", originalRunIdentity(t, store, "run"), 1); err != nil {
						t.Fatal(err)
					}
					recoveryGet(t, rpc, false)
				}
				assertPoisonOrderingSuccess(t, store)
				run, _ := store.GetRun(context.Background(), "run")
				if _, exists := run.Metadata[state.CrashRecoveryKey]; exists {
					t.Fatal("known outcome labeled unknown")
				}
			})
		}
	}
}
func TestCrashRecoveryCeilingRecordsUnknownAndCancellationWins(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{true: "cancelled", false: "unknown"}[cancelled], func(t *testing.T) {
			store, q, b, c := completionFixture(t, recoveryPolicyMetadata(models.CrashRecoveryReconcile))
			plane := api.NewServer(store, q, b, c)
			beginPoisonOrderingAttempt(t, store, q)
			pill := retainedPoisonOrderingPill(t, q)
			if cancelled {
				if accepted, err := plane.CompleteRun(context.Background(), &state.RunCompletion{TrustedSystem: true, CancelCurrentAttempt: true, RunID: "run", ExpectedIncarnationID: originalRunIdentity(t, store, "run"), Generation: 1, Status: models.RunStatusInterrupted}); err != nil || !accepted {
					t.Fatal(accepted, err)
				}
			}
			if ok, err := plane.CompleteReclaimedRun(context.Background(), pill, "ceiling"); err != nil || !ok {
				t.Fatal(ok, err)
			}
			if cancelled {
				run, _ := store.GetRun(context.Background(), "run")
				if run.Status != models.RunStatusInterrupted {
					t.Fatal(run)
				}
				if _, exists := run.Metadata[state.CrashRecoveryKey]; exists {
					t.Fatal("cancellation replaced with uncertainty")
				}
			} else {
				assertReconciliation(t, store)
			}
		})
	}
}
func TestCrashRecoveryOutagesRetainWorkUntilDurableDisposition(t *testing.T) {
	for _, failure := range []string{"storage", "replay", "finalization"} {
		t.Run(failure, func(t *testing.T) {
			store, q, b, c := completionFixture(t, recoveryPolicyMetadata(models.CrashRecoveryReconcile))
			fault := &completionFaultStore{Store: store}
			broker := &poisonOrderingBroker{EventBroker: b}
			plane := api.NewServer(fault, q, broker, c)
			rpc := bridge.NewServer(q, broker, c, nil)
			rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
			recoveryGet(t, rpc, true)
			fault.fail = failure == "storage"
			broker.failReplay = failure == "replay"
			broker.failClose = failure == "finalization"
			if err := q.Nack(context.Background(), "run", originalRunIdentity(t, store, "run"), 1); err != nil {
				t.Fatal(err)
			}
			if _, err := rpc.GetJob(context.Background(), &pb.GetJobRequest{RunnerKind: "kind", TimeoutSeconds: 1, AssignmentIdentityVersion: 1}); status.Code(err) != codes.Unavailable {
				t.Fatal("outage returned disposable work", err)
			}
			run, _ := store.GetRun(context.Background(), "run")
			if failure != "finalization" && run.Status != models.RunStatusRunning {
				t.Fatal("failed write/read claimed a terminal state", run)
			}
			fault.fail = false
			broker.failReplay = false
			broker.failClose = false
			recoveryGet(t, rpc, false)
			assertReconciliation(t, store)
		})
	}
}

type uncertainAttemptStore struct {
	state.Store
	fail bool
}

func (s *uncertainAttemptStore) BeginRunAttempt(ctx context.Context, id, incarnation string, generation int64) (bool, error) {
	accepted, err := s.Store.BeginRunAttempt(ctx, id, incarnation, generation)
	if s.fail && accepted && err == nil {
		s.fail = false
		return false, errors.New("lost attempt acknowledgement")
	}
	return accepted, err
}
func TestCrashRecoveryUnknownAttemptCommitDoesNotRedeliver(t *testing.T) {
	store, q, b, c := completionFixture(t, recoveryPolicyMetadata(models.CrashRecoveryReconcile))
	fault := &uncertainAttemptStore{Store: store, fail: true}
	plane := api.NewServer(fault, q, b, c)
	rpc := bridge.NewServer(q, b, c, nil)
	rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
	if _, err := rpc.GetJob(context.Background(), &pb.GetJobRequest{RunnerKind: "kind", TimeoutSeconds: 1, AssignmentIdentityVersion: 1}); status.Code(err) != codes.Unavailable {
		t.Fatal(err)
	}
	recoveryGet(t, rpc, false)
	assertReconciliation(t, store)
}

type recoveryAgentReadFailure struct{ state.Store }

func (s recoveryAgentReadFailure) GetAgent(context.Context, string) (*models.Agent, error) {
	return nil, errors.New("synthetic agent read unavailable")
}
func TestCrashRecoveryAdmissionFreezesTrustedPolicyAndRejectsUnavailableSource(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	agent := &models.Agent{AgentID: "recovery-agent", Name: "agent", Metadata: map[string]interface{}{"crash_recovery": models.CrashRecoveryReconcile}}
	if err := env.store.UpsertAgent(ctx, agent); err != nil {
		t.Fatal(err)
	}
	response, err := postJSON(env.srv.URL+"/threads", map[string]interface{}{})
	if err != nil {
		t.Fatal(err)
	}
	var thread models.Thread
	json.NewDecoder(response.Body).Decode(&thread)
	response.Body.Close()
	response, err = postJSON(env.srv.URL+"/threads/"+thread.ThreadID+"/runs", map[string]interface{}{"agent_id": agent.AgentID, "metadata": map[string]interface{}{"run_manifest": map[string]interface{}{"crash_recovery": "reclaim"}, state.CrashRecoveryKey: map[string]interface{}{"outcome": "known"}, "crash_recovery": "reclaim"}})
	if err != nil {
		t.Fatal(err)
	}
	var run models.Run
	if err := json.NewDecoder(response.Body).Decode(&run); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if run.RunID == "" {
		t.Fatal("run was not admitted", response.Status)
	}
	stored, err := env.store.GetRun(ctx, run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if mode, err := state.RunCrashRecovery(stored.Metadata); err != nil || mode != models.CrashRecoveryReconcile {
		t.Fatal(mode, err)
	}
	if _, exists := stored.Metadata[state.CrashRecoveryKey]; exists {
		t.Fatal("caller forged recovery evidence")
	}
	agent.Metadata["crash_recovery"] = models.CrashRecoveryReclaim
	if err := env.store.UpsertAgent(ctx, agent); err != nil {
		t.Fatal(err)
	}
	stored, _ = env.store.GetRun(ctx, run.RunID)
	if mode, err := state.RunCrashRecovery(stored.Metadata); err != nil || mode != models.CrashRecoveryReconcile {
		t.Fatal("live agent changed frozen run policy", mode, err)
	}
	job, err := env.queue.Dequeue(ctx, "python-langgraph", time.Second)
	if err != nil || job == nil {
		t.Fatal(job, err)
	}
	var manifest models.RunManifest
	if err := json.Unmarshal(job.RunManifest, &manifest); err != nil || manifest.CrashRecovery != models.CrashRecoveryReconcile {
		t.Fatal(manifest, err)
	}
	bad := httptest.NewServer(api.NewServer(recoveryAgentReadFailure{env.store}, env.queue, env.broker, env.cancel).Handler())
	defer bad.Close()
	response, err = postJSON(bad.URL+"/threads/"+thread.ThreadID+"/runs", map[string]interface{}{"agent_id": agent.AgentID})
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode < 500 {
		t.Fatal("unavailable trusted policy admitted a run", response.Status)
	}
}
