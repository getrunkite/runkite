package credentials

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// HealthEvidence separates a local registration and stored lifecycle metadata
// from access verification. It never grants authority or establishes that a
// credential, provider endpoint or downstream permission works.
type HealthEvidence struct {
	SchemaVersion       int                         `json:"schema_version"`
	EvaluatedAt         time.Time                   `json:"evaluated_at"`
	Scope               string                      `json:"scope"`
	BindingRegistration BindingRegistrationEvidence `json:"binding_registration"`
	ProviderReference   ProviderReferenceEvidence   `json:"provider_reference"`
	RecordedTTL         RecordedTTLEvidence         `json:"recorded_ttl"`
	Revocation          RevocationEvidence          `json:"revocation"`
	AccessVerification  AccessVerificationEvidence  `json:"access_verification"`
}

type BindingRegistrationEvidence struct {
	State                      string  `json:"state"`
	RecordedRevisionRegistered bool    `json:"recorded_revision_registered"`
	ActiveRevision             *string `json:"active_revision"`
}

type ProviderReferenceEvidence struct {
	Kind     string  `json:"kind"`
	Revision *string `json:"revision"`
}

type RecordedTTLEvidence struct {
	State string `json:"state"`
}

type RevocationEvidence struct {
	State string `json:"state"`
}

type AccessVerificationEvidence struct {
	State      string     `json:"state"`
	ReasonCode string     `json:"reason_code"`
	CheckedAt  *time.Time `json:"checked_at"`
	ValidUntil *time.Time `json:"valid_until"`
}

type healthProviderReference struct {
	kind, revision string
}

// captureHealthProviderReference reads only immutable registration data during
// construction. No Provider operation or credential-file read is performed.
func captureHealthProviderReference(b Binding) healthProviderReference {
	p, ok := b.Provider.(*VaultProvider)
	if !ok || p == nil || b.Revision != p.Revision(b.ConsumerID, b.MaxTTL, b.RenewIncrement) {
		return healthProviderReference{kind: "unreported"}
	}
	return healthProviderReference{kind: "vault_database", revision: b.Revision}
}

// Health is a pure, serving-replica projection. In particular it does not call
// the store, provider, owner checker, keyring, connector or reconciler. Metadata
// refreshes and consumer-use intent never become scoped access verification.
func (m *Manager) Health(record *Record) HealthEvidence {
	var now time.Time
	if m != nil && m.now != nil {
		now = m.now().UTC()
	} else {
		now = time.Now().UTC()
	}
	result := HealthEvidence{
		SchemaVersion: 1,
		EvaluatedAt:   now,
		Scope:         "serving_replica",
		BindingRegistration: BindingRegistrationEvidence{
			State: "inconsistent",
		},
		ProviderReference:  ProviderReferenceEvidence{Kind: "unreported"},
		RecordedTTL:        RecordedTTLEvidence{State: "not_established"},
		Revocation:         RevocationEvidence{State: "unknown"},
		AccessVerification: AccessVerificationEvidence{State: "unverified", ReasonCode: "no_scoped_check_recorded"},
	}
	if record == nil {
		return result
	}
	if !record.ExpiresAt.IsZero() && record.ExpiresAt.Year() >= 1 && record.ExpiresAt.Year() <= 9999 {
		result.RecordedTTL.State = "elapsed"
		if record.ExpiresAt.After(now) {
			result.RecordedTTL.State = "within_recorded_ttl"
		}
	}
	result.Revocation.State = healthRevocation(record)
	if record.ID == "" || !record.Owner.valid() || !healthRegistrationText(record.BindingID, 256) || !healthRegistrationText(record.BindingRevision, 128) || !healthRegistrationText(record.Owner.ConsumerID, 256) {
		return result
	}
	result.BindingRegistration.State = "unregistered"
	if m == nil {
		return result
	}
	recorded, registered := m.revisions[record.BindingRevision]
	if registered && (recorded.ID != record.BindingID || recorded.Revision != record.BindingRevision || recorded.ConsumerID != record.Owner.ConsumerID || recorded.Provider == nil) {
		result.BindingRegistration.State = "inconsistent"
		return result
	}
	result.BindingRegistration.RecordedRevisionRegistered = registered
	if registered {
		if reference, ok := m.healthProviderReferences[record.BindingRevision]; ok && reference.kind == "vault_database" {
			revision := reference.revision
			result.ProviderReference = ProviderReferenceEvidence{Kind: reference.kind, Revision: &revision}
		}
	}
	active, current := m.active[record.BindingID]
	if current {
		if active.ID != record.BindingID || active.ConsumerID != record.Owner.ConsumerID || active.Retired || active.Provider == nil || !healthRegistrationText(active.Revision, 128) {
			result.BindingRegistration.State = "inconsistent"
			return result
		}
		installed, ok := m.revisions[active.Revision]
		if !ok || installed.ID != active.ID || installed.Revision != active.Revision || installed.ConsumerID != active.ConsumerID || installed.Retired || installed.Provider == nil {
			result.BindingRegistration.State = "inconsistent"
			return result
		}
		revision := active.Revision
		result.BindingRegistration.ActiveRevision = &revision
	}
	if !registered {
		return result
	}
	if !current {
		result.BindingRegistration.State = "inconsistent"
		if recorded.Retired {
			result.BindingRegistration.State = "retired_only"
		}
		return result
	}
	if active.Revision == record.BindingRevision && !recorded.Retired {
		result.BindingRegistration.State = "current"
	} else if active.Revision != record.BindingRevision && recorded.Retired {
		result.BindingRegistration.State = "superseded"
	} else {
		result.BindingRegistration.State = "inconsistent"
	}
	return result
}

func healthRegistrationText(value string, limit int) bool {
	return value != "" && len(value) <= limit && utf8.ValidString(value) && strings.TrimSpace(value) == value && !strings.ContainsFunc(value, unicode.IsControl)
}

func healthRevocation(record *Record) string {
	switch record.State {
	case StateRevoked:
		switch record.ReasonCode {
		case "provider_confirmed_revoked":
			return "provider_confirmed_revoked"
		case "provider_confirmed_absent":
			return "provider_confirmed_absent"
		}
	case StateNotIssued:
		if record.ReasonCode == "issuance_not_sent" {
			return "not_issued"
		}
	case StateRevoking:
		if record.ReasonCode == "revocation_requested" {
			return "intent_recorded"
		}
	case StateRevocationUnknown:
		if record.ReasonCode == "revocation_unconfirmed" {
			return "unconfirmed"
		}
		if record.ReasonCode == "issuance_commit_unconfirmed" && record.CleanupRequested {
			return "cleanup_requested"
		}
	case StateIssuing, StateActive, StateIssuanceUnknown, StateRenewing, StateRenewalUnknown:
		validReason := record.ReasonCode == ""
		switch record.State {
		case StateActive:
			validReason = validReason || record.ReasonCode == "provider_grant_outside_contract" || record.ReasonCode == "provider_credential_unavailable"
		case StateIssuanceUnknown:
			validReason = record.ReasonCode == "issuance_outcome_unknown" || record.ReasonCode == "issuance_acknowledgement_lost"
		case StateRenewalUnknown:
			validReason = record.ReasonCode == "owner_changed_before_renewal" || record.ReasonCode == "renewal_outcome_unknown"
		}
		if validReason {
			if record.CleanupRequested {
				return "cleanup_requested"
			}
			return "not_requested"
		}
	}
	return "unknown"
}
