package state

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
)

func recoveryMetadata(mode interface{}) map[string]interface{} {
	return map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 1, "crash_recovery": mode}}
}

func TestRunCrashRecoveryFrozenPolicy(t *testing.T) {
	for _, test := range []struct {
		name string
		meta map[string]interface{}
		want string
	}{
		{"legacy_absent", nil, models.CrashRecoveryReclaim},
		{"legacy_manifest", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 1}}, models.CrashRecoveryReclaim},
		{"reclaim", recoveryMetadata(models.CrashRecoveryReclaim), models.CrashRecoveryReclaim},
		{"reconcile", recoveryMetadata(models.CrashRecoveryReconcile), models.CrashRecoveryReconcile},
		{"typed_manifest", map[string]interface{}{"run_manifest": models.RunManifest{SchemaVersion: 1, CrashRecovery: models.CrashRecoveryReconcile}}, models.CrashRecoveryReconcile},
		{"legacy_typed_manifest", map[string]interface{}{"run_manifest": models.RunManifest{SchemaVersion: 1}}, models.CrashRecoveryReclaim},
		{"explicit_number_version", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": json.Number("1"), "crash_recovery": models.CrashRecoveryReconcile}}, models.CrashRecoveryReconcile},
		{"explicit_missing_version", map[string]interface{}{"run_manifest": map[string]interface{}{"crash_recovery": models.CrashRecoveryReconcile}}, ""},
		{"explicit_future_version", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 2, "crash_recovery": models.CrashRecoveryReclaim}}, ""},
		{"explicit_string_version", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": "1", "crash_recovery": models.CrashRecoveryReclaim}}, ""},
		{"explicit_fractional_version", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 1.5, "crash_recovery": models.CrashRecoveryReclaim}}, ""},
		{"explicit_decimal_version", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": json.Number("1.0"), "crash_recovery": models.CrashRecoveryReclaim}}, ""},
		{"legacy_future_version_without_mode", map[string]interface{}{"run_manifest": map[string]interface{}{"schema_version": 2}}, models.CrashRecoveryReclaim},
		{"null_manifest", map[string]interface{}{"run_manifest": nil}, ""},
		{"scalar_manifest", map[string]interface{}{"run_manifest": "reclaim"}, ""},
		{"array_manifest", map[string]interface{}{"run_manifest": []interface{}{}}, ""},
		{"null_mode", recoveryMetadata(nil), ""},
		{"nonstring_mode", recoveryMetadata(true), ""},
		{"empty_mode", recoveryMetadata(""), ""},
		{"unknown_mode", recoveryMetadata("retry_safe"), ""},
		{"padded_mode", recoveryMetadata(" reconcile"), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := RunCrashRecovery(test.meta)
			if got != test.want || (err != nil) != (test.want == "") {
				t.Fatalf("mode=%q error=%v, want=%q", got, err, test.want)
			}
		})
	}
}

func TestReconcileAttemptBoundaryIncludesSameAndLegacyZero(t *testing.T) {
	for _, prior := range []int64{0, 1, 19} {
		metadata := recoveryMetadata(models.CrashRecoveryReconcile)
		if err := CheckRunAttemptRecovery(metadata, prior); err != nil {
			t.Fatalf("first dispatch refused: %v", err)
		}
		metadata[AttemptGenerationKey] = prior
		for _, next := range []int64{prior, prior + 1} {
			var required *ErrRecoveryRequired
			if err := CheckRunAttemptRecovery(metadata, next); !errors.As(err, &required) || required.PriorGeneration != prior {
				t.Fatalf("prior=%d next=%d did not retain uncertainty: %v", prior, next, err)
			}
		}
	}
}

func TestRecoveryCompletionCannotBeBorrowedOrPromoteBusinessValues(t *testing.T) {
	metadata := recoveryMetadata(models.CrashRecoveryReconcile)
	metadata[AttemptGenerationKey] = int64(7)
	base := RunCompletion{RunID: "run", ExpectedIncarnationID: "original", Generation: 7, Status: models.RunStatusError, TrustedSystem: true, RecoveryRequired: true, Values: map[string]interface{}{"answer": "unfinished"}}
	for _, test := range []struct {
		name string
		edit func(*RunCompletion)
	}{
		{"untrusted", func(c *RunCompletion) { c.TrustedSystem = false }},
		{"missing_original", func(c *RunCompletion) { c.ExpectedIncarnationID = "" }},
		{"success", func(c *RunCompletion) { c.Status = models.RunStatusSuccess }},
		{"cancel", func(c *RunCompletion) { c.CancelCurrentAttempt = true }},
		{"replay_only", func(c *RunCompletion) { c.ReplayOnly = true }},
		{"fail_unstarted", func(c *RunCompletion) { c.FailUnstarted = true }},
		{"borrowed_usage", func(c *RunCompletion) { c.CancelUsage = map[string]interface{}{} }},
		{"stale", func(c *RunCompletion) { c.Generation = 6 }},
		{"future", func(c *RunCompletion) { c.Generation = 8 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := base
			test.edit(&c)
			if got := CheckCompletion(metadata, models.RunStatusRunning, &c); got.Accepted || got.Applied {
				t.Fatalf("invalid reconciliation accepted: %+v", got)
			}
		})
	}
	if got := CheckCompletion(metadata, models.RunStatusRunning, &base); !got.Applied {
		t.Fatalf("trusted fenced reconciliation rejected: %+v", got)
	}
	stripped := WithoutRecoveryValues(&base)
	if stripped.Values != nil || base.Values["answer"] != "unfinished" {
		t.Fatal("recovery values were retained or the caller was mutated")
	}
	observed := time.Date(2026, 12, 5, 12, 0, 0, 123, time.FixedZone("offset", 3600))
	RecordRunRecovery(metadata, &base, observed)
	metadata[CompletionGenerationKey] = int64(7)
	before, _ := json.Marshal(metadata)
	if got := CheckCompletion(metadata, models.RunStatusError, &base); !got.Accepted || got.Applied {
		t.Fatalf("committed recovery was not replayable: %+v", got)
	}
	after, _ := json.Marshal(metadata)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("replay changed the original observation")
	}
	disposition := metadata[CrashRecoveryKey].(map[string]interface{})
	if disposition["attempt_generation"] != "7" || disposition["outcome"] != "unknown" || disposition["observed_at"] != observed.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("incorrect disposition: %#v", disposition)
	}
	delete(metadata, CrashRecoveryKey)
	if got := CheckCompletion(metadata, models.RunStatusError, &base); got.Accepted {
		t.Fatal("ordinary error result was mislabeled as a recovery decision")
	}
	for _, mode := range []interface{}{models.CrashRecoveryReclaim, "invalid", nil} {
		meta := recoveryMetadata(mode)
		meta[AttemptGenerationKey] = int64(7)
		if got := CheckCompletion(meta, models.RunStatusRunning, &base); got.Accepted {
			t.Fatalf("recovery flag used with policy %v", mode)
		}
	}
}
