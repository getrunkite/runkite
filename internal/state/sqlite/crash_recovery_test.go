package sqlite

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func TestRecoveryDecisionRollsBackWithThreadRelease(t *testing.T) {
	s, ctx := seedCompletion(t)
	raw, err := json.Marshal(map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 1, "crash_recovery": models.CrashRecoveryReconcile}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE runs SET metadata = ? WHERE run_id = 'run'`, raw); err != nil {
		t.Fatal(err)
	}
	identity := originalRunIdentity(t, s, "run")
	if ok, err := s.BeginRunAttempt(ctx, "run", identity, 1); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER fail_recovery_release BEFORE UPDATE OF status ON threads WHEN NEW.status = 'idle' BEGIN SELECT RAISE(ABORT, 'injected recovery release failure'); END`); err != nil {
		t.Fatal(err)
	}
	c := &state.RunCompletion{RunID: "run", ExpectedIncarnationID: identity, Generation: 1, Status: models.RunStatusError, Error: "reconciliation required", TrustedSystem: true, RecoveryRequired: true, Values: map[string]interface{}{"answer": "unfinished"}}
	if _, err := s.CompleteRun(ctx, c); err == nil {
		t.Fatal("expected injected thread-release failure")
	}
	run, err := s.GetRun(ctx, "run")
	if err != nil || run.Status != models.RunStatusRunning || run.Metadata[state.CompletionGenerationKey] != nil || run.Metadata[state.CrashRecoveryKey] != nil || len(run.Output) != 0 {
		t.Fatalf("failed transaction leaked recovery decision: %+v error=%v", run, err)
	}
	thread, err := s.GetThread(ctx, "thread")
	if err != nil || thread.Status != models.ThreadStatusBusy || thread.Values["old"] != "kept" || len(thread.Values) != 1 {
		t.Fatalf("failed transaction changed conversation: %+v error=%v", thread, err)
	}
	if _, err := s.db.Exec(`DROP TRIGGER fail_recovery_release`); err != nil {
		t.Fatal(err)
	}
	if result, err := s.CompleteRun(ctx, c); err != nil || !result.Applied {
		t.Fatal("retry after rollback", result, err)
	}
	if result, err := s.CompleteRun(ctx, c); err != nil || !result.Accepted || result.Applied {
		t.Fatal("committed recovery replay", result, err)
	}
}

func TestMalformedStoredGenerationFailsAllSQLRecoveryReads(t *testing.T) {
	for _, key := range []string{state.AttemptGenerationKey, state.CompletionGenerationKey} {
		for _, value := range []string{`1.5`, `9223372036854775808`, `null`, `"not-an-integer"`} {
			t.Run(key+"_"+value, func(t *testing.T) {
				s, ctx := seedCompletion(t)
				identity := originalRunIdentity(t, s, "run")
				raw := fmt.Sprintf(`{"run_manifest":{"schema_version":1,"crash_recovery":"reconcile"},"%s":%s}`, key, value)
				if _, err := s.db.Exec(`UPDATE runs SET metadata = ? WHERE run_id = 'run'`, raw); err != nil {
					t.Fatal(err)
				}
				if _, err := s.GetRun(ctx, "run"); err == nil {
					t.Fatal("GetRun accepted malformed generation")
				}
				if _, err := s.SearchRuns(ctx, &models.RunSearchRequest{Limit: 10}); err == nil {
					t.Fatal("SearchRuns accepted malformed generation")
				}
				if _, err := s.ListActiveRunsCreatedBefore(ctx, time.Now().Add(time.Hour), 10); err == nil {
					t.Fatal("active-run projection accepted malformed generation")
				}
				if accepted, err := s.BeginRunAttempt(ctx, "run", identity, 1); err == nil || accepted {
					t.Fatal("malformed generation was dispatched", accepted, err)
				}
				if result, err := s.CompleteRun(ctx, &state.RunCompletion{RunID: "run", ExpectedIncarnationID: identity, Generation: 1, TrustedSystem: true, RecoveryRequired: true, Status: models.RunStatusError}); err == nil || result.Accepted {
					t.Fatal("malformed generation was completed", result, err)
				}
				var stored, status string
				if err := s.db.QueryRow(`SELECT metadata,status FROM runs WHERE run_id = 'run'`).Scan(&stored, &status); err != nil || stored != raw || status != string(models.RunStatusPending) {
					t.Fatalf("rejected malformed row changed: metadata=%s status=%s error=%v", stored, status, err)
				}
			})
		}
	}
}
