package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
)

// Fingerprints include exact policy fields, not just IDs and timestamps. A
// restored row or a timestamp collision must not conceal a changed restriction.
func policyGrantsFingerprint(rows []*PolicyGrant) string {
	type rowDescriptor struct {
		ID, TenantID, AgentID, Connector string
		ToolsPresent                     bool
		Allow, Deny                      []string
		UpdatedSeconds                   int64
		UpdatedNanoseconds               int
	}
	encoded := make([]string, 0, len(rows))
	for _, g := range rows {
		if g == nil {
			continue
		}
		descriptor := rowDescriptor{
			ID: g.ID, TenantID: g.TenantID, AgentID: g.AgentID, Connector: g.Connector,
			ToolsPresent: g.Tools != nil, UpdatedSeconds: g.UpdatedAt.Unix(), UpdatedNanoseconds: g.UpdatedAt.Nanosecond(),
		}
		if g.Tools != nil {
			descriptor.Allow, descriptor.Deny = g.Tools.Allow, g.Tools.Deny
		}
		raw, err := json.Marshal(descriptor)
		if err != nil {
			return ""
		}
		encoded = append(encoded, string(raw))
	}
	return policyOverlayRowsFingerprint(encoded)
}

func mandatoryHITLFingerprint(rows []*MandatoryHITLRule) string {
	type rowDescriptor struct {
		ID, TenantID, AgentID, Connector string
		Tools                            []string
		UpdatedSeconds                   int64
		UpdatedNanoseconds               int
	}
	encoded := make([]string, 0, len(rows))
	for _, rule := range rows {
		if rule == nil {
			continue
		}
		raw, err := json.Marshal(rowDescriptor{
			ID: rule.ID, TenantID: rule.TenantID, AgentID: rule.AgentID, Connector: rule.Connector,
			Tools: rule.Tools, UpdatedSeconds: rule.UpdatedAt.Unix(), UpdatedNanoseconds: rule.UpdatedAt.Nanosecond(),
		})
		if err != nil {
			return ""
		}
		encoded = append(encoded, string(raw))
	}
	return policyOverlayRowsFingerprint(encoded)
}

func policyOverlayRowsFingerprint(rows []string) string {
	if len(rows) == 0 {
		return "0"
	}
	sort.Strings(rows)
	// JSON-encoded primitive rows contain no literal newlines. This separator
	// cannot alias field contents, arbitrary IDs or another row boundary.
	digest := sha256.Sum256([]byte(strings.Join(rows, "\n")))
	return hex.EncodeToString(digest[:])
}

// PolicyOverlaySnapshotFingerprint identifies exact durable rows without exposing
// their contents. It is order-independent across rows. Nil snapshots or encoding
// failures return empty; a nonempty fingerprint is not policy validation.
func PolicyOverlaySnapshotFingerprint(snapshot *PolicyOverlaySnapshot) string {
	if snapshot == nil {
		return ""
	}
	grantFingerprint, mandatoryFingerprint := policyGrantsFingerprint(snapshot.Grants), mandatoryHITLFingerprint(snapshot.MandatoryHITLRules)
	if grantFingerprint == "" || mandatoryFingerprint == "" {
		return ""
	}
	return "g:" + grantFingerprint + "|m:" + mandatoryFingerprint
}
