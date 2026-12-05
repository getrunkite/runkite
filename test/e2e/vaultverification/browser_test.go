package vaultverification_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/credentials"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

type browserObservations struct {
	mu      sync.Mutex
	reads   map[string]int
	receipt *credentials.ProviderCheckReceipt
}

type browserResponse struct {
	http.ResponseWriter
	status  int
	capture bool
	body    bytes.Buffer
}

func (w *browserResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *browserResponse) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if w.capture && w.body.Len()+len(data) <= 65536 {
		_, _ = w.body.Write(data)
	}
	return w.ResponseWriter.Write(data)
}

func browserObservationHandler(next http.Handler, c *checkCase, observations *browserObservations) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/admin-api/credential-leases") && !strings.HasPrefix(r.URL.Path, "/review-api/credential-leases") {
			next.ServeHTTP(w, r)
			return
		}
		check := r.Method == http.MethodPost && r.URL.Path == "/admin-api/credential-leases/"+c.row.ID+"/check-provider"
		response := &browserResponse{ResponseWriter: w, capture: check}
		next.ServeHTTP(response, r)
		observations.mu.Lock()
		defer observations.mu.Unlock()
		if r.Method == http.MethodGet && response.status == http.StatusOK {
			switch r.URL.Path {
			case "/admin-api/credential-leases":
				observations.reads["admin_list"]++
			case "/admin-api/credential-leases/" + c.row.ID:
				observations.reads["admin_detail"]++
			case "/review-api/credential-leases":
				observations.reads["review_list"]++
			case "/review-api/credential-leases/" + c.row.ID:
				observations.reads["review_detail"]++
			}
		}
		if check && response.status == http.StatusOK {
			var envelope struct {
				Receipt    *credentials.ProviderCheckReceipt `json:"receipt"`
				AuditState string                            `json:"audit_state"`
			}
			if json.Unmarshal(response.body.Bytes(), &envelope) == nil && envelope.AuditState == "recorded" && envelope.Receipt != nil && envelope.Receipt.TenantID == c.row.Owner.TenantID && envelope.Receipt.LeaseRef == c.row.ID && envelope.Receipt.BindingRevision == c.binding.Revision && envelope.Receipt.ProfileRevision == c.profile {
				observations.receipt = envelope.Receipt
			}
		}
	})
}

// TestLiveVaultProviderBrowser keeps an owned actual API/UI fixture available
// for computer-use qualification. Successful HTTP observations complement the
// recorded visual inspection; they do not themselves prove a browser rendered.
func TestLiveVaultProviderBrowser(t *testing.T) {
	if os.Getenv("RUNKITE_VAULT_BROWSER_FIXTURE") != "1" {
		t.Skip("set RUNKITE_VAULT_BROWSER_FIXTURE=1 for the owned actual UI fixture")
	}
	f := startVault(t)
	directory := os.Getenv("RUNKITE_VAULT_EVIDENCE_DIR")
	if directory == "" || os.MkdirAll(directory, 0700) != nil {
		t.Fatal("browser fixture requires its owned evidence directory")
	}
	stopFile := filepath.Join(directory, "browser-stop")
	if _, err := os.Lstat(stopFile); !os.IsNotExist(err) {
		t.Fatal("browser fixture requires a fresh evidence directory without a stop flag")
	}
	evidence := &qualificationEvidence{SchemaVersion: 1, Status: "running", StartedAt: time.Now().UTC(), VaultVersion: f.version, Topology: "actual embedded Admin/Review UI and authenticated API with real Vault TLS metadata checks in the owned Linux container", NonClaims: []string{"HTTP counters alone do not prove visual rendering", "downstream database access", "Vault HA or Enterprise namespaces", "production credentials or deployment"}, Cases: []*caseEvidence{}}
	f.evidence = evidence
	t.Cleanup(func() {
		evidence.CompletedAt, evidence.Status = time.Now().UTC(), "pass"
		if t.Failed() {
			evidence.Status = "fail"
		}
		f.writeEvidenceFile(t, evidence, "vault-provider-browser.json")
	})
	policy := inspectionPolicy + `path "database/creds/readonly" { capabilities = ["read"] }
path "sys/leases/lookup" { capabilities = ["update"] }
path "sys/leases/revoke" { capabilities = ["deny"] }
`
	c := newCheckCase(t, f, f.token(t, policy, 0, "1h"), "", false)
	server := api.NewServer(c.database, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetCredentialManager(c.manager)
	server.SetStrictPermissions(true)
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{
		"qualification-admin":    {Name: "qualification-operator", Permissions: []string{"admin"}},
		"qualification-reviewer": {Name: "qualification-reviewer", TenantID: c.row.Owner.TenantID, Permissions: []string{auth.GovernanceReadPermission}},
	})
	admins := auth.NewAdminSessionStore(0)
	reviewers := auth.NewReviewSessionStore(0)
	server.SetAdminSessions(&auth.AdminSessionHandlers{Store: admins, Provider: provider, Strict: true})
	server.SetReviewSessions(&auth.ReviewSessionHandlers{Store: reviewers, Provider: provider})
	handler := auth.MiddlewareWithOpts(provider, nil, nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: admins, ReviewSessions: reviewers}, server.Handler())
	observations := &browserObservations{reads: map[string]int{}}
	httpServer := &http.Server{Handler: browserObservationHandler(handler, c, observations), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}
	listener, err := net.Listen("tcp", "0.0.0.0:8787")
	if err != nil {
		t.Fatal("owned UI fixture port unavailable")
	}
	serveResult := make(chan error, 1)
	go func() { serveResult <- httpServer.Serve(listener) }()
	t.Cleanup(func() {
		observations.mu.Lock()
		defer observations.mu.Unlock()
		for _, name := range []string{"admin_list", "admin_detail", "review_list", "review_detail"} {
			if observations.reads[name] == 0 {
				t.Errorf("browser fixture stopped without the required authenticated %s route observation", name)
			}
		}
		c.evidence.Receipt = observations.receipt
		if observations.receipt == nil || observations.receipt.SelfLookup != "accepted" || observations.receipt.DatabaseAccess != "unverified" || observations.receipt.Capabilities != (credentials.ProviderCheckCapabilities{Issue: "reported_present", LeaseLookup: "reported_present", Renew: "reported_missing", Revoke: "reported_missing"}) {
			t.Error("browser fixture stopped without an actual audited mixed-capability provider receipt")
		}
		c.evidence.Notes = []string{fmt.Sprintf("Authenticated API observations: admin_list=%d, admin_detail=%d, review_list=%d, review_detail=%d.", observations.reads["admin_list"], observations.reads["admin_detail"], observations.reads["review_list"], observations.reads["review_detail"]), "A separate visual browser record is required to substantiate layout and interaction claims."}
	})
	// Registered last so all handlers finish before observations, native Vault
	// audit counts and lifecycle rows are inspected by earlier cleanup callbacks.
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if httpServer.Shutdown(ctx) != nil {
			_ = httpServer.Close()
			t.Error("owned UI fixture did not shut down within its bounded grace period")
		}
	})
	ready, err := json.MarshalIndent(map[string]any{
		"schema_version": 1, "status": "ready", "vault_version": f.version,
		"process_uid": os.Getuid(), "process_gid": os.Getgid(),
		"tenant_id": c.row.Owner.TenantID, "lease_ref": c.row.ID,
		"admin_list_path":    "/admin/credential-leases?tenant_id=" + url.QueryEscape(c.row.Owner.TenantID),
		"admin_detail_path":  "/admin/credential-leases/" + c.row.ID + "?tenant_id=" + url.QueryEscape(c.row.Owner.TenantID),
		"review_list_path":   "/admin/review/credential-leases",
		"review_detail_path": "/admin/review/credential-leases/" + c.row.ID,
		"stop_flag":          "browser-stop",
	}, "", "  ")
	if err != nil || writePublicSidecar(filepath.Join(directory, "browser-ready.json"), append(ready, '\n')) != nil {
		t.Fatal("could not write sanitized browser readiness sidecar")
	}
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.NewTimer(15 * time.Minute)
	defer deadline.Stop()
	for {
		select {
		case err := <-serveResult:
			if !errors.Is(err, http.ErrServerClosed) {
				t.Fatal("owned UI fixture stopped unexpectedly")
			}
			return
		case <-ticker.C:
			if info, err := os.Lstat(stopFile); err == nil && info.Mode().IsRegular() {
				return
			}
		case <-deadline.C:
			t.Fatal("owned UI fixture reached its bounded observation deadline")
		case <-t.Context().Done():
			t.Fatal("owned UI fixture qualification was cancelled")
		}
	}
}
