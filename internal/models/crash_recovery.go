package models

// Crash recovery is an operator assertion captured at admission. Reclaim keeps
// the existing bounded retry behavior; it does not establish idempotent effects.
const (
	CrashRecoveryReclaim   = "reclaim"
	CrashRecoveryReconcile = "reconcile"
)
