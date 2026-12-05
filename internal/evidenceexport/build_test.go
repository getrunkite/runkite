package evidenceexport

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
)

func fixture(sources int, version int64) Input {
	started := time.Date(2026, 12, 5, 12, 0, 0, 123456789, time.UTC)
	summary := &investigation.Summary{SchemaVersion: 1, EvaluatedAt: started, TenantID: "acme", Subject: investigation.Subject{Kind: investigation.PendingActions, ID: "pending-v2-fixture"}, Ownership: "managed", Operation: investigation.Operation{AgentID: "agent", Connector: "files", Tool: "write", RunID: "run", Generation: "2", ArgsDigest: strings.Repeat("a", 64)}, Attempts: []investigation.Attempt{}, OriginalRun: investigation.OriginalRun{State: "matched", AttemptState: "current", Recovery: "absent"}, NextStep: investigation.NextStep{Owner: "operator", Code: "inspect_recorded_attempts"}, Coverage: investigation.Coverage{Approval: "not_applicable", Attempts: "complete", OriginalRun: "complete", CurrentPolicy: "complete", CurrentTarget: "complete", CurrentTool: "not_checked", CandidateLimit: MaxCandidates, AttemptLimit: MaxSources}, Limitations: []string{"read_only_no_execution_authority"}}
	in := Input{ExportID: uuid.NewString(), StartedAt: started, CompletedAt: started.Add(time.Millisecond), Summary: summary, Sources: []SourceInput{}}
	for i := 0; i < sources; i++ {
		id := uuid.NewString()
		summary.Attempts = append(summary.Attempts, investigation.Attempt{ActionID: id, Version: strconv.FormatInt(version, 10), Generation: "2", RecordedState: models.ConnectorActionOutcomeUnknown, EvidenceState: models.ConnectorActionOutcomeUnknown, CreatedAt: started.Add(-time.Minute), UpdatedAt: started.Add(-time.Second), OriginalRun: summary.OriginalRun, NextStep: summary.NextStep})
		source := SourceInput{ActionID: id, State: "complete", Version: version, Events: []*models.ConnectorActionEvent{}}
		for sequence := int64(1); sequence <= version && sequence <= PerActionEvents+1; sequence++ {
			kind, state := "observation", models.ConnectorActionOutcomeUnknown
			if sequence == 1 {
				kind, state = "received", models.ConnectorActionReceived
			}
			source.Events = append(source.Events, &models.ConnectorActionEvent{ActionID: id, TenantID: "acme", Sequence: sequence, Kind: kind, ObservedAt: started.Add(-time.Second), State: state})
		}
		in.Sources = append(in.Sources, source)
	}
	summary.Coverage.AttemptsReturned = len(summary.Attempts)
	return in
}

type decodedBundle struct {
	types    []string
	sources  []SourceRecord
	events   []Event
	terminal Terminal
	prefix   []byte
}

func decode(t *testing.T, bundle *Bundle) decodedBundle {
	t.Helper()
	if len(bundle.Bytes) > MaxBytes || len(bundle.Bytes) == 0 || bundle.Bytes[len(bundle.Bytes)-1] != '\n' || bytes.Contains(bundle.Bytes, []byte("\r\n")) {
		t.Fatal("invalid NDJSON framing or byte cap")
	}
	lines := bytes.Split(bundle.Bytes[:len(bundle.Bytes)-1], []byte("\n"))
	out := decodedBundle{}
	for i, line := range lines {
		var tag struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &tag) != nil {
			t.Fatal("invalid record JSON")
		}
		out.types = append(out.types, tag.Type)
		switch tag.Type {
		case "manifest":
			if i != 0 {
				t.Fatal("manifest out of order")
			}
		case "investigation":
			if i != 1 {
				t.Fatal("investigation out of order")
			}
		case "source":
			var source SourceRecord
			if json.Unmarshal(line, &source) != nil {
				t.Fatal("source decode")
			}
			out.sources = append(out.sources, source)
		case "event":
			var event EventRecord
			if json.Unmarshal(line, &event) != nil {
				t.Fatal("event decode")
			}
			out.events = append(out.events, event.Event)
		case "completeness":
			if i != len(lines)-1 {
				t.Fatal("terminal was not last")
			}
			if json.Unmarshal(line, &out.terminal) != nil {
				t.Fatal("terminal decode")
			}
			out.prefix = bytes.Join(lines[:i], []byte("\n"))
			out.prefix = append(out.prefix, '\n')
		default:
			t.Fatalf("unexpected record %q", tag.Type)
		}
	}
	if len(out.prefix) == 0 || out.terminal.Type != "completeness" {
		t.Fatal("missing terminal")
	}
	digest := sha256.Sum256(out.prefix)
	if out.terminal.PrefixSHA256 != hex.EncodeToString(digest[:]) || out.terminal.PrefixBytes != len(out.prefix) || out.terminal.RecordsBeforeTerminal != len(lines)-1 || out.terminal.EventsReturned != len(out.events) || out.terminal.SourcesDeclared != len(out.sources) || out.terminal.HistoryComplete {
		t.Fatal("terminal did not bind the exact collection bytes and counters")
	}
	if out.terminal.CollectionComplete != (len(out.terminal.ReasonCodes) == 0) {
		t.Fatal("partial collection looked complete")
	}
	return out
}
func has(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
func built(t *testing.T, in Input) (*Bundle, decodedBundle) {
	t.Helper()
	b, err := Build(in)
	if err != nil {
		t.Fatal(err)
	}
	return b, decode(t, b)
}

func TestCompleteCollectionBindsExactUTF8PrefixAndScope(t *testing.T) {
	in := fixture(2, 4)
	in.Summary.TenantID = "租户"
	for _, s := range in.Sources {
		for _, e := range s.Events {
			e.TenantID = in.Summary.TenantID
		}
	}
	bundle, out := built(t, in)
	if !out.terminal.CollectionComplete || out.terminal.HistoryComplete || out.terminal.SourcesComplete != 2 || out.terminal.EventsReturned != 8 || out.terminal.TenantID != "租户" || out.terminal.ExportID != in.ExportID {
		t.Fatalf("incorrect scoped completeness: %+v", out.terminal)
	}
	if bundle.Terminal.PrefixBytes != out.terminal.PrefixBytes {
		t.Fatal("returned and encoded terminal differ")
	}
	if len(out.prefix) == utf8.RuneCount(out.prefix) {
		t.Fatal("fixture failed to exercise UTF-8 byte accounting")
	}
	firstTerminalByte := len(out.prefix)
	if bytes.Contains(bundle.Bytes[:firstTerminalByte], []byte(`"type":"completeness"`)) {
		t.Fatal("terminal digest became recursive")
	}
}

func TestEqualEventTimestampsUsePerActionSequenceWithoutGlobalSort(t *testing.T) {
	in := fixture(2, 4)
	in.Sources[0], in.Sources[1] = in.Sources[1], in.Sources[0]
	_, out := built(t, in)
	for i, event := range out.events {
		source := i / 4
		if event.ActionID != in.Summary.Attempts[source].ActionID || event.Sequence != strconv.Itoa(i%4+1) {
			t.Fatal("input list or equal timestamps replaced declared source/sequence ordering")
		}
	}
}

func TestEventProjectionExcludesFreeTextIdentitiesAndUnknownReferences(t *testing.T) {
	in := fixture(1, 2)
	event := in.Sources[0].Events[1]
	event.Observer = "sensitive-observer"
	event.MutationID = "sensitive-mutation"
	event.ReasonCode = "sensitive-reason"
	event.RuleID = "sensitive-rule"
	event.BreakGlassID = "sensitive-break-glass"
	event.VaultIssueRequestID = "sensitive-vault"
	event.ResponseDigest = "sensitive-response-digest"
	event.PendingActionID = "sensitive-unknown-approval"
	event.DispatchID = "sensitive-unknown-dispatch"
	bundle, out := built(t, in)
	if bytes.Contains(bundle.Bytes, []byte("sensitive-")) || out.events[1].PendingActionID != nil || out.events[1].DispatchID != nil {
		t.Fatal("event projection leaked omitted metadata or unbound references")
	}
	in.Summary.Approval = &investigation.Approval{ID: "pending-v2-bound", Applicability: investigation.Applicability{State: "recorded_bindings_match", ReasonCodes: []string{}}}
	dispatch := "bound-dispatch"
	in.Summary.Attempts[0].DispatchID = &dispatch
	event.PendingActionID = in.Summary.Approval.ID
	event.DispatchID = dispatch
	_, out = built(t, in)
	if out.events[1].PendingActionID == nil || *out.events[1].PendingActionID != "pending-v2-bound" || out.events[1].DispatchID == nil || *out.events[1].DispatchID != dispatch {
		t.Fatal("bound metadata references lost")
	}
}

func TestIndependentUnavailableChangedAndMissingSourcesNeverLookComplete(t *testing.T) {
	for _, state := range []string{"not_found", "unavailable", "changed", "unsupported", "not_collected", "unknown-secret-state"} {
		t.Run(state, func(t *testing.T) {
			in := fixture(1, 4)
			in.Sources[0].State = state
			bundle, out := built(t, in)
			if out.terminal.CollectionComplete || len(out.events) != 0 || out.sources[0].EventsReturned != 0 || out.sources[0].RowsRead != 4 || bytes.Contains(bundle.Bytes, []byte("unknown-secret-state")) {
				t.Fatal("unavailable or changed source leaked events or looked complete")
			}
		})
	}
	in := fixture(1, 4)
	in.Sources = nil
	_, out := built(t, in)
	if out.sources[0].State != "not_collected" || !has(out.terminal.ReasonCodes, ReasonSourceNotCollected) {
		t.Fatal("missing input source hidden")
	}
}

func TestSourceVersionMismatchSuppressesAllEvents(t *testing.T) {
	in := fixture(1, 4)
	in.Sources[0].Version = 5
	_, out := built(t, in)
	if len(out.events) != 0 || out.sources[0].State != "changed" || out.sources[0].CapturedVersion != "4" || !has(out.terminal.ReasonCodes, ReasonSourceVersionMismatch) {
		t.Fatal("newer source substituted for captured action prefix")
	}
}

func TestGapDuplicateForeignAndMalformedEventsStayPartialAndRedacted(t *testing.T) {
	for _, mode := range []string{"gap", "duplicate", "foreign-tenant", "foreign-action", "unknown-kind", "unknown-state", "unknown-decision", "unknown-authority", "invalid-status", "invalid-time", "nil"} {
		t.Run(mode, func(t *testing.T) {
			in := fixture(1, 4)
			event := in.Sources[0].Events[1]
			switch mode {
			case "gap":
				in.Sources[0].Events = append(in.Sources[0].Events[:1], in.Sources[0].Events[2:]...)
			case "duplicate":
				event.Sequence = 1
			case "foreign-tenant":
				event.TenantID = "sensitive-foreign"
			case "foreign-action":
				event.ActionID = "sensitive-foreign"
			case "unknown-kind":
				event.Kind = "sensitive-unknown-kind"
			case "unknown-state":
				event.State = "sensitive-unknown-state"
			case "unknown-decision":
				event.Decision = "sensitive-unknown-decision"
			case "unknown-authority":
				event.AuthorizationSource = "sensitive-unknown-authority"
			case "invalid-status":
				value := 999
				event.HTTPStatus = &value
			case "invalid-time":
				event.ObservedAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			case "nil":
				in.Sources[0].Events[1] = nil
			}
			bundle, out := built(t, in)
			if out.terminal.CollectionComplete || out.sources[0].State != "partial" || len(out.events) >= 4 || bytes.Contains(bundle.Bytes, []byte("sensitive-")) {
				t.Fatal("invalid event made a complete or unredacted collection")
			}
			var last int64
			for _, event := range out.events {
				sequence, _ := strconv.ParseInt(event.Sequence, 10, 64)
				if sequence <= last || sequence > 4 {
					t.Fatal("event sequence not strictly ascending within captured version")
				}
				last = sequence
			}
		})
	}
}

func TestWindowBoundaryAndLateObservationCannotBecomeComplete(t *testing.T) {
	for _, delta := range []time.Duration{0, time.Nanosecond} {
		t.Run(delta.String(), func(t *testing.T) {
			in := fixture(1, 4)
			in.Sources[0].Events[3].ObservedAt = in.StartedAt.Add(delta)
			_, out := built(t, in)
			if len(out.events) != 3 || out.terminal.CollectionComplete || !has(out.terminal.ReasonCodes, ReasonEventOutsideWindow) {
				t.Fatal("exclusive upper window silently included late event")
			}
		})
	}
}

func TestPerActionAndGlobalEventCapsRemainExplicit(t *testing.T) {
	in := fixture(1, 201)
	_, out := built(t, in)
	if len(out.events) != 200 || out.sources[0].RowsRead != 201 || !has(out.terminal.ReasonCodes, ReasonEventLimit) || out.terminal.CollectionComplete {
		t.Fatal("per-source cap hidden")
	}
	in = fixture(6, 200)
	_, out = built(t, in)
	if len(out.events) != 1000 || out.terminal.SourcesDeclared != 6 || out.sources[5].State != "partial" || out.sources[5].EventsReturned != 0 || !has(out.sources[5].ReasonCodes, ReasonEventLimit) {
		t.Fatal("global cap hidden or rows lost source record")
	}
	in = fixture(6, 200)
	in.Sources[5].State = "not_collected"
	in.Sources[5].Events = nil
	_, out = built(t, in)
	if !has(out.sources[5].ReasonCodes, ReasonEventLimit) || !has(out.sources[5].ReasonCodes, ReasonSourceNotCollected) {
		t.Fatal("collector's exhausted global budget did not identify cap")
	}
}

func TestByteCapRetainsEverySourceAndValidTerminal(t *testing.T) {
	in := fixture(2, 200)
	bundle, err := build(in, 16<<10)
	if err != nil {
		t.Fatal(err)
	}
	out := decode(t, bundle)
	if len(bundle.Bytes) > 16<<10 || out.terminal.SourcesDeclared != 2 || len(out.events) == 0 || len(out.events) >= 400 || out.terminal.CollectionComplete || !has(out.terminal.ReasonCodes, ReasonByteLimit) {
		t.Fatal("byte cap truncated terminal or source list")
	}
	for _, source := range out.sources {
		if source.EventsReturned == 0 && (source.FirstSequence != nil || source.LastSequence != nil) {
			t.Fatal("empty source invented sequence bounds")
		}
	}
}

func TestSourceDuplicatesUnexpectedAndOversizedSetsCannotBeSilentlyIgnored(t *testing.T) {
	in := fixture(1, 4)
	in.Sources = append(in.Sources, in.Sources[0])
	_, out := built(t, in)
	if out.sources[0].State != "partial" || len(out.events) != 0 || !has(out.terminal.ReasonCodes, ReasonDuplicateSource) {
		t.Fatal("duplicate source made arbitrary first input authoritative")
	}
	in = fixture(1, 4)
	in.Sources = append(in.Sources, SourceInput{ActionID: "sensitive-foreign-source", State: "complete"})
	bundle, out := built(t, in)
	if !has(out.terminal.ReasonCodes, ReasonUnexpectedSource) || bytes.Contains(bundle.Bytes, []byte("sensitive-foreign-source")) {
		t.Fatal("unexpected source leaked or silently disappeared")
	}
	in = fixture(0, 0)
	in.Sources = make([]SourceInput, 21)
	_, out = built(t, in)
	if !has(out.terminal.ReasonCodes, ReasonSourceLimit) || out.terminal.CollectionComplete {
		t.Fatal("oversized input source list looked complete")
	}
}

func TestExistingInvestigationPartialAndDeadlineAreNotBusinessSuccess(t *testing.T) {
	for _, state := range []string{"partial", "not_found", "unavailable", "unsupported"} {
		in := fixture(1, 4)
		in.Summary.Coverage.OriginalRun = state
		_, out := built(t, in)
		if !has(out.terminal.ReasonCodes, ReasonInvestigationPartial) || out.terminal.CollectionComplete {
			t.Fatalf("missing original run %s became complete", state)
		}
	}
	in := fixture(0, 0)
	in.Summary.Ownership = "app_owned"
	in.Summary.Coverage.Attempts = "not_applicable"
	in.Summary.Coverage.OriginalRun = "not_applicable"
	in.Summary.Coverage.CurrentTarget = "not_applicable"
	_, out := built(t, in)
	if !out.terminal.CollectionComplete || out.terminal.HistoryComplete {
		t.Fatal("planned app-owned omissions invented missing source or complete history")
	}
	in.CompletedAt = in.StartedAt.Add(5*time.Second + time.Nanosecond)
	_, out = built(t, in)
	if !has(out.terminal.ReasonCodes, ReasonCollectionDeadline) || out.terminal.CollectionComplete {
		t.Fatal("expired collection called complete")
	}
}

func TestLargeSequencesAndSignedResponseCodesStayExactStrings(t *testing.T) {
	in := fixture(1, 1)
	in.Summary.Attempts[0].Version = strconv.FormatInt(math.MaxInt64, 10)
	in.Sources[0].Version = math.MaxInt64
	raw := in.Sources[0].Events[0]
	raw.Sequence = math.MaxInt64
	raw.Kind = "observation_missing"
	raw.State = models.ConnectorActionOutcomeUnknown
	code := int64(math.MinInt64)
	raw.RPCErrorCode = &code
	_, out := built(t, in)
	if len(out.events) != 1 || out.events[0].Sequence != "9223372036854775807" || out.events[0].RPCErrorCode == nil || *out.events[0].RPCErrorCode != "-9223372036854775808" || out.events[0].Kind != "observation_missing" || out.sources[0].CapturedVersion != "9223372036854775807" || out.terminal.CollectionComplete {
		t.Fatal("exact int64 or reconciler observation semantics lost")
	}
}

func TestInputAndOutputHaveNoSharedMutableProjection(t *testing.T) {
	in := fixture(1, 4)
	before, _ := json.Marshal(in)
	bundle, _ := built(t, in)
	after, _ := json.Marshal(in)
	if !bytes.Equal(before, after) {
		t.Fatal("builder mutated input observations")
	}
	original := append([]byte(nil), bundle.Bytes...)
	in.Summary.TenantID = "changed"
	in.Sources[0].Events[0].ActionID = "changed"
	in.Summary.Attempts[0].Version = "99"
	if !bytes.Equal(original, bundle.Bytes) || bundle.Terminal.TenantID != "acme" {
		t.Fatal("output shares mutable input state")
	}
}

func TestInvalidScopeAndUnsupportedSummaryNeverProduceDownload(t *testing.T) {
	for _, mode := range []string{"nil-summary", "empty-id", "zero-id", "uppercase-id", "reverse-time", "zero-time", "future-summary", "old-summary", "bad-tenant", "bad-kind", "bad-subject", "duplicate-attempt", "oversized-attempts", "invalid-version", "wrong-counter", "oversized-summary"} {
		t.Run(mode, func(t *testing.T) {
			in := fixture(1, 4)
			switch mode {
			case "nil-summary":
				in.Summary = nil
			case "empty-id":
				in.ExportID = ""
			case "zero-id":
				in.ExportID = uuid.Nil.String()
			case "uppercase-id":
				in.ExportID = strings.ToUpper("2c450eea-75e2-44b9-b4ac-afd5a87d259b")
			case "reverse-time":
				in.CompletedAt = in.StartedAt.Add(-time.Second)
			case "zero-time":
				in.StartedAt = time.Time{}
			case "future-summary":
				in.Summary.EvaluatedAt = in.CompletedAt.Add(time.Nanosecond)
			case "old-summary":
				in.Summary.EvaluatedAt = in.StartedAt.Add(-time.Nanosecond)
			case "bad-tenant":
				in.Summary.TenantID = "acme\n"
			case "bad-kind":
				in.Summary.Subject.Kind = "credentials"
			case "bad-subject":
				in.Summary.Subject.ID = "../foreign"
			case "duplicate-attempt":
				in.Summary.Attempts = append(in.Summary.Attempts, in.Summary.Attempts[0])
				in.Summary.Coverage.AttemptsReturned = 2
			case "oversized-attempts":
				in = fixture(21, 1)
			case "invalid-version":
				in.Summary.Attempts[0].Version = "01"
			case "wrong-counter":
				in.Summary.Coverage.AttemptsReturned = 0
			case "oversized-summary":
				in.Summary.Operation.Tool = strings.Repeat("x", summaryLimit)
			}
			if bundle, err := Build(in); err == nil || bundle != nil {
				t.Fatal("unsafe observations produced download")
			}
		})
	}
}

func TestDiscardedChangedSourceRetainsKnownReadWork(t *testing.T) {
	in := fixture(1, 4)
	in.Sources[0].State = "changed"
	in.Sources[0].RowsRead = 201
	in.Sources[0].Events = nil
	_, out := built(t, in)
	if out.sources[0].RowsRead != 201 || out.sources[0].EventsReturned != 0 || len(out.events) != 0 || out.terminal.CollectionComplete {
		t.Fatal("discarded unsafe rows hid known collection work or leaked events")
	}
	in.Sources[0].RowsRead = 10000
	_, out = built(t, in)
	if out.sources[0].RowsRead != 201 || !has(out.sources[0].ReasonCodes, ReasonEventLimit) {
		t.Fatal("overproducing source exceeded reported read cap without limitation")
	}
}
