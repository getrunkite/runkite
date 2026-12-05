package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type healthTrapStore struct{}

func (healthTrapStore) Create(context.Context, *Record) (*Record, bool, error) {
	panic("health projection called Store.Create")
}
func (healthTrapStore) Get(context.Context, string, string) (*Record, error) {
	panic("health projection called Store.Get")
}
func (healthTrapStore) CAS(context.Context, *Record, int64) (*Record, error) {
	panic("health projection called Store.CAS")
}
func (healthTrapStore) ListUnresolved(context.Context, int) ([]*Record, error) {
	panic("health projection called Store.ListUnresolved")
}
func (healthTrapStore) Search(context.Context, string, int) ([]*Record, error) {
	panic("health projection called Store.Search")
}

type healthTrapProvider struct{ SensitiveExportedField string }

func (healthTrapProvider) Issue(context.Context) (Grant, error) {
	panic("health projection called Provider.Issue")
}
func (healthTrapProvider) Renew(context.Context, string, time.Duration) (Grant, error) {
	panic("health projection called Provider.Renew")
}
func (healthTrapProvider) Revoke(context.Context, string) error {
	panic("health projection called Provider.Revoke")
}
func (healthTrapProvider) Lookup(context.Context, string) (LeaseStatus, error) {
	panic("health projection called Provider.Lookup")
}

type healthTrapTransport struct{}

func (healthTrapTransport) RoundTrip(*http.Request) (*http.Response, error) {
	panic("health projection contacted a provider")
}

type healthWrappedVaultProvider struct {
	*VaultProvider
	SensitiveExportedField string
}

func healthBinding(p Provider, revision string, retired bool) Binding {
	return Binding{ID: "reporting", Revision: revision, ConsumerID: "reporting-mcp", MaxTTL: time.Minute, RenewIncrement: 30 * time.Second, Provider: p, Retired: retired}
}

func healthManager(t *testing.T, bindings ...Binding) *Manager {
	t.Helper()
	if len(bindings) == 0 {
		bindings = []Binding{healthBinding(healthTrapProvider{"synthetic-provider-secret"}, "revision-1", false)}
	}
	m, err := NewManager(healthTrapStore{}, &Keyring{}, bindings, func(context.Context, Owner, string) error {
		panic("health projection called ActiveChecker")
	})
	if err != nil {
		t.Fatal(err)
	}
	m.now = func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 123, time.UTC) }
	return m
}

func healthRecord(m *Manager, revision string) *Record {
	return &Record{
		ID: "cred-" + strings.Repeat("a", 56), Owner: fixtureOwner(),
		BindingID: "reporting", BindingRevision: revision,
		State: StateActive, Version: 1, CreatedAt: m.now().Add(-time.Minute),
		UpdatedAt: m.now().Add(-time.Second), ExpiresAt: m.now().Add(time.Minute),
		GrantedTTLSeconds: 60, Renewable: true,
		ProtectedHandle: "invalid-protected-cleanup-material-must-not-be-opened",
	}
}

func healthVaultBinding(t *testing.T, role string, retired bool) Binding {
	t.Helper()
	provider, err := NewVaultProvider(VaultConfig{
		Address: "https://synthetic-private-provider.invalid", Namespace: "synthetic-private-namespace",
		TokenFile: filepath.Join(t.TempDir(), "nonexistent-private-token"), Mount: "database",
		Role: role,
	})
	if err != nil {
		t.Fatal(err)
	}
	provider.client = &http.Client{Transport: healthTrapTransport{}}
	revision := provider.Revision("reporting-mcp", time.Minute, 30*time.Second)
	return healthBinding(provider, revision, retired)
}

func assertHealthUnverified(t *testing.T, evidence HealthEvidence) {
	t.Helper()
	if evidence.SchemaVersion != 1 || evidence.Scope != "serving_replica" ||
		evidence.AccessVerification.State != "unverified" ||
		evidence.AccessVerification.ReasonCode != "no_scoped_check_recorded" ||
		evidence.AccessVerification.CheckedAt != nil || evidence.AccessVerification.ValidUntil != nil {
		t.Fatalf("metadata became access verification: %+v", evidence)
	}
}

func TestHealthIsPureMetadataEvenWithActiveUseAndRecentBookkeeping(t *testing.T) {
	m := healthManager(t)
	r := healthRecord(m, "revision-1")
	use := m.now().Add(-time.Second)
	r.UseStartedAt = &use
	before := clone(r)
	clockCalls := 0
	now := m.now().In(time.FixedZone("synthetic-offset", 3600))
	m.now = func() time.Time { clockCalls++; return now }
	first := m.Health(r)
	if clockCalls != 1 || !first.EvaluatedAt.Equal(now) || first.EvaluatedAt.Location() != time.UTC {
		t.Fatalf("projection did not capture its clock once in UTC: calls=%d evidence=%+v", clockCalls, first)
	}
	assertHealthUnverified(t, first)
	if first.BindingRegistration.State != "current" || first.ProviderReference.Kind != "unreported" || first.ProviderReference.Revision != nil {
		t.Fatalf("custom provider was described as verified or introspected: %+v", first)
	}
	if !reflect.DeepEqual(r, before) {
		t.Fatal("pure projection mutated a durable record")
	}
	encoded, err := json.Marshal(first)
	if err != nil || strings.Contains(string(encoded), "synthetic-provider-secret") {
		t.Fatal("custom provider fields were serialized", err)
	}
	// Reconciliation can update these two fields without contacting a provider.
	r.UpdatedAt = now.Add(time.Hour)
	r.Version = 999
	assertHealthUnverified(t, m.Health(r))
}

func TestHealthBindingRegistrationSeparatesRotationRetirementAndMissingHistory(t *testing.T) {
	old := healthVaultBinding(t, "old-private-role", true)
	current := healthVaultBinding(t, "new-private-role", false)
	for _, test := range []struct {
		name       string
		bindings   []Binding
		revision   string
		state      string
		registered bool
		active     string
		provider   string
	}{
		{"current", []Binding{current}, current.Revision, "current", true, current.Revision, current.Revision},
		{"retained_rotation", []Binding{old, current}, old.Revision, "superseded", true, current.Revision, old.Revision},
		{"retired_only", []Binding{old}, old.Revision, "retired_only", true, "", old.Revision},
		{"missing_recorded_revision", []Binding{current}, old.Revision, "unregistered", false, current.Revision, ""},
		{"unregistered_binding", []Binding{current}, "unknown-revision", "unregistered", false, current.Revision, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := healthManager(t, test.bindings...)
			r := healthRecord(m, test.revision)
			evidence := m.Health(r)
			assertHealthUnverified(t, evidence)
			actualActive := ""
			if evidence.BindingRegistration.ActiveRevision != nil {
				actualActive = *evidence.BindingRegistration.ActiveRevision
			}
			if evidence.BindingRegistration.State != test.state || evidence.BindingRegistration.RecordedRevisionRegistered != test.registered || actualActive != test.active {
				t.Fatalf("registration mismatch: %+v", evidence.BindingRegistration)
			}
			if test.provider == "" {
				if evidence.ProviderReference.Kind != "unreported" || evidence.ProviderReference.Revision != nil {
					t.Fatalf("missing old provider was guessed: %+v", evidence.ProviderReference)
				}
			} else if evidence.ProviderReference.Kind != "vault_database" || evidence.ProviderReference.Revision == nil || *evidence.ProviderReference.Revision != test.provider {
				t.Fatalf("provider reference did not bind the recorded revision: %+v", evidence.ProviderReference)
			}
		})
	}
}

func TestHealthInconsistentBindingsDoNotProjectAnotherConsumersRevision(t *testing.T) {
	old := healthVaultBinding(t, "old-private-role", true)
	other := healthVaultBinding(t, "other-private-role", false)
	other.ConsumerID = "another-consumer"
	provider := other.Provider.(*VaultProvider)
	other.Revision = provider.Revision(other.ConsumerID, other.MaxTTL, other.RenewIncrement)
	m := healthManager(t, old, other)
	evidence := m.Health(healthRecord(m, old.Revision))
	if evidence.BindingRegistration.State != "inconsistent" || !evidence.BindingRegistration.RecordedRevisionRegistered || evidence.BindingRegistration.ActiveRevision != nil {
		t.Fatalf("different consumer's active revision escaped: %+v", evidence)
	}
	for _, edit := range []func(*Record){
		func(r *Record) { r.BindingID = "another-binding" },
		func(r *Record) { r.Owner.ConsumerID = "another-consumer" },
		func(r *Record) { r.Owner.TenantID = "" },
		func(r *Record) { r.Owner.Generation = 0 },
		func(r *Record) { r.BindingRevision = "" },
		func(r *Record) { r.BindingRevision = strings.Repeat("x", 129) },
		func(r *Record) { r.BindingID = "reporting\n" },
		func(r *Record) { r.Owner.ConsumerID = string([]byte{0xff}) },
	} {
		r := healthRecord(m, old.Revision)
		edit(r)
		got := m.Health(r)
		if got.BindingRegistration.State != "inconsistent" || got.BindingRegistration.ActiveRevision != nil || got.ProviderReference.Revision != nil {
			t.Fatalf("malformed binding was projected: %+v", got)
		}
	}
	assertHealthUnverified(t, m.Health(nil))
}

func TestHealthProviderReferenceIsCapturedOpaqueAndDefensivelyCopied(t *testing.T) {
	binding := healthVaultBinding(t, "synthetic-private-role", false)
	m := healthManager(t, binding)
	r := healthRecord(m, binding.Revision)
	evidence := m.Health(r)
	if evidence.ProviderReference.Revision == nil || evidence.BindingRegistration.ActiveRevision == nil {
		t.Fatal("expected configured nonsecret references")
	}
	*evidence.ProviderReference.Revision = "caller-mutation"
	*evidence.BindingRegistration.ActiveRevision = "caller-mutation"
	fresh := m.Health(r)
	if fresh.ProviderReference.Revision == nil || *fresh.ProviderReference.Revision != binding.Revision || fresh.BindingRegistration.ActiveRevision == nil || *fresh.BindingRegistration.ActiveRevision != binding.Revision {
		t.Fatal("caller mutated the manager's captured registration")
	}
	raw, err := json.Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"synthetic-private-provider", "synthetic-private-namespace", "synthetic-private-role", "nonexistent-private-token", "ProtectedHandle", "protected_handle", r.ProtectedHandle} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("private registration material appeared in health DTO: %q", private)
		}
	}
	// A concrete provider whose declared revision does not match its configured
	// contract is not represented as a known Vault contract.
	binding.Revision = "not-the-configured-contract"
	mismatch := healthManager(t, binding)
	if got := mismatch.Health(healthRecord(mismatch, binding.Revision)); got.ProviderReference.Kind != "unreported" || got.ProviderReference.Revision != nil {
		t.Fatalf("mismatched provider contract was reported: %+v", got)
	}
	// A custom wrapper can change issuance behavior even if it embeds Vault.
	// Do not infer a trusted provider kind from promoted methods or a prefix.
	binding = healthVaultBinding(t, "wrapped-private-role", false)
	binding.Provider = &healthWrappedVaultProvider{binding.Provider.(*VaultProvider), "synthetic-wrapper-secret"}
	wrapped := healthManager(t, binding)
	wrappedEvidence := wrapped.Health(healthRecord(wrapped, binding.Revision))
	if wrappedEvidence.ProviderReference.Kind != "unreported" || wrappedEvidence.ProviderReference.Revision != nil {
		t.Fatal("custom Vault wrapper was treated as a trusted concrete provider")
	}
}

func TestHealthRecordedTTLIsSeparateFromLifecycleAndRevocation(t *testing.T) {
	m := healthManager(t)
	for _, test := range []struct {
		name    string
		expires time.Time
		want    string
	}{
		{"unknown", time.Time{}, "not_established"},
		{"future", m.now().Add(time.Second), "within_recorded_ttl"},
		{"boundary", m.now(), "elapsed"},
		{"past", m.now().Add(-time.Second), "elapsed"},
		{"unrepresentable_year", time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), "not_established"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := healthRecord(m, "revision-1")
			r.ExpiresAt = test.expires
			r.OperationDeadline = m.now().Add(-time.Hour)
			evidence := m.Health(r)
			if evidence.RecordedTTL.State != test.want || evidence.Revocation.State != "not_requested" || r.State != StateActive {
				t.Fatalf("TTL rewrote or implied lifecycle state: %+v", evidence)
			}
			assertHealthUnverified(t, evidence)
		})
	}
}

func TestHealthRevocationUsesExactLifecycleAndReasonPairs(t *testing.T) {
	m := healthManager(t)
	for _, test := range []struct {
		state   State
		reason  string
		cleanup bool
		want    string
	}{
		{StateIssuing, "", false, "not_requested"},
		{StateIssuing, "", true, "cleanup_requested"},
		{StateActive, "", false, "not_requested"},
		{StateActive, "", true, "cleanup_requested"},
		{StateActive, "provider_grant_outside_contract", true, "cleanup_requested"},
		{StateActive, "provider_credential_unavailable", true, "cleanup_requested"},
		{StateIssuanceUnknown, "issuance_outcome_unknown", true, "cleanup_requested"},
		{StateIssuanceUnknown, "issuance_acknowledgement_lost", true, "cleanup_requested"},
		{StateRenewing, "", false, "not_requested"},
		{StateRenewalUnknown, "owner_changed_before_renewal", true, "cleanup_requested"},
		{StateRenewalUnknown, "renewal_outcome_unknown", true, "cleanup_requested"},
		{StateRevoking, "revocation_requested", true, "intent_recorded"},
		{StateRevoking, "", true, "unknown"},
		{StateRevocationUnknown, "revocation_unconfirmed", true, "unconfirmed"},
		{StateRevocationUnknown, "issuance_commit_unconfirmed", true, "cleanup_requested"},
		{StateRevocationUnknown, "issuance_commit_unconfirmed", false, "unknown"},
		{StateRevoked, "provider_confirmed_revoked", true, "provider_confirmed_revoked"},
		{StateRevoked, "provider_confirmed_absent", true, "provider_confirmed_absent"},
		{StateRevoked, "", true, "unknown"},
		{StateRevoked, "revocation_requested", true, "unknown"},
		{StateActive, "provider_confirmed_revoked", true, "unknown"},
		{StateRevoking, "provider_confirmed_absent", true, "unknown"},
		{StateNotIssued, "issuance_not_sent", true, "not_issued"},
		{StateNotIssued, "", false, "unknown"},
		{StateNotIssued, "provider_confirmed_revoked", true, "unknown"},
		{StateActive, "future_reason", false, "unknown"},
		{State("future_state"), "provider_confirmed_revoked", true, "unknown"},
	} {
		t.Run(string(test.state)+"_"+test.reason+"_"+test.want, func(t *testing.T) {
			r := healthRecord(m, "revision-1")
			r.State, r.ReasonCode, r.CleanupRequested = test.state, test.reason, test.cleanup
			r.ExpiresAt = m.now().Add(-time.Hour)
			evidence := m.Health(r)
			if evidence.Revocation.State != test.want {
				t.Fatalf("revocation=%s want=%s", evidence.Revocation.State, test.want)
			}
			assertHealthUnverified(t, evidence)
		})
	}
}

func TestHealthJSONKeepsExplicitNullVerificationAndRegistrationFields(t *testing.T) {
	m := healthManager(t)
	raw, err := json.Marshal(m.Health(healthRecord(m, "unregistered-revision")))
	if err != nil {
		t.Fatal(err)
	}
	var evidence map[string]json.RawMessage
	if err := json.Unmarshal(raw, &evidence); err != nil {
		t.Fatal(err)
	}
	for section, fields := range map[string][]string{
		"binding_registration": {"active_revision"},
		"provider_reference":   {"revision"},
		"access_verification":  {"checked_at", "valid_until"},
	} {
		var object map[string]json.RawMessage
		if err := json.Unmarshal(evidence[section], &object); err != nil {
			t.Fatal(err)
		}
		for _, field := range fields {
			value, present := object[field]
			// A known active revision remains present even if this old revision
			// is unregistered. The other fields must explicitly be null.
			if section == "binding_registration" {
				if !present || string(value) != `"revision-1"` {
					t.Fatalf("active revision missing: %s", raw)
				}
			} else if !present || string(value) != "null" {
				t.Fatalf("nullable health field %s.%s was omitted or populated: %s", section, field, raw)
			}
		}
	}
	nilRaw, err := json.Marshal(m.Health(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"active_revision":null`, `"revision":null`, `"checked_at":null`, `"valid_until":null`} {
		if !strings.Contains(string(nilRaw), field) {
			t.Fatalf("nil projection omitted an explicit null: field=%s json=%s", field, nilRaw)
		}
	}
}

type healthReadOverrideStore struct {
	Store
	getOverride    bool
	getRecord      *Record
	getCalls       int
	searchOverride bool
	searchRecords  []*Record
}

func (s *healthReadOverrideStore) Get(ctx context.Context, tenant, id string) (*Record, error) {
	s.getCalls++
	if s.getOverride {
		return s.getRecord, nil
	}
	return s.Store.Get(ctx, tenant, id)
}
func (s *healthReadOverrideStore) Search(ctx context.Context, tenant string, limit int) ([]*Record, error) {
	if s.searchOverride {
		return s.searchRecords, nil
	}
	return s.Store.Search(ctx, tenant, limit)
}

func TestHealthMetadataReadsRejectNilForeignAndWrongRowsBeforeCloning(t *testing.T) {
	store, _ := fixtureStore(t)
	wrapped := &healthReadOverrideStore{Store: store}
	m := fixtureManager(t, wrapped, healthTrapProvider{}, nil)
	r := seedActive(t, m, fixtureOwner(), m.active["reporting"], "database/creds/readonly/synthetic-health-private-handle")
	for _, selected := range []struct{ tenant, id string }{{"", r.ID}, {"acme", ""}} {
		wrapped.getCalls = 0
		if row, err := m.Get(t.Context(), selected.tenant, selected.id); !errors.Is(err, ErrUnavailable) || row != nil || wrapped.getCalls != 0 {
			t.Fatalf("unscoped read reached storage: row=%+v error=%v calls=%d", row, err, wrapped.getCalls)
		}
	}
	wrapped.getOverride = true
	foreign := clone(r)
	foreign.Owner.TenantID = "other-tenant"
	wrong := clone(r)
	wrong.ID = "different-lease"
	for _, invalid := range []*Record{nil, foreign, wrong} {
		wrapped.getRecord = invalid
		if row, err := m.Get(t.Context(), "acme", r.ID); !errors.Is(err, ErrUnavailable) || row != nil {
			t.Fatalf("invalid storage row escaped scope: row=%+v error=%v", row, err)
		}
	}
	wrapped.getOverride = false
	row, err := m.Get(t.Context(), "acme", r.ID)
	if err != nil || row.ProtectedHandle != "" || r.ProtectedHandle == "" {
		t.Fatal("safe get did not preserve private storage", row, err)
	}
	wrapped.searchOverride = true
	for _, invalid := range [][]*Record{{nil}, {foreign}, {r, nil}, {r, foreign}} {
		wrapped.searchRecords = invalid
		if rows, err := m.Search(t.Context(), "acme", 100); !errors.Is(err, ErrUnavailable) || rows != nil {
			t.Fatalf("invalid bounded search escaped scope: rows=%+v error=%v", rows, err)
		}
	}
	wrapped.searchOverride = false
	rows, err := m.Search(t.Context(), "acme", 100)
	if err != nil || len(rows) != 1 || rows[0].ProtectedHandle != "" {
		t.Fatal("safe search changed", rows, err)
	}
}
