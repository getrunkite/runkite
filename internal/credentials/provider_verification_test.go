package credentials

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

type providerCheckTestTransport func(*http.Request) (*http.Response, error)

func (f providerCheckTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

type providerCheckTestStore struct {
	mu   sync.Mutex
	row  *Record
	gets int
	hook func(int, *Record) (*Record, error)
}

func (s *providerCheckTestStore) Get(_ context.Context, _, _ string) (*Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gets++
	if s.hook != nil {
		return s.hook(s.gets, clone(s.row))
	}
	return clone(s.row), nil
}
func (*providerCheckTestStore) Create(context.Context, *Record) (*Record, bool, error) {
	panic("provider check attempted lifecycle creation")
}
func (*providerCheckTestStore) CAS(context.Context, *Record, int64) (*Record, error) {
	panic("provider check attempted lifecycle mutation")
}
func (*providerCheckTestStore) ListUnresolved(context.Context, int) ([]*Record, error) {
	panic("provider check attempted reconciliation")
}
func (*providerCheckTestStore) Search(context.Context, string, int) ([]*Record, error) {
	panic("provider check attempted metadata search")
}

type providerCheckFixture struct {
	manager  *Manager
	store    *providerCheckTestStore
	provider *VaultProvider
	binding  Binding
	row      *Record
	now      time.Time
	token    string
	file     string
	calls    int
	cleanups int
	response providerCheckTestTransport
	profile  string
}

func newProviderCheckFixture(t *testing.T) *providerCheckFixture {
	t.Helper()
	f := &providerCheckFixture{now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), token: "synthetic-verification-material", profile: "verification-profile-r1"}
	f.file = filepath.Join(t.TempDir(), "private-material")
	if err := os.WriteFile(f.file, []byte(f.token), 0600); err != nil {
		t.Fatal(err)
	}
	var err error
	f.provider, err = NewVaultProvider(VaultConfig{Address: "https://vault-check.invalid", Namespace: "tenant/ops", TokenFile: f.file, Mount: "custom/database", Role: "readonly"})
	if err != nil {
		t.Fatal(err)
	}
	verification, err := NewVaultVerification(f.provider, f.profile, func(ctx context.Context) (*http.Client, func(), error) {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > providerCheckTimeout {
			t.Error("factory received no bounded operation deadline")
		}
		return &http.Client{Transport: providerCheckTestTransport(func(r *http.Request) (*http.Response, error) {
			f.calls++
			if r.Header.Get("X-Vault-Token") != f.token || r.Header.Get("X-Vault-Namespace") != "tenant/ops" || r.URL.Scheme != "https" || r.URL.Host != "vault-check.invalid" {
				t.Error("check did not use its captured registered origin, namespace and material")
			}
			if f.response != nil {
				return f.response(r)
			}
			return providerCheckResponse(http.StatusOK, f.responseFor(r)), nil
		})}, func() { f.cleanups++ }, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	f.provider.client = &http.Client{Transport: healthTrapTransport{}}
	f.binding = Binding{ID: "reporting", ConsumerID: "reporting-mcp", MaxTTL: time.Minute, RenewIncrement: 30 * time.Second, Provider: f.provider, Verification: verification}
	f.binding.Revision = f.provider.Revision(f.binding.ConsumerID, f.binding.MaxTTL, f.binding.RenewIncrement)
	f.row = &Record{ID: "cred-" + strings.Repeat("a", 56), Owner: fixtureOwner(), BindingID: f.binding.ID, BindingRevision: f.binding.Revision, State: StateActive, Version: 7, CreatedAt: f.now.Add(-time.Minute), UpdatedAt: f.now, ExpiresAt: f.now.Add(time.Minute), ProtectedHandle: "invalid-private-cleanup-material"}
	f.store = &providerCheckTestStore{row: clone(f.row)}
	f.manager, err = NewManager(f.store, &Keyring{}, []Binding{f.binding}, func(context.Context, Owner, string) error {
		panic("provider management check called runtime owner checker")
	})
	if err != nil {
		t.Fatal(err)
	}
	f.manager.now = func() time.Time { return f.now }
	return f
}

func providerCheckResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func (f *providerCheckFixture) responseFor(r *http.Request) string {
	if r.URL.Path == "/v1/auth/token/lookup-self" {
		return fmt.Sprintf(`{"data":{"id":%q,"type":"service","num_uses":0,"ttl":120,"expire_time":%q,"policies":["private-policy"],"accessor":"private-accessor"},"auth":null,"wrap_info":null}`, f.token, f.now.Add(2*time.Minute).Format(time.RFC3339Nano))
	}
	return `{"data":{"custom/database/creds/readonly":["read"],"sys/leases/lookup":["update"],"sys/leases/renew":["deny"],"sys/leases/revoke":["update"]}}`
}

func providerCheckTestAudit(context.Context, string, ProviderCheckReceipt) error { return nil }

func (f *providerCheckFixture) check(ctx context.Context, audit ProviderCheckAuditor) (*ProviderCheckReceipt, error) {
	return f.manager.CheckProvider(ctx, f.row.Owner.TenantID, f.row.ID, f.binding.Revision, f.profile, audit)
}

func assertProviderCheckSafe(t *testing.T, receipt *ProviderCheckReceipt) {
	t.Helper()
	if receipt == nil || receipt.CompletedAt == nil || receipt.CompletedAt.Before(receipt.StartedAt) || receipt.Scope != "historical_serving_replica" || receipt.DatabaseAccess != "unverified" {
		t.Fatalf("invalid final historical receipt: %+v", receipt)
	}
	for _, value := range []string{receipt.CheckID, receipt.SnapshotID} {
		id, err := uuid.Parse(value)
		if err != nil || id == uuid.Nil || id.String() != value {
			t.Fatal("receipt identifier is not a canonical random UUID")
		}
	}
	if receipt.EvidenceExpiresAt != nil && receipt.EvidenceExpiresAt.After(receipt.StartedAt.Add(time.Minute)) {
		t.Fatal("evidence outlives the bounded observation age")
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	for _, forbidden := range []string{"synthetic-verification-material", "vault-check.invalid", "custom/database", "readonly", "tenant/ops", "private-policy", "private-accessor", "private-material", "private-cleanup"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("receipt exposed %q", forbidden)
		}
	}
}

func TestProviderVerificationFixedProtocolAuditsWithoutLifecycleMutation(t *testing.T) {
	f := newProviderCheckFixture(t)
	before := clone(f.store.row)
	var phases []string
	f.response = func(r *http.Request) (*http.Response, error) {
		if f.calls == 1 {
			if r.Method != http.MethodGet || r.URL.Path != "/v1/auth/token/lookup-self" || len(phases) != 1 {
				t.Fatal("first request was not an audited fixed self lookup")
			}
		} else {
			if r.Method != http.MethodPost || r.URL.Path != "/v1/sys/capabilities-self" {
				t.Fatal("check attempted a non-capability operation")
			}
			var payload struct {
				Paths []string `json:"paths"`
			}
			if json.NewDecoder(r.Body).Decode(&payload) != nil || !reflect.DeepEqual(payload.Paths, []string{"custom/database/creds/readonly", "sys/leases/lookup", "sys/leases/renew", "sys/leases/revoke"}) {
				t.Fatal("capability paths were not fixed server-derived operations")
			}
		}
		return providerCheckResponse(http.StatusOK, f.responseFor(r)), nil
	}
	receipt, err := f.check(t.Context(), func(ctx context.Context, phase string, value ProviderCheckReceipt) error {
		phases = append(phases, phase)
		if _, ok := ctx.Deadline(); !ok {
			t.Error("audit callback has no deadline")
		}
		if phase == "start" && (value.CompletedAt != nil || f.calls != 0) {
			t.Error("start audit occurred after remote work")
		}
		if value.EvidenceExpiresAt != nil {
			*value.EvidenceExpiresAt = time.Time{}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	assertProviderCheckSafe(t, receipt)
	if f.calls != 2 || f.cleanups != 1 || !reflect.DeepEqual(phases, []string{"start", "result"}) || !reflect.DeepEqual(before, f.store.row) || receipt.SelfLookup != "accepted" || receipt.Applicability != "snapshot" {
		t.Fatalf("wrong bounded protocol result: calls=%d phases=%v receipt=%+v", f.calls, phases, receipt)
	}
	if receipt.Capabilities != (ProviderCheckCapabilities{"reported_present", "reported_present", "reported_missing", "reported_present"}) || receipt.EvidenceExpiresAt == nil || !receipt.EvidenceExpiresAt.Equal(f.now.Add(time.Minute)) {
		t.Fatal("reported capabilities or independently copied expiry are incorrect")
	}
}

func TestProviderVerificationAvailabilityIsPureAndUsesExactRetainedRegistration(t *testing.T) {
	f := newProviderCheckFixture(t)
	f.manager.store = healthTrapStore{}
	if err := os.Remove(f.file); err != nil {
		t.Fatal(err)
	}
	f.manager.revisions[f.binding.Revision] = func() Binding { b := f.binding; b.Retired = true; return b }()
	for _, tc := range []struct {
		name string
		row  *Record
		want string
	}{
		{"retired exact revision", clone(f.row), "available"},
		{"missing registration", func() *Record { r := clone(f.row); r.BindingRevision = "not-registered"; return r }(), "unregistered"},
		{"consumer mismatch", func() *Record { r := clone(f.row); r.Owner.ConsumerID = "another-consumer"; return r }(), "inconsistent"},
		{"nil row", nil, "inconsistent"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := f.manager.ProviderCheckAvailability(tc.row)
			if got.State != tc.want || got.SchemaVersion != 1 {
				t.Fatalf("availability=%+v", got)
			}
			if got.ProfileRevision != nil {
				*got.ProfileRevision = "caller-mutation"
			}
		})
	}
	if got := f.manager.ProviderCheckAvailability(f.row); got.ProfileRevision == nil || *got.ProfileRevision != f.profile || f.calls != 0 {
		t.Fatal("pure availability mutated private registration or contacted provider")
	}
	b := f.manager.revisions[f.binding.Revision]
	b.Verification = nil
	f.manager.revisions[f.binding.Revision] = b
	if f.manager.ProviderCheckAvailability(f.row).State != "disabled" {
		t.Fatal("missing opt-in was not disabled")
	}
}

func TestProviderVerificationAuditFailureAndPreconditionsPreventProviderWork(t *testing.T) {
	for _, tc := range []string{"nil audit", "failed audit", "wrong binding", "wrong profile", "foreign tenant", "missing id"} {
		t.Run(tc, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			f.binding.Verification.factory = func(context.Context) (*http.Client, func(), error) {
				t.Fatal("rejected request constructed a provider client")
				return nil, nil, nil
			}
			tenant, id, binding, profile := f.row.Owner.TenantID, f.row.ID, f.binding.Revision, f.profile
			audit := ProviderCheckAuditor(providerCheckTestAudit)
			want := ErrProviderCheckPrecondition
			switch tc {
			case "nil audit":
				audit, want = nil, ErrAuditUnconfirmed
			case "failed audit":
				audit, want = func(context.Context, string, ProviderCheckReceipt) error {
					return errors.New("private audit diagnostics")
				}, ErrAuditUnconfirmed
			case "wrong binding":
				binding = "other-binding-revision"
			case "wrong profile":
				profile = "other-profile-revision"
			case "foreign tenant":
				tenant, want = "another-tenant", ErrUnavailable
			case "missing id":
				id, want = "", ErrUnavailable
			}
			receipt, err := f.manager.CheckProvider(t.Context(), tenant, id, binding, profile, audit)
			if receipt != nil || !errors.Is(err, want) || f.calls != 0 || strings.Contains(err.Error(), "private") {
				t.Fatalf("preflight result receipt=%v err=%v", receipt, err)
			}
		})
	}
}

func TestProviderVerificationStartsAuditBeforeReadingMaterialAndRetainsUnauditedResult(t *testing.T) {
	f := newProviderCheckFixture(t)
	if err := os.Remove(f.file); err != nil {
		t.Fatal(err)
	}
	receipt, err := f.check(t.Context(), func(ctx context.Context, phase string, value ProviderCheckReceipt) error {
		if phase == "start" {
			return os.WriteFile(f.file, []byte(f.token), 0600)
		}
		if value.CompletedAt == nil || value.SelfLookup != "accepted" || ctx.Err() != nil {
			t.Error("result audit lost completed observation or usable bounded context")
		}
		return errors.New("synthetic private audit backend failure")
	})
	if !errors.Is(err, ErrAuditUnconfirmed) || receipt == nil || f.calls != 2 {
		t.Fatalf("lost result audit was not explicit: receipt=%v err=%v calls=%d", receipt, err, f.calls)
	}
	assertProviderCheckSafe(t, receipt)
}

func TestProviderVerificationRotationUsesOneSnapshotAndMarksSuperseded(t *testing.T) {
	for _, change := range []string{"rotate material", "remove material", "owner incarnation", "binding revision", "row unavailable", "bookkeeping only"} {
		t.Run(change, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			f.response = func(r *http.Request) (*http.Response, error) {
				if f.calls == 1 {
					switch change {
					case "rotate material":
						if err := os.WriteFile(f.file, []byte("new-synthetic-material"), 0600); err != nil {
							t.Fatal(err)
						}
					case "remove material":
						if err := os.Remove(f.file); err != nil {
							t.Fatal(err)
						}
					}
				}
				return providerCheckResponse(http.StatusOK, f.responseFor(r)), nil
			}
			f.store.hook = func(n int, row *Record) (*Record, error) {
				if n == 2 {
					switch change {
					case "owner incarnation":
						row.Owner.RunIncarnationID = "replacement"
					case "binding revision":
						row.BindingRevision = "replacement-revision"
					case "row unavailable":
						return nil, ErrUnavailable
					case "bookkeeping only":
						row.Version++
						row.UpdatedAt = row.UpdatedAt.Add(time.Second)
					}
				}
				return row, nil
			}
			receipt, err := f.check(t.Context(), providerCheckTestAudit)
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			want := "superseded"
			if change == "bookkeeping only" {
				want = "snapshot"
			}
			if f.calls != 2 || receipt.SelfLookup != "accepted" || receipt.Applicability != want {
				t.Fatalf("rotation result=%+v calls=%d", receipt, f.calls)
			}
		})
	}
}

func TestProviderVerificationProtocolFailuresDoNotProbeOtherOperations(t *testing.T) {
	for _, tc := range []struct {
		name, self, outcome, reason string
		status, calls               int
	}{
		{"denied", `{"errors":["private provider diagnostics"]}`, "denied", "provider_self_lookup_denied", 403, 1},
		{"not found", `{}`, "unavailable", "provider_self_lookup_unavailable", 404, 1},
		{"limited use", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":1,"ttl":120}}`, "limited_use", "limited_use_token_not_supported", 200, 1},
		{"batch token", `{"data":{"id":"synthetic-verification-material","type":"batch","num_uses":0,"ttl":120}}`, "unsupported_token", "token_type_not_supported", 200, 1},
		{"wrong identity", `{"data":{"id":"another-material","type":"service","num_uses":0,"ttl":120}}`, "malformed", "provider_response_invalid", 200, 1},
		{"fractional TTL", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":0,"ttl":1.5}}`, "malformed", "provider_response_invalid", 200, 1},
		{"missing uses", `{"data":{"id":"synthetic-verification-material","type":"service","ttl":120}}`, "malformed", "provider_response_invalid", 200, 1},
		{"negative uses", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":-1,"ttl":120}}`, "malformed", "provider_response_invalid", 200, 1},
		{"duplicate JSON", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":0,"ttl":120,"ttl":121}}`, "malformed", "provider_response_invalid", 200, 1},
		{"wrapped response", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":0,"ttl":120},"wrap_info":{"token":"private-wrapper"}}`, "malformed", "provider_response_invalid", 200, 1},
		{"bad expiry", `{"data":{"id":"synthetic-verification-material","type":"service","num_uses":0,"ttl":120,"expire_time":"tomorrow"}}`, "malformed", "provider_response_invalid", 200, 1},
		{"oversized body", strings.Repeat("x", 65537), "unavailable", "provider_self_lookup_unavailable", 200, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			f.response = func(*http.Request) (*http.Response, error) { return providerCheckResponse(tc.status, tc.self), nil }
			receipt, err := f.check(t.Context(), providerCheckTestAudit)
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			if receipt.SelfLookup != tc.outcome || receipt.ReasonCode != tc.reason || f.calls != tc.calls || receipt.Capabilities.Issue != "not_observed" {
				t.Fatalf("wrong partial failure: %+v calls=%d", receipt, f.calls)
			}
		})
	}
}

func TestProviderVerificationCapabilityReportsRequireAllExactPaths(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		valid      bool
		issue      string
	}{
		{"root", `{"data":{"custom/database/creds/readonly":["root"],"sys/leases/lookup":["root"],"sys/leases/renew":["root"],"sys/leases/revoke":["root"]}}`, true, "reported_present"},
		{"missing", `{"data":{"custom/database/creds/readonly":["deny"],"sys/leases/lookup":["read"],"sys/leases/renew":["read"],"sys/leases/revoke":["read"]}}`, true, "reported_missing"},
		{"missing path", `{"data":{"custom/database/creds/readonly":["read"]}}`, false, "not_observed"},
		{"extra path", `{"data":{"custom/database/creds/readonly":["read"],"sys/leases/lookup":["update"],"sys/leases/renew":["update"],"sys/leases/revoke":["update"],"arbitrary/path":["root"]}}`, false, "not_observed"},
		{"mixed denial", `{"data":{"custom/database/creds/readonly":["deny","read"],"sys/leases/lookup":["update"],"sys/leases/renew":["update"],"sys/leases/revoke":["update"]}}`, false, "not_observed"},
		{"unknown capability", `{"data":{"custom/database/creds/readonly":["future-access"],"sys/leases/lookup":["update"],"sys/leases/renew":["update"],"sys/leases/revoke":["update"]}}`, false, "not_observed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			f.response = func(r *http.Request) (*http.Response, error) {
				body := f.responseFor(r)
				if r.Method == http.MethodPost {
					body = tc.body
				}
				return providerCheckResponse(http.StatusOK, body), nil
			}
			receipt, err := f.check(t.Context(), providerCheckTestAudit)
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			if receipt.SelfLookup != "accepted" || receipt.Capabilities.Issue != tc.issue || (receipt.ReasonCode == "provider_capabilities_reported") != tc.valid {
				t.Fatalf("invalid capabilities result: %+v", receipt)
			}
		})
	}
}

func TestProviderVerificationExpiryAndCancellationKeepHistoricalScope(t *testing.T) {
	for _, tc := range []string{"short TTL", "already expired", "cancelled", "transport failure"} {
		t.Run(tc, func(t *testing.T) {
			f := newProviderCheckFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			f.response = func(r *http.Request) (*http.Response, error) {
				if tc == "transport failure" {
					return nil, errors.New("private endpoint and credential diagnostics")
				}
				body := f.responseFor(r)
				if f.calls == 1 {
					switch tc {
					case "short TTL":
						body = fmt.Sprintf(`{"data":{"id":%q,"type":"service","num_uses":0,"ttl":5}}`, f.token)
					case "already expired":
						body = fmt.Sprintf(`{"data":{"id":%q,"type":"service","num_uses":0,"ttl":120,"expire_time":%q}}`, f.token, f.now.Add(-time.Second).Format(time.RFC3339))
					case "cancelled":
						cancel()
					}
				}
				return providerCheckResponse(200, body), nil
			}
			receipt, err := f.check(ctx, func(ctx context.Context, phase string, _ ProviderCheckReceipt) error {
				if phase == "result" && ctx.Err() != nil {
					t.Error("result audit inherited caller cancellation")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			assertProviderCheckSafe(t, receipt)
			if tc == "short TTL" && (receipt.EvidenceExpiresAt == nil || !receipt.EvidenceExpiresAt.Equal(f.now.Add(5*time.Second))) {
				t.Fatal("provider TTL did not bound evidence")
			}
			if tc == "already expired" && receipt.Applicability != "expired" {
				t.Fatal("expired token observation remained applicable")
			}
			if (tc == "cancelled" || tc == "transport failure") && f.calls != 1 {
				t.Fatal("failed operation was retried")
			}
		})
	}
}

func TestProviderVerificationCooldownIncludesFailures(t *testing.T) {
	f := newProviderCheckFixture(t)
	f.response = func(*http.Request) (*http.Response, error) {
		return providerCheckResponse(403, `{"errors":["denied"]}`), nil
	}
	if _, err := f.check(t.Context(), providerCheckTestAudit); err != nil {
		t.Fatal(err)
	}
	if receipt, err := f.check(t.Context(), providerCheckTestAudit); receipt != nil || !errors.Is(err, ErrProviderCheckRateLimited) || f.calls != 1 {
		t.Fatalf("failed check escaped cooldown: %v %v", receipt, err)
	}
	f.now = f.now.Add(time.Minute)
	if _, err := f.check(t.Context(), providerCheckTestAudit); err != nil || f.calls != 2 {
		t.Fatalf("cooldown did not expire: %v", err)
	}
}

func TestProviderVerificationLimitsConcurrentBindingsWithoutGrowingState(t *testing.T) {
	f := newProviderCheckFixture(t)
	var calls atomic.Int32
	entered := make(chan struct{}, 4)
	release := make(chan struct{})
	factory := func(context.Context) (*http.Client, func(), error) {
		return &http.Client{Transport: providerCheckTestTransport(func(*http.Request) (*http.Response, error) {
			calls.Add(1)
			entered <- struct{}{}
			<-release
			return providerCheckResponse(403, `{}`), nil
		})}, func() {}, nil
	}
	bindings := make([]Binding, 5)
	for i := range bindings {
		b := f.binding
		b.ID = fmt.Sprintf("binding-%d", i)
		b.ConsumerID = fmt.Sprintf("consumer-%d", i)
		b.Revision = f.provider.Revision(b.ConsumerID, b.MaxTTL, b.RenewIncrement)
		var err error
		b.Verification, err = NewVaultVerification(f.provider, f.profile, factory)
		if err != nil {
			t.Fatal(err)
		}
		bindings[i] = b
	}
	m, err := NewManager(&providerCheckMultiStore{bindings: bindings, template: f.row}, &Keyring{}, bindings, func(context.Context, Owner, string) error { panic("owner check") })
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errorsOut := make(chan error, 4)
	for i := range 4 {
		wg.Go(func() {
			_, err := m.CheckProvider(t.Context(), f.row.Owner.TenantID, bindings[i].ID, bindings[i].Revision, f.profile, providerCheckTestAudit)
			errorsOut <- err
		})
	}
	for range 4 {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("bounded checks did not enter")
		}
	}
	if _, err := m.CheckProvider(t.Context(), f.row.Owner.TenantID, bindings[0].ID, bindings[0].Revision, f.profile, providerCheckTestAudit); !errors.Is(err, ErrProviderCheckBusy) {
		t.Fatalf("same binding was not blocked: %v", err)
	}
	if _, err := m.CheckProvider(t.Context(), f.row.Owner.TenantID, bindings[4].ID, bindings[4].Revision, f.profile, providerCheckTestAudit); !errors.Is(err, ErrProviderCheckBusy) {
		t.Fatalf("global concurrency exceeded: %v", err)
	}
	close(release)
	wg.Wait()
	close(errorsOut)
	for err := range errorsOut {
		if err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 4 || len(m.verificationSlots) != len(bindings) || m.verificationInflight != 0 {
		t.Fatal("concurrency state grew or was not released")
	}
}

type providerCheckMultiStore struct {
	healthTrapStore
	bindings []Binding
	template *Record
}

func (s *providerCheckMultiStore) Get(_ context.Context, tenant, id string) (*Record, error) {
	for _, b := range s.bindings {
		if b.ID == id {
			r := clone(s.template)
			r.ID = id
			r.Owner.TenantID = tenant
			r.Owner.ConsumerID = b.ConsumerID
			r.BindingID = b.ID
			r.BindingRevision = b.Revision
			return r, nil
		}
	}
	return nil, ErrNotFound
}
