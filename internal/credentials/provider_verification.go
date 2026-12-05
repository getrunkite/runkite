package credentials

import (
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrProviderCheckBusy         = errors.New("provider check concurrency limit reached")
	ErrProviderCheckRateLimited  = errors.New("provider check cooldown is active")
	ErrProviderCheckPrecondition = errors.New("provider check registration changed or is unavailable")
	ErrProviderCheckUnavailable  = errors.New("provider check unavailable")
	ErrAuditUnconfirmed          = errors.New("provider check audit is not confirmed")
)

const (
	providerCheckTimeout  = 10 * time.Second
	providerCheckCooldown = time.Minute
	providerCheckAuditTTL = 3 * time.Second
)

// VerificationClientFactory is trusted bootstrap wiring, never request input.
// It must return a fresh operation-scoped client that enforces the registered
// HTTPS origin and pinned destination policy, plus a nonnil cleanup function.
// No provider URL or token may be included in its errors.
type VerificationClientFactory func(context.Context) (*http.Client, func(), error)

// VaultVerification registers a fixed metadata check. It neither issues a grant
// nor proves the database accepts credentials issued by this provider.
type VaultVerification struct {
	provider        *VaultProvider
	profileRevision string
	factory         VerificationClientFactory
}

func NewVaultVerification(p *VaultProvider, profileRevision string, factory VerificationClientFactory) (*VaultVerification, error) {
	if p == nil || factory == nil || !providerCheckRevision(profileRevision) {
		return nil, ErrProviderCheckUnavailable
	}
	u, err := url.Parse(p.cfg.Address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return nil, ErrProviderCheckUnavailable
	}
	return &VaultVerification{provider: p, profileRevision: profileRevision, factory: factory}, nil
}

func providerCheckRevision(value string) bool {
	if value == "" || len(value) > 128 || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if r < 0x21 || r > 0x7e {
			return false
		}
	}
	return true
}

func (v *VaultVerification) matches(b Binding) bool {
	p, ok := b.Provider.(*VaultProvider)
	return v != nil && p != nil && ok && v.provider == p && v.factory != nil && providerCheckRevision(v.profileRevision) && b.Revision == p.Revision(b.ConsumerID, b.MaxTTL, b.RenewIncrement)
}

type ProviderCheckAvailability struct {
	SchemaVersion   int     `json:"schema_version"`
	State           string  `json:"state"`
	ProfileRevision *string `json:"profile_revision"`
}

// ProviderCheckAvailability is pure local registration inspection. Page reads
// must never resolve token files, construct clients, decrypt handles or audit.
func (m *Manager) ProviderCheckAvailability(record *Record) ProviderCheckAvailability {
	result := ProviderCheckAvailability{SchemaVersion: 1, State: "inconsistent"}
	if m == nil || record == nil || record.ID == "" || !record.Owner.valid() {
		return result
	}
	b, ok := m.revisions[record.BindingRevision]
	if !ok {
		result.State = "unregistered"
		return result
	}
	if b.ID != record.BindingID || b.ConsumerID != record.Owner.ConsumerID || b.Revision != record.BindingRevision || b.Provider == nil {
		return result
	}
	result.State = "disabled"
	if b.Verification == nil {
		return result
	}
	if !b.Verification.matches(b) {
		result.State = "inconsistent"
		return result
	}
	revision := b.Verification.profileRevision
	result.ProfileRevision = &revision
	result.State = "available"
	return result
}

type ProviderCheckCapabilities struct {
	Issue       string `json:"issue"`
	LeaseLookup string `json:"lease_lookup"`
	Renew       string `json:"renew"`
	Revoke      string `json:"revoke"`
}

// ProviderCheckReceipt is one historical serving-replica observation. Random
// snapshot IDs identify this check's captured material, not durable generations.
// No field asserts current or future database access.
type ProviderCheckReceipt struct {
	SchemaVersion     int                       `json:"schema_version"`
	CheckID           string                    `json:"check_id"`
	SnapshotID        string                    `json:"snapshot_id"`
	Scope             string                    `json:"scope"`
	TenantID          string                    `json:"tenant_id"`
	LeaseRef          string                    `json:"lease_ref"`
	BindingRevision   string                    `json:"binding_revision"`
	ProfileRevision   string                    `json:"profile_revision"`
	StartedAt         time.Time                 `json:"started_at"`
	CompletedAt       *time.Time                `json:"completed_at"`
	EvidenceExpiresAt *time.Time                `json:"evidence_expires_at"`
	SelfLookup        string                    `json:"self_lookup"`
	Capabilities      ProviderCheckCapabilities `json:"capabilities"`
	DatabaseAccess    string                    `json:"database_access"`
	Applicability     string                    `json:"applicability"`
	ReasonCode        string                    `json:"reason_code"`
}

// ProviderCheckAuditor must durably record sanitized start and result events.
// Start failure prevents all secret and network work. A result-audit failure
// cannot erase an already observed response and is returned with the receipt.
type ProviderCheckAuditor func(context.Context, string, ProviderCheckReceipt) error

type providerCheckSlot struct {
	inflight    bool
	nextAllowed time.Time
}

func (m *Manager) acquireProviderCheck(revision string, now time.Time) (func(), error) {
	m.verificationMu.Lock()
	defer m.verificationMu.Unlock()
	slot := m.verificationSlots[revision]
	if slot == nil {
		return nil, ErrProviderCheckPrecondition
	}
	if slot.inflight || m.verificationInflight >= 4 {
		return nil, ErrProviderCheckBusy
	}
	if now.Before(slot.nextAllowed) {
		return nil, ErrProviderCheckRateLimited
	}
	slot.inflight = true
	slot.nextAllowed = now.Add(providerCheckCooldown)
	m.verificationInflight++
	return func() {
		m.verificationMu.Lock()
		defer m.verificationMu.Unlock()
		slot.inflight = false
		m.verificationInflight--
	}, nil
}

func (m *Manager) providerCheckNow() time.Time { return m.now().UTC() }

func cloneProviderCheckReceipt(value ProviderCheckReceipt) ProviderCheckReceipt {
	if value.CompletedAt != nil {
		completed := *value.CompletedAt
		value.CompletedAt = &completed
	}
	if value.EvidenceExpiresAt != nil {
		expires := *value.EvidenceExpiresAt
		value.EvidenceExpiresAt = &expires
	}
	return value
}

func auditProviderCheck(ctx context.Context, phase string, receipt ProviderCheckReceipt, audit ProviderCheckAuditor) error {
	if audit == nil {
		return ErrAuditUnconfirmed
	}
	auditCtx, cancel := context.WithTimeout(ctx, providerCheckAuditTTL)
	defer cancel()
	if audit(auditCtx, phase, cloneProviderCheckReceipt(receipt)) != nil || auditCtx.Err() != nil {
		return ErrAuditUnconfirmed
	}
	return nil
}

func newProviderCheckReceipt(row *Record, profile string, now time.Time) (*ProviderCheckReceipt, error) {
	checkID, err := uuid.NewRandom()
	if err != nil {
		return nil, ErrProviderCheckUnavailable
	}
	snapshotID, err := uuid.NewRandom()
	if err != nil {
		return nil, ErrProviderCheckUnavailable
	}
	expires := now.Add(time.Minute)
	return &ProviderCheckReceipt{
		SchemaVersion: 1, CheckID: checkID.String(), SnapshotID: snapshotID.String(),
		Scope: "historical_serving_replica", TenantID: row.Owner.TenantID, LeaseRef: row.ID,
		BindingRevision: row.BindingRevision, ProfileRevision: profile, StartedAt: now,
		EvidenceExpiresAt: &expires, SelfLookup: "not_checked", DatabaseAccess: "unverified",
		Applicability: "snapshot", ReasonCode: "provider_check_started",
		Capabilities: ProviderCheckCapabilities{"not_observed", "not_observed", "not_observed", "not_observed"},
	}, nil
}

// CheckProvider never invokes the owner checker or any issuance, renewal,
// revocation or lease-lookup method. Its only remote operations are fixed token
// self inspection and fixed path-capability reporting.
func (m *Manager) CheckProvider(ctx context.Context, tenant, id, expectedBindingRev, expectedProfileRev string, audit ProviderCheckAuditor) (*ProviderCheckReceipt, error) {
	if m == nil || ctx == nil || ctx.Err() != nil || !providerCheckRevision(expectedBindingRev) || !providerCheckRevision(expectedProfileRev) {
		return nil, ErrProviderCheckPrecondition
	}
	row, err := m.Get(ctx, tenant, id)
	if err != nil {
		return nil, err
	}
	available := m.ProviderCheckAvailability(row)
	if available.State != "available" || available.ProfileRevision == nil || row.BindingRevision != expectedBindingRev || *available.ProfileRevision != expectedProfileRev {
		return nil, ErrProviderCheckPrecondition
	}
	b := m.revisions[row.BindingRevision]
	now := m.providerCheckNow()
	release, err := m.acquireProviderCheck(row.BindingRevision, now)
	if err != nil {
		return nil, err
	}
	defer release()
	receipt, err := newProviderCheckReceipt(row, expectedProfileRev, now)
	if err != nil {
		return nil, err
	}
	if err := auditProviderCheck(ctx, "start", *receipt, audit); err != nil {
		return nil, err
	}
	checkCtx, cancel := context.WithTimeout(ctx, providerCheckTimeout)
	defer cancel()
	captured := b.Verification.perform(checkCtx, receipt)
	defer clear(captured)
	// Revalidation makes rotation during this check visible. It does not promise
	// to detect an external rotation after the check or make a GET resolve secrets.
	if len(captured) > 0 {
		current, readErr := readProviderCheckToken(b.Verification.provider.cfg.TokenFile)
		if readErr != nil || subtle.ConstantTimeCompare(captured, current) != 1 {
			receipt.Applicability = "superseded"
			receipt.ReasonCode = "provider_check_superseded"
		}
		clear(current)
	}
	revalidateCtx, cancelRevalidate := context.WithTimeout(context.WithoutCancel(ctx), providerCheckAuditTTL)
	actual, getErr := m.Get(revalidateCtx, tenant, id)
	cancelRevalidate()
	if getErr != nil {
		receipt.Applicability = "superseded"
		receipt.ReasonCode = "provider_check_revalidation_unavailable"
	} else if actual.ID != row.ID || actual.Owner != row.Owner || actual.BindingID != row.BindingID || actual.BindingRevision != row.BindingRevision {
		receipt.Applicability = "superseded"
		receipt.ReasonCode = "provider_check_superseded"
	}
	completed := m.providerCheckNow()
	if completed.Before(receipt.StartedAt) {
		completed = receipt.StartedAt
		receipt.Applicability = "expired"
		receipt.ReasonCode = "provider_check_expired"
	}
	receipt.CompletedAt = &completed
	if receipt.Applicability == "snapshot" && receipt.EvidenceExpiresAt != nil && !receipt.EvidenceExpiresAt.After(completed) {
		receipt.Applicability = "expired"
		receipt.ReasonCode = "provider_check_expired"
	}
	if err := auditProviderCheck(context.WithoutCancel(ctx), "result", *receipt, audit); err != nil {
		return receipt, err
	}
	return receipt, nil
}

func readProviderCheckToken(path string) ([]byte, error) {
	raw, err := ReadPrivateFile(path, 16384)
	if err != nil {
		return nil, ErrProviderCheckUnavailable
	}
	token := bytes.TrimSpace(raw)
	if len(token) == 0 || bytes.ContainsAny(token, "\r\n\x00") {
		clear(raw)
		return nil, ErrProviderCheckUnavailable
	}
	// Own the complete backing array so clearing the returned capture also clears
	// trimmed whitespace rather than retaining a hidden prefix in process memory.
	result := bytes.Clone(token)
	clear(raw)
	return result, nil
}
