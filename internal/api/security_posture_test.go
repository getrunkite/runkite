package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
)

const securityPosturePath = "/admin-api/security-posture"

func postureTestHandler(s *Server, primary, admin auth.Provider, opts auth.MiddlewareOpts) http.Handler {
	s.SetStrictPermissions(opts.StrictPermissions)
	return auth.MiddlewareWithOpts(primary, admin, nil, opts, s.Handler())
}

func postureTestRequest(handler http.Handler, method, path, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func decodePosture(t *testing.T, rec *httptest.ResponseRecorder) securityPostureResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("posture status = %d, body %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var response securityPostureResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response
}

func TestSecurityPostureActualRoutePermissionBoundary(t *testing.T) {
	cases := []struct {
		name        string
		permissions []string
		strict      bool
		open        bool
		status      int
		label       string
	}{
		{name: "explicit admin strict", permissions: []string{"admin"}, strict: true, status: 200, label: "explicit_admin"},
		{name: "explicit admin compatibility", permissions: []string{"admin"}, status: 200, label: "explicit_admin"},
		{name: "read", permissions: []string{"read"}, strict: true, status: 403},
		{name: "write", permissions: []string{"write"}, strict: true, status: 403},
		{name: "read and write", permissions: []string{"read", "write"}, strict: true, status: 403},
		{name: "scoped review", permissions: []string{auth.GovernanceReadPermission}, strict: true, status: 403},
		{name: "scoped approval", permissions: []string{auth.GovernanceApprovePermission}, strict: true, status: 403},
		{name: "runner limited role", permissions: []string{"agents:example:run"}, strict: true, status: 403},
		{name: "legacy strict", strict: true, status: 403},
		{name: "legacy compatibility", status: 200, label: "legacy_unrestricted"},
		{name: "open compatibility", open: true, status: 200, label: "open"},
		{name: "open strict handler gate", open: true, strict: true, status: 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(nil, nil, nil, nil)
			var provider auth.Provider
			key := ""
			if !tc.open {
				key = "synthetic-posture-key"
				provider = auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{key: {
					Name: "synthetic-operator", TenantID: "tenant-a", Permissions: tc.permissions,
				}})
			}
			h := postureTestHandler(s, provider, nil, auth.MiddlewareOpts{StrictPermissions: tc.strict})
			rec := postureTestRequest(h, http.MethodGet, securityPosturePath, key)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tc.status, rec.Body.String())
			}
			if tc.status != http.StatusOK {
				if strings.Contains(rec.Body.String(), "instance_id") || strings.Contains(rec.Body.String(), "overlay_snapshots") {
					t.Fatal("denied request received process-wide posture")
				}
				return
			}
			response := decodePosture(t, rec)
			if response.Caller.ManagementAccess != tc.label || response.Caller.Authenticated == tc.open || response.Caller.StrictPermissions != tc.strict || !response.Caller.CanManageGovernance {
				t.Fatalf("incorrect effective caller label: %+v", response.Caller)
			}
			if response.Scope != "http_process" || response.SchemaVersion != 1 {
				t.Fatalf("incorrect report scope/schema: %+v", response)
			}
		})
	}
}

func TestSecurityPostureIndependentAdminProviderStillNeedsAdminPermission(t *testing.T) {
	for _, permissions := range [][]string{{"read"}, {auth.GovernanceApprovePermission}, {"agents:example:run"}, {}} {
		provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-independent": {
			Name: "limited-independent", Permissions: permissions,
		}})
		s := NewServer(nil, nil, nil, nil)
		h := postureTestHandler(s, nil, provider, auth.MiddlewareOpts{StrictPermissions: true})
		rec := postureTestRequest(h, http.MethodGet, securityPosturePath, "synthetic-independent")
		if rec.Code != http.StatusForbidden || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("limited independent provider response = %d %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "instance_id") {
			t.Fatal("direct handler gate disclosed posture")
		}
	}
}

func TestSecurityPostureRejectsReviewCookiesAndRunnerCredentials(t *testing.T) {
	primary := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-admin": {Name: "admin", Permissions: []string{"admin"}}})
	review := auth.NewReviewSessionStore(0)
	session, err := review.CreateReview(&auth.AuthResult{Identity: "reviewer", TenantID: "tenant-a", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{auth.CookieReviewSession, auth.CookieAdminSession} {
		s := NewServer(nil, nil, nil, nil)
		h := postureTestHandler(s, primary, nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: review, ReviewSessions: review})
		req := httptest.NewRequest(http.MethodGet, securityPosturePath, nil)
		req.AddCookie(&http.Cookie{Name: name, Value: session.ID})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "instance_id") {
			t.Fatalf("review cookie %q received %d: %s", name, rec.Code, rec.Body.String())
		}
	}
	t.Setenv(auth.EnvPrefix+"PYTHON_LANGGRAPH", "synthetic-posture-runner-token")
	runners := auth.LoadRunnerTokensFromEnv()
	if !runners.Validate("python-langgraph", "synthetic-posture-runner-token") {
		t.Fatal("runner fixture is not valid")
	}
	s := NewServer(nil, nil, nil, nil)
	s.SetStrictPermissions(true)
	h := auth.MiddlewareWithOpts(primary, nil, runners, auth.MiddlewareOpts{StrictPermissions: true}, s.Handler())
	req := httptest.NewRequest(http.MethodGet, securityPosturePath, nil)
	req.Header.Set(auth.HeaderRunnerKind, "python-langgraph")
	req.Header.Set(auth.HeaderRunnerToken, "synthetic-posture-runner-token")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "instance_id") {
		t.Fatalf("runner credentials received %d: %s", rec.Code, rec.Body.String())
	}
}

func TestSecurityPostureHasNoReviewOrPublicAnalogueAndCannotMutate(t *testing.T) {
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-admin": {Name: "admin", TenantID: "tenant-a", Permissions: []string{"admin"}}})
	s := NewServer(&postureAllCapabilitiesTrap{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	h := postureTestHandler(s, provider, nil, auth.MiddlewareOpts{StrictPermissions: true})
	before := decodePosture(t, postureTestRequest(h, http.MethodGet, securityPosturePath, "synthetic-admin"))
	for _, path := range []string{"/review-api/security-posture", "/security-posture", "/internal/security-posture"} {
		rec := postureTestRequest(h, http.MethodGet, path, "synthetic-admin")
		if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "instance_id") {
			t.Fatalf("unregistered analogue %s exposed %d: %s", path, rec.Code, rec.Body.String())
		}
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := postureTestRequest(h, method, securityPosturePath, "synthetic-admin")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s status = %d, want 405", method, rec.Code)
		}
	}
	after := decodePosture(t, postureTestRequest(h, http.MethodGet, securityPosturePath, "synthetic-admin"))
	if !reflect.DeepEqual(before.Policy, after.Policy) || before.InstanceID != after.InstanceID || !before.InstanceStartedAt.Equal(after.InstanceStartedAt) {
		t.Fatal("read-only route or rejected mutation changed report identity/policy")
	}
}

// Embedded nil interfaces deliberately panic on any method call. Advertising a
// capability must not trigger a backend health probe or query from this report.
type postureStoreTrap struct{ state.Store }
type postureAllCapabilitiesTrap struct {
	state.Store
	state.PolicyOverlayStore
	policy.AuditStore
	state.ProtectedActionStore
	state.ActionDeliveryStore
}

func TestSecurityPostureCapabilitiesDoNotProbeBackends(t *testing.T) {
	cases := []struct {
		name    string
		store   state.Store
		enabled bool
		backend securityPostureBackend
		overlay string
	}{
		{name: "nil disabled", overlay: "disabled"},
		{name: "config only unsupported", store: &postureStoreTrap{}, enabled: true, overlay: "unsupported"},
		{name: "advertised capabilities unobserved", store: &postureAllCapabilitiesTrap{}, enabled: true, backend: securityPostureBackend{true, true, true, true}, overlay: "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(tc.store, nil, nil, nil)
			if tc.enabled {
				s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
			}
			response := decodePosture(t, postureTestRequest(postureTestHandler(s, nil, nil, auth.MiddlewareOpts{}), http.MethodGet, securityPosturePath, ""))
			if response.Backend != tc.backend || response.Overlays.State != tc.overlay || response.Overlays.Supported != tc.backend.OverlaySnapshots {
				t.Fatalf("incorrect capability-only state: backend %+v, overlays %+v", response.Backend, response.Overlays)
			}
			if response.Audit.LastWrite.Result != "not_observed" || response.Audit.LastWrite.ObservedAt != nil || response.Audit.AuditorAttached {
				t.Fatalf("unobserved backend incorrectly reported write evidence: %+v", response.Audit)
			}
			if tc.enabled && (response.Policy.State != "active" || !models.ValidPolicyRevision(response.Policy.Revision)) {
				t.Fatalf("effective config policy not reported: %+v", response.Policy)
			}
		})
	}
}

type postureFailureAuditor struct{ calls int }

func (a *postureFailureAuditor) WritePolicyDecision(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
	a.calls++
	return errors.New("synthetic-private-audit-error https://private-audit.invalid")
}

func TestSecurityPostureProjectsActualAuditOutcomeWithoutSensitiveDetails(t *testing.T) {
	auditor := &postureFailureAuditor{}
	engine := policy.New(policy.Config{AuditRequired: true, ActionEvidence: true, Auditor: auditor, Grants: []policy.Grant{{
		ID: "synthetic-private-grant", TenantID: "synthetic-private-tenant", AgentID: "synthetic-private-agent", Connector: "synthetic-private-connector",
	}}})
	engine.Decide(context.Background(), policy.PolicyInput{Stage: policy.StageToolCall, TenantID: "synthetic-private-tenant", AgentID: "synthetic-private-agent", Connector: "synthetic-private-connector", Tool: "synthetic-private-tool", Principal: "synthetic-private-principal", Claims: map[string]any{"synthetic-private-claim": "synthetic-private-claim-value"}})
	if auditor.calls != 1 {
		t.Fatalf("actual auditor calls = %d, want 1", auditor.calls)
	}
	s := NewServer(&postureAllCapabilitiesTrap{}, nil, nil, nil)
	s.SetPolicyEngine(engine)
	provider := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-key": {Name: "synthetic-private-identity", TenantID: "synthetic-private-tenant", Permissions: []string{"admin"}, Extra: map[string]interface{}{"synthetic-private-extra": "synthetic-private-secret"}}})
	rec := postureTestRequest(postureTestHandler(s, provider, nil, auth.MiddlewareOpts{StrictPermissions: true}), http.MethodGet, securityPosturePath, "synthetic-key")
	response := decodePosture(t, rec)
	if !response.Audit.Required || !response.Audit.AuditorAttached || response.Audit.Enforcement != "required" || response.Audit.LastWrite.Result != "failed" || response.Audit.LastWrite.ObservedAt == nil || response.Audit.LastWrite.LastFailureAt == nil || !models.ValidPolicyRevision(response.Audit.LastWrite.PolicyRevision) {
		t.Fatalf("actual audit failure not projected: %+v", response.Audit)
	}
	if response.ActionEvidence.State != "configured" || response.ActionEvidence.ReasonCode != "wiring_present_unverified_persistence" {
		t.Fatalf("audit failure incorrectly promoted persistence health: %+v", response.ActionEvidence)
	}
	if strings.Contains(rec.Body.String(), "synthetic-private") || strings.Contains(rec.Body.String(), "https://") {
		t.Fatalf("report leaked private context: %s", rec.Body.String())
	}
	if auditor.calls != 1 {
		t.Fatalf("posture read performed another audit write: %d", auditor.calls)
	}
	// Configuration alone is enough for the opaque policy revision. It must
	// neither expose nor contact the configured webhook endpoint.
	s.SetPolicyEngine(policy.New(policy.Config{Webhook: &policy.WebhookConfig{URL: "https://synthetic-private-webhook.invalid/path", Secret: "synthetic-private-webhook-secret"}}))
	rec = postureTestRequest(postureTestHandler(s, provider, nil, auth.MiddlewareOpts{StrictPermissions: true}), http.MethodGet, securityPosturePath, "synthetic-key")
	response = decodePosture(t, rec)
	if response.Policy.State != "active" || strings.Contains(rec.Body.String(), "synthetic-private") || strings.Contains(rec.Body.String(), "https://") {
		t.Fatalf("webhook posture exposed configuration: %s", rec.Body.String())
	}
}

func TestSecurityPostureSQLiteDoesNotInferWorkerQualificationFromRegisteredAgent(t *testing.T) {
	db, err := sqlite.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertAgent(context.Background(), &models.Agent{AgentID: "synthetic-registered-agent", Name: "synthetic-registered-agent", Capabilities: map[string]interface{}{"governance": true}}); err != nil {
		t.Fatal(err)
	}
	s := NewServer(db, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, AuditRequired: true, ActionEvidence: true}))
	response := decodePosture(t, postureTestRequest(postureTestHandler(s, nil, nil, auth.MiddlewareOpts{}), http.MethodGet, securityPosturePath, ""))
	if response.Backend != (securityPostureBackend{true, true, true, true}) {
		t.Fatalf("SQLite capabilities = %+v", response.Backend)
	}
	if response.Workers.State != "unknown" || response.Workers.ReasonCode != "no_worker_observation_feed" || response.Workers.RequiredAssignmentIdentityVersion != 1 || response.Qualification.State != "unknown" {
		t.Fatalf("registered agent inferred worker qualification: workers %+v, qualification %+v", response.Workers, response.Qualification)
	}
	if response.Audit.AuditorAttached || response.Audit.LastWrite.Result != "not_observed" || response.ActionEvidence.State != "unavailable" {
		t.Fatalf("backend support inferred missing audit wiring: audit %+v, evidence %+v", response.Audit, response.ActionEvidence)
	}
	if response.InstanceID == "" || response.InstanceStartedAt.IsZero() || response.SampledAt.IsZero() || response.SampledAt.Before(response.InstanceStartedAt) {
		t.Fatalf("invalid report instance identity/times: %+v", response)
	}
	if response.InstanceStartedAt.Location() != time.UTC || response.SampledAt.Location() != time.UTC {
		t.Fatal("report timestamps are not UTC")
	}
}

func TestSecurityPostureAuditProjectionRejectsUntrustworthyTimes(t *testing.T) {
	now := time.Date(2026, 12, 4, 6, 0, 0, 0, time.UTC)
	stamp := func(offset time.Duration) *time.Time {
		value := now.Add(offset)
		return &value
	}
	valid := func() policy.AuditWriteObservation {
		return policy.AuditWriteObservation{Outcome: "success", StartedAt: stamp(-2 * time.Second), CompletedAt: stamp(-time.Second), LastSuccessAt: stamp(-time.Second), PolicyRevision: "policy-v1-" + strings.Repeat("a", 64)}
	}
	cases := []struct {
		name      string
		change    func(*policy.AuditWriteObservation)
		result    string
		anomalous bool
	}{
		{name: "actual success", result: "succeeded"},
		{name: "unknown outcome", change: func(write *policy.AuditWriteObservation) { write.Outcome = "not-a-known-result" }, result: "unknown"},
		{name: "clock already anomalous", change: func(write *policy.AuditWriteObservation) { write.ClockAnomaly = true }, result: "unknown", anomalous: true},
		{name: "future start", change: func(write *policy.AuditWriteObservation) { write.StartedAt = stamp(time.Second) }, result: "unknown", anomalous: true},
		{name: "future completion", change: func(write *policy.AuditWriteObservation) { write.CompletedAt = stamp(time.Second) }, result: "unknown", anomalous: true},
		{name: "retained future success", change: func(write *policy.AuditWriteObservation) { write.LastSuccessAt = stamp(time.Second) }, result: "unknown", anomalous: true},
		{name: "retained future failure", change: func(write *policy.AuditWriteObservation) { write.LastFailureAt = stamp(time.Second) }, result: "unknown", anomalous: true},
		{name: "rollback retains success after latest write", change: func(write *policy.AuditWriteObservation) {
			write.Outcome = "failure"
			write.StartedAt, write.CompletedAt = stamp(-5*time.Second), stamp(-4*time.Second)
			write.LastFailureAt = stamp(-4 * time.Second)
		}, result: "unknown", anomalous: true},
		{name: "rollback retains failure after latest write", change: func(write *policy.AuditWriteObservation) { write.LastFailureAt = stamp(-time.Second / 2) }, result: "unknown", anomalous: true},
		{name: "completion before start", change: func(write *policy.AuditWriteObservation) { write.StartedAt = stamp(-time.Second / 2) }, result: "unknown", anomalous: true},
		{name: "zero start", change: func(write *policy.AuditWriteObservation) { write.StartedAt = new(time.Time) }, result: "unknown", anomalous: true},
		{name: "zero completion", change: func(write *policy.AuditWriteObservation) { write.CompletedAt = new(time.Time) }, result: "unknown", anomalous: true},
		{name: "zero retained success", change: func(write *policy.AuditWriteObservation) { write.LastSuccessAt = new(time.Time) }, result: "unknown", anomalous: true},
		{name: "zero retained failure", change: func(write *policy.AuditWriteObservation) { write.LastFailureAt = new(time.Time) }, result: "unknown", anomalous: true},
		{name: "missing write start", change: func(write *policy.AuditWriteObservation) { write.StartedAt = nil }, result: "unknown", anomalous: true},
		{name: "missing write completion", change: func(write *policy.AuditWriteObservation) { write.CompletedAt = nil }, result: "unknown"},
		{name: "failure missing both times", change: func(write *policy.AuditWriteObservation) {
			write.Outcome, write.StartedAt, write.CompletedAt, write.LastSuccessAt = "failure", nil, nil, nil
		}, result: "unknown"},
		{name: "never observed", change: func(write *policy.AuditWriteObservation) {
			*write = policy.AuditWriteObservation{Outcome: "never_observed"}
		}, result: "not_observed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			write := valid()
			if tc.change != nil {
				tc.change(&write)
			}
			got := securityPostureAuditWriteFor(write, now)
			if got.Result != tc.result || got.ClockAnomaly != tc.anomalous {
				t.Fatalf("audit projection = %+v, want %s anomaly=%v", got, tc.result, tc.anomalous)
			}
		})
	}
	write := valid()
	write.PolicyRevision = "synthetic-private-invalid-revision"
	projected := securityPostureAuditWriteFor(write, now)
	if projected.PolicyRevision != "" {
		t.Fatal("invalid raw revision escaped the explicit projection")
	}
	*projected.StartedAt = time.Time{}
	if write.StartedAt.IsZero() {
		t.Fatal("response timestamp aliases the source observation")
	}
	if projected := securityPostureAuditWriteFor(valid(), time.Time{}); projected.Result != "unknown" || !projected.ClockAnomaly {
		t.Fatalf("zero sample clock accepted audit evidence: %+v", projected)
	}
}
