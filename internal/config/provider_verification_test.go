package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const verificationPolicyFixture = `{"name":"vault-check","revision":"1","allowed_hosts":["vault.example.test"],"allowed_ports":[443]}`
const verificationOptInFixture = `{"token_use_policy":"unlimited","destination_policy":` + verificationPolicyFixture + `}`
const verificationBindingFixture = `{"id":"fixture","address":"https://vault.example.test","token_file":"not-read","mount":"database","role":"readonly","consumer_id":"database","max_ttl_seconds":60,"renew_seconds":30,"provider_verification":` + verificationOptInFixture + `}`

func TestProviderVerificationConfigRejectsAmbiguousOptIn(t *testing.T) {
	for _, value := range []string{
		`null`, `{}`, `[]`, `true`,
		`{"token_use_policy":"unlimited"}`,
		`{"token_use_policy":"limited","destination_policy":` + verificationPolicyFixture + `}`,
		`{"token_use_policy":null,"destination_policy":` + verificationPolicyFixture + `}`,
		`{"token_use_policy":"unlimited","destination_policy":null}`,
		`{"token_use_policy":"unlimited","destination_policy":` + verificationPolicyFixture + `,"extra":true}`,
		`{"Token_use_policy":"unlimited","destination_policy":` + verificationPolicyFixture + `}`,
		`{"token_use_policy":"unlimited","token_use_policy":"unlimited","destination_policy":` + verificationPolicyFixture + `}`,
		`{"token_use_policy":"unlimited","destination_policy":` + verificationPolicyFixture + `,"destination_policy":` + verificationPolicyFixture + `}`,
		`{"token_use_policy":"unlimited","destination_policy":{"name":"vault-check","revision":"1","allowed_hosts":["vault.example.test"],"allowed_ports":[443],"extra":true}}`,
		`{"token_use_policy":"unlimited","destination_policy":{"name":"vault-check","revision":"1","allowed_hosts":["vault.example.test"],"allowed_hosts":["vault.example.test"],"allowed_ports":[443]}}`,
	} {
		t.Run(value, func(t *testing.T) {
			raw := strings.Replace(verificationBindingFixture, verificationOptInFixture, value, 1)
			var binding CredentialBindingEntry
			if err := json.Unmarshal([]byte(raw), &binding); err == nil {
				t.Fatal("invalid requested opt-in silently accepted")
			}
		})
	}
}

func TestProviderVerificationConfigConsumingLoaderFailsClosed(t *testing.T) {
	base := `{"graphs":{"echo":"graph.py:graph"},"credential_leases":{"keyring_file":"not-read","bindings":[` + verificationBindingFixture + `]}}`
	for name, raw := range map[string]string{
		"duplicate top-level":    strings.TrimSuffix(base, "}") + `,"credential_leases":null}`,
		"case top-level":         strings.Replace(base, `"credential_leases"`, `"Credential_Leases"`, 1),
		"alternate top-level":    strings.Replace(base, `"credential_leases"`, `"credential-leases"`, 1),
		"duplicate binding list": strings.Replace(base, `"bindings":[`, `"bindings":[],"bindings":[`, 1),
		"case binding list":      strings.Replace(base, `"bindings"`, `"Bindings"`, 1),
		"duplicate opt-in":       strings.Replace(base, `"provider_verification":`, `"provider_verification":null,"provider_verification":`, 1),
		"case opt-in":            strings.Replace(base, `"provider_verification"`, `"Provider_Verification"`, 1),
		"misspelled opt-in":      strings.Replace(base, `"provider_verification"`, `"provider-verification"`, 1),
		"http origin":            strings.Replace(base, "https://vault.example.test", "http://vault.example.test", 1),
		"origin query":           strings.Replace(base, "https://vault.example.test", "https://vault.example.test?", 1),
		"wrong policy host":      strings.Replace(base, `"allowed_hosts":["vault.example.test"]`, `"allowed_hosts":["other.example.test"]`, 1),
		"wrong policy port":      strings.Replace(base, `"allowed_ports":[443]`, `"allowed_ports":[444]`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "langgraph.json")
			if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadLangGraphJSON(path); err == nil {
				t.Fatal("malformed verification configuration reached startup")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "langgraph.json")
	if err := os.WriteFile(path, []byte(base), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadLangGraphJSON(path)
	if err != nil || cfg.CredentialLeases == nil || cfg.CredentialLeases.Bindings[0].ProviderVerification == nil {
		t.Fatalf("valid explicit opt-in failed: %v", err)
	}
	// Both synthetic paths are absent. Parsing must not read issuer credentials.
	legacy := strings.Replace(verificationBindingFixture, `,"provider_verification":`+verificationOptInFixture, "", 1)
	legacy = strings.Replace(legacy, "https://vault.example.test", "http://127.0.0.1:8200", 1)
	var binding CredentialBindingEntry
	if err := json.Unmarshal([]byte(legacy), &binding); err != nil || binding.ProviderVerification != nil {
		t.Fatalf("legacy non-verifying binding changed: %v", err)
	}
}
