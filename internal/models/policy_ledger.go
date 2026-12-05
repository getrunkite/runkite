package models

import "time"

const (
	MaxPolicyCommitBytes  = 1 << 20
	MaxPolicyArchiveBytes = 1 << 20 // combined before/after content; legacy oversize is metadata-only
	MaxPolicyCommitRows   = 256
)

// PolicyPublicationHead describes a durable SQL commit. A checked engine may
// bind it into runtime identity; a storage read alone proves no application.
type PolicyPublicationHead struct {
	LineageID       string
	Generation      int64
	PublicationID   string
	ContentDigest   string
	RowsFingerprint string
	CommittedAt     time.Time
}

type PolicyGrantContent struct {
	ID        string            `json:"id"`
	TenantID  string            `json:"tenant_id"`
	AgentID   string            `json:"agent_id"`
	Connector string            `json:"connector"`
	Tools     *PolicyToolFilter `json:"tools,omitempty"`
}

type PolicyHITLContent struct {
	ID        string   `json:"id"`
	TenantID  string   `json:"tenant_id"`
	AgentID   string   `json:"agent_id,omitempty"`
	Connector string   `json:"connector"`
	Tools     []string `json:"tools,omitempty"`
}

type PolicyOverlayContent struct {
	Grants        []PolicyGrantContent `json:"grants"`
	MandatoryHITL []PolicyHITLContent  `json:"mandatory_hitl"`
}

// Actor is supplied through trusted context, never a publication request body.
// Unknown direct/internal writers have no invented identity or verified flag.
type PolicyPublicationActor struct {
	Identity string
	Verified bool
	Source   string
}

type PolicyOverlayArchive struct {
	Content            *PolicyOverlayContent
	MetadataOnly       bool
	ByteLength         int64
	GrantCount         int
	MandatoryHITLCount int
	ContentDigest      string
	RowsFingerprint    string
}

// PolicyPublicationBinding records public publication intent separately from
// execution authority. The server supplies it after validating its source.
// An omitted binding preserves legacy/internal operation replay identities.
type PolicyPublicationBinding struct {
	SourceDigest         string `json:"source_digest"`
	PolicyRevision       string `json:"policy_revision"`
	IntentDigest         string `json:"intent_digest"`
	RestorePublicationID string `json:"restore_publication_id,omitempty"`
}

type PolicyPublicationSummary struct {
	Head                 PolicyPublicationHead
	ParentPublicationID  string
	OperationID          string
	RequestDigest        string
	Kind                 string
	Actor                PolicyPublicationActor
	Reason               string
	SnapshotMetadataOnly bool
	SnapshotReason       string
	PublicationBinding   *PolicyPublicationBinding `json:",omitempty"`
}

type PolicyPublication struct {
	PolicyPublicationSummary
	Before *PolicyOverlayArchive
	After  *PolicyOverlayArchive
}

type PolicyPublicationPage struct {
	State                PolicyPublicationState
	LineageID            string
	UpperGeneration      int64
	Items                []PolicyPublicationSummary
	HasMore              bool
	NextBeforeGeneration *int64
}

type PolicyCommitReceipt struct {
	Head     PolicyPublicationHead
	Replayed bool
}

type PolicyPublicationState struct {
	Head                   *PolicyPublicationHead
	CurrentRowsFingerprint string
	Drift                  bool
}
