package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/getrunkite/runkite/internal/connector"
)

var errProviderVerification = errors.New("invalid credential provider_verification configuration")

// ProviderVerificationEntry opts into management-token self lookup. Unlimited
// token use is an operator assertion: the initial lookup itself can consume a
// use when that assertion is false. No database credentials are issued here.
type ProviderVerificationEntry struct {
	TokenUsePolicy    string                       `json:"token_use_policy"`
	DestinationPolicy *connector.DestinationPolicy `json:"destination_policy"`
}

func (entry *ProviderVerificationEntry) UnmarshalJSON(raw []byte) error {
	fields, err := destinationConfigJSONFields(raw)
	if err != nil || len(fields) != 2 {
		return errProviderVerification
	}
	seen := map[string]bool{}
	for _, field := range fields {
		if seen[field.name] || field.name != "token_use_policy" && field.name != "destination_policy" || bytes.Equal(bytes.TrimSpace(field.raw), []byte("null")) {
			return errProviderVerification
		}
		seen[field.name] = true
	}
	type plain ProviderVerificationEntry
	var value plain
	if json.Unmarshal(raw, &value) != nil || value.TokenUsePolicy != "unlimited" || value.DestinationPolicy == nil {
		return errProviderVerification
	}
	*entry = ProviderVerificationEntry(value)
	return nil
}

func (entry *CredentialBindingEntry) UnmarshalJSON(raw []byte) error {
	fields, err := destinationConfigJSONFields(raw)
	if err != nil {
		return errProviderVerification
	}
	seen := map[string]bool{}
	for _, field := range fields {
		if seen[field.name] {
			return errProviderVerification
		}
		seen[field.name] = true
		normalized := providerVerificationField(field.name)
		if strings.HasPrefix(normalized, "providerverification") && (field.name != "provider_verification" || bytes.Equal(bytes.TrimSpace(field.raw), []byte("null"))) {
			return errProviderVerification
		}
	}
	type plain CredentialBindingEntry
	var value plain
	if json.Unmarshal(raw, &value) != nil {
		return errProviderVerification
	}
	if value.ProviderVerification != nil {
		if value.ProviderVerification.TokenUsePolicy != "unlimited" {
			return errProviderVerification
		}
		if _, _, err := connector.NewProviderVerificationClientFactory(value.Address, value.ProviderVerification.DestinationPolicy); err != nil {
			return errProviderVerification
		}
	}
	*entry = CredentialBindingEntry(value)
	return nil
}

func (entry *CredentialLeasesEntry) UnmarshalJSON(raw []byte) error {
	fields, err := destinationConfigJSONFields(raw)
	if err != nil {
		return errProviderVerification
	}
	seen := map[string]bool{}
	for _, field := range fields {
		if seen[field.name] || providerVerificationField(field.name) == "bindings" && field.name != "bindings" || strings.HasPrefix(providerVerificationField(field.name), "providerverification") {
			return errProviderVerification
		}
		seen[field.name] = true
	}
	type plain CredentialLeasesEntry
	var value plain
	if json.Unmarshal(raw, &value) != nil {
		return errProviderVerification
	}
	*entry = CredentialLeasesEntry(value)
	return nil
}

func providerVerificationField(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(name))
}

// Validate the security envelope before permissive application decoding can
// replace an enabled declaration with a later null or ambiguous alias.
func validateProviderVerificationSection(raw []byte) error {
	fields, err := destinationConfigJSONFields(raw)
	if err != nil {
		return errProviderVerification
	}
	seen := false
	for _, field := range fields {
		if strings.HasPrefix(providerVerificationField(field.name), "providerverification") {
			return errProviderVerification
		}
		if providerVerificationField(field.name) != "credentialleases" {
			continue
		}
		if field.name != "credential_leases" || seen {
			return errProviderVerification
		}
		seen = true
	}
	return nil
}
