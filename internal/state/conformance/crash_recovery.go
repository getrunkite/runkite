package conformance

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport"
)

func runCrashRecoveryTests(t *testing.T, factory StoreFactory) {
	seed := func(t *testing.T, manifest interface{}) (state.Store, context.Context, string) {
		t.Helper()
		s := factory(t)
		ctx := tenant.WithContext(context.Background(), "recovery-tenant")
		now := time.Now().UTC()
		if err := s.CreateThread(ctx, &models.Thread{ThreadID: "recovery-thread", Status: models.ThreadStatusBusy, Values: map[string]interface{}{"previous": "kept"}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		metadata := map[string]interface{}{"preserved": "metadata"}
		if manifest != nil {
			metadata["run_manifest"] = manifest
		}
		if err := s.CreateRun(ctx, &models.Run{RunID: "recovery-run", ThreadID: "recovery-thread", AgentID: "agent", Status: models.RunStatusPending, Metadata: metadata, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		run, err := s.GetRun(ctx, "recovery-run")
		if err != nil {
			t.Fatal(err)
		}
		return s, ctx, state.RunIdentity(run)
	}
	manifest := func(mode interface{}) map[string]interface{} {
		return map[string]interface{}{"schema_version": 1, "crash_recovery": mode}
	}
	t.Run("compatibility_modes_keep_existing_retries", func(t *testing.T) {
		for _, mode := range []string{"legacy", models.CrashRecoveryReclaim} {
			t.Run(mode, func(t *testing.T) {
				var frozen interface{}
				if mode != "legacy" {
					frozen = manifest(mode)
				}
				s, ctx, identity := seed(t, frozen)
				for _, generation := range []int64{1, 1, 2} {
					if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, generation); err != nil || !ok {
						t.Fatalf("compatibility dispatch %d: accepted=%v error=%v", generation, ok, err)
					}
				}
				if got, err := s.CompleteRun(ctx, &state.RunCompletion{RunID: "recovery-run", ExpectedIncarnationID: identity, Generation: 2, Status: models.RunStatusSuccess, Values: map[string]interface{}{"answer": "done"}}); err != nil || !got.Applied {
					t.Fatal(got, err)
				}
			})
		}
	})
	t.Run("reconcile_refuses_repeated_dispatch_without_mutating_owner", func(t *testing.T) {
		s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
		if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1); err != nil || !ok {
			t.Fatal(ok, err)
		}
		before, err := s.GetRun(ctx, "recovery-run")
		if err != nil {
			t.Fatal(err)
		}
		for _, generation := range []int64{1, 2} {
			for _, recovery := range []bool{false, true} {
				attemptCtx := transport.WithWorkloadIdentity(ctx, &transport.WorkloadIdentity{URI: "spiffe://test/replacement", KeySHA256: "0000000000000000000000000000000000000000000000000000000000000000", NotAfter: time.Now().Add(time.Hour)})
				if recovery {
					attemptCtx = state.WithTrustedAttemptRecovery(attemptCtx)
				}
				ok, err := s.BeginRunAttempt(attemptCtx, "recovery-run", identity, generation)
				var required *state.ErrRecoveryRequired
				if ok || !errors.As(err, &required) || required.PriorGeneration != 1 {
					t.Fatalf("repeated dispatch %d trusted=%v: accepted=%v error=%v", generation, recovery, ok, err)
				}
			}
		}
		after, err := s.GetRun(ctx, "recovery-run")
		if err != nil || !reflect.DeepEqual(before.Metadata, after.Metadata) || !before.UpdatedAt.Equal(after.UpdatedAt) || after.Status != models.RunStatusRunning {
			t.Fatalf("refusal changed durable run: before=%+v after=%+v error=%v", before, after, err)
		}
	})
	t.Run("reconcile_concurrent_first_dispatch_has_one_winner", func(t *testing.T) {
		s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
		var accepted, refused atomic.Int32
		var group sync.WaitGroup
		start := make(chan struct{})
		for range 8 {
			group.Go(func() {
				<-start
				ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1)
				if ok {
					accepted.Add(1)
				}
				var required *state.ErrRecoveryRequired
				if errors.As(err, &required) {
					refused.Add(1)
				} else if err != nil {
					t.Errorf("unexpected concurrent dispatch error: %v", err)
				}
			})
		}
		close(start)
		group.Wait()
		if accepted.Load() != 1 || refused.Load() != 7 {
			t.Fatalf("concurrent dispatches: accepted=%d refused=%d", accepted.Load(), refused.Load())
		}
	})
	t.Run("concurrent_recovery_respects_each_frozen_mode", func(t *testing.T) {
		for _, mode := range []string{models.CrashRecoveryReclaim, models.CrashRecoveryReconcile} {
			t.Run(mode, func(t *testing.T) {
				s, ctx, identity := seed(t, manifest(mode))
				if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1); err != nil || !ok {
					t.Fatal(ok, err)
				}
				var group sync.WaitGroup
				for _, generation := range []int64{1, 1, 2, 2, 3, 3} {
					group.Go(func() {
						accepted, err := s.BeginRunAttempt(ctx, "recovery-run", identity, generation)
						if mode == models.CrashRecoveryReconcile {
							var required *state.ErrRecoveryRequired
							if accepted || !errors.As(err, &required) || required.PriorGeneration != 1 {
								t.Errorf("concurrent reconcile generation %d: accepted=%v error=%v", generation, accepted, err)
							}
						} else if err != nil {
							t.Errorf("concurrent reclaim generation %d: %v", generation, err)
						}
					})
				}
				group.Wait()
				run, err := s.GetRun(ctx, "recovery-run")
				want := int64(3)
				if mode == models.CrashRecoveryReconcile {
					want = 1
				}
				if err != nil || state.MetadataGeneration(run.Metadata, state.AttemptGenerationKey) != want || run.Status != models.RunStatusRunning {
					t.Fatalf("concurrent policy result: run=%+v error=%v want_generation=%d", run, err, want)
				}
			})
		}
	})
	t.Run("reconcile_legacy_zero_attempt_is_not_unstarted", func(t *testing.T) {
		s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
		if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 0); err != nil || !ok {
			t.Fatal(ok, err)
		}
		for _, generation := range []int64{0, 1} {
			var required *state.ErrRecoveryRequired
			if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, generation); ok || !errors.As(err, &required) || required.PriorGeneration != 0 {
				t.Fatalf("legacy zero attempt was treated as absent: accepted=%v error=%v", ok, err)
			}
		}
		if result, err := s.CompleteRun(ctx, &state.RunCompletion{TrustedSystem: true, RecoveryRequired: true, RunID: "recovery-run", ExpectedIncarnationID: identity, Generation: 0, Status: models.RunStatusError}); err != nil || !result.Applied {
			t.Fatal(result, err)
		}
		run, err := s.GetRun(ctx, "recovery-run")
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(run.Metadata[state.CrashRecoveryKey])
		var disposition struct {
			AttemptGeneration string `json:"attempt_generation"`
		}
		if err := json.Unmarshal(raw, &disposition); err != nil || disposition.AttemptGeneration != "0" {
			t.Fatalf("legacy attempt evidence: %s error=%v", raw, err)
		}
	})
	t.Run("sql_large_generations_remain_exact_through_reconciliation", func(t *testing.T) {
		for _, generation := range []int64{9007199254740993, math.MaxInt64} {
			t.Run(strconv.FormatInt(generation, 10), func(t *testing.T) {
				s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
				initial, err := s.GetRun(ctx, "recovery-run")
				if err != nil {
					t.Fatal(err)
				}
				if initial.IncarnationID == "" {
					t.Skip("exact SQL JSON generation qualification requires a SQL run incarnation")
				}
				if accepted, err := s.BeginRunAttempt(ctx, "recovery-run", identity, generation); err != nil || !accepted {
					t.Fatal("first exact generation", accepted, err)
				}
				assertGeneration := func(run *models.Run) {
					t.Helper()
					if value, ok := run.Metadata[state.AttemptGenerationKey].(int64); !ok || value != generation {
						t.Fatalf("SQL generation rounded: actual=%T %v want=%d", run.Metadata[state.AttemptGenerationKey], run.Metadata[state.AttemptGenerationKey], generation)
					}
				}
				run, err := s.GetRun(ctx, "recovery-run")
				if err != nil {
					t.Fatal(err)
				}
				assertGeneration(run)
				searched, err := s.SearchRuns(ctx, &models.RunSearchRequest{AgentID: "agent", Limit: 10})
				if err != nil || len(searched) != 1 {
					t.Fatal("exact search projection", len(searched), err)
				}
				assertGeneration(searched[0])
				active, err := s.ListActiveRunsCreatedBefore(ctx, time.Now().Add(time.Hour), 10)
				if err != nil || len(active) != 1 {
					t.Fatal("exact active projection", len(active), err)
				}
				assertGeneration(active[0])
				var required *state.ErrRecoveryRequired
				if accepted, err := s.BeginRunAttempt(ctx, "recovery-run", identity, generation); accepted || !errors.As(err, &required) || required.PriorGeneration != generation {
					t.Fatalf("exact refusal failed: accepted=%v error=%v", accepted, err)
				}
				c := &state.RunCompletion{RunID: "recovery-run", ExpectedIncarnationID: identity, Generation: generation, Status: models.RunStatusError, TrustedSystem: true, RecoveryRequired: true}
				if result, err := s.CompleteRun(ctx, c); err != nil || !result.Applied {
					t.Fatal("exact completion", result, err)
				}
				run, err = s.GetRun(ctx, "recovery-run")
				if err != nil {
					t.Fatal(err)
				}
				assertGeneration(run)
				if actual, ok := run.Metadata[state.CompletionGenerationKey].(int64); !ok || actual != generation {
					t.Fatalf("completion generation rounded: %T %v", run.Metadata[state.CompletionGenerationKey], run.Metadata[state.CompletionGenerationKey])
				}
				disposition, ok := run.Metadata[state.CrashRecoveryKey].(map[string]interface{})
				if !ok || disposition["attempt_generation"] != strconv.FormatInt(generation, 10) {
					t.Fatalf("recovery evidence rounded: %#v", run.Metadata[state.CrashRecoveryKey])
				}
				if result, err := s.CompleteRun(ctx, c); err != nil || !result.Accepted || result.Applied {
					t.Fatal("exact receipt replay", result, err)
				}
			})
		}
	})
	t.Run("invalid_explicit_policy_never_starts", func(t *testing.T) {
		for _, invalid := range []interface{}{"", "retry_safe", true, nil} {
			t.Run(stringifyRecoveryCase(invalid), func(t *testing.T) {
				s, ctx, identity := seed(t, manifest(invalid))
				if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1); err == nil || ok {
					t.Fatalf("invalid policy dispatched: accepted=%v error=%v", ok, err)
				}
				run, err := s.GetRun(ctx, "recovery-run")
				if err != nil || run.Status != models.RunStatusPending || run.Metadata[state.AttemptGenerationKey] != nil {
					t.Fatalf("invalid policy changed run: %+v error=%v", run, err)
				}
			})
		}
	})
	t.Run("recovery_retains_only_acknowledged_private_usage", func(t *testing.T) {
		s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
		usage, supported := s.(state.RunUsageStore)
		if !supported {
			t.Skip("durable usage snapshots require a supporting SQL store")
		}
		if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1); err != nil || !ok {
			t.Fatal(ok, err)
		}
		binding := state.RunUsageBinding{RunCheckpointBinding: state.RunCheckpointBinding{RunID: "recovery-run", ThreadID: "recovery-thread", Generation: 1}, RunIncarnationID: identity, TenantID: "recovery-tenant"}
		if _, applied, err := usage.ReportRunUsage(ctx, binding, models.RunUsageReport{SchemaVersion: 1, Sequence: 1, Status: models.RunUsageUnknown}); err != nil || !applied {
			t.Fatal("initial usage report", applied, err)
		}
		in, out := int64(10), int64(4)
		if _, applied, err := usage.ReportRunUsage(ctx, binding, models.RunUsageReport{SchemaVersion: 1, Sequence: 2, Status: models.RunUsageReported, PromptTokens: &in, CompletionTokens: &out, Model: "offline-fixture"}); err != nil || !applied {
			t.Fatal("partial usage report", applied, err)
		}
		c := &state.RunCompletion{TrustedSystem: true, RecoveryRequired: true, ExpectedIncarnationID: identity, RunID: "recovery-run", Generation: 1, Status: models.RunStatusError, Values: map[string]interface{}{"answer": "unfinished", "usage": map[string]interface{}{"prompt_tokens": 999}}}
		if result, err := s.CompleteRun(ctx, c); err != nil || !result.Applied {
			t.Fatal(result, err)
		}
		run, err := s.GetRun(ctx, "recovery-run")
		if err != nil {
			t.Fatal(err)
		}
		var output map[string]interface{}
		if err := json.Unmarshal(run.Output, &output); err != nil {
			t.Fatal(err)
		}
		report, ok := output["usage"].(map[string]interface{})
		if !ok || len(output) != 1 || report["prompt_tokens"] != float64(10) || report["completion_tokens"] != float64(4) || report["reporting_source"] != "isolated_workload" {
			t.Fatalf("recovery lost acknowledged usage or accepted unfinished values: %s", run.Output)
		}
		thread, err := s.GetThread(ctx, "recovery-thread")
		if err != nil || len(thread.Values) != 1 || thread.Values["previous"] != "kept" {
			t.Fatalf("usage settlement changed conversation: %+v error=%v", thread, err)
		}
		history, err := s.ListCheckpoints(ctx, "recovery-thread", 10, "")
		if err != nil || len(history) != 0 {
			t.Fatalf("recovery usage created conversation history: %d error=%v", len(history), err)
		}
	})
	t.Run("recovery_decision_is_atomic_fenced_and_replayable", func(t *testing.T) {
		s, ctx, identity := seed(t, manifest(models.CrashRecoveryReconcile))
		if ok, err := s.BeginRunAttempt(ctx, "recovery-run", identity, 1); err != nil || !ok {
			t.Fatal(ok, err)
		}
		c := &state.RunCompletion{RunID: "recovery-run", ExpectedIncarnationID: identity, Generation: 1, Status: models.RunStatusError, Error: "prior dispatch requires reconciliation", RecoveryRequired: true, Values: map[string]interface{}{"answer": "unfinished", "usage": map[string]interface{}{"prompt_tokens": 999}}}
		if result, err := s.CompleteRun(ctx, c); err != nil || result.Accepted {
			t.Fatal("untrusted recovery decision accepted", result, err)
		}
		c.TrustedSystem = true
		c.Generation = 2
		if result, err := s.CompleteRun(ctx, c); err != nil || result.Accepted {
			t.Fatal("future recovery decision accepted", result, err)
		}
		c.Generation = 1
		if result, err := s.CompleteRun(ctx, c); err != nil || !result.Applied {
			t.Fatal(result, err)
		}
		run, err := s.GetRun(ctx, "recovery-run")
		if err != nil {
			t.Fatal(err)
		}
		before, _ := json.Marshal(run.Metadata[state.CrashRecoveryKey])
		var disposition struct {
			Mode              string `json:"mode"`
			Outcome           string `json:"outcome"`
			Disposition       string `json:"disposition"`
			AttemptGeneration string `json:"attempt_generation"`
			ObservedAt        string `json:"observed_at"`
		}
		if err := json.Unmarshal(before, &disposition); err != nil || disposition.Mode != models.CrashRecoveryReconcile || disposition.Outcome != "unknown" || disposition.Disposition != "reconciliation_required" || disposition.AttemptGeneration != "1" {
			t.Fatalf("missing recovery evidence: %s error=%v", before, err)
		}
		if _, err := time.Parse(time.RFC3339Nano, disposition.ObservedAt); err != nil {
			t.Fatalf("invalid observation time: %v", err)
		}
		c.Error = "replacement must not rewrite the original error"
		if result, err := s.CompleteRun(ctx, c); err != nil || !result.Accepted || result.Applied {
			t.Fatal("recovery replay rewrote the result", result, err)
		}
		after, err := s.GetRun(ctx, "recovery-run")
		if err != nil || after.Status != models.RunStatusError || len(after.Output) != 0 || after.Error != run.Error {
			t.Fatalf("invalid durable recovery result: %+v error=%v", after, err)
		}
		afterEvidence, _ := json.Marshal(after.Metadata[state.CrashRecoveryKey])
		if string(before) != string(afterEvidence) {
			t.Fatal("replay changed recovery evidence")
		}
		thread, err := s.GetThread(ctx, "recovery-thread")
		if err != nil || thread.Status != models.ThreadStatusIdle || thread.Values["previous"] != "kept" || len(thread.Values) != 1 {
			t.Fatalf("uncertain output changed conversation: %+v error=%v", thread, err)
		}
		history, err := s.ListCheckpoints(ctx, "recovery-thread", 10, "")
		if err != nil || len(history) != 0 {
			t.Fatalf("uncertain output created history: count=%d error=%v", len(history), err)
		}
		if err := s.DeleteRun(ctx, "recovery-run"); err != nil {
			t.Fatal(err)
		}
		now := time.Now().UTC()
		if err := s.CreateRun(ctx, &models.Run{RunID: "recovery-run", ThreadID: "recovery-thread", AgentID: "agent", Status: models.RunStatusPending, Metadata: map[string]interface{}{"run_manifest": manifest(models.CrashRecoveryReconcile)}, CreatedAt: now, UpdatedAt: now}); err != nil {
			t.Fatal(err)
		}
		if result, err := s.CompleteRun(ctx, c); err == nil || result.Accepted {
			t.Fatal("old recovery decision mutated reused run ID", result, err)
		}
		replacement, err := s.GetRun(ctx, "recovery-run")
		if err != nil || replacement.Status != models.RunStatusPending || replacement.Metadata[state.CrashRecoveryKey] != nil || replacement.Metadata[state.AttemptGenerationKey] != nil {
			t.Fatalf("replacement mutated: %+v error=%v", replacement, err)
		}
	})
}

func stringifyRecoveryCase(v interface{}) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}
