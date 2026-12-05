package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/credentials"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
)

type checkAuditStore struct {
	*sqlite.SQLiteStore
	failPhase string
	events    []models.AuditEvent
	onResult  func()
}

func (s *checkAuditStore) WriteAuditEvent(ctx context.Context, event *models.AuditEvent) error {
	if event.Action == "credential.provider_check.result" && s.onResult != nil {
		s.onResult()
	}
	if event.Action == "credential.provider_check."+s.failPhase {
		return errors.New("synthetic audit failure")
	}
	s.events = append(s.events, *event)
	return s.SQLiteStore.WriteAuditEvent(ctx, event)
}

type providerCheckAPIFixture struct {
	s        *Server
	store    *checkAuditStore
	h        http.Handler
	row      *credentials.Record
	body     string
	requests atomic.Int32
	admin    *auth.AdminSession
	reads    *providerCheckReadStore
}

type providerCheckReadStore struct {
	credentials.Store
	fail bool
}

func (s *providerCheckReadStore) Get(ctx context.Context, scope, id string) (*credentials.Record, error) {
	if s.fail {
		return nil, credentials.ErrUnavailable
	}
	return s.Store.Get(ctx, scope, id)
}

type providerCheckNoAuditStore struct{ state.Store }

func newProviderCheckAPIFixture(t *testing.T, failAudit string) *providerCheckAPIFixture {
	t.Helper()
	db, err := sqlite.New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	store, err := db.CredentialLeaseStorage()
	if err != nil {
		t.Fatal(err)
	}
	fixture := &providerCheckAPIFixture{store: &checkAuditStore{SQLiteStore: db, failPhase: failAudit}}
	const token = "synthetic-provider-check-token"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.requests.Add(1)
		if r.Header.Get("X-Vault-Token") != token {
			t.Error("wrong captured token")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/auth/token/lookup-self":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": token, "type": "service", "num_uses": 0, "ttl": 300, "expire_time": time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339Nano)}})
		case "/v1/sys/capabilities-self":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"database/creds/readonly": []string{"read"}, "sys/leases/lookup": []string{"update"}, "sys/leases/renew": []string{"update"}, "sys/leases/revoke": []string{"deny"}}})
		default:
			t.Error("unexpected provider operation", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(server.Close)
	tokenFile := filepath.Join(t.TempDir(), "synthetic-token")
	if err := os.WriteFile(tokenFile, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	vault, err := credentials.NewVaultProvider(credentials.VaultConfig{Address: server.URL, TokenFile: tokenFile, Mount: "database", Role: "readonly"})
	if err != nil {
		t.Fatal(err)
	}
	check, err := credentials.NewVaultVerification(vault, "verification-profile-1", func(context.Context) (*http.Client, func(), error) { return server.Client(), func() {}, nil })
	if err != nil {
		t.Fatal(err)
	}
	keys, err := credentials.NewKeyring("fixture", map[string][]byte{"fixture": []byte(strings.Repeat("f", 32))})
	if err != nil {
		t.Fatal(err)
	}
	revision := vault.Revision("reporting", time.Minute, 30*time.Second)
	fixture.reads = &providerCheckReadStore{Store: store}
	manager, err := credentials.NewManager(&metadataOnlyStore{fixture.reads}, keys, []credentials.Binding{{ID: "database", Revision: revision, ConsumerID: "reporting", Provider: vault, MaxTTL: time.Minute, RenewIncrement: 30 * time.Second, Verification: check}}, func(context.Context, credentials.Owner, string) error { panic("check called active owner checker") })
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	row, created, err := store.Create(tenant.ScopedContext(t.Context(), "a"), &credentials.Record{ID: "cred-" + strings.Repeat("a", 56), Owner: credentials.Owner{TenantID: "a", RunID: "run", RunIncarnationID: "instance", Generation: 1, ActionID: "action", ConsumerID: "reporting"}, BindingID: "database", BindingRevision: revision, State: credentials.StateIssuing, Version: 1, CreatedAt: now, UpdatedAt: now, OperationDeadline: now.Add(-time.Minute)})
	if err != nil || !created {
		t.Fatal("seed lease", created, err)
	}
	fixture.row = row
	fixture.s = NewServer(fixture.store, nil, nil, nil)
	fixture.s.SetCredentialManager(manager)
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"admin":  {Name: "operator", Permissions: []string{"admin"}},
		"review": {Name: "reviewer", TenantID: "a", Permissions: []string{auth.GovernanceReadPermission}},
		"legacy": {Name: "legacy"},
	})
	admins := auth.NewAdminSessionStore(0)
	fixture.admin, err = admins.Create(&auth.AuthResult{Identity: "operator", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	fixture.h = auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{AdminSessions: admins}, fixture.s.Handler())
	raw, _ := json.Marshal(credentialProviderCheckRequest{SchemaVersion: 1, ExpectedBindingRevision: revision, ExpectedProfileRevision: "verification-profile-1"})
	fixture.body = string(raw)
	return fixture
}

func (f *providerCheckAPIFixture) request(method, path, key, body string, cookie bool, csrf string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	if cookie {
		r.AddCookie(&http.Cookie{Name: auth.CookieAdminSession, Value: f.admin.ID})
	}
	if csrf != "" {
		r.Header.Set(auth.HeaderCSRF, csrf)
	}
	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)
	return w
}

func TestCredentialProviderCheckActualRouteAndAuditBoundaries(t *testing.T) {
	for _, phase := range []string{"", "start", "result"} {
		t.Run("audit_"+phase, func(t *testing.T) {
			f := newProviderCheckAPIFixture(t, phase)
			path := "/admin-api/credential-leases/" + f.row.ID
			for _, prefix := range []string{"/admin-api", "/review-api"} {
				key := "admin"
				query := "?tenant_id=a"
				if prefix == "/review-api" {
					key = "review"
					query = ""
				}
				rec := f.request("GET", prefix+"/credential-leases/"+f.row.ID+query, key, "", false, "")
				if rec.Code != 200 || f.requests.Load() != 0 || len(f.store.events) != 0 {
					t.Fatal("page read triggered check", rec.Code)
				}
				if prefix == "/review-api" && strings.Contains(rec.Body.String(), "provider_check") {
					t.Fatal("Review received provider verification configuration")
				}
			}
			rec := f.request("POST", path+"/check-provider?tenant_id=a", "admin", f.body, false, "")
			var response credentialProviderCheckResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(rec.Code, rec.Body.String())
			}
			want := 200
			if phase != "" {
				want = 503
			}
			if rec.Code != want {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if phase == "start" {
				if f.requests.Load() != 0 || response.Receipt != nil {
					t.Fatal("audit failure did external work")
				}
			} else {
				if f.requests.Load() != 2 || response.Receipt == nil || response.Receipt.SelfLookup != "accepted" || response.Receipt.Capabilities.Revoke != "reported_missing" || response.Receipt.DatabaseAccess != "unverified" {
					t.Fatal("wrong historical receipt", rec.Body.String())
				}
			}
			if phase != "" && response.AuditState != "unconfirmed" {
				t.Fatal("audit failure concealed")
			}
			if phase == "" {
				again := f.request("POST", path+"/check-provider?tenant_id=a", "admin", f.body, false, "")
				if again.Code != 429 || again.Header().Get("Retry-After") != "60" || f.requests.Load() != 2 {
					t.Fatal("cooldown not enforced")
				}
				var rejected credentialProviderCheckResponse
				if json.Unmarshal(again.Body.Bytes(), &rejected) != nil || rejected.Receipt != nil || rejected.AuditState != "not_started" {
					t.Fatal("preflight rejection invented an audit record", again.Body.String())
				}
			}
			raw, _ := json.Marshal(f.store.events)
			for _, secret := range []string{"synthetic-provider-check-token", "/v1/", "database/creds/readonly", "token_file", "policies", "accessor"} {
				if strings.Contains(rec.Body.String()+string(raw), secret) {
					t.Fatal("provider data escaped", secret)
				}
			}
			actual, err := f.s.credentialManager.Load().Get(t.Context(), "a", f.row.ID)
			if err != nil || actual.Version != f.row.Version || !actual.UpdatedAt.Equal(f.row.UpdatedAt) || actual.State != f.row.State {
				t.Fatal("check mutated lifecycle", err)
			}
		})
	}
}

func TestCredentialProviderCheckRejectsUntrustedTriggerBeforeProviderWork(t *testing.T) {
	f := newProviderCheckAPIFixture(t, "")
	path := "/admin-api/credential-leases/" + f.row.ID + "/check-provider?tenant_id=a"
	for _, tc := range []struct {
		path, key, body string
		cookie          bool
		csrf            string
		status          int
	}{
		{path, "review", f.body, false, "", 403}, {path, "legacy", f.body, false, "", 403}, {path, "", f.body, false, "", 401},
		{path, "", f.body, true, "", 403}, {path, "admin", `{"schema_version":1,"schema_version":1}`, false, "", 400},
		{path, "admin", `{"schema_version":1,"url":"https://example.com"}`, false, "", 400},
		{strings.Replace(path, "tenant_id=a", "tenant_id=b", 1), "admin", f.body, false, "", 404},
		{strings.Replace(path, "/admin-api/", "/review-api/", 1), "review", f.body, false, "", 403},
	} {
		rec := f.request("POST", tc.path, tc.key, tc.body, tc.cookie, tc.csrf)
		if rec.Code != tc.status {
			t.Fatalf("status=%d want=%d: %s", rec.Code, tc.status, rec.Body.String())
		}
	}
	if f.requests.Load() != 0 || len(f.store.events) != 0 {
		t.Fatal("denied request reached provider or audit")
	}
	rec := f.request("POST", path, "", f.body, true, f.admin.CSRF)
	if rec.Code != 200 {
		t.Fatal("valid Admin cookie/CSRF rejected", rec.Code, rec.Body.String())
	}
}

func TestCredentialProviderCheckManagerReplacementCannotReturnApplicableSnapshot(t *testing.T) {
	f := newProviderCheckAPIFixture(t, "")
	f.store.onResult = func() { f.s.SetCredentialManager(nil) }
	rec := f.request("POST", "/admin-api/credential-leases/"+f.row.ID+"/check-provider?tenant_id=a", "admin", f.body, false, "")
	var response credentialProviderCheckResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || rec.Code != 200 || response.Receipt == nil {
		t.Fatal(rec.Code, rec.Body.String(), err)
	}
	if response.ServingContext != "superseded" || response.Receipt.Applicability != "snapshot" {
		t.Fatal("replaced manager changed historical provider evidence", rec.Body.String())
	}
	attrs := f.store.events[len(f.store.events)-1].Attrs
	if attrs["applicability"] != response.Receipt.Applicability || attrs["check_reason_code"] != response.Receipt.ReasonCode {
		t.Fatal("returned receipt differs from audited receipt")
	}
	auditedExpiry, _ := json.Marshal(attrs["evidence_expires_at"])
	returnedExpiry, _ := json.Marshal(response.Receipt.EvidenceExpiresAt)
	if string(auditedExpiry) != string(returnedExpiry) {
		t.Fatal("returned expiry differs from audited receipt")
	}
}

func TestCredentialProviderCheckPreflightUnavailableUsesTypedNoStartEnvelope(t *testing.T) {
	for _, scenario := range []string{"audit_capability", "metadata"} {
		t.Run(scenario, func(t *testing.T) {
			f := newProviderCheckAPIFixture(t, "")
			if scenario == "audit_capability" {
				f.s.store = &providerCheckNoAuditStore{Store: f.store}
			} else {
				f.reads.fail = true
			}
			rec := f.request("POST", "/admin-api/credential-leases/"+f.row.ID+"/check-provider?tenant_id=a", "admin", f.body, false, "")
			var response credentialProviderCheckResponse
			if rec.Code != 503 || json.Unmarshal(rec.Body.Bytes(), &response) != nil || response.SchemaVersion != 1 || response.Receipt != nil || response.AuditState != "not_started" || response.ReasonCode == nil || response.ServingContext != "unchanged" {
				t.Fatal("invalid preflight failure contract", rec.Code, rec.Body.String())
			}
			if f.requests.Load() != 0 || len(f.store.events) != 0 {
				t.Fatal("preflight failure did provider work or audit")
			}
		})
	}
}
