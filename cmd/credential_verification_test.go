package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/config"
	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

func verificationBindingEntry() config.CredentialBindingEntry {
	return config.CredentialBindingEntry{ID: "reporting", Address: "https://vault.example.test", TokenFile: "not-read", Mount: "database", Role: "readonly", ConsumerID: "database", MaxTTLSeconds: 60, RenewSeconds: 30}
}

func verificationEntry() *config.ProviderVerificationEntry {
	return &config.ProviderVerificationEntry{TokenUsePolicy: "unlimited", DestinationPolicy: &connector.DestinationPolicy{Name: "vault-check", Revision: "1", AllowedHosts: []string{"vault.example.test"}, AllowedPorts: []int{443}}}
}

func TestConfiguredCredentialVerificationIsOptInAndPreservesLifecycleRevision(t *testing.T) {
	entry := verificationBindingEntry()
	legacy, err := configuredCredentialBinding(entry, "/synthetic/not-read/management-token")
	if err != nil || legacy.Verification != nil {
		t.Fatalf("legacy binding changed: %v", err)
	}
	entry.ProviderVerification = verificationEntry()
	verified, err := configuredCredentialBinding(entry, "/synthetic/not-read/management-token")
	if err != nil || verified.Verification == nil || verified.Revision != legacy.Revision {
		t.Fatalf("verification altered existing lifecycle authority: %v", err)
	}
	rotatedSource, err := configuredCredentialBinding(entry, "/different/not-read/management-token")
	if err != nil || rotatedSource.Revision != legacy.Revision {
		t.Fatal("token source altered lifecycle revision")
	}
	entry.ProviderVerification.TokenUsePolicy = "limited"
	if _, err := configuredCredentialBinding(entry, "/not-read"); err == nil {
		t.Fatal("programmatic opt-in bypassed unlimited-use assertion")
	}
	entry.ProviderVerification = verificationEntry()
	entry.Address = "http://127.0.0.1:8200"
	entry.AllowInsecureLoopback = true
	if _, err := configuredCredentialBinding(entry, "/not-read"); err == nil {
		t.Fatal("lifecycle loopback allowance weakened verification HTTPS contract")
	}
}

func TestCredentialVerificationProfileBindsOnlyHashedPrivateInputs(t *testing.T) {
	path := "/synthetic/private/management-token"
	base := credentialVerificationProfileRevision("binding", "destination", path)
	if !strings.HasPrefix(base, "vault-verification-profile-v1-") || strings.Contains(base, "private") || len(base) > 128 {
		t.Fatal("profile exposes a path or violates core bounds")
	}
	if base != credentialVerificationProfileRevision("binding", "destination", path) {
		t.Fatal("identical private configuration is unstable")
	}
	for _, changed := range []string{
		credentialVerificationProfileRevision("other-binding", "destination", path),
		credentialVerificationProfileRevision("binding", "other-destination", path),
		credentialVerificationProfileRevision("binding", "destination", "/different/source"),
	} {
		if changed == base {
			t.Fatal("profile does not bind changed configuration")
		}
	}
}

func TestCredentialVerificationStartupDoesNotReadManagementToken(t *testing.T) {
	db := securityConfigStore(t)
	dir := t.TempDir()
	key, err := json.Marshal(map[string]any{"active": "fixture", "keys": map[string]string{"fixture": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 32)))}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "keyring.json"), key, 0600); err != nil {
		t.Fatal(err)
	}
	entry := verificationBindingEntry()
	entry.Address = "https://vault.invalid"
	entry.ProviderVerification = verificationEntry()
	entry.ProviderVerification.DestinationPolicy.AllowedHosts = []string{"vault.invalid"}
	settings, err := json.Marshal(map[string]any{"policy": map[string]bool{"audit_required": true, "action_evidence": true}, "credential_leases": config.CredentialLeasesEntry{KeyringFile: "keyring.json", Bindings: []config.CredentialBindingEntry{entry}}})
	if err != nil {
		t.Fatal(err)
	}
	path := writeSecurityCompletionConfig(t, dir, string(settings))
	registry := connector.NewRegistry(map[string]connector.ConnectorConfig{"database": {Auth: connector.AuthConfig{Type: "vault_database", CredentialBinding: "reporting"}, MCP: &connector.MCPConfig{URL: "https://consumer.invalid/mcp"}}})
	server := api.NewServer(db, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := initCredentialLeases(ctx, path, db, server, registry); err != nil {
		t.Fatalf("explicit verification must register without reading its missing token: %v", err)
	}
	registered, err := registry.Get("database")
	if err != nil || !strings.HasPrefix(registered.Config.Auth.CredentialBindingRevision, "vault-db-v1-") {
		t.Fatal("verification bootstrap lost the existing consumer contract")
	}
}
