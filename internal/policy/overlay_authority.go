package policy

import (
	"errors"
	"strconv"
	"time"

	"github.com/getrunkite/runkite/internal/models"
)

var (
	ErrOverlaySnapshotInvalid   = errors.New("invalid policy overlay snapshot")
	ErrOverlayAuthorityConflict = errors.New("policy overlay authority conflicts with active publication")
	ErrOverlayAuthorityRequired = errors.New("published policy overlays require a complete versioned snapshot")
)

// OverlayAuthoritySnapshot describes this engine's active SQL binding only.
// It does not attest that SQL is current or that any other replica has applied it.
type OverlayAuthoritySnapshot struct {
	Mode string                `json:"mode"`
	Head *OverlayAuthorityHead `json:"head"`
}

type OverlayAuthorityHead struct {
	LineageID       string    `json:"lineage_id"`
	Generation      string    `json:"generation"`
	PublicationID   string    `json:"publication_id"`
	ContentDigest   string    `json:"content_digest"`
	RowsFingerprint string    `json:"rows_fingerprint"`
	CommittedAt     time.Time `json:"committed_at"`
}

// The complete immutable SQL head is retained privately. Wire generations are
// decimal strings so clients cannot round a signed-64-bit SQL generation.
type overlayAuthority = models.PolicyPublicationHead

type overlayRevisionAuthority struct {
	LineageID       string
	Generation      int64
	PublicationID   string
	ContentDigest   string
	RowsFingerprint string
}

func revisionAuthority(head *overlayAuthority) *overlayRevisionAuthority {
	if head == nil {
		return nil
	}
	return &overlayRevisionAuthority{head.LineageID, head.Generation, head.PublicationID, head.ContentDigest, head.RowsFingerprint}
}

func (e *Engine) OverlayAuthority() OverlayAuthoritySnapshot {
	if e == nil {
		return authoritySnapshot(nil)
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	return authoritySnapshot(e.overlayAuthority)
}

func authoritySnapshot(head *overlayAuthority) OverlayAuthoritySnapshot {
	result := OverlayAuthoritySnapshot{Mode: "content_only"}
	if head != nil {
		result.Mode = "sql_publication"
		result.Head = &OverlayAuthorityHead{LineageID: head.LineageID, Generation: strconv.FormatInt(head.Generation, 10), PublicationID: head.PublicationID, ContentDigest: head.ContentDigest, RowsFingerprint: head.RowsFingerprint, CommittedAt: head.CommittedAt.UTC()}
	}
	return result
}

func cloneOverlayAuthority(head *overlayAuthority) *overlayAuthority {
	if head == nil {
		return nil
	}
	copy := *head
	return &copy
}

func sameOverlayAuthority(a, b *overlayAuthority) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.LineageID == b.LineageID && a.Generation == b.Generation && a.PublicationID == b.PublicationID && a.ContentDigest == b.ContentDigest && a.RowsFingerprint == b.RowsFingerprint && a.CommittedAt.Equal(b.CommittedAt)
}

// ApplyPolicyOverlaySnapshot freezes one caller-owned pair before validating
// its SQL binding. It performs no storage reads or initialization. Once a valid
// publication is active, unversioned or regressing snapshots cannot replace it.
func (e *Engine) ApplyPolicyOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) (string, bool, error) {
	if e == nil {
		return "", false, ErrOverlaySnapshotInvalid
	}
	frozen, err := freezeOverlaySnapshot(snapshot)
	if err != nil {
		return "", false, err
	}
	fingerprint := models.PolicyOverlaySnapshotFingerprint(frozen)
	if !models.ValidPolicyRowsFingerprint(fingerprint) {
		return "", false, ErrOverlaySnapshotInvalid
	}
	head := frozen.Head
	if head != nil {
		if !models.ValidPolicyPublicationID(head.LineageID) || head.Generation < 1 || !models.ValidPolicyPublicationID(head.PublicationID) || !models.ValidPolicyContentDigest(head.ContentDigest) || !models.ValidPolicyRowsFingerprint(head.RowsFingerprint) || head.CommittedAt.IsZero() || head.RowsFingerprint != fingerprint {
			return "", false, ErrOverlaySnapshotInvalid
		}
		content, err := models.PolicyOverlayContentFromSnapshot(frozen)
		if err != nil {
			return "", false, ErrOverlaySnapshotInvalid
		}
		digest, err := models.PolicyOverlayContentDigest(content)
		if err != nil || digest != head.ContentDigest {
			return "", false, ErrOverlaySnapshotInvalid
		}
	}
	grants := make([]Grant, 0, len(frozen.Grants))
	for _, row := range frozen.Grants {
		grant := Grant{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector}
		if row.Tools != nil {
			grant.Tools = &ToolFilter{Allow: row.Tools.Allow, Deny: row.Tools.Deny}
		}
		grants = append(grants, grant)
	}
	mandatory := make([]MandatoryHITLRule, 0, len(frozen.MandatoryHITLRules))
	for _, row := range frozen.MandatoryHITLRules {
		mandatory = append(mandatory, MandatoryHITLRule{ID: row.ID, TenantID: row.TenantID, AgentID: row.AgentID, Connector: row.Connector, Tools: row.Tools})
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if previous := e.overlayAuthority; previous != nil {
		if head == nil {
			return "", false, ErrOverlayAuthorityRequired
		}
		if head.LineageID != previous.LineageID || head.Generation < previous.Generation || (head.Generation == previous.Generation && !sameOverlayAuthority(head, previous)) || (head.Generation > previous.Generation && head.PublicationID == previous.PublicationID) {
			return "", false, ErrOverlayAuthorityConflict
		}
	}
	if e.overlaySnapshotApplied && e.overlaySnapshotFingerprint == fingerprint && sameOverlayAuthority(e.overlayAuthority, head) {
		return e.revisionLocked(), false, nil
	}
	e.applyOverlaysLocked(grants)
	e.applyMandatoryHITLOverlaysLocked(mandatory)
	e.overlayAuthority = cloneOverlayAuthority(head)
	e.overlaySnapshotApplied = true
	e.overlaySnapshotFingerprint = fingerprint
	e.cache.clear()
	return e.revisionLocked(), true, nil
}

func (e *Engine) clearOverlaySnapshotLocked() {
	e.overlaySnapshotApplied = false
	e.overlaySnapshotFingerprint = ""
}

func freezeOverlaySnapshot(snapshot *models.PolicyOverlaySnapshot) (*models.PolicyOverlaySnapshot, error) {
	if snapshot == nil {
		return nil, ErrOverlaySnapshotInvalid
	}
	copy := &models.PolicyOverlaySnapshot{Head: cloneOverlayAuthority(snapshot.Head), Grants: make([]*models.PolicyGrant, 0, len(snapshot.Grants)), MandatoryHITLRules: make([]*models.MandatoryHITLRule, 0, len(snapshot.MandatoryHITLRules))}
	for _, row := range snapshot.Grants {
		if row == nil {
			return nil, ErrOverlaySnapshotInvalid
		}
		cloned := *row
		if row.Tools != nil {
			cloned.Tools = &models.PolicyToolFilter{Allow: clonePolicyStrings(row.Tools.Allow), Deny: clonePolicyStrings(row.Tools.Deny)}
		}
		copy.Grants = append(copy.Grants, &cloned)
	}
	for _, row := range snapshot.MandatoryHITLRules {
		if row == nil {
			return nil, ErrOverlaySnapshotInvalid
		}
		cloned := *row
		cloned.Tools = clonePolicyStrings(row.Tools)
		copy.MandatoryHITLRules = append(copy.MandatoryHITLRules, &cloned)
	}
	return copy, nil
}
