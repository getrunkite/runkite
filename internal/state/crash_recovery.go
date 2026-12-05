package state

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/models"
)

// CrashRecoveryKey is server-owned disposition evidence, never executable input.
const CrashRecoveryKey = "_runkite_crash_recovery"

// ErrRecoveryRequired reports a prior durable dispatch which may have reached a
// worker. This includes the same generation after an uncertain GetJob handoff.
type ErrRecoveryRequired struct {
	PriorGeneration int64
}

func (e *ErrRecoveryRequired) Error() string {
	return fmt.Sprintf("run requires reconciliation after dispatch generation %d", e.PriorGeneration)
}

// RunCrashRecovery reads the frozen admission snapshot. Only a missing policy
// uses the legacy default. Malformed or unknown explicit policies fail closed.
func RunCrashRecovery(metadata map[string]interface{}) (string, error) {
	manifest, present := metadata["run_manifest"]
	if !present {
		return models.CrashRecoveryReclaim, nil
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		return "", fmt.Errorf("invalid frozen crash recovery manifest")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return "", fmt.Errorf("invalid frozen crash recovery manifest")
	}
	policy, present := fields["crash_recovery"]
	if !present {
		return models.CrashRecoveryReclaim, nil
	}
	version, err := jsonvalue.DecodeUnique(fields["schema_version"])
	schema, validVersion := version.(json.Number)
	if err != nil || !validVersion || schema.String() != "1" {
		return "", fmt.Errorf("unsupported frozen crash recovery manifest version")
	}
	var mode string
	if json.Unmarshal(policy, &mode) != nil || (mode != models.CrashRecoveryReclaim && mode != models.CrashRecoveryReconcile) {
		return "", fmt.Errorf("invalid frozen crash recovery policy")
	}
	return mode, nil
}

// CheckRunAttemptRecovery must run while holding the durable attempt lock,
// before assigning a replacement workload or changing the generation.
func CheckRunAttemptRecovery(metadata map[string]interface{}, generation int64) error {
	mode, err := RunCrashRecovery(metadata)
	if err != nil {
		return err
	}
	prior := MetadataGeneration(metadata, AttemptGenerationKey)
	if _, attempted := metadata[AttemptGenerationKey]; attempted && mode == models.CrashRecoveryReconcile && prior <= generation {
		return &ErrRecoveryRequired{PriorGeneration: prior}
	}
	return nil
}

func validRecoveryCompletion(metadata map[string]interface{}, c *RunCompletion) bool {
	if !c.TrustedSystem || c.ExpectedIncarnationID == "" || c.Status != models.RunStatusError || c.CancelCurrentAttempt || c.ReplayOnly || c.FailUnstarted || c.CancelUsage != nil {
		return false
	}
	mode, err := RunCrashRecovery(metadata)
	_, attempted := metadata[AttemptGenerationKey]
	return err == nil && mode == models.CrashRecoveryReconcile && attempted
}

// WithoutRecoveryValues prevents an uncertainty decision from converting an
// unfinished business result into output or conversation history. SQL may add
// its separately acknowledged private usage snapshot afterwards.
func WithoutRecoveryValues(c *RunCompletion) *RunCompletion {
	if !c.RecoveryRequired {
		return c
	}
	copy := *c
	copy.Values = nil
	return &copy
}

// RecordRunRecovery is called only for an accepted first completion, under its
// transaction lock. Replays retain the original observation and disposition.
func RecordRunRecovery(metadata map[string]interface{}, c *RunCompletion, observedAt time.Time) {
	if !c.RecoveryRequired {
		return
	}
	metadata[CrashRecoveryKey] = map[string]interface{}{
		"schema_version":     1,
		"mode":               models.CrashRecoveryReconcile,
		"disposition":        "reconciliation_required",
		"outcome":            "unknown",
		"attempt_generation": strconv.FormatInt(c.Generation, 10),
		"observed_at":        observedAt.UTC().Format(time.RFC3339Nano),
		"reason":             "prior_dispatch_may_have_executed",
	}
}

func hasRecoveryDisposition(metadata map[string]interface{}, generation int64) bool {
	raw, err := json.Marshal(metadata[CrashRecoveryKey])
	if err != nil {
		return false
	}
	var evidence struct {
		SchemaVersion     int    `json:"schema_version"`
		Mode              string `json:"mode"`
		Disposition       string `json:"disposition"`
		Outcome           string `json:"outcome"`
		AttemptGeneration string `json:"attempt_generation"`
	}
	return json.Unmarshal(raw, &evidence) == nil && evidence.SchemaVersion == 1 &&
		evidence.Mode == models.CrashRecoveryReconcile && evidence.Disposition == "reconciliation_required" &&
		evidence.Outcome == "unknown" && evidence.AttemptGeneration == strconv.FormatInt(generation, 10)
}
