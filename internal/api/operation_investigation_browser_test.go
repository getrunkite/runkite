package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

// TestOperationInvestigationBrowserFixture exposes only disposable, synthetic
// SQLite records on a fresh loopback listener for actual embedded-UI inspection.
// HTTP observations complement a separate visual record, never replace it.
func TestOperationInvestigationBrowserFixture(t *testing.T) {
	directory := os.Getenv("RUNKITE_INVESTIGATION_BROWSER_DIR")
	if directory == "" {
		t.Skip("opt-in synthetic embedded-UI fixture")
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	stop := filepath.Join(directory, "browser-stop")
	if _, err := os.Lstat(stop); !os.IsNotExist(err) {
		t.Fatal("fresh browser evidence directory required")
	}
	env := newActionAPIEnv(t, "json", "approved")
	pendingID := env.approve(t)
	// One actual synthetic managed request has an unverified response identity.
	env.setTool(func(w http.ResponseWriter, _ *http.Request, _ json.RawMessage) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"different","result":{}}`))
	})
	unknownID := env.call(t).Header().Get(headerConnectorActionID)
	beforeAction, actionErr := env.store.GetConnectorAction(env.ctx, unknownID)
	beforePending, pendingErr := env.store.GetPendingAction(env.ctx, pendingID)
	beforeRun, runErr := env.store.GetRun(env.ctx, "run")
	if unknownID == "" || actionErr != nil || beforeAction == nil || beforeAction.State != models.ConnectorActionOutcomeUnknown || pendingErr != nil || beforePending == nil || runErr != nil || beforeRun == nil {
		t.Fatal("browser fixture requires verified persisted source records")
	}
	expires := time.Now().Add(time.Hour).UTC()
	app := &models.PendingAction{ID: "pending-v2-browser-app", TenantID: "acme", RunID: "run", AgentID: "agent", Connector: "fixture", Tool: "write", Generation: 0, ArgsDigest: strings.Repeat("a", 64), PolicyRevision: env.s.policy.Revision(), RequiredApprovals: 1, Status: models.PendingStatusPending, ExpiresAt: &expires, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := env.store.CreatePendingAction(tenant.ScopedContext(t.Context(), "acme"), app); err != nil {
		t.Fatal(err)
	}
	beforeApp, appErr := env.store.GetPendingAction(env.ctx, app.ID)
	if appErr != nil || beforeApp == nil {
		t.Fatal("app fixture snapshot unavailable")
	}
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"qualification-admin":    {Name: "qualification-operator", Permissions: []string{"admin"}},
		"qualification-reviewer": {Name: "qualification-reviewer", TenantID: "acme", Permissions: []string{auth.GovernanceReadPermission}},
	})
	admins, reviewers := auth.NewAdminSessionStore(0), auth.NewReviewSessionStore(0)
	env.s.SetAdminSessions(&auth.AdminSessionHandlers{Store: admins, Provider: provider, Strict: true})
	env.s.SetReviewSessions(&auth.ReviewSessionHandlers{Store: reviewers, Provider: provider})
	handler := auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: admins, ReviewSessions: reviewers}, env.s.Handler())
	var mu sync.Mutex
	reads := map[string]int{}
	mutations := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/operation-investigations/") {
			mu.Lock()
			if r.Method == "GET" {
				reads[r.URL.Path]++
			} else {
				mutations++
			}
			mu.Unlock()
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	ready := map[string]any{"schema_version": 1, "url": server.URL, "tenant_id": "acme", "pending_id": pendingID, "unknown_action_id": unknownID, "app_pending_id": app.ID, "admin_path": "/admin/operation-investigations/connector-actions/" + unknownID + "?tenant_id=acme", "review_path": "/admin/review/operation-investigations/connector-actions/" + unknownID, "app_path": "/admin/operation-investigations/pending-actions/" + app.ID + "?tenant_id=acme"}
	raw, _ := json.MarshalIndent(ready, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "browser-ready.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(15 * time.Minute)
	defer deadline.Stop()
wait:
	for {
		select {
		case <-ticker.C:
			if info, err := os.Lstat(stop); err == nil && info.Mode().IsRegular() {
				break wait
			}
		case <-deadline.C:
			t.Fatal("browser inspection timed out")
		case <-t.Context().Done():
			t.Fatal("browser inspection cancelled")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	afterAction, actionErr := env.store.GetConnectorAction(tenant.ScopedContext(ctx, "acme"), unknownID)
	afterPending, pendingErr := env.store.GetPendingAction(tenant.ScopedContext(ctx, "acme"), pendingID)
	afterRun, runErr := env.store.GetRun(tenant.ScopedContext(ctx, "acme"), "run")
	afterApp, appErr := env.store.GetPendingAction(tenant.ScopedContext(ctx, "acme"), app.ID)
	if actionErr != nil || pendingErr != nil || runErr != nil || appErr != nil || afterAction == nil || afterPending == nil || afterRun == nil || afterApp == nil {
		t.Fatal("browser final source read unavailable")
	}
	unchanged := reflect.DeepEqual(beforeApp, afterApp) && reflect.DeepEqual(beforeAction, afterAction) && reflect.DeepEqual(beforePending, afterPending) && reflect.DeepEqual(beforeRun, afterRun) && env.effects.Load() == 1
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/admin-api/operation-investigations/connector-actions/" + unknownID, "/review-api/operation-investigations/connector-actions/" + unknownID, "/admin-api/operation-investigations/pending-actions/" + app.ID} {
		if reads[path] == 0 {
			t.Errorf("required browser source not observed: %s", path)
		}
	}
	if !unchanged || mutations != 0 {
		t.Error("browser fixture mutated evidence or dispatched again")
	}
	result := map[string]any{"schema_version": 1, "records_unchanged": unchanged, "investigation_mutations": mutations, "effects": env.effects.Load(), "observed_reads": reads, "pass": !t.Failed(), "non_claims": []string{"HTTP observations alone do not prove rendering", "no production services or credentials", "no external business-effect verification"}}
	raw, _ = json.MarshalIndent(result, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "browser-result.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
