package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
)

func publicationObject(value any, names ...string) bool {
	object, ok := value.(map[string]any)
	if !ok || len(object) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := object[name]; !ok {
			return false
		}
	}
	return true
}

func publicationJSONDepth(raw []byte) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	depth := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return depth == 0
		}
		if err != nil {
			return false
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '[', '{':
				depth++
				if depth > 36 {
					return false
				}
			case ']', '}':
				depth--
			}
		}
	}
}

// Numbers in declared fixture arguments keep their lexical representation.
// Object ordering and insignificant whitespace alone do not change the intent.
func parsePolicyPublication(raw []byte) (*policyPublicationRequest, *policy.PreviewRequest, *state.PolicyCommitRequest, error) {
	invalid := publicationError(422, "publication_invalid")
	if len(raw) == 0 || len(raw) > policy.MaxPreviewBytes || !publicationJSONDepth(raw) {
		return nil, nil, nil, invalid
	}
	value, err := jsonvalue.DecodeUnique(raw)
	if err != nil || !publicationObject(value, "schema_version", "operation_id", "reason", "expected", "preview", "restore_from_publication_id") {
		return nil, nil, nil, invalid
	}
	object := value.(map[string]any)
	if !publicationObject(object["expected"], "head", "rows_fingerprint") {
		return nil, nil, nil, invalid
	}
	expected := object["expected"].(map[string]any)
	if expected["head"] != nil && !publicationObject(expected["head"], "lineage_id", "generation", "publication_id", "content_digest", "rows_fingerprint", "committed_at") {
		return nil, nil, nil, invalid
	}
	var request policyPublicationRequest
	if json.Unmarshal(raw, &request) != nil || request.SchemaVersion != 1 || !models.ValidPolicyPublicationID(request.OperationID) || !publicationReason(request.Reason) || !validPublicationExpected(request.Expected) || (request.RestoreFromPublicationID != nil && !models.ValidPolicyPublicationID(*request.RestoreFromPublicationID)) {
		return nil, nil, nil, invalid
	}
	preview, err := policy.ParsePreviewRequest(request.Preview)
	if err != nil {
		return nil, nil, nil, invalid
	}
	content := publicationContent(preview.Candidate)
	if models.ValidatePolicyOverlayContent(content) != nil {
		return nil, nil, nil, invalid
	}
	// Preview and SQL must agree on row order and empty-filter representation.
	// Reject differences instead of silently changing the reviewed candidate.
	before, err := json.Marshal(preview.Candidate)
	if err != nil {
		return nil, nil, nil, invalid
	}
	after, err := json.Marshal(publicationOverlays(content))
	if err != nil || !bytes.Equal(before, after) {
		return nil, nil, nil, invalid
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		return nil, nil, nil, invalid
	}
	sum := sha256.Sum256(canonical)
	binding := &state.PolicyPublicationBinding{SourceDigest: preview.ExpectedSourceDigest, PolicyRevision: preview.ExpectedPolicyRevision, IntentDigest: "policy-publication-intent-v1-" + hex.EncodeToString(sum[:])}
	if request.RestoreFromPublicationID != nil {
		binding.RestorePublicationID = *request.RestoreFromPublicationID
	}
	commit := &state.PolicyCommitRequest{PolicyLedgerPrecondition: publicationPrecondition(request.Expected), OperationID: request.OperationID, Reason: request.Reason, Candidate: content, PublicationBinding: binding}
	return &request, preview, commit, nil
}

func publicationReason(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= 1024 && utf8.ValidString(value) && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' })
}

func validPublicationExpected(expected policyPublicationExpected) bool {
	if !models.ValidPolicyRowsFingerprint(expected.RowsFingerprint) {
		return false
	}
	head := expected.Head
	if head == nil {
		return true
	}
	generation, ok := validPolicyHistoryGeneration(head.Generation)
	return ok && generation > 0 && models.ValidPolicyPublicationID(head.LineageID) && models.ValidPolicyPublicationID(head.PublicationID) && models.ValidPolicyContentDigest(head.ContentDigest) && models.ValidPolicyRowsFingerprint(head.RowsFingerprint) && head.RowsFingerprint == expected.RowsFingerprint && !head.CommittedAt.IsZero()
}

func publicationPrecondition(expected policyPublicationExpected) state.PolicyLedgerPrecondition {
	result := state.PolicyLedgerPrecondition{ExpectedRowsFingerprint: expected.RowsFingerprint}
	if head := expected.Head; head != nil {
		result.ExpectedLineageID = head.LineageID
		result.ExpectedGeneration, _ = validPolicyHistoryGeneration(head.Generation)
		result.ExpectedPublicationID = head.PublicationID
	}
	return result
}

func publicationContent(overlays policy.PreviewOverlaySet) models.PolicyOverlayContent {
	content := models.PolicyOverlayContent{Grants: []models.PolicyGrantContent{}, MandatoryHITL: []models.PolicyHITLContent{}}
	for _, row := range overlays.Grants {
		grant := models.PolicyGrantContent{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector}
		if row.Tools != nil {
			grant.Tools = &models.PolicyToolFilter{Allow: row.Tools.Allow, Deny: row.Tools.Deny}
		}
		content.Grants = append(content.Grants, grant)
	}
	for _, row := range overlays.MandatoryHITL {
		content.MandatoryHITL = append(content.MandatoryHITL, models.PolicyHITLContent{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector, Tools: row.Tools})
	}
	return models.CanonicalPolicyOverlayContent(content)
}

func publicationOverlays(content models.PolicyOverlayContent) policy.PreviewOverlaySet {
	content = models.CanonicalPolicyOverlayContent(content)
	result := policy.PreviewOverlaySet{Grants: []policy.Grant{}, MandatoryHITL: []policy.MandatoryHITLRule{}}
	for _, row := range content.Grants {
		grant := policy.Grant{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector}
		if row.Tools != nil {
			grant.Tools = &policy.ToolFilter{Allow: row.Tools.Allow, Deny: row.Tools.Deny}
		}
		result.Grants = append(result.Grants, grant)
	}
	for _, row := range content.MandatoryHITL {
		result.MandatoryHITL = append(result.MandatoryHITL, policy.MandatoryHITLRule{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector, Tools: row.Tools})
	}
	return result
}
