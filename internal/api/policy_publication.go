package api

import (
	"encoding/json"
	"time"

	"github.com/getrunkite/runkite/internal/policy"
)

const policyPublicationSource = "conditional_sql_policy_publication"

type policyPublicationExpected struct {
	Head            *policyHistoryHead `json:"head"`
	RowsFingerprint string             `json:"rows_fingerprint"`
}

type policyPublicationSourceResponse struct {
	SchemaVersion            int                          `json:"schema_version"`
	Source                   string                       `json:"source"`
	InstanceID               string                       `json:"instance_id"`
	SampledAt                time.Time                    `json:"sampled_at"`
	AuthorizesExecution      bool                         `json:"authorizes_execution"`
	Expected                 policyPublicationExpected    `json:"expected"`
	PreviewSource            *policyPreviewSourceResponse `json:"preview_source"`
	Candidate                policy.PreviewOverlaySet     `json:"candidate"`
	RestoreFromPublicationID *string                      `json:"restore_from_publication_id"`
}

type policyPublicationRequest struct {
	SchemaVersion            int                       `json:"schema_version"`
	OperationID              string                    `json:"operation_id"`
	Reason                   string                    `json:"reason"`
	Expected                 policyPublicationExpected `json:"expected"`
	Preview                  json.RawMessage           `json:"preview"`
	RestoreFromPublicationID *string                   `json:"restore_from_publication_id"`
}

type policyPublicationReceipt struct {
	Head                     policyHistoryHead `json:"head"`
	OperationID              string            `json:"operation_id"`
	Replayed                 bool              `json:"replayed"`
	RestoreFromPublicationID *string           `json:"restore_from_publication_id"`
}

type policyPublicationApplication struct {
	State            string                           `json:"state"`
	PolicyRevision   *string                          `json:"policy_revision"`
	OverlayAuthority *policy.OverlayAuthoritySnapshot `json:"overlay_authority"`
}

type policyPublicationResponse struct {
	SchemaVersion       int                          `json:"schema_version"`
	Source              string                       `json:"source"`
	InstanceID          string                       `json:"instance_id"`
	SampledAt           time.Time                    `json:"sampled_at"`
	AuthorizesExecution bool                         `json:"authorizes_execution"`
	Receipt             policyPublicationReceipt     `json:"receipt"`
	LocalApplication    policyPublicationApplication `json:"local_application"`
}

type policyPublicationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
