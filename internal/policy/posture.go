package policy

import "time"

// PostureSnapshot reports configured facts and real, process-local audit-write
// observations. It does not probe a backend or attest any other HTTP replica.
type PostureSnapshot struct {
	Enabled          bool
	Revision         string
	AuditRequired    bool
	ActionEvidence   bool
	AuditorAttached  bool
	OverlayAuthority OverlayAuthoritySnapshot
	Audit            AuditWriteObservation
}

// AuditWriteObservation contains no decision context or raw persistence error.
// A previous successful write is historical evidence, not a health guarantee.
type AuditWriteObservation struct {
	StartedAt      *time.Time
	CompletedAt    *time.Time
	Outcome        string
	ReasonCode     string
	LastSuccessAt  *time.Time
	LastFailureAt  *time.Time
	PolicyRevision string
	ClockAnomaly   bool
}

// Posture takes effective configuration and its revision under one engine lock.
// It performs no I/O and does not hold that lock while reading audit history.
func (e *Engine) Posture() PostureSnapshot {
	result := PostureSnapshot{Audit: AuditWriteObservation{Outcome: "never_observed"}}
	if e == nil {
		return result
	}
	e.mu.RLock()
	result.Enabled = true
	result.Revision = e.revisionLocked()
	result.AuditRequired = e.auditRequired
	result.ActionEvidence = e.actionEvidence
	result.AuditorAttached = e.auditor != nil
	result.OverlayAuthority = authoritySnapshot(e.overlayAuthority)
	e.mu.RUnlock()
	if observation := e.auditObservation.Load(); observation != nil {
		result.Audit = cloneAuditWriteObservation(*observation)
	}
	return result
}

func (e *Engine) postureTime() time.Time {
	if e.postureClock != nil {
		return e.postureClock().UTC()
	}
	return time.Now().UTC()
}

// The short publication lock orders completed observations, including concurrent
// decisions. Neither the evaluator lock nor this lock spans an auditor call.
func (e *Engine) observeAuditWrite(started time.Time, revision string, success bool) {
	e.auditObservationMu.Lock()
	defer e.auditObservationMu.Unlock()
	completed := e.postureTime()
	next := AuditWriteObservation{}
	if previous := e.auditObservation.Load(); previous != nil {
		next = cloneAuditWriteObservation(*previous)
	}
	next.StartedAt = auditTimePointer(started)
	next.CompletedAt = auditTimePointer(completed)
	next.PolicyRevision = revision
	next.ClockAnomaly = started.IsZero() || completed.IsZero() || completed.Before(started)
	next.Outcome, next.ReasonCode = "success", ""
	if success {
		next.LastSuccessAt = latestAuditTime(next.LastSuccessAt, completed)
	} else {
		next.Outcome, next.ReasonCode = "failure", "audit_write_failed"
		next.LastFailureAt = latestAuditTime(next.LastFailureAt, completed)
	}
	// Preserve the high timestamp on each result across wall-clock rollback.
	// Otherwise a second rolled-back success could hide the anomaly entirely.
	for _, retained := range []*time.Time{next.LastSuccessAt, next.LastFailureAt} {
		if retained != nil && (retained.IsZero() || retained.After(completed)) {
			next.ClockAnomaly = true
		}
	}
	e.auditObservation.Store(&next)
}

func latestAuditTime(previous *time.Time, completed time.Time) *time.Time {
	if previous != nil && previous.After(completed) {
		return copyAuditTime(previous)
	}
	return auditTimePointer(completed)
}

func auditTimePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func cloneAuditWriteObservation(value AuditWriteObservation) AuditWriteObservation {
	value.StartedAt = copyAuditTime(value.StartedAt)
	value.CompletedAt = copyAuditTime(value.CompletedAt)
	value.LastSuccessAt = copyAuditTime(value.LastSuccessAt)
	value.LastFailureAt = copyAuditTime(value.LastFailureAt)
	return value
}

func copyAuditTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
