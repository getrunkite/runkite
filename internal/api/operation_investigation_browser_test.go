package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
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
	runOperationInvestigationBrowserFixture(t, false)
}
func TestEvidenceExportBrowserFixture(t *testing.T) { runOperationInvestigationBrowserFixture(t, true) }
func runOperationInvestigationBrowserFixture(t *testing.T, exportQualification bool) {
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
	beforeEvents, eventErr := env.store.ListConnectorActionEvents(env.ctx, unknownID, 0, 201)
	if unknownID == "" || actionErr != nil || beforeAction == nil || beforeAction.State != models.ConnectorActionOutcomeUnknown || pendingErr != nil || beforePending == nil || runErr != nil || beforeRun == nil || eventErr != nil || len(beforeEvents) == 0 {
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
	exportReceipts := map[string]evidenceBrowserReceipt{}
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
		if exportQualification && r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/export") {
			capture := httptest.NewRecorder()
			handler.ServeHTTP(capture, r)
			for name, values := range capture.Header() {
				w.Header()[name] = append([]string(nil), values...)
			}
			data := capture.Body.Bytes()
			if capture.Code == http.StatusOK {
				receipt, valid := checkEvidenceBrowserCapture(data)
				if !valid {
					t.Error("browser export lacked valid terminal integrity")
				} else {
					mu.Lock()
					exportReceipts[r.URL.Path] = receipt
					mu.Unlock()
					if strings.Contains(r.URL.Path, "/connector-actions/") {
						if err := os.WriteFile(filepath.Join(directory, "browser-served-evidence.ndjson"), data, 0600); err != nil {
							t.Error("cannot record synthetic browser export")
						}
					}
				}
				// Model a legitimate reverse proxy. Fetch exposes decoded NDJSON while
				// Content-Length still describes this encoded transfer representation.
				var encoded bytes.Buffer
				compressor := gzip.NewWriter(&encoded)
				if _, err := compressor.Write(data); err != nil {
					t.Error("fixture compression failed")
				}
				if err := compressor.Close(); err != nil {
					t.Error("fixture compression finalization failed")
				}
				data = encoded.Bytes()
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			}
			w.WriteHeader(capture.Code)
			_, _ = w.Write(data)
			return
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
	afterEvents, eventErr := env.store.ListConnectorActionEvents(tenant.ScopedContext(ctx, "acme"), unknownID, 0, 201)
	afterApp, appErr := env.store.GetPendingAction(tenant.ScopedContext(ctx, "acme"), app.ID)
	if actionErr != nil || pendingErr != nil || runErr != nil || eventErr != nil || appErr != nil || afterAction == nil || afterPending == nil || afterRun == nil || afterApp == nil {
		t.Fatal("browser final source read unavailable")
	}
	unchanged := reflect.DeepEqual(beforeEvents, afterEvents) && reflect.DeepEqual(beforeApp, afterApp) && reflect.DeepEqual(beforeAction, afterAction) && reflect.DeepEqual(beforePending, afterPending) && reflect.DeepEqual(beforeRun, afterRun) && env.effects.Load() == 1
	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/admin-api/operation-investigations/connector-actions/" + unknownID, "/review-api/operation-investigations/connector-actions/" + unknownID, "/admin-api/operation-investigations/pending-actions/" + app.ID} {
		if reads[path] == 0 {
			t.Errorf("required browser source not observed: %s", path)
		}
	}
	if exportQualification && len(exportReceipts) == 0 {
		t.Error("no validated authenticated browser export observed")
	}
	if !unchanged || mutations != 0 {
		t.Error("browser fixture mutated evidence or dispatched again")
	}
	result := map[string]any{"schema_version": 1, "records_unchanged": unchanged, "investigation_mutations": mutations, "effects": env.effects.Load(), "observed_reads": reads, "pass": !t.Failed(), "export_receipts": exportReceipts, "export_transfer_encoding": "gzip", "non_claims": []string{"HTTP observations alone do not prove rendering", "no production services or credentials", "no external business-effect verification"}}
	raw, _ = json.MarshalIndent(result, "", "  ")
	if err := os.WriteFile(filepath.Join(directory, "browser-result.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}
