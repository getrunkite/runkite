// Package evidenceexport builds a bounded, read-only NDJSON collection from
// already authorized investigation observations. It performs no source reads.
package evidenceexport

import (
	"time"

	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
)

const (
	MaxBytes        = 1 << 20
	MaxEvents       = 1000
	PerActionEvents = 200
	MaxSources      = 20
	MaxCandidates   = 100
	DeadlineSeconds = 5
	Ordering        = "investigation_attempt_order_then_sequence_asc"
)

// SourceInput contains an independently collected action prefix. The caller
// must revalidate the full parent binding before and after reading its events.
type SourceInput struct {
	ActionID string
	State    string
	Version  int64
	// RowsRead retains the known returned-row count when unsafe events are discarded.
	RowsRead int
	Events   []*models.ConnectorActionEvent
}

type Input struct {
	ExportID    string
	StartedAt   time.Time
	CompletedAt time.Time
	Summary     *investigation.Summary
	Sources     []SourceInput
}

type Limits struct {
	MaxBytes        int `json:"max_bytes"`
	MaxEvents       int `json:"max_events"`
	PerActionEvents int `json:"per_action_events"`
	MaxSources      int `json:"max_sources"`
	MaxCandidates   int `json:"max_candidates"`
	DeadlineSeconds int `json:"deadline_seconds"`
}

type Manifest struct {
	Type            string                `json:"type"`
	SchemaVersion   int                   `json:"schema_version"`
	ExportID        string                `json:"export_id"`
	TenantID        string                `json:"tenant_id"`
	Subject         investigation.Subject `json:"subject"`
	StartedAt       time.Time             `json:"started_at"`
	WindowStart     *time.Time            `json:"window_start"`
	WindowEnd       time.Time             `json:"window_end"`
	Limits          Limits                `json:"limits"`
	Ordering        string                `json:"ordering"`
	CursorSupported bool                  `json:"cursor_supported"`
	OmittedSources  []string              `json:"omitted_sources"`
}

type InvestigationRecord struct {
	Type     string                 `json:"type"`
	ExportID string                 `json:"export_id"`
	Summary  *investigation.Summary `json:"summary"`
}

type SourceRecord struct {
	Type            string   `json:"type"`
	ExportID        string   `json:"export_id"`
	ActionID        string   `json:"action_id"`
	CapturedVersion string   `json:"captured_version"`
	State           string   `json:"state"`
	RowsRead        int      `json:"rows_read"`
	EventsReturned  int      `json:"events_returned"`
	FirstSequence   *string  `json:"first_sequence"`
	LastSequence    *string  `json:"last_sequence"`
	ReasonCodes     []string `json:"reason_codes"`
}

// Event is an explicit field allowlist. It omits storage mutation identities,
// observer text, identities, reasons, rule text, credential references and data.
type Event struct {
	ActionID            string    `json:"action_id"`
	Sequence            string    `json:"sequence"`
	Kind                string    `json:"kind"`
	ObservedAt          time.Time `json:"observed_at"`
	State               string    `json:"state"`
	Decision            *string   `json:"decision"`
	AuthorizationSource *string   `json:"authorization_source"`
	PendingActionID     *string   `json:"pending_action_id"`
	DispatchID          *string   `json:"dispatch_id"`
	ResponseKind        *string   `json:"response_kind"`
	HTTPStatus          *int      `json:"http_status"`
	RPCErrorCode        *string   `json:"rpc_error_code"`
}

type EventRecord struct {
	Type     string `json:"type"`
	ExportID string `json:"export_id"`
	Event    Event  `json:"event"`
}

// Terminal authenticates neither the source nor a business effect. Its digest
// covers exact UTF-8 prefix bytes including newlines, excluding this last line.
type Terminal struct {
	Type                  string                `json:"type"`
	SchemaVersion         int                   `json:"schema_version"`
	ExportID              string                `json:"export_id"`
	TenantID              string                `json:"tenant_id"`
	Subject               investigation.Subject `json:"subject"`
	CompletedAt           time.Time             `json:"completed_at"`
	CollectionComplete    bool                  `json:"collection_complete"`
	HistoryComplete       bool                  `json:"history_complete"`
	SourcesDeclared       int                   `json:"sources_declared"`
	SourcesComplete       int                   `json:"sources_complete"`
	EventsReturned        int                   `json:"events_returned"`
	RecordsBeforeTerminal int                   `json:"records_before_terminal"`
	PrefixBytes           int                   `json:"prefix_bytes"`
	PrefixSHA256          string                `json:"prefix_sha256"`
	ReasonCodes           []string              `json:"reason_codes"`
}

type Bundle struct {
	Bytes    []byte
	Terminal Terminal
}
