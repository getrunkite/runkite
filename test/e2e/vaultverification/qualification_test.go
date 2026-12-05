package vaultverification_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/credentials"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
)

const fullCapabilities = `path "database/creds/readonly" { capabilities = ["read"] }
path "sys/leases/lookup" { capabilities = ["update"] }
path "sys/leases/renew" { capabilities = ["update"] }
path "sys/leases/revoke" { capabilities = ["update"] }
`

type readonlyLifecycleStore struct{ credentials.Store }

func (readonlyLifecycleStore) Create(context.Context, *credentials.Record) (*credentials.Record, bool, error) {
	panic("provider qualification attempted lifecycle creation after setup")
}
func (readonlyLifecycleStore) CAS(context.Context, *credentials.Record, int64) (*credentials.Record, error) {
	panic("provider qualification attempted lifecycle mutation")
}
func (readonlyLifecycleStore) ListUnresolved(context.Context, int) ([]*credentials.Record, error) {
	panic("provider qualification attempted reconciliation")
}

type checkCase struct {
	t        *testing.T
	vault    *vaultFixture
	database *sqlite.SQLiteStore
	ledger   credentials.Store
	manager  *credentials.Manager
	row      *credentials.Record
	before   *credentials.Record
	binding  credentials.Binding
	profile  string
	token    string
	file     string
	offset   int64
	observer *callObserver
	evidence *caseEvidence
	phases   []string
}

func newCheckCase(t *testing.T, vault *vaultFixture, token, address string, denySubnet bool) *checkCase {
	t.Helper()
	if address == "" {
		address = vault.address
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal("invalid owned fixture origin")
	}
	subnet := vault.ip.String() + "/32"
	if denySubnet {
		subnet = "10.255.255.254/32"
		if subnet == vault.ip.String()+"/32" {
			subnet = "192.168.255.254/32"
		}
	}
	policy := &connector.DestinationPolicy{Name: "qualification-vault", Revision: "1", AllowedHosts: []string{u.Hostname()}, AllowedPorts: []int{vault.port}, AllowedPrivateCIDRs: []string{subnet}}
	factory, _, err := connector.NewProviderVerificationClientFactory(address, policy)
	if err != nil {
		t.Fatal("production verification destination factory rejected fixture registration")
	}
	directory := t.TempDir()
	file := filepath.Join(directory, "management-token-private")
	if err := os.WriteFile(file, []byte(token), 0600); err != nil {
		t.Fatal("could not write private synthetic management material")
	}
	provider, err := credentials.NewVaultProvider(credentials.VaultConfig{Address: address, TokenFile: file, Mount: "database", Role: "readonly"})
	if err != nil {
		t.Fatal("could not register owned provider")
	}
	observer := &callObserver{counts: map[string]int{}, token: token, sameSnapshot: true}
	profile := "qualification-profile-" + uuid.NewString()
	verification, err := credentials.NewVaultVerification(provider, profile, func(ctx context.Context) (*http.Client, func(), error) {
		client, cleanup, err := factory(ctx)
		if err != nil {
			return client, cleanup, err
		}
		observer.next = client.Transport
		client.Transport = observer
		return client, cleanup, nil
	})
	if err != nil {
		t.Fatal("could not register production verification core")
	}
	db, err := sqlite.New(filepath.Join(directory, "qualification.db"))
	if err != nil {
		t.Fatal("could not open owned SQLite ledger")
	}
	t.Cleanup(func() { _ = db.Close() })
	if db.Init(t.Context()) != nil {
		t.Fatal("could not initialize owned SQLite ledger")
	}
	ledger, err := db.CredentialLeaseStorage()
	if err != nil {
		t.Fatal("could not obtain owned lifecycle store")
	}
	consumer := "qualification-consumer-" + uuid.NewString()
	binding := credentials.Binding{ID: "qualification-database", ConsumerID: consumer, MaxTTL: time.Minute, RenewIncrement: 30 * time.Second, Provider: provider, Verification: verification}
	binding.Revision = provider.Revision(consumer, binding.MaxTTL, binding.RenewIncrement)
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal("could not create disposable in-memory keyring")
	}
	keys, err := credentials.NewKeyring("qualification", map[string][]byte{"qualification": key})
	clear(key)
	if err != nil {
		t.Fatal("could not create disposable in-memory keyring")
	}
	manager, err := credentials.NewManager(readonlyLifecycleStore{ledger}, keys, []credentials.Binding{binding}, func(context.Context, credentials.Owner, string) error {
		panic("management verification called runtime owner checker")
	})
	if err != nil {
		t.Fatal("could not create production lifecycle manager")
	}
	now := time.Now().UTC()
	owner := credentials.Owner{TenantID: "qualification-tenant", RunID: "qualification-run", RunIncarnationID: uuid.NewString(), Generation: 1, ActionID: uuid.NewString(), ConsumerID: consumer}
	leaseRef, err := manager.ReferenceFor(owner, binding.ID)
	if err != nil {
		t.Fatal("could not derive the production opaque lease reference")
	}
	ctx := tenant.ScopedContext(t.Context(), owner.TenantID)
	row, created, err := ledger.Create(ctx, &credentials.Record{ID: leaseRef, Owner: owner, BindingID: binding.ID, BindingRevision: binding.Revision, State: credentials.StateIssuing, Version: 1, CreatedAt: now, UpdatedAt: now, OperationDeadline: now.Add(time.Minute)})
	if err != nil || !created {
		t.Fatal("could not seed synthetic lease metadata")
	}
	// This is synthetic retained metadata, explicitly not an issued credential.
	row.State, row.ReasonCode, row.Version = credentials.StateNotIssued, "issuance_not_sent", 2
	row, err = ledger.CAS(ctx, row, 1)
	if err != nil {
		t.Fatal("could not label synthetic row as not issued")
	}
	before, err := ledger.Get(ctx, owner.TenantID, row.ID)
	if err != nil {
		t.Fatal("could not snapshot synthetic lifecycle row")
	}
	c := &checkCase{t: t, vault: vault, database: db, ledger: ledger, manager: manager, row: row, before: before, binding: binding, profile: profile, token: token, file: file, observer: observer, offset: vault.auditOffset(t), evidence: &caseEvidence{Name: t.Name(), Status: "running"}}
	if vault.evidence != nil {
		vault.evidence.Cases = append(vault.evidence.Cases, c.evidence)
	}
	t.Cleanup(c.finish)
	return c
}

func (c *checkCase) audit(ctx context.Context, phase string, receipt credentials.ProviderCheckReceipt) error {
	c.phases = append(c.phases, phase)
	return c.database.WriteAuditEvent(tenant.ScopedContext(ctx, c.row.Owner.TenantID), &models.AuditEvent{ID: "provider-check-" + receipt.CheckID + "-" + phase, TS: time.Now().UTC(), TenantID: c.row.Owner.TenantID, Actor: "qualification-operator", Action: "credential.provider_check." + phase, ResourceType: "credential_lease", ResourceID: c.row.ID, Decision: "allow", ReasonCode: "provider_check_" + phase, Attrs: map[string]any{"receipt": receipt}})
}

func (c *checkCase) run() *credentials.ProviderCheckReceipt {
	c.t.Helper()
	ctx := tenant.ScopedContext(c.t.Context(), c.row.Owner.TenantID)
	receipt, err := c.manager.CheckProvider(ctx, c.row.Owner.TenantID, c.row.ID, c.binding.Revision, c.profile, c.audit)
	if err != nil || receipt == nil {
		c.t.Fatal("production provider check failed before an audited receipt")
	}
	c.evidence.Receipt = receipt
	if receipt.CompletedAt == nil || receipt.Scope != "historical_serving_replica" || receipt.DatabaseAccess != "unverified" || receipt.TenantID != c.row.Owner.TenantID || receipt.LeaseRef != c.row.ID || receipt.BindingRevision != c.binding.Revision || receipt.ProfileRevision != c.profile {
		c.t.Fatal("provider receipt lost its exact historical scope")
	}
	if !reflect.DeepEqual(c.phases, []string{"start", "result"}) {
		c.t.Fatal("required audit phases were not recorded")
	}
	rows, err := c.database.SearchAuditEvents(ctx, &models.AuditSearchRequest{TenantID: c.row.Owner.TenantID, Limit: 10})
	if err != nil || len(rows) != 2 {
		c.t.Fatal("provider check audit was not persisted in real SQLite")
	}
	return receipt
}

func (c *checkCase) finish() {
	c.t.Helper()
	defer func() {
		c.evidence.Status = "pass"
		if c.t.Failed() {
			c.evidence.Status = "fail"
		}
		c.token = ""
		c.observer.token = ""
	}()
	counts, same := c.observer.snapshot()
	c.evidence.TransportCalls = counts
	c.evidence.CapturedSnapshotUnchanged = same
	if c.evidence.VaultRequests == nil {
		c.evidence.VaultRequests = c.vault.auditCounts(c.t, c.token, c.offset)
		c.evidence.VaultAuditCorrelation = "exact_token_hmac"
	}
	if c.evidence.VaultAuditCorrelation == "exact_token_hmac" && !reflect.DeepEqual(counts, c.evidence.VaultRequests) {
		c.t.Error("real Vault token-HMAC audit counts differ from observed production transport calls")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(c.t.Context()), 5*time.Second)
	defer cancel()
	actual, err := c.ledger.Get(tenant.ScopedContext(ctx, c.row.Owner.TenantID), c.row.Owner.TenantID, c.row.ID)
	c.evidence.LifecycleUnchanged = err == nil && reflect.DeepEqual(c.before, actual)
	if !c.evidence.LifecycleUnchanged {
		c.t.Error("provider check changed durable lifecycle metadata or private cleanup material")
	}
	if !same {
		c.t.Error("two provider requests did not use one captured management snapshot")
	}
	for _, name := range []string{"credential_issuance", "lease_lookup", "lease_renew", "lease_revoke", "unexpected"} {
		if counts[name] != 0 || c.evidence.VaultRequests[name] != 0 {
			c.t.Error("provider check attempted an unrelated provider operation")
		}
	}
	c.evidence.Status = "pass"
	if c.t.Failed() {
		c.evidence.Status = "fail"
	}
}

func (c *checkCase) assertCalls(self, capabilities int) {
	c.t.Helper()
	counts, _ := c.observer.snapshot()
	if counts["self_lookup"] != self || counts["capabilities_self"] != capabilities {
		c.t.Fatalf("wrong checker operation counts: self=%d capabilities=%d", counts["self_lookup"], counts["capabilities_self"])
	}
	counts = c.vault.auditCounts(c.t, c.token, c.offset)
	c.evidence.VaultRequests = counts
	c.evidence.VaultAuditCorrelation = "exact_token_hmac"
	if counts["self_lookup"] != self || counts["capabilities_self"] != capabilities {
		c.t.Fatalf("real Vault audit did not corroborate operation counts: self=%d capabilities=%d", counts["self_lookup"], counts["capabilities_self"])
	}
}

func (c *checkCase) assertRejectedCalls() {
	c.t.Helper()
	counts, same := c.observer.snapshot()
	if !same || counts["self_lookup"] != 1 || len(counts) != 1 {
		c.t.Fatal("rejected-token check did not make exactly one captured-token self lookup")
	}
	matched, window := c.vault.auditEvidence(c.t, c.token, c.offset)
	if len(matched) != 0 || window["self_lookup"] != 1 || len(window) != 1 {
		c.t.Fatal("exclusive real Vault rejected-token window did not contain exactly one unattributed self lookup")
	}
	c.evidence.VaultRequests = window
	c.evidence.VaultAuditCorrelation = "exclusive_rejected_request_window"
	c.evidence.Notes = append(c.evidence.Notes, "Vault rejected this token without an audit identity matching its token HMAC. Counts use the exclusive checker window before any root audit-hash control request, not authenticated token identity evidence.")
}

func TestLiveVaultProviderQualification(t *testing.T) {
	f := startVault(t)
	evidence := &qualificationEvidence{SchemaVersion: 1, Status: "running", StartedAt: time.Now().UTC(), VaultVersion: f.version, Topology: "normal Vault TLS child and Go qualification in one isolated Linux container; production DNS-pinned exact-origin factory; real SQLite", NonClaims: []string{"downstream database login or permissions", "Vault HA or Enterprise namespaces", "distributed rate limiting or durable verification cache", "public cloud or production credentials", "CLI process deployment or arbitrary worker networking"}, Cases: []*caseEvidence{}}
	t.Cleanup(func() {
		evidence.CompletedAt = time.Now().UTC()
		evidence.Status = "pass"
		if t.Failed() {
			evidence.Status = "fail"
		}
		f.writeEvidence(t, evidence)
	})
	f.evidence = evidence
	run := func(name string, fn func(*testing.T) *checkCase) { t.Run(name, func(t *testing.T) { _ = fn(t) }) }
	run("normal_full_capabilities", func(t *testing.T) *checkCase {
		c := newCheckCase(t, f, f.token(t, inspectionPolicy+fullCapabilities, 0, "10m"), "", false)
		r := c.run()
		if r.SelfLookup != "accepted" || r.ReasonCode != "provider_capabilities_reported" || r.Applicability != "snapshot" || r.Capabilities != (credentials.ProviderCheckCapabilities{Issue: "reported_present", LeaseLookup: "reported_present", Renew: "reported_present", Revoke: "reported_present"}) {
			t.Fatalf("real Vault protocol mismatch: self=%s reason=%s capabilities=%+v", r.SelfLookup, r.ReasonCode, r.Capabilities)
		}
		c.assertCalls(1, 1)
		return c
	})
	run("mixed_capabilities", func(t *testing.T) *checkCase {
		policy := inspectionPolicy + `path "database/creds/readonly" { capabilities = ["read"] }
path "sys/leases/lookup" { capabilities = ["update"] }
path "sys/leases/revoke" { capabilities = ["deny"] }
`
		c := newCheckCase(t, f, f.token(t, policy, 0, "10m"), "", false)
		r := c.run()
		if r.SelfLookup != "accepted" || r.Capabilities != (credentials.ProviderCheckCapabilities{Issue: "reported_present", LeaseLookup: "reported_present", Renew: "reported_missing", Revoke: "reported_missing"}) {
			t.Fatal("real Vault missing or explicit-deny capability was misrepresented")
		}
		c.assertCalls(1, 1)
		return c
	})
	run("self_lookup_denied", func(t *testing.T) *checkCase {
		c := newCheckCase(t, f, f.token(t, `path "sys/capabilities-self" { capabilities = ["update"] }`+"\n"+fullCapabilities, 0, "10m"), "", false)
		if r := c.run(); r.SelfLookup != "denied" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("self-lookup denial was not isolated")
		}
		c.assertCalls(1, 0)
		return c
	})
	run("capabilities_self_denied", func(t *testing.T) *checkCase {
		c := newCheckCase(t, f, f.token(t, `path "auth/token/lookup-self" { capabilities = ["read"] }`+"\n"+fullCapabilities, 0, "10m"), "", false)
		if r := c.run(); r.SelfLookup != "accepted" || r.ReasonCode != "provider_capabilities_unavailable" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("capability denial erased or overstated the self observation")
		}
		c.assertCalls(1, 1)
		return c
	})
	run("parameter_constraints", func(t *testing.T) *checkCase {
		policy := inspectionPolicy + `path "database/creds/readonly" { capabilities = ["read"] }
path "sys/leases/lookup" {
 capabilities = ["update"]
 allowed_parameters = { "lease_id" = ["database/creds/readonly/allowed-synthetic-id"] }
}
path "sys/leases/renew" { capabilities = ["update"] }
path "sys/leases/revoke" { capabilities = ["update"] }
`
		c := newCheckCase(t, f, f.token(t, policy, 0, "10m"), "", false)
		if r := c.run(); r.Capabilities.LeaseLookup != "reported_present" {
			t.Fatal("path capability was not reported independently of parameters")
		}
		c.assertCalls(1, 1)
		// This separate harness control is outside the already captured check
		// window. The invented ID is not a real cleanup handle or issued lease.
		status, control, err := f.request(t.Context(), http.MethodPost, "sys/leases/lookup", c.token, map[string]string{"lease_id": "database/creds/readonly/allowed-synthetic-id"})
		if err != nil || status != http.StatusBadRequest {
			t.Fatal("allowed invented-ID control did not reach the real Vault metadata lookup")
		}
		controlErrors, ok := control["errors"].([]any)
		if !ok || len(controlErrors) != 1 || controlErrors[0] != "invalid lease" {
			t.Fatal("allowed invented-ID control did not observe the expected provider invalid-lease result")
		}
		status, _, err = f.request(t.Context(), http.MethodPost, "sys/leases/lookup", c.token, map[string]string{"lease_id": "database/creds/readonly/disallowed-synthetic-id"})
		if err != nil || status != http.StatusForbidden {
			t.Fatal("real Vault did not enforce the separately tested parameter restriction")
		}
		c.evidence.Notes = []string{"Separate harness-only invented-ID metadata lookups returned HTTP 400 for the allowed parameter and HTTP 403 for the disallowed parameter after the captured check window. Neither control was part of CheckProvider."}
		return c
	})
	run("token_rotation", func(t *testing.T) *checkCase {
		first := f.token(t, inspectionPolicy+fullCapabilities, 0, "10m")
		second := f.token(t, inspectionPolicy, 0, "10m")
		c := newCheckCase(t, f, first, "", false)
		c.observer.afterFirst = func() {
			if os.WriteFile(c.file, []byte(second), 0600) != nil {
				t.Error("could not rotate private synthetic material")
			}
		}
		if r := c.run(); r.SelfLookup != "accepted" || r.Capabilities.Issue != "reported_present" || r.Applicability != "superseded" {
			t.Fatal("rotation mixed token observations or retained applicability")
		}
		c.assertCalls(1, 1)
		return c
	})
	run("revoked_token", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 0, "10m")
		f.call(t, http.MethodPost, "auth/token/revoke", f.root, map[string]string{"token": token}, http.StatusNoContent)
		c := newCheckCase(t, f, token, "", false)
		if r := c.run(); r.SelfLookup != "denied" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("revoked token was accepted")
		}
		c.assertRejectedCalls()
		return c
	})
	run("expired_token", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 0, "1s")
		time.Sleep(1500 * time.Millisecond)
		c := newCheckCase(t, f, token, "", false)
		if r := c.run(); r.SelfLookup != "denied" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("expired token was accepted")
		}
		c.assertRejectedCalls()
		return c
	})
	run("limited_four_uses", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 4, "10m")
		c := newCheckCase(t, f, token, "", false)
		if r := c.run(); r.SelfLookup != "limited_use" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("limited-use token did not stop before capabilities")
		}
		c.assertCalls(1, 0)
		lookup := f.call(t, http.MethodPost, "auth/token/lookup", f.root, map[string]string{"token": token}, http.StatusOK)
		data, ok := lookup["data"].(map[string]any)
		if !ok || data["num_uses"] != float64(3) {
			t.Fatal("the single metadata lookup did not consume exactly one synthetic token use")
		}
		c.evidence.Notes = []string{"A separate root-authenticated control lookup confirmed three remaining uses after the checker consumed one of four; no capabilities request followed."}
		return c
	})
	run("limited_final_use", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 1, "10m")
		c := newCheckCase(t, f, token, "", false)
		r := c.run()
		if r.SelfLookup == "accepted" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("final-use token gained a follow-up capability request")
		}
		c.assertCalls(1, 0)
		status, _, err := f.request(t.Context(), http.MethodPost, "auth/token/lookup", f.root, map[string]string{"token": token})
		if err != nil {
			t.Fatal("final-use control observation unavailable")
		}
		c.evidence.Notes = []string{fmt.Sprintf("Final-use characterization only: self_lookup=%s; separate root token lookup HTTP %d. The test does not assume the provider's final-use response label.", r.SelfLookup, status)}
		return c
	})
	run("wrong_tls_identity", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 0, "10m")
		c := newCheckCase(t, f, token, fmt.Sprintf("https://%s:%d", f.ip, f.port), false)
		if r := c.run(); r.SelfLookup != "unavailable" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("wrong certificate identity was accepted")
		}
		counts, _ := c.observer.snapshot()
		if counts["self_lookup"] != 1 {
			t.Fatal("TLS identity test did not exercise the production guard")
		}
		matched, window := f.auditEvidence(t, token, c.offset)
		c.evidence.VaultRequests = window
		c.evidence.VaultAuditCorrelation = "exclusive_no_request_window"
		if len(matched) != 0 || len(window) != 0 {
			t.Fatal("wrong TLS identity delivered an authenticated request")
		}
		return c
	})
	run("denied_subnet", func(t *testing.T) *checkCase {
		token := f.token(t, inspectionPolicy+fullCapabilities, 0, "10m")
		c := newCheckCase(t, f, token, "", true)
		if r := c.run(); r.SelfLookup != "unavailable" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("disallowed private destination was accepted")
		}
		counts, _ := c.observer.snapshot()
		if counts["self_lookup"] != 1 {
			t.Fatal("subnet denial did not exercise the production guard")
		}
		matched, window := f.auditEvidence(t, token, c.offset)
		c.evidence.VaultRequests = window
		c.evidence.VaultAuditCorrelation = "exclusive_no_request_window"
		if len(matched) != 0 || len(window) != 0 {
			t.Fatal("denied subnet delivered an authenticated request")
		}
		return c
	})
	run("untrusted_ca", func(t *testing.T) *checkCase {
		otherTLS, err := makeFixtureTLS(suiteTLS.host)
		if err != nil {
			t.Fatal("could not create the separate untrusted fixture CA")
		}
		t.Cleanup(func() { _ = os.RemoveAll(otherTLS.directory) })
		// Bootstrap trusts this second CA explicitly, but the production client
		// still uses the original process trust source established by TestMain.
		other := startVaultTLS(t, otherTLS)
		other.evidence = evidence
		token := other.token(t, inspectionPolicy+fullCapabilities, 0, "10m")
		f.remember(other.secrets...)
		c := newCheckCase(t, other, token, "", false)
		if r := c.run(); r.SelfLookup != "unavailable" || r.Capabilities.Issue != "not_observed" {
			t.Fatal("the production verifier accepted a separate untrusted certificate authority")
		}
		counts, _ := c.observer.snapshot()
		if counts["self_lookup"] != 1 {
			t.Fatal("untrusted CA case did not exercise the production transport")
		}
		matched, window := other.auditEvidence(t, token, c.offset)
		c.evidence.VaultRequests = window
		c.evidence.VaultAuditCorrelation = "exclusive_no_request_window"
		if len(matched) != 0 || len(window) != 0 {
			t.Fatal("untrusted TLS delivered an authenticated HTTP request")
		}
		c.evidence.Notes = []string{"A separate real Vault instance used the same owned DNS alias and a different generated CA. Only its private bootstrap client trusted that CA; the production verifier rejected it."}
		return c
	})
	run("page_reads", func(t *testing.T) *checkCase {
		c := newCheckCase(t, f, f.token(t, inspectionPolicy+fullCapabilities, 0, "10m"), "", false)
		if os.Remove(c.file) != nil {
			t.Fatal("could not remove synthetic token before metadata reads")
		}
		server := api.NewServer(c.database, nil, nil, nil)
		server.SetCredentialManager(c.manager)
		provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"qualification-admin": {Name: "qualification-operator", Permissions: []string{"admin"}}, "qualification-reviewer": {Name: "qualification-reviewer", TenantID: c.row.Owner.TenantID, Permissions: []string{auth.GovernanceReadPermission}}})
		handler := auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{}, server.Handler())
		for _, prefix := range []string{"/admin-api", "/review-api"} {
			for _, suffix := range []string{"", "/" + c.row.ID} {
				path := prefix + "/credential-leases" + suffix
				key := "qualification-reviewer"
				if prefix == "/admin-api" {
					path += "?tenant_id=" + url.QueryEscape(c.row.Owner.TenantID)
					key = "qualification-admin"
				}
				request := httptest.NewRequest(http.MethodGet, path, nil)
				request.Header.Set("X-API-Key", key)
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != http.StatusOK {
					t.Fatalf("actual API metadata route failed: HTTP %d", response.Code)
				}
				if prefix == "/review-api" && strings.Contains(response.Body.String(), "provider_check") {
					t.Fatal("Review received global management-token check configuration")
				}
			}
		}
		c.assertCalls(0, 0)
		rows, err := c.database.SearchAuditEvents(t.Context(), &models.AuditSearchRequest{TenantID: c.row.Owner.TenantID, Limit: 10})
		if err != nil || len(rows) != 0 {
			t.Fatal("page reads wrote provider-check audit")
		}
		c.evidence.Notes = []string{"Actual authenticated Admin and Review list/detail handlers succeeded with the private management-token file absent and made zero Vault requests."}
		return c
	})
}
