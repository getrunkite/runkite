package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

var ErrInvalidPolicyContent = errors.New("invalid policy overlay content")

func ValidPolicyPublicationID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

func ValidPolicyContentDigest(value string) bool {
	return validRevision(value, "policy-content-v1-")
}

func ValidPolicyRowsFingerprint(value string) bool {
	parts := strings.Split(value, "|")
	if len(parts) != 2 {
		return false
	}
	for i, prefix := range []string{"g:", "m:"} {
		if !strings.HasPrefix(parts[i], prefix) {
			return false
		}
		digest := parts[i][len(prefix):]
		if digest != "0" && !validRevision(prefix+digest, prefix) {
			return false
		}
	}
	return true
}

// ValidatePolicyOverlayContent applies bounds only to the new full-set API.
// Legacy row writers and imports deliberately do not call this validator.
func ValidatePolicyOverlayContent(content PolicyOverlayContent) error {
	if content.Grants == nil || content.MandatoryHITL == nil || len(content.Grants) > MaxPolicyCommitRows || len(content.MandatoryHITL) > MaxPolicyCommitRows {
		return ErrInvalidPolicyContent
	}
	type scope struct{ tenant, agent, connector string }
	ids, scopes := map[string]bool{}, map[scope]bool{}
	for _, row := range content.Grants {
		key := scope{row.TenantID, row.AgentID, row.Connector}
		if !policyLedgerIdentity(row.ID, true, true) || ids[row.ID] || scopes[key] || !policyLedgerIdentity(row.TenantID, true, false) || !policyLedgerIdentity(row.AgentID, true, false) || !policyLedgerIdentity(row.Connector, true, false) {
			return ErrInvalidPolicyContent
		}
		if row.Tools != nil && (!validPolicyLedgerTools(row.Tools.Allow) || !validPolicyLedgerTools(row.Tools.Deny)) {
			return ErrInvalidPolicyContent
		}
		ids[row.ID], scopes[key] = true, true
	}
	ids, scopes = map[string]bool{}, map[scope]bool{}
	for _, row := range content.MandatoryHITL {
		key := scope{strings.TrimSpace(row.TenantID), strings.TrimSpace(row.AgentID), strings.TrimSpace(row.Connector)}
		if !policyLedgerIdentity(row.ID, true, true) || ids[row.ID] || scopes[key] || !policyLedgerIdentity(row.TenantID, true, false) || !policyLedgerIdentity(row.AgentID, false, false) || !policyLedgerIdentity(row.Connector, true, false) || !validPolicyLedgerTools(row.Tools) {
			return ErrInvalidPolicyContent
		}
		ids[row.ID], scopes[key] = true, true
	}
	raw, err := json.Marshal(content)
	if err != nil || len(raw) > MaxPolicyCommitBytes {
		return ErrInvalidPolicyContent
	}
	return nil
}

func policyLedgerIdentity(value string, required, clean bool) bool {
	return len(value) <= 255 && policyLedgerText(value, required, clean)
}

func policyLedgerText(value string, required, clean bool) bool {
	return (!required || value != "") && (value == "" || strings.TrimSpace(value) != "") && len(value) <= 256 && utf8.ValidString(value) && !strings.ContainsFunc(value, unicode.IsControl) && (!clean || strings.TrimSpace(value) == value)
}

func validPolicyLedgerTools(tools []string) bool {
	if len(tools) > 128 {
		return false
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if !policyLedgerText(tool, true, false) || seen[tool] {
			return false
		}
		seen[tool] = true
	}
	return true
}

func canonicalPolicyContent(content PolicyOverlayContent) PolicyOverlayContent {
	result := PolicyOverlayContent{Grants: make([]PolicyGrantContent, len(content.Grants)), MandatoryHITL: make([]PolicyHITLContent, len(content.MandatoryHITL))}
	copy(result.Grants, content.Grants)
	copy(result.MandatoryHITL, content.MandatoryHITL)
	for i := range result.Grants {
		if tools := content.Grants[i].Tools; tools != nil && (len(tools.Allow) > 0 || len(tools.Deny) > 0) {
			result.Grants[i].Tools = &PolicyToolFilter{Allow: append([]string(nil), tools.Allow...), Deny: append([]string(nil), tools.Deny...)}
		} else {
			result.Grants[i].Tools = nil
		}
	}
	for i := range result.MandatoryHITL {
		result.MandatoryHITL[i].Tools = append([]string(nil), content.MandatoryHITL[i].Tools...)
	}
	sort.Slice(result.Grants, func(i, j int) bool {
		a, b := result.Grants[i], result.Grants[j]
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		return a.ID < b.ID
	})
	sort.Slice(result.MandatoryHITL, func(i, j int) bool {
		a, b := result.MandatoryHITL[i], result.MandatoryHITL[j]
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		return a.ID < b.ID
	})
	return result
}

// CanonicalPolicyOverlayContent returns an independent timestamp-free copy.
// Ordering follows exact tenant/id bytes, independent of SQL collation.
func CanonicalPolicyOverlayContent(content PolicyOverlayContent) PolicyOverlayContent {
	return canonicalPolicyContent(content)
}

func PolicyOverlayContentFromSnapshot(snapshot *PolicyOverlaySnapshot) (PolicyOverlayContent, error) {
	if snapshot == nil {
		return PolicyOverlayContent{}, ErrInvalidPolicyContent
	}
	content := PolicyOverlayContent{Grants: []PolicyGrantContent{}, MandatoryHITL: []PolicyHITLContent{}}
	for _, row := range snapshot.Grants {
		if row == nil {
			return PolicyOverlayContent{}, ErrInvalidPolicyContent
		}
		content.Grants = append(content.Grants, PolicyGrantContent{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector, Tools: row.Tools})
	}
	for _, row := range snapshot.MandatoryHITLRules {
		if row == nil {
			return PolicyOverlayContent{}, ErrInvalidPolicyContent
		}
		content.MandatoryHITL = append(content.MandatoryHITL, PolicyHITLContent{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector, Tools: row.Tools})
	}
	return canonicalPolicyContent(content), nil
}

func PolicyOverlayContentDigest(content PolicyOverlayContent) (string, error) {
	raw, err := json.Marshal(canonicalPolicyContent(content))
	if err != nil {
		return "", ErrInvalidPolicyContent
	}
	digest := sha256.Sum256(raw)
	return "policy-content-v1-" + hex.EncodeToString(digest[:]), nil
}

// PolicyOverlayArchiveFromSnapshot never truncates. The caller enforces the
// combined pair cap by removing both Content values when necessary.
func PolicyOverlayArchiveFromSnapshot(snapshot *PolicyOverlaySnapshot) (*PolicyOverlayArchive, error) {
	content, err := PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(content)
	if err != nil {
		return nil, ErrInvalidPolicyContent
	}
	digest := sha256.Sum256(raw)
	archive := &PolicyOverlayArchive{ByteLength: int64(len(raw)), GrantCount: len(content.Grants), MandatoryHITLCount: len(content.MandatoryHITL), ContentDigest: "policy-content-v1-" + hex.EncodeToString(digest[:]), RowsFingerprint: PolicyOverlaySnapshotFingerprint(snapshot)}
	if len(raw) > MaxPolicyArchiveBytes {
		archive.MetadataOnly = true
	} else {
		archive.Content = &content
	}
	return archive, nil
}
