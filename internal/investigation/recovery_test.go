package investigation

import (
	"encoding/json"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func withRecovery(in Input, generation int64) Input {
	in.Pending.Generation = generation
	in.Run.Status = models.RunStatusError
	in.Run.Metadata[state.AttemptGenerationKey] = generation
	in.Run.Metadata[state.CompletionGenerationKey] = generation
	in.Run.Metadata["run_manifest"] = map[string]any{"schema_version": 1, "crash_recovery": "reconcile"}
	in.Run.Metadata[state.CrashRecoveryKey] = map[string]any{
		"schema_version": 1, "mode": "reconcile", "disposition": "reconciliation_required", "outcome": "unknown", "attempt_generation": strconv.FormatInt(generation, 10), "observed_at": in.Now.Add(-time.Second).Format(time.RFC3339Nano), "reason": "prior_dispatch_may_have_executed",
	}
	return in
}

func TestRecoveryEvidenceIsExactAndScoped(t *testing.T) {
	for _, generation := range []int64{9, 9007199254740993, math.MaxInt64} {
		in := withRecovery(fixture(), generation)
		s := build(t, in)
		if s.OriginalRun.Recovery != "required" || s.NextStep.Owner == "managed_caller" {
			t.Fatal("valid original recovery evidence was lost or offered continuation")
		}
		in.Run.IncarnationID = "replacement"
		if r := build(t, in).OriginalRun; r.State != "replaced" || r.Recovery != "unknown" || r.Status != nil {
			t.Fatal("recovery from replacement run was joined")
		}
	}
}

func TestMalformedRecoveryNeverBecomesRecordedDisposition(t *testing.T) {
	for _, name := range []string{"schema", "mode", "disposition", "outcome", "generation", "time", "reason", "extra", "completion", "frozen", "status", "non-object"} {
		t.Run(name, func(t *testing.T) {
			in := withRecovery(fixture(), 9)
			marker := in.Run.Metadata[state.CrashRecoveryKey].(map[string]any)
			switch name {
			case "schema":
				marker["schema_version"] = 2
			case "mode":
				marker["mode"] = "reclaim"
			case "disposition":
				marker["disposition"] = "safe"
			case "outcome":
				marker["outcome"] = "succeeded"
			case "generation":
				marker["attempt_generation"] = "09"
			case "time":
				marker["observed_at"] = "invalid"
			case "reason":
				marker["reason"] = "private-reason"
			case "extra":
				marker["extra"] = "private-metadata"
			case "completion":
				in.Run.Metadata[state.CompletionGenerationKey] = int64(10)
			case "frozen":
				in.Run.Metadata["run_manifest"] = map[string]any{"schema_version": 1, "crash_recovery": "reclaim"}
			case "status":
				in.Run.Status = models.RunStatusRunning
			case "non-object":
				in.Run.Metadata[state.CrashRecoveryKey] = "private-marker"
			}
			s := build(t, in)
			if s.OriginalRun.Recovery != "unknown" || s.NextStep.Owner == "managed_caller" {
				t.Fatalf("unsupported recovery marker accepted: %+v", s.OriginalRun)
			}
		})
	}
}

func TestGenerationDecoderRejectsLossyOrNoncanonicalInputs(t *testing.T) {
	for _, input := range []any{int64(0), int(9), float64(9), json.Number("9007199254740993"), "9223372036854775807"} {
		if _, valid := exactGeneration(input); !valid {
			t.Fatalf("valid exact generation rejected: %v", input)
		}
	}
	for _, input := range []any{nil, true, int64(-1), float64(1.5), float64(9007199254740992), math.NaN(), math.Inf(1), "01", "+1", " 1", "1e3", "9223372036854775808", json.Number("1.0")} {
		if _, valid := exactGeneration(input); valid {
			t.Fatalf("lossy or noncanonical generation accepted: %v", input)
		}
	}
}

func TestNewerAttemptRecoveryDoesNotAttachToHistoricalOperation(t *testing.T) {
	in := withRecovery(fixture(), 10)
	in.Pending.Generation = 9
	s := build(t, in)
	if s.OriginalRun.AttemptState != "superseded" || s.OriginalRun.Recovery != "unknown" || s.NextStep.Owner == "managed_caller" {
		t.Fatal("newer attempt marker was joined to older operation")
	}
	in = withRecovery(fixture(), 9)
	in.Run.Metadata[state.AttemptGenerationKey] = int64(10)
	if build(t, in).OriginalRun.Recovery != "unknown" {
		t.Fatal("marker omitted current attempt mismatch")
	}
}
