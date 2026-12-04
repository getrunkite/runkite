package policy

import (
	"encoding/json"
	"errors"
)

var (
	ErrPreviewInvalid     = errors.New("invalid policy preview")
	ErrPreviewUnavailable = errors.New("policy preview source unavailable")
	ErrPreviewConflict    = errors.New("policy preview source changed")
)

const (
	MaxPreviewBytes = 1 << 20
	maxPreviewDepth = 32
	maxPreviewCases = 256
	maxPreviewRules = 256
	maxPreviewArgs  = 64 << 10
)

// PreviewOverlaySet is a full replacement pair, not a patch or publication.
type PreviewOverlaySet struct {
	Grants        []Grant             `json:"grants"`
	MandatoryHITL []MandatoryHITLRule `json:"mandatory_hitl"`
}

// PreviewSource exposes only the bounded active overlay pair and its identities.
// The independent private bundle preserves the configured baseline, predicates
// and declared remote contract without exposing its URL or signing secret.
type PreviewSource struct {
	SchemaVersion        int                       `json:"schema_version"`
	SourceDigest         string                    `json:"source_digest"`
	PolicyRevision       string                    `json:"policy_revision"`
	OverlayDigest        string                    `json:"overlay_digest"`
	Overlays             PreviewOverlaySet         `json:"overlays"`
	RemotePolicy         bool                      `json:"remote_policy"`
	RemotePolicyRevision string                    `json:"remote_policy_revision,omitempty"`
	OverlayAuthority     *OverlayAuthoritySnapshot `json:"overlay_authority,omitempty"`
	bundle               *previewBundle
}

type PreviewRequest struct {
	SchemaVersion          int               `json:"schema_version"`
	ExpectedSourceDigest   string            `json:"expected_source_digest"`
	ExpectedPolicyRevision string            `json:"expected_policy_revision"`
	Candidate              PreviewOverlaySet `json:"candidate"`
	Cases                  []PreviewCase     `json:"cases"`
}

type PreviewCase struct {
	ID              string                `json:"id"`
	Input           PreviewInput          `json:"input"`
	BaselineRemote  *PreviewRemoteFixture `json:"baseline_remote,omitempty"`
	CandidateRemote *PreviewRemoteFixture `json:"candidate_remote,omitempty"`
}

// PreviewInput contains declared fixture identities, never an authenticated run
// assignment. Argument numbers retain their exact JSON representation.
type PreviewInput struct {
	Stage     string          `json:"stage"`
	TenantID  string          `json:"tenant_id"`
	Principal string          `json:"principal"`
	AgentID   string          `json:"agent_id"`
	Connector string          `json:"connector,omitempty"`
	Tool      string          `json:"tool,omitempty"`
	Args      json.RawMessage `json:"args,omitempty"`
}

// A remote fixture is an assumption for one side and case. It is not evidence
// that a live PDP would return the same answer, or that its service is reachable.
type PreviewRemoteFixture struct {
	ContractRevision string `json:"contract_revision"`
	Effect           string `json:"effect"`
	ReasonCode       string `json:"reason_code,omitempty"`
	RuleID           string `json:"rule_id,omitempty"`
}

type PreviewReport struct {
	SchemaVersion            int                       `json:"schema_version"`
	PreviewOnly              bool                      `json:"preview_only"`
	Applied                  bool                      `json:"applied"`
	AuthorizesExecution      bool                      `json:"authorizes_execution"`
	EvaluationScope          string                    `json:"evaluation_scope"`
	OmittedLiveGates         []string                  `json:"omitted_live_gates"`
	SourceDigest             string                    `json:"source_digest"`
	BaselinePolicyRevision   string                    `json:"baseline_policy_revision"`
	BaselineOverlayAuthority *OverlayAuthoritySnapshot `json:"baseline_overlay_authority,omitempty"`
	CandidatePolicyRevision  string                    `json:"candidate_policy_revision"`
	CandidateRevisionScope   string                    `json:"candidate_revision_scope"`
	BaselineOverlayDigest    string                    `json:"baseline_overlay_digest"`
	CandidateOverlayDigest   string                    `json:"candidate_overlay_digest"`
	Diff                     PreviewDiff               `json:"diff"`
	Cases                    []PreviewCaseResult       `json:"cases"`
}

// PreviewDiff is a bounded exact-content diff. Lists identify overlay rows,
// not an exhaustive security-impact analysis across unprovided inputs.
type PreviewDiff struct {
	Grants        PreviewRowDiff `json:"grants"`
	MandatoryHITL PreviewRowDiff `json:"mandatory_hitl"`
}

type PreviewRowDiff struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

type PreviewCaseResult struct {
	ID        string         `json:"id"`
	Baseline  PreviewOutcome `json:"baseline"`
	Candidate PreviewOutcome `json:"candidate"`
}

type PreviewOutcome struct {
	Status        string `json:"status"`
	Effect        string `json:"effect,omitempty"`
	ReasonCode    string `json:"reason_code,omitempty"`
	RuleID        string `json:"rule_id,omitempty"`
	RemoteFixture bool   `json:"remote_fixture"`
}
