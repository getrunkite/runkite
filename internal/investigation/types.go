// Package investigation projects bounded, non-executable operation evidence.
// It performs no reads, policy evaluations, provider requests or mutations.
package investigation

import (
	"time"

	"github.com/getrunkite/runkite/internal/models"
)

const (
	PendingActions   = "pending-actions"
	ConnectorActions = "connector-actions"
	CandidateLimit   = 100
	AttemptLimit     = 20
)

// ReadState records an independent source observation. Missing is distinct
// from an unavailable source and never proves that an operation did not occur.
type ReadState string

const (
	ReadComplete      ReadState = "complete"
	ReadMissing       ReadState = "not_found"
	ReadUnavailable   ReadState = "unavailable"
	ReadUnsupported   ReadState = "unsupported"
	ReadNotApplicable ReadState = "not_applicable"
	ReadNotChecked    ReadState = "not_checked"
)

// PolicySnapshot is local configuration evidence, never a new policy decision.
type PolicySnapshot struct {
	State             ReadState
	Enabled           bool
	Revision          string
	RequiredApprovals int
	ExcludeRequester  bool
}

// TargetSnapshot contains only a locally computed registered target digest.
type TargetSnapshot struct {
	State    ReadState
	Revision string
}

// Input contains observations already acquired under the caller's tenant scope.
// Build validates each join again and copies only the output allowlist.
type Input struct {
	Now                 time.Time
	TenantID            string
	Kind                string
	ID                  string
	Pending             *models.PendingAction
	PendingState        ReadState
	AnchorAction        *models.ConnectorAction
	RelatedActions      []*models.ConnectorAction
	ActionsState        ReadState
	CandidatesTruncated bool
	Run                 *models.Run
	RunState            ReadState
	Policy              PolicySnapshot
	Target              TargetSnapshot
}

type Subject struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type Operation struct {
	AgentID          string  `json:"agent_id"`
	Connector        string  `json:"connector"`
	Tool             string  `json:"tool"`
	RunID            string  `json:"run_id"`
	RunIncarnationID *string `json:"run_incarnation_id"`
	Generation       string  `json:"generation"`
	ArgsDigest       string  `json:"args_digest"`
	PolicyRevision   *string `json:"policy_revision"`
	TargetRevision   *string `json:"target_revision"`
	ToolRevision     *string `json:"tool_revision"`
}

type Applicability struct {
	State       string   `json:"state"`
	ReasonCodes []string `json:"reason_codes"`
}

type Approval struct {
	ID                string        `json:"id"`
	RecordedStatus    string        `json:"recorded_status"`
	EffectiveStatus   string        `json:"effective_status"`
	RequiredApprovals int           `json:"required_approvals"`
	ApprovalCount     int           `json:"approval_count"`
	ExcludeRequester  bool          `json:"exclude_requester"`
	CreatedAt         time.Time     `json:"created_at"`
	UpdatedAt         time.Time     `json:"updated_at"`
	ExpiresAt         *time.Time    `json:"expires_at"`
	Expiry            string        `json:"expiry"`
	Applicability     Applicability `json:"applicability"`
}

type OriginalRun struct {
	State             string  `json:"state"`
	Status            *string `json:"status"`
	CurrentGeneration *string `json:"current_generation"`
	AttemptState      string  `json:"attempt_state"`
	Recovery          string  `json:"recovery"`
}

type NextStep struct {
	Owner string `json:"owner"`
	Code  string `json:"code"`
}

type Attempt struct {
	ActionID      string      `json:"action_id"`
	Version       string      `json:"version"`
	Generation    string      `json:"generation"`
	RecordedState string      `json:"recorded_state"`
	EvidenceState string      `json:"evidence_state"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
	DispatchID    *string     `json:"dispatch_id"`
	ResponseKind  *string     `json:"response_kind"`
	HTTPStatus    *int        `json:"http_status"`
	RPCErrorCode  *string     `json:"rpc_error_code"`
	OriginalRun   OriginalRun `json:"original_run"`
	NextStep      NextStep    `json:"next_step"`
}

type Coverage struct {
	Approval           string `json:"approval"`
	Attempts           string `json:"attempts"`
	OriginalRun        string `json:"original_run"`
	CurrentPolicy      string `json:"current_policy"`
	CurrentTarget      string `json:"current_target"`
	CurrentTool        string `json:"current_tool"`
	CandidateLimit     int    `json:"candidate_limit"`
	CandidatesObserved int    `json:"candidates_observed"`
	AttemptLimit       int    `json:"attempt_limit"`
	AttemptsReturned   int    `json:"attempts_returned"`
}

type Summary struct {
	SchemaVersion int         `json:"schema_version"`
	EvaluatedAt   time.Time   `json:"evaluated_at"`
	TenantID      string      `json:"tenant_id"`
	Subject       Subject     `json:"subject"`
	Ownership     string      `json:"ownership"`
	Operation     Operation   `json:"operation"`
	Approval      *Approval   `json:"approval"`
	Attempts      []Attempt   `json:"attempts"`
	OriginalRun   OriginalRun `json:"original_run"`
	NextStep      NextStep    `json:"next_step"`
	Coverage      Coverage    `json:"coverage"`
	Limitations   []string    `json:"limitations"`
}
