package api

import (
	"time"

	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
)

const overlayPostureStaleAfter = 60 * time.Second

// SecurityPostureStateSnapshot is one process-local observation, not a fleet or
// worker attestation. It contains no policy rows or raw persistence errors.
type SecurityPostureStateSnapshot struct {
	InstanceID string
	StartedAt  time.Time
	SampledAt  time.Time
	Policy     policy.PostureSnapshot
	Overlay    OverlayPosture
}

type OverlayPosture struct {
	Supported         bool
	Status            string
	ReasonCode        string
	StaleAfterSeconds int64
	Observation       OverlayObservation
}

// OverlayObservation records both check start and completion. A slow consistent
// SQL read cannot reset freshness to its completion time. All timestamp pointers
// returned to callers are copies of the immutable published state.
type OverlayObservation struct {
	AttemptStartedAt               *time.Time
	AttemptCompletedAt             *time.Time
	LastSuccessfulCheckStartedAt   *time.Time
	LastSuccessfulCheckCompletedAt *time.Time
	LastAppliedAt                  *time.Time
	Outcome                        string
	ReasonCode                     string
	AppliedFingerprint             string
	AppliedPolicyRevision          string
	DatabaseCheckValid             bool
}

// Publication never mutates after Store. Only refresh/apply/setter writers use
// policyOverlayMu. Readers never take it, including while SQL is blocked.
type securityPosturePublication struct {
	engine             *policy.Engine
	observation        OverlayObservation
	checkFailureReason string
	clockAnomaly       bool
	clockHighWatermark time.Time
}

// SecurityPostureState samples the published engine pointer rather than the
// legacy evaluator field, whose setter is intended for startup wiring.
func (s *Server) SecurityPostureState(now time.Time) SecurityPostureStateSnapshot {
	result := SecurityPostureStateSnapshot{
		InstanceID: s.postureInstanceID,
		StartedAt:  s.postureStartedAt,
		SampledAt:  now.UTC(),
	}
	publication := s.securityPosture.Load()
	if publication == nil {
		publication = &securityPosturePublication{}
	}
	result.Policy = publication.engine.Posture()
	_, supported := s.store.(state.PolicyOverlayStore)
	result.Overlay = OverlayPosture{
		Supported:         supported,
		StaleAfterSeconds: int64(overlayPostureStaleAfter / time.Second),
		Observation:       cloneOverlayObservation(publication.observation),
	}
	if result.Overlay.Observation.Outcome == "" {
		result.Overlay.Observation.Outcome = "never_observed"
	}
	result.Overlay.Status, result.Overlay.ReasonCode = overlayObservationStatus(result.Policy, result.Overlay, publication, now)
	if result.Policy.Enabled && supported && (result.StartedAt.IsZero() || now.Before(result.StartedAt)) {
		result.Overlay.Status, result.Overlay.ReasonCode = "unknown", "overlay_clock_anomaly"
	}
	return result
}

func overlayObservationStatus(engine policy.PostureSnapshot, overlay OverlayPosture, publication *securityPosturePublication, now time.Time) (string, string) {
	if !engine.Enabled {
		return "disabled", "policy_disabled"
	}
	if !overlay.Supported {
		return "unsupported", "overlay_backend_unsupported"
	}
	observation := overlay.Observation
	if publication.clockAnomaly || publication.clockHighWatermark.After(now) || overlayTimesInvalid(observation, now) {
		return "unknown", "overlay_clock_anomaly"
	}
	if observation.AppliedPolicyRevision != "" && observation.AppliedPolicyRevision != engine.Revision {
		return "unknown", "overlay_revision_unobserved"
	}
	if publication.checkFailureReason != "" {
		if observation.AppliedPolicyRevision == "" {
			return "unavailable", publication.checkFailureReason
		}
		return "stale", publication.checkFailureReason
	}
	if observation.AppliedPolicyRevision == "" || observation.AppliedFingerprint == "" {
		return "unknown", "overlay_never_observed"
	}
	if !observation.DatabaseCheckValid || observation.LastSuccessfulCheckStartedAt == nil || observation.LastSuccessfulCheckCompletedAt == nil {
		return "unknown", "overlay_check_required"
	}
	if now.Sub(*observation.LastSuccessfulCheckStartedAt) >= overlayPostureStaleAfter {
		return "stale", "overlay_check_stale"
	}
	return "recent", "overlay_check_recent"
}

func overlayTimesInvalid(observation OverlayObservation, now time.Time) bool {
	if now.IsZero() {
		return true
	}
	for _, stamp := range []*time.Time{observation.AttemptStartedAt, observation.AttemptCompletedAt, observation.LastSuccessfulCheckStartedAt, observation.LastSuccessfulCheckCompletedAt, observation.LastAppliedAt} {
		if stamp != nil && (stamp.IsZero() || stamp.After(now)) {
			return true
		}
	}
	if observation.AttemptCompletedAt != nil && (observation.AttemptStartedAt == nil || observation.AttemptCompletedAt.Before(*observation.AttemptStartedAt)) {
		return true
	}
	return observation.LastSuccessfulCheckCompletedAt != nil && (observation.LastSuccessfulCheckStartedAt == nil || observation.LastSuccessfulCheckCompletedAt.Before(*observation.LastSuccessfulCheckStartedAt))
}

func (s *Server) policyPostureTime() time.Time {
	if s.postureClock != nil {
		return s.postureClock().UTC()
	}
	return time.Now().UTC()
}

// Caller holds policyOverlayMu. Begin preserves prior successfully applied
// evidence, including the last failed check until a later check succeeds.
func (s *Server) beginOverlayObservation() securityPosturePublication {
	next := securityPosturePublication{engine: s.policy}
	if previous := s.securityPosture.Load(); previous != nil && previous.engine == s.policy {
		next.observation = cloneOverlayObservation(previous.observation)
		next.checkFailureReason = previous.checkFailureReason
		next.clockHighWatermark = previous.clockHighWatermark
	}
	started := s.policyPostureTime()
	next.observeClock(started)
	next.observation.AttemptStartedAt = overlayTimePointer(started)
	next.observation.AttemptCompletedAt = nil
	next.observation.Outcome, next.observation.ReasonCode = "checking", ""
	s.publishOverlayObservation(next)
	return next
}

func (s *Server) finishOverlayObservation(next securityPosturePublication, outcome, reason string) {
	completed := s.policyPostureTime()
	next.observeClock(completed)
	if next.observation.AttemptStartedAt == nil || completed.IsZero() || completed.Before(*next.observation.AttemptStartedAt) {
		next.clockAnomaly = true
	}
	next.observation.AttemptCompletedAt = overlayTimePointer(completed)
	next.observation.Outcome, next.observation.ReasonCode = outcome, reason
	if outcome == "failed" {
		next.checkFailureReason = reason
	}
	if outcome == "applied" || outcome == "unchanged" {
		next.checkFailureReason = ""
		next.observation.LastSuccessfulCheckStartedAt = copyOverlayTime(next.observation.AttemptStartedAt)
		next.observation.LastSuccessfulCheckCompletedAt = overlayTimePointer(completed)
		next.observation.DatabaseCheckValid = true
	}
	s.publishOverlayObservation(next)
}

func (publication *securityPosturePublication) observeClock(observed time.Time) {
	if observed.IsZero() || observed.Before(publication.clockHighWatermark) {
		publication.clockAnomaly = true
	}
	if observed.After(publication.clockHighWatermark) {
		publication.clockHighWatermark = observed
	}
}

func (s *Server) publishOverlayObservation(next securityPosturePublication) {
	next.observation = cloneOverlayObservation(next.observation)
	s.securityPosture.Store(&next)
}

func overlayTimePointer(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

func copyOverlayTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneOverlayObservation(value OverlayObservation) OverlayObservation {
	value.AttemptStartedAt = copyOverlayTime(value.AttemptStartedAt)
	value.AttemptCompletedAt = copyOverlayTime(value.AttemptCompletedAt)
	value.LastSuccessfulCheckStartedAt = copyOverlayTime(value.LastSuccessfulCheckStartedAt)
	value.LastSuccessfulCheckCompletedAt = copyOverlayTime(value.LastSuccessfulCheckCompletedAt)
	value.LastAppliedAt = copyOverlayTime(value.LastAppliedAt)
	return value
}
