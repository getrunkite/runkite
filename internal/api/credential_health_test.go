package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/credentials"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
)

// A metadata read must not become lease lookup, renewal, issuance or cleanup.
type metadataOnlyProvider struct{ SensitiveConfiguration string }

func (*metadataOnlyProvider) Issue(context.Context) (credentials.Grant, error) {
	panic("credential page invoked Issue")
}
func (*metadataOnlyProvider) Renew(context.Context, string, time.Duration) (credentials.Grant, error) {
	panic("credential page invoked Renew")
}
func (*metadataOnlyProvider) Revoke(context.Context, string) error {
	panic("credential page invoked Revoke")
}
func (*metadataOnlyProvider) Lookup(context.Context, string) (credentials.LeaseStatus, error) {
	panic("credential page invoked Lookup")
}

type metadataOnlyStore struct{ credentials.Store }

func (*metadataOnlyStore) Create(context.Context, *credentials.Record) (*credentials.Record, bool, error) {
	panic("credential page invoked Create")
}
func (*metadataOnlyStore) CAS(context.Context, *credentials.Record, int64) (*credentials.Record, error) {
	panic("credential page invoked CAS")
}
func (*metadataOnlyStore) ListUnresolved(context.Context, int) ([]*credentials.Record, error) {
	panic("credential page invoked reconciliation scan")
}

func TestCredentialHealthActualReadsAreTenantBoundAndSideEffectFree(t *testing.T) {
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
	before := map[string]*credentials.Record{}
	now := time.Now().UTC().Truncate(time.Second)
	for _, scope := range []string{"a", "b"} {
		ctx := tenant.ScopedContext(t.Context(), scope)
		row := &credentials.Record{
			ID:        "cred-" + strings.Repeat(scope, 56),
			Owner:     credentials.Owner{TenantID: scope, RunID: "run-" + scope, RunIncarnationID: "instance-" + scope, Generation: 1, ActionID: "action-" + scope, ConsumerID: "reporting"},
			BindingID: "database", BindingRevision: "recorded-revision", State: credentials.StateIssuing,
			Version: 1, CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute),
			OperationDeadline: now.Add(-45 * time.Second),
		}
		row, created, err := store.Create(ctx, row)
		if err != nil || !created {
			t.Fatal("seed credential intent", created, err)
		}
		row.Version++
		row.State = credentials.StateActive
		row.UpdatedAt = now
		row.ExpiresAt = now.Add(time.Minute)
		row.GrantedTTLSeconds = 120
		row.Renewable = true
		row.UseStartedAt = &now
		row.ProtectedHandle = "synthetic-private-cleanup-material"
		row, err = store.CAS(ctx, row, 1)
		if err != nil {
			t.Fatal(err)
		}
		before[scope] = row
	}
	keys, err := credentials.NewKeyring("fixture", map[string][]byte{"fixture": []byte(strings.Repeat("f", 32))})
	if err != nil {
		t.Fatal(err)
	}
	provider := &metadataOnlyProvider{SensitiveConfiguration: "synthetic-provider-config-must-not-leak"}
	manager, err := credentials.NewManager(&metadataOnlyStore{store}, keys, []credentials.Binding{{
		ID: "database", Revision: "recorded-revision", ConsumerID: "reporting", Provider: provider,
		MaxTTL: time.Minute, RenewIncrement: 30 * time.Second,
	}}, func(context.Context, credentials.Owner, string) error {
		panic("credential page invoked active checker")
	})
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(db, nil, nil, nil)
	s.SetCredentialManager(manager)
	primary := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"admin-a":  {Name: "admin", TenantID: "a", Permissions: []string{"admin"}},
		"read-a":   {Name: "reader", TenantID: "a", Permissions: []string{auth.GovernanceReadPermission}},
		"read-b":   {Name: "reader", TenantID: "b", Permissions: []string{auth.GovernanceReadPermission}},
		"ordinary": {Name: "ordinary", TenantID: "a", Permissions: []string{"read"}},
	})
	s.SetStrictPermissions(true)
	handler := auth.MiddlewareWithOpts(primary, nil, nil, auth.MiddlewareOpts{StrictPermissions: true}, s.Handler())
	id := before["a"].ID
	for _, tc := range []struct {
		path, key string
		status    int
		list      bool
	}{
		{"/admin-api/credential-leases?tenant_id=a", "admin-a", 200, true},
		{"/admin-api/credential-leases/" + id + "?tenant_id=a", "admin-a", 200, false},
		{"/review-api/credential-leases", "read-a", 200, true},
		{"/review-api/credential-leases/" + id, "read-a", 200, false},
		{"/review-api/credential-leases?tenant_id=b", "read-a", 403, true},
		{"/review-api/credential-leases/" + id + "?tenant_id=b", "read-a", 403, false},
		{"/admin-api/credential-leases", "admin-a", 400, true},
		{"/admin-api/credential-leases/" + id + "?tenant_id=b", "admin-a", 404, false},
		{"/review-api/credential-leases/" + id, "read-b", 404, false},
		{"/admin-api/credential-leases?tenant_id=a", "read-a", 403, true},
		{"/review-api/credential-leases", "ordinary", 403, true},
		{"/review-api/credential-leases", "", 401, true},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method+tc.path+tc.key, func(t *testing.T) {
				r := httptest.NewRequest(method, tc.path, nil)
				if tc.key != "" {
					r.Header.Set("Authorization", "Bearer "+tc.key)
				}
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, r)
				if w.Code != tc.status {
					t.Fatalf("status = %d, want %d: %s", w.Code, tc.status, w.Body.String())
				}
				raw := w.Body.String()
				for _, forbidden := range []string{before["b"].ID, "synthetic-private", "synthetic-provider", "SensitiveConfiguration", "protected_handle", "https://", "token_file"} {
					if strings.Contains(raw, forbidden) {
						t.Fatalf("metadata disclosed forbidden value %q", forbidden)
					}
				}
				if tc.status != 200 || raw == "" {
					return
				}
				var rows []credentialLeaseView
				if tc.list {
					if err := json.Unmarshal(w.Body.Bytes(), &rows); err != nil {
						t.Fatal(err)
					}
				} else {
					var row credentialLeaseView
					if err := json.Unmarshal(w.Body.Bytes(), &row); err != nil {
						t.Fatal(err)
					}
					rows = append(rows, row)
				}
				if len(rows) != 1 || rows[0].ID != id || rows[0].Owner.TenantID != "a" {
					t.Fatal("read escaped exact authenticated/selected tenant")
				}
				var health map[string]any
				healthRaw, err := json.Marshal(rows[0].Health)
				if err != nil || json.Unmarshal(healthRaw, &health) != nil {
					t.Fatal("decode health", err)
				}
				access := health["access_verification"].(map[string]any)
				if access["state"] != "unverified" || access["checked_at"] != nil || access["valid_until"] != nil || health["scope"] != "serving_replica" || health["schema_version"] != float64(1) {
					t.Fatalf("metadata invented verified access: %s", healthRaw)
				}
			})
		}
	}
	for scope, expected := range before {
		actual, err := store.Get(tenant.ScopedContext(t.Context(), scope), scope, expected.ID)
		if err != nil || !reflect.DeepEqual(actual, expected) {
			t.Fatalf("read changed durable credential metadata for %s: %v", scope, err)
		}
	}
}
