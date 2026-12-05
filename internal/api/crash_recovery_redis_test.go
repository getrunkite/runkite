package api_test

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/bridge"
	pb "github.com/getrunkite/runkite/internal/bridge/runnerpb"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/transport"
	redistransport "github.com/getrunkite/runkite/internal/transport/redis"
	goredis "github.com/redis/go-redis/v9"
)

// This focused qualification owns only rk:* keys in disposable DB13 and must
// run exclusively after other consumers of that fixture have stopped.
func redisCrashRecoveryFixture(t *testing.T, mode string) (*sqlite.SQLiteStore, *goredis.Client, *redistransport.Queue, *api.Server, *bridge.Server, *bridge.Server) {
	t.Helper()
	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL not set; requires exclusive disposable Redis DB13")
	}
	options, err := goredis.ParseURL(url)
	if err != nil {
		t.Fatal("invalid REDIS_URL")
	}
	if options.DB != 13 {
		t.Skip("crash recovery Redis qualification requires exclusive disposable DB13")
	}
	rdb := goredis.NewClient(options)
	t.Cleanup(func() { _ = rdb.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Fatal("Redis qualification fixture is unavailable", err)
	}
	if err := redistransport.FlushAll(ctx, rdb); err != nil {
		t.Fatal(err)
	}
	store, seed, _, _ := completionFixture(t, recoveryPolicyMetadata(mode))
	job, err := seed.Dequeue(ctx, "kind", time.Second)
	if err != nil || job == nil {
		t.Fatalf("seed assignment: %+v error=%v", job, err)
	}
	if accepted, err := seed.Ack(ctx, job.RunID, job.RunIncarnationID, job.Generation); err != nil || !accepted {
		t.Fatal("release seed transport", accepted, err)
	}
	run, err := store.GetRun(ctx, job.RunID)
	if err != nil {
		t.Fatal(err)
	}
	job.RunManifest, err = json.Marshal(run.Metadata["run_manifest"])
	if err != nil {
		t.Fatal(err)
	}
	queueA, queueB := redistransport.NewQueue(rdb), redistransport.NewQueue(rdb)
	brokerA, brokerB := redistransport.NewBroker(rdb), redistransport.NewBroker(rdb)
	cancelA, cancelB := redistransport.NewCancelBus(rdb), redistransport.NewCancelBus(rdb)
	planeA := api.NewServer(store, queueA, brokerA, cancelA)
	planeB := api.NewServer(store, queueB, brokerB, cancelB)
	rpcA := bridge.NewServer(queueA, brokerA, cancelA, nil)
	rpcB := bridge.NewServer(queueB, brokerB, cancelB, nil)
	rpcA.SetRunLifecycle(planeA.BeginRunAttempt, planeA.CompleteRun)
	rpcB.SetRunLifecycle(planeB.BeginRunAttempt, planeB.CompleteRun)
	if err := queueA.Enqueue(ctx, job); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		// Release both replicas' real Pub/Sub watchers, including the simulated
		// crashed delivery which never sent ReportStatus.
		_ = cancelA.PublishCancel(cleanup, job.RunID, job.RunIncarnationID)
		if err := redistransport.FlushAll(cleanup, rdb); err != nil {
			t.Error(err)
		}
	})
	return store, rdb, queueB, planeB, rpcA, rpcB
}

func redisCrashRecoveryDelivery(t *testing.T, ctx context.Context, rpc *bridge.Server, rdb *goredis.Client, identity string, want bool, generation int64) {
	t.Helper()
	response, err := rpc.GetJob(ctx, &pb.GetJobRequest{RunnerKind: "kind", TimeoutSeconds: 1, AssignmentIdentityVersion: 1})
	if err != nil || response == nil || response.HasJob != want {
		t.Fatalf("Redis GetJob: response=%+v error=%v want_executable=%v", response, err, want)
	}
	if !want {
		return
	}
	var assignment transport.RunAssignment
	if err := json.Unmarshal([]byte(response.AssignmentJson), &assignment); err != nil || assignment.RunID != "run" || assignment.RunIncarnationID != identity || assignment.Generation != generation {
		t.Fatalf("Redis assignment identity changed: %+v error=%v", assignment, err)
	}
	// Model a downstream effect in Redis, outside the SQLite completion
	// transaction. A replacement increments it only after executable delivery.
	if _, err := rdb.Incr(ctx, "rk:test:crash-recovery:external-effects").Result(); err != nil {
		t.Fatal(err)
	}
}

func redisCrashRecoveryEffects(t *testing.T, ctx context.Context, rdb *goredis.Client, want int64) {
	t.Helper()
	if effects, err := rdb.Get(ctx, "rk:test:crash-recovery:external-effects").Int64(); err != nil || effects != want {
		t.Fatalf("external effects=%d want=%d error=%v", effects, want, err)
	}
}

func TestCrashRecoveryRedisConcurrentReapers(t *testing.T) {
	for _, mode := range []string{models.CrashRecoveryReconcile, models.CrashRecoveryReclaim} {
		t.Run(mode, func(t *testing.T) {
			store, rdb, queue, plane, first, replacement := redisCrashRecoveryFixture(t, mode)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			identity := originalRunIdentity(t, store, "run")
			redisCrashRecoveryDelivery(t, ctx, first, rdb, identity, true, 1)
			redisCrashRecoveryEffects(t, ctx, rdb, 1)
			if err := rdb.ZAdd(ctx, "rk:inflight:zset", goredis.Z{Score: 0, Member: "run"}).Err(); err != nil {
				t.Fatal(err)
			}
			const replicas = 8
			var group sync.WaitGroup
			start := make(chan struct{})
			counts := make([]int, replicas)
			for index := range replicas {
				group.Go(func() {
					<-start
					instance := redistransport.NewQueue(rdb)
					count, dead, err := instance.ReclaimStale(ctx, time.Hour, 2)
					if err != nil || len(dead) != 0 {
						t.Errorf("reaper %d: count=%d dead=%+v error=%v", index, count, dead, err)
					}
					counts[index] = count
				})
			}
			close(start)
			group.Wait()
			total := 0
			for _, count := range counts {
				total += count
			}
			if total != 1 {
				t.Fatalf("concurrent Redis reapers requeued %d times, want exactly one", total)
			}
			if depth, err := rdb.LLen(ctx, "rk:queue:kind").Result(); err != nil || depth != 1 {
				t.Fatalf("replacement queue depth=%d want=1 error=%v", depth, err)
			}
			redisCrashRecoveryEffects(t, ctx, rdb, 1)
			if mode == models.CrashRecoveryReconcile {
				redisCrashRecoveryDelivery(t, ctx, replacement, rdb, identity, false, 0)
				assertReconciliation(t, store)
				redisCrashRecoveryEffects(t, ctx, rdb, 1)
			} else {
				redisCrashRecoveryDelivery(t, ctx, replacement, rdb, identity, true, 2)
				redisCrashRecoveryEffects(t, ctx, rdb, 2)
				if err := rdb.ZAdd(ctx, "rk:inflight:zset", goredis.Z{Score: 0, Member: "run"}).Err(); err != nil {
					t.Fatal(err)
				}
				count, dead, err := queue.ReclaimStale(ctx, time.Hour, 2)
				if err != nil || count != 0 || len(dead) != 1 || dead[0].Generation != 3 || dead[0].RunID != "run" || dead[0].RunIncarnationID != identity {
					t.Fatalf("bounded reclaim: count=%d dead=%+v error=%v", count, dead, err)
				}
				if disposable, err := plane.CompleteReclaimedRun(ctx, dead[0], "bounded Redis recovery exhausted"); err != nil || !disposable {
					t.Fatal("persist retry ceiling", disposable, err)
				}
				if accepted, err := queue.Ack(transport.TrustedQueueContext(ctx), "run", identity, 2); err != nil || !accepted {
					t.Fatal("acknowledge persisted ceiling", accepted, err)
				}
				run, err := store.GetRun(ctx, "run")
				if err != nil || run.Status != models.RunStatusError || state.MetadataGeneration(run.Metadata, state.AttemptGenerationKey) != 2 || state.MetadataGeneration(run.Metadata, state.CompletionGenerationKey) != 2 || run.Metadata[state.CrashRecoveryKey] != nil {
					t.Fatalf("compatibility ceiling changed: %+v error=%v", run, err)
				}
				redisCrashRecoveryEffects(t, ctx, rdb, 2)
			}
			if inflight, err := queue.LookupInflight(ctx, "run"); err != nil || inflight != nil {
				t.Fatalf("settled run retained an executable lease: %+v error=%v", inflight, err)
			}
			if depth, err := rdb.LLen(ctx, "rk:queue:kind").Result(); err != nil || depth != 0 {
				t.Fatalf("settled run retained queued work: depth=%d error=%v", depth, err)
			}
		})
	}
	t.Run("reconcile_same_generation_nack", func(t *testing.T) {
		store, rdb, queue, _, first, replacement := redisCrashRecoveryFixture(t, models.CrashRecoveryReconcile)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		identity := originalRunIdentity(t, store, "run")
		redisCrashRecoveryDelivery(t, ctx, first, rdb, identity, true, 1)
		if err := queue.Nack(transport.TrustedQueueContext(ctx), "run", identity, 1); err != nil {
			t.Fatal(err)
		}
		redisCrashRecoveryDelivery(t, ctx, replacement, rdb, identity, false, 0)
		assertReconciliation(t, store)
		redisCrashRecoveryEffects(t, ctx, rdb, 1)
		if inflight, err := queue.LookupInflight(ctx, "run"); err != nil || inflight != nil {
			t.Fatalf("same-generation unknown retained executable work: %+v error=%v", inflight, err)
		}
	})
}
