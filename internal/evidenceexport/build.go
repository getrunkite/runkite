package evidenceexport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
)

const (
	ReasonInvestigationPartial  = "investigation_partial"
	ReasonSourceNotFound        = "source_not_found"
	ReasonSourceUnavailable     = "source_unavailable"
	ReasonSourceChanged         = "source_changed"
	ReasonSourceUnsupported     = "source_unsupported"
	ReasonSourceNotCollected    = "source_not_collected"
	ReasonSourceInvalid         = "source_invalid"
	ReasonSourceVersionMismatch = "source_version_mismatch"
	ReasonSourceLimit           = "source_limit"
	ReasonUnexpectedSource      = "unexpected_source"
	ReasonDuplicateSource       = "duplicate_source"
	ReasonEventLimit            = "event_limit"
	ReasonByteLimit             = "byte_limit"
	ReasonEventGap              = "event_gap"
	ReasonEventInvalid          = "event_invalid"
	ReasonEventOutsideWindow    = "event_outside_window"
	ReasonCollectionDeadline    = "collection_deadline"
	terminalReserve             = 4096
	sourceReserve               = 2048
	summaryLimit                = 128 << 10
)

var errInvalid = errors.New("invalid evidence export observations")

// Build serializes one bounded batch. The terminal line is emitted only after
// all source projections and byte accounting succeed. The caller must reject a
// failed or disconnected write; a successful status alone is never completion.
func Build(in Input) (*Bundle, error) { return build(in, MaxBytes) }

func build(in Input, byteLimit int) (*Bundle, error) {
	if !validInput(in) || byteLimit < terminalReserve+sourceReserve*len(in.Summary.Attempts)+1024 || byteLimit > MaxBytes {
		return nil, errInvalid
	}
	summaryBytes, err := json.Marshal(InvestigationRecord{Type: "investigation", ExportID: in.ExportID, Summary: in.Summary})
	if err != nil || len(summaryBytes) > summaryLimit {
		return nil, errInvalid
	}
	manifest := Manifest{Type: "manifest", SchemaVersion: 1, ExportID: in.ExportID, TenantID: in.Summary.TenantID, Subject: in.Summary.Subject, StartedAt: in.StartedAt.UTC(), WindowEnd: in.StartedAt.UTC(), Limits: Limits{MaxBytes: MaxBytes, MaxEvents: MaxEvents, PerActionEvents: PerActionEvents, MaxSources: MaxSources, MaxCandidates: MaxCandidates, DeadlineSeconds: DeadlineSeconds}, Ordering: Ordering, OmittedSources: []string{"general_audit", "credential_leases", "conversations", "provider_receipts", "push_delivery_state"}}
	var prefix bytes.Buffer
	records := 0
	appendLine := func(raw []byte) { prefix.Write(raw); prefix.WriteByte('\n'); records++ }
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		return nil, errInvalid
	}
	appendLine(manifestBytes)
	appendLine(summaryBytes)
	if prefix.Len()+terminalReserve+sourceReserve*len(in.Summary.Attempts) > byteLimit {
		return nil, errInvalid
	}
	terminal := Terminal{Type: "completeness", SchemaVersion: 1, ExportID: in.ExportID, TenantID: in.Summary.TenantID, Subject: in.Summary.Subject, CompletedAt: in.CompletedAt.UTC(), SourcesDeclared: len(in.Summary.Attempts), ReasonCodes: []string{}}
	addReason := func(reason string) { terminal.ReasonCodes = uniqueReason(terminal.ReasonCodes, reason) }
	if !completeInvestigation(in.Summary) {
		addReason(ReasonInvestigationPartial)
	}
	if in.CompletedAt.Sub(in.StartedAt) > DeadlineSeconds*time.Second {
		addReason(ReasonCollectionDeadline)
	}
	inputs := map[string]SourceInput{}
	duplicates := map[string]bool{}
	allowed := map[string]bool{}
	for _, attempt := range in.Summary.Attempts {
		allowed[attempt.ActionID] = true
	}
	if len(in.Sources) > MaxSources {
		addReason(ReasonSourceLimit)
	}
	for i, source := range in.Sources {
		if i > MaxSources {
			break
		}
		if !allowed[source.ActionID] {
			addReason(ReasonUnexpectedSource)
			continue
		}
		if _, exists := inputs[source.ActionID]; exists {
			duplicates[source.ActionID] = true
			addReason(ReasonDuplicateSource)
			continue
		}
		inputs[source.ActionID] = source
	}
	byteCapped := false
	for index, attempt := range in.Summary.Attempts {
		source, present := inputs[attempt.ActionID]
		if !present {
			source = SourceInput{ActionID: attempt.ActionID, State: "not_collected"}
		}
		projected, events := projectSource(in, attempt, source, duplicates[attempt.ActionID])
		if source.State == "not_collected" && terminal.EventsReturned >= MaxEvents {
			projected.ReasonCodes = uniqueReason(projected.ReasonCodes, ReasonEventLimit)
		}
		eventBytes := make([][]byte, 0, len(events))
		var firstSequence, lastSequence *string
		available := byteLimit - terminalReserve - sourceReserve*(len(in.Summary.Attempts)-index) - prefix.Len()
		for _, event := range events {
			if terminal.EventsReturned+len(eventBytes) >= MaxEvents {
				projected.ReasonCodes = uniqueReason(projected.ReasonCodes, ReasonEventLimit)
				break
			}
			raw, marshalErr := json.Marshal(EventRecord{Type: "event", ExportID: in.ExportID, Event: event})
			if marshalErr != nil {
				projected.ReasonCodes = uniqueReason(projected.ReasonCodes, ReasonEventInvalid)
				continue
			}
			if byteCapped || len(raw)+1 > available {
				projected.ReasonCodes = uniqueReason(projected.ReasonCodes, ReasonByteLimit)
				byteCapped = true
				break
			}
			eventBytes = append(eventBytes, raw)
			if firstSequence == nil {
				firstSequence = copyString(event.Sequence)
			}
			lastSequence = copyString(event.Sequence)
			available -= len(raw) + 1
		}
		if byteCapped && len(events) > len(eventBytes) {
			projected.ReasonCodes = uniqueReason(projected.ReasonCodes, ReasonByteLimit)
		}
		projected.EventsReturned = len(eventBytes)
		projected.FirstSequence, projected.LastSequence = firstSequence, lastSequence
		if len(projected.ReasonCodes) > 0 && projected.State == "complete" {
			projected.State = "partial"
		}
		if projected.State == "complete" {
			terminal.SourcesComplete++
		}
		for _, reason := range projected.ReasonCodes {
			addReason(reason)
		}
		raw, marshalErr := json.Marshal(projected)
		if marshalErr != nil || len(raw)+1 > sourceReserve {
			return nil, errInvalid
		}
		appendLine(raw)
		for _, event := range eventBytes {
			appendLine(event)
		}
		terminal.EventsReturned += len(eventBytes)
	}
	terminal.CollectionComplete = len(terminal.ReasonCodes) == 0
	terminal.RecordsBeforeTerminal = records
	terminal.PrefixBytes = prefix.Len()
	digest := sha256.Sum256(prefix.Bytes())
	terminal.PrefixSHA256 = hex.EncodeToString(digest[:])
	final, err := json.Marshal(terminal)
	if err != nil || len(final)+1 > terminalReserve || prefix.Len()+len(final)+1 > byteLimit {
		return nil, errInvalid
	}
	prefix.Write(final)
	prefix.WriteByte('\n')
	return &Bundle{Bytes: prefix.Bytes(), Terminal: terminal}, nil
}

func projectSource(in Input, attempt investigation.Attempt, source SourceInput, duplicate bool) (SourceRecord, []Event) {
	record := SourceRecord{Type: "source", ExportID: in.ExportID, ActionID: attempt.ActionID, CapturedVersion: attempt.Version, State: source.State, RowsRead: min(max(source.RowsRead, len(source.Events)), PerActionEvents+1), ReasonCodes: []string{}}
	reason := func(code string) { record.ReasonCodes = uniqueReason(record.ReasonCodes, code) }
	if source.RowsRead < 0 {
		record.State = "unsupported"
		reason(ReasonSourceInvalid)
		return record, nil
	}
	if source.RowsRead > PerActionEvents+1 {
		reason(ReasonEventLimit)
	}
	if duplicate {
		record.State = "partial"
		reason(ReasonDuplicateSource)
		return record, nil
	}
	switch source.State {
	case "complete":
	case "not_found":
		reason(ReasonSourceNotFound)
	case "unavailable":
		reason(ReasonSourceUnavailable)
	case "changed":
		reason(ReasonSourceChanged)
	case "unsupported":
		reason(ReasonSourceUnsupported)
	case "not_collected":
		reason(ReasonSourceNotCollected)
	default:
		record.State = "unsupported"
		reason(ReasonSourceInvalid)
	}
	if record.State != "complete" {
		return record, nil
	}
	captured, _ := strconv.ParseInt(attempt.Version, 10, 64)
	if source.Version != captured {
		record.State = "changed"
		reason(ReasonSourceVersionMismatch)
		return record, nil
	}
	if len(source.Events) > PerActionEvents || captured > PerActionEvents {
		reason(ReasonEventLimit)
	}
	events := make([]Event, 0, min(len(source.Events), PerActionEvents))
	last := int64(0)
	for i, raw := range source.Events {
		if i >= PerActionEvents {
			break
		}
		event, ok := projectEvent(in, attempt, raw)
		if !ok {
			reason(ReasonEventInvalid)
			continue
		}
		sequence := raw.Sequence
		if sequence <= last || sequence > captured {
			reason(ReasonEventInvalid)
			continue
		}
		if sequence != last+1 {
			reason(ReasonEventGap)
		}
		last = sequence
		if !raw.ObservedAt.Before(in.StartedAt) {
			reason(ReasonEventOutsideWindow)
			continue
		}
		events = append(events, event)
	}
	if last != captured {
		reason(ReasonEventGap)
	}
	if len(record.ReasonCodes) > 0 {
		record.State = "partial"
	}
	return record, events
}

func projectEvent(in Input, attempt investigation.Attempt, raw *models.ConnectorActionEvent) (Event, bool) {
	if raw == nil || raw.TenantID != in.Summary.TenantID || raw.ActionID != attempt.ActionID || raw.Sequence < 1 || !validTime(raw.ObservedAt) {
		return Event{}, false
	}
	switch raw.Kind {
	case "received", "decision", "dispatch_intent", "observation", "observation_missing":
	default:
		return Event{}, false
	}
	switch raw.State {
	case models.ConnectorActionReceived, models.ConnectorActionBlocked, models.ConnectorActionApprovalRequired, models.ConnectorActionReady, models.ConnectorActionNotDispatched, models.ConnectorActionDispatchIntent, models.ConnectorActionResponseObserved, models.ConnectorActionOutcomeUnknown:
	default:
		return Event{}, false
	}
	event := Event{ActionID: attempt.ActionID, Sequence: strconv.FormatInt(raw.Sequence, 10), Kind: raw.Kind, ObservedAt: raw.ObservedAt.UTC(), State: raw.State}
	if raw.Decision != "" {
		switch raw.Decision {
		case "allow", "deny", "pending":
			event.Decision = copyString(raw.Decision)
		default:
			return Event{}, false
		}
	}
	if raw.AuthorizationSource != "" {
		switch raw.AuthorizationSource {
		case "policy", "approved_capability", "break_glass":
			event.AuthorizationSource = copyString(raw.AuthorizationSource)
		default:
			return Event{}, false
		}
	}
	// A retained event can outlive its approval. Never copy an unknown or
	// mismatched approval reference into this field-level export contract.
	if raw.PendingActionID != "" && in.Summary.Approval != nil && raw.PendingActionID == in.Summary.Approval.ID {
		event.PendingActionID = copyString(raw.PendingActionID)
	}
	if raw.DispatchID != "" {
		if !validID(raw.DispatchID) {
			return Event{}, false
		}
		if attempt.DispatchID != nil && raw.DispatchID == *attempt.DispatchID {
			event.DispatchID = copyString(raw.DispatchID)
		}
	}
	if raw.ResponseKind != "" {
		switch raw.ResponseKind {
		case "jsonrpc_error", "tool_error_reported", "jsonrpc_result", "sdk_jsonrpc_error", "sdk_tool_error_reported", "sdk_jsonrpc_result", "unverified_response":
			event.ResponseKind = copyString(raw.ResponseKind)
		default:
			return Event{}, false
		}
	}
	if raw.HTTPStatus != nil {
		if *raw.HTTPStatus < 100 || *raw.HTTPStatus > 599 {
			return Event{}, false
		}
		value := *raw.HTTPStatus
		event.HTTPStatus = &value
	}
	if raw.RPCErrorCode != nil {
		event.RPCErrorCode = copyString(strconv.FormatInt(*raw.RPCErrorCode, 10))
	}
	return event, true
}

func validInput(in Input) bool {
	id, err := uuid.Parse(in.ExportID)
	if err != nil || id == uuid.Nil || id.String() != in.ExportID || !validTime(in.StartedAt) || !validTime(in.CompletedAt) || in.CompletedAt.Before(in.StartedAt) {
		return false
	}
	s := in.Summary
	if s == nil || s.SchemaVersion != 1 || !text(s.TenantID, 255) || strings.TrimSpace(s.TenantID) == "" || !validID(s.Subject.ID) || (s.Subject.Kind != investigation.PendingActions && s.Subject.Kind != investigation.ConnectorActions) || len(s.Attempts) > MaxSources || s.Attempts == nil || s.Limitations == nil || !validTime(s.EvaluatedAt) || s.EvaluatedAt.Before(in.StartedAt) || s.EvaluatedAt.After(in.CompletedAt) {
		return false
	}
	if s.Coverage.AttemptLimit != MaxSources || s.Coverage.CandidateLimit != MaxCandidates || s.Coverage.AttemptsReturned != len(s.Attempts) {
		return false
	}
	seen := map[string]bool{}
	for _, attempt := range s.Attempts {
		if !validID(attempt.ActionID) || seen[attempt.ActionID] {
			return false
		}
		seen[attempt.ActionID] = true
		version, err := strconv.ParseInt(attempt.Version, 10, 64)
		if err != nil || version < 1 || strconv.FormatInt(version, 10) != attempt.Version {
			return false
		}
	}
	return true
}

func completeInvestigation(s *investigation.Summary) bool {
	if s.Ownership == "unsupported" {
		return false
	}
	for _, state := range []string{s.Coverage.Approval, s.Coverage.Attempts, s.Coverage.OriginalRun, s.Coverage.CurrentPolicy, s.Coverage.CurrentTarget} {
		if state != "complete" && state != "not_applicable" {
			return false
		}
	}
	return true
}
func uniqueReason(reasons []string, reason string) []string {
	for _, existing := range reasons {
		if existing == reason {
			return reasons
		}
	}
	return append(reasons, reason)
}
func text(value string, limit int) bool {
	return value != "" && len(value) <= limit && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl)
}
func validID(value string) bool {
	return text(value, 256) && value != "." && value != ".." && !strings.ContainsAny(value, "/\\")
}
func validTime(value time.Time) bool {
	return !value.IsZero() && value.Year() >= 1 && value.Year() <= 9999
}
func copyString(value string) *string { copied := value; return &copied }
