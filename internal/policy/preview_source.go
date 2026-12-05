package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/jsonvalue"
)

// These fields deliberately retain the raw layer boundary. Effective policy
// revisions alone cannot distinguish baselines hidden by the same overlay.
type previewBundle struct {
	Semantics             string
	BaselineGrants        []Grant
	BaselineMandatoryHITL []MandatoryHITLRule
	Overlays              PreviewOverlaySet
	Predicates            []Predicate
	DefaultEffect         string
	FailClosed            bool
	AuditRequired         bool
	ActionEvidence        bool
	Approval              ApprovalRequirements
	Webhook               *previewWebhookContract
	Authority             *overlayAuthority `json:",omitempty"`
	webhookURL            string
	sourceDigest          string
	policyRevision        string
	overlayDigest         string
}

type previewWebhookContract struct {
	URLDigest string
	Revision  string
	Timeout   time.Duration
}

// CapturePreviewSource copies active in-process authority without loading SQL,
// resolving secrets or retaining live I/O providers. Unsupported or oversized
// existing configurations are rejected rather than silently approximated.
func (e *Engine) CapturePreviewSource() (*PreviewSource, error) {
	if e == nil {
		return nil, ErrPreviewUnavailable
	}
	e.mu.RLock()
	bundle, err := e.capturePreviewBundleLocked()
	e.mu.RUnlock()
	if err != nil {
		return nil, ErrPreviewUnavailable
	}
	bundle.sourceDigest, err = previewHash("preview-source-v1-", bundle)
	if err != nil {
		return nil, ErrPreviewUnavailable
	}
	bundle.overlayDigest, err = previewHash("preview-overlays-v1-", bundle.Overlays)
	if err != nil {
		return nil, ErrPreviewUnavailable
	}
	result := &PreviewSource{
		SchemaVersion: 1, SourceDigest: bundle.sourceDigest, PolicyRevision: bundle.policyRevision,
		OverlayDigest: bundle.overlayDigest, Overlays: clonePreviewOverlays(bundle.Overlays),
		RemotePolicy: bundle.Webhook != nil, bundle: bundle,
	}
	authority := authoritySnapshot(bundle.Authority)
	result.OverlayAuthority = &authority
	if bundle.Webhook != nil {
		result.RemotePolicyRevision = bundle.Webhook.Revision
	}
	if raw, err := json.Marshal(result); err != nil || len(raw) > MaxPreviewBytes {
		return nil, ErrPreviewUnavailable
	}
	return result, nil
}

// PreviewSourceMatches is an optimistic current-process recheck, not a lock or
// authority to publish. The HTTP caller must also recheck its engine pointer.
func (e *Engine) PreviewSourceMatches(digest string) (bool, error) {
	source, err := e.CapturePreviewSource()
	if err != nil {
		return false, err
	}
	return source.bundle.sourceDigest == digest, nil
}

func (e *Engine) capturePreviewBundleLocked() (*previewBundle, error) {
	if !e.approvalRequirements.Valid() || !validPreviewGrants(e.baseline, false) || !validPreviewGrants(e.overlays, true) || !validPreviewHITL(e.mandatoryHITLBaseline, false) || !validPreviewHITL(e.mandatoryHITLOverlays, true) || len(e.predicates) > maxPreviewRules {
		return nil, ErrPreviewUnavailable
	}
	bundle := &previewBundle{
		Semantics: evaluatorSemantics, BaselineGrants: cloneGrants(e.baseline),
		BaselineMandatoryHITL: cloneMandatoryHITLRules(e.mandatoryHITLBaseline),
		Overlays:              clonePreviewOverlays(PreviewOverlaySet{e.overlays, e.mandatoryHITLOverlays}),
		DefaultEffect:         e.defaultEffect, FailClosed: e.failClosed, AuditRequired: e.auditRequired,
		ActionEvidence: e.actionEvidence, Approval: e.approvalRequirements,
		Authority: cloneOverlayAuthority(e.overlayAuthority),
	}
	ids := map[string]bool{}
	for _, predicate := range e.predicates {
		if !previewText(predicate.ID, true) || ids[predicate.ID] || !previewScope(predicate.TenantID, true) || !previewScope(predicate.AgentID, false) || !previewScope(predicate.Connector, true) || !previewScope(predicate.Tool, false) || !previewText(predicate.Path, true) || !previewText(predicate.ReasonCode, false) || !previewText(predicate.Reason, false) {
			return nil, ErrPreviewUnavailable
		}
		if _, err := ValidatePredicate(predicate); err != nil {
			return nil, ErrPreviewUnavailable
		}
		ids[predicate.ID] = true
		budget := maxPreviewArgs
		value, err := clonePreviewValue(predicate.Value, 0, &budget)
		if err != nil {
			return nil, ErrPreviewUnavailable
		}
		predicate.Value = value
		bundle.Predicates = append(bundle.Predicates, predicate)
	}
	if e.webhook != nil {
		contract := e.webhook.cfg
		if !previewText(contract.Revision, false) || len(contract.URL) > maxPreviewArgs {
			return nil, ErrPreviewUnavailable
		}
		bundle.webhookURL = contract.URL
		bundle.Webhook = &previewWebhookContract{URLDigest: previewBytesHash([]byte(contract.URL)), Revision: contract.Revision, Timeout: contract.Timeout}
	}
	// Use the copied layers to capture the same effective revision without
	// invoking any arbitrary json.Marshaler on a configured predicate value.
	bundle.policyRevision = bundle.detached(bundle.Overlays).Revision()
	if !previewDigest(bundle.policyRevision, "policy-v1-") {
		return nil, ErrPreviewUnavailable
	}
	return bundle, nil
}

func (bundle *previewBundle) detached(overlays PreviewOverlaySet) *Engine {
	engine := &Engine{
		baseline: bundle.BaselineGrants, mandatoryHITLBaseline: bundle.BaselineMandatoryHITL,
		predicates: bundle.Predicates, defaultEffect: bundle.DefaultEffect, failClosed: bundle.FailClosed,
		auditRequired: bundle.AuditRequired, actionEvidence: bundle.ActionEvidence, approvalRequirements: bundle.Approval,
		overlayAuthority: cloneOverlayAuthority(bundle.Authority),
	}
	if bundle.Webhook != nil {
		// Preserve remote presence in local default/no-grant semantics and in
		// revision hashing. This descriptor intentionally has no HTTP client.
		engine.webhook = &Webhook{cfg: WebhookConfig{URL: bundle.webhookURL, Revision: bundle.Webhook.Revision, Timeout: bundle.Webhook.Timeout}}
	}
	engine.applyOverlaysLocked(overlays.Grants)
	engine.applyMandatoryHITLOverlaysLocked(overlays.MandatoryHITL)
	return engine
}

func clonePreviewOverlays(overlays PreviewOverlaySet) PreviewOverlaySet {
	grants, rules := cloneGrants(overlays.Grants), cloneMandatoryHITLRules(overlays.MandatoryHITL)
	if grants == nil {
		grants = []Grant{}
	}
	if rules == nil {
		rules = []MandatoryHITLRule{}
	}
	return PreviewOverlaySet{Grants: grants, MandatoryHITL: rules}
}

func previewHash(prefix string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > MaxPreviewBytes {
		return "", ErrPreviewInvalid
	}
	return prefix + previewBytesHash(raw), nil
}

func previewBytesHash(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

// Only ordinary JSON values are accepted. A custom marshaler must not become
// executable code, secret resolution or other I/O during a preview capture.
func clonePreviewValue(value any, depth int, budget *int) (any, error) {
	if depth > maxPreviewDepth || *budget < 0 {
		return nil, ErrPreviewUnavailable
	}
	*budget -= 4
	if *budget < 0 {
		return nil, ErrPreviewUnavailable
	}
	switch typed := value.(type) {
	case nil, bool:
		return value, nil
	case string:
		if !utf8.ValidString(typed) {
			return nil, ErrPreviewUnavailable
		}
		*budget -= len(typed) * 6
		if *budget < 0 {
			return nil, ErrPreviewUnavailable
		}
		return typed, nil
	case json.Number, float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		raw, err := json.Marshal(typed)
		if err != nil {
			return nil, ErrPreviewUnavailable
		}
		*budget -= len(raw)
		if *budget < 0 {
			return nil, ErrPreviewUnavailable
		}
		if _, err := jsonvalue.DecodeUnique(raw); err != nil {
			return nil, ErrPreviewUnavailable
		}
		return value, nil
	case []any:
		if typed == nil {
			return []any(nil), nil
		}
		copy := make([]any, 0, min(len(typed), maxPreviewArgs))
		for _, child := range typed {
			cloned, err := clonePreviewValue(child, depth+1, budget)
			if err != nil {
				return nil, err
			}
			copy = append(copy, cloned)
		}
		return copy, nil
	case map[string]any:
		if typed == nil {
			return map[string]any(nil), nil
		}
		copy := make(map[string]any)
		for key, child := range typed {
			if !utf8.ValidString(key) {
				return nil, ErrPreviewUnavailable
			}
			*budget -= len(key)*6 + 3
			cloned, err := clonePreviewValue(child, depth+1, budget)
			if err != nil {
				return nil, err
			}
			copy[key] = cloned
		}
		return copy, nil
	default:
		return nil, ErrPreviewUnavailable
	}
}
