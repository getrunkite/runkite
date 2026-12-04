package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/auth"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
)

const policyPreviewPath = "/admin-api/policy-preview"

func previewAPIHandler(s *Server, primary, admin auth.Provider, opts auth.MiddlewareOpts) http.Handler {
	s.SetStrictPermissions(opts.StrictPermissions)
	return auth.MiddlewareWithOpts(primary, admin, nil, opts, s.Handler())
}

func previewAPIRequest(handler http.Handler, method, path, key string, body []byte) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(string(body)))
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func previewAPIAdmin() auth.Provider {
	return auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-preview-admin": {Name: "preview-admin", TenantID: "tenant-a", Permissions: []string{"admin"}}})
}

func previewAPISource(t *testing.T, handler http.Handler, key string) policyPreviewSourceResponse {
	t.Helper()
	rec := previewAPIRequest(handler, http.MethodGet, policyPreviewPath, key, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("source status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("source Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	var source policyPreviewSourceResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.SchemaVersion != 1 || source.Source != "active_http_process_policy" || source.InstanceID == "" || source.SampledAt.IsZero() || !source.PreviewOnly || source.AuthorizesExecution {
		t.Fatalf("incorrect source provenance: %+v", source)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["authorizes_execution"]) != "false" || fields["remote_policy_revision"] == nil {
		t.Fatal("source omitted an explicit safety or remote-contract field")
	}
	return source
}

func previewAPIBody(t *testing.T, source policyPreviewSourceResponse) []byte {
	t.Helper()
	request := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision,
		Candidate: policy.PreviewOverlaySet{Grants: []policy.Grant{}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		Cases:     []policy.PreviewCase{{ID: "run-fixture", Input: policy.PreviewInput{Stage: policy.StageRunCreate, TenantID: "tenant-a", Principal: "fixture-principal", AgentID: "agent"}}},
	}
	return previewAPIMarshal(t, request)
}

func previewAPIMarshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func previewAPIReport(t *testing.T, rec *httptest.ResponseRecorder) *policy.PreviewReport {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("preview Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	var result policyPreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.SchemaVersion != 1 || result.Source != "active_http_process_policy" || result.InstanceID == "" || result.SampledAt.IsZero() || result.Preview == nil {
		t.Fatalf("incorrect preview envelope: %+v", result)
	}
	report := result.Preview
	if !report.PreviewOnly || report.Applied || report.AuthorizesExecution || report.SchemaVersion != 1 {
		t.Fatalf("preview claimed publication or execution authority: %+v", report)
	}
	var fields struct{ Preview map[string]json.RawMessage }
	if err := json.Unmarshal(rec.Body.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields.Preview["preview_only"]) != "true" || string(fields.Preview["applied"]) != "false" || string(fields.Preview["authorizes_execution"]) != "false" {
		t.Fatal("preview omitted explicit safety flags")
	}
	return report
}

func TestPolicyPreviewActualRouteAdminBoundary(t *testing.T) {
	cases := []struct {
		name        string
		permissions []string
		strict      bool
		open        bool
		status      int
	}{
		{name: "explicit admin", permissions: []string{"admin"}, strict: true, status: 200},
		{name: "read", permissions: []string{"read"}, strict: true, status: 403},
		{name: "write", permissions: []string{"write"}, strict: true, status: 403},
		{name: "review read", permissions: []string{auth.GovernanceReadPermission}, strict: true, status: 403},
		{name: "review approve", permissions: []string{auth.GovernanceApprovePermission}, strict: true, status: 403},
		{name: "limited runner", permissions: []string{"agents:agent:run"}, strict: true, status: 403},
		{name: "limited compatibility", permissions: []string{"read"}, status: 403},
		{name: "empty strict", strict: true, status: 403},
		{name: "legacy unrestricted", status: 200},
		{name: "open compatibility", open: true, status: 200},
		{name: "open strict handler gate", open: true, strict: true, status: 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			engine := policy.New(policy.Config{ForceEnable: true})
			s := NewServer(&previewNoIOStore{}, nil, nil, nil)
			s.SetPolicyEngine(engine)
			source, err := engine.CapturePreviewSource()
			if err != nil {
				t.Fatal(err)
			}
			body := previewAPIBody(t, policyPreviewSourceResponse{SourceDigest: source.SourceDigest, PolicyRevision: source.PolicyRevision})
			var provider auth.Provider
			key := ""
			if !tc.open {
				key = "synthetic-preview-role"
				provider = auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{key: {Name: "operator", TenantID: "tenant-a", Permissions: tc.permissions}})
			}
			h := previewAPIHandler(s, provider, nil, auth.MiddlewareOpts{StrictPermissions: tc.strict})
			for _, method := range []string{http.MethodGet, http.MethodPost} {
				rec := previewAPIRequest(h, method, policyPreviewPath, key, body)
				if rec.Code != tc.status {
					t.Fatalf("%s status = %d, want %d: %s", method, rec.Code, tc.status, rec.Body.String())
				}
				if tc.status != 200 && (strings.Contains(rec.Body.String(), "source_digest") || strings.Contains(rec.Body.String(), "baseline_policy_revision")) {
					t.Fatal("limited caller received global policy data")
				}
			}
		})
	}
	// An independent Admin provider authenticates before the generic middleware
	// permission gate. The endpoint must still enforce its own Admin boundary.
	limited := auth.NewAPIKeyProvider(map[string]auth.APIKeyEntry{"synthetic-limited-admin": {Name: "limited", Permissions: []string{"read"}}})
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	h := previewAPIHandler(s, nil, limited, auth.MiddlewareOpts{StrictPermissions: true})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		rec := previewAPIRequest(h, method, policyPreviewPath, "synthetic-limited-admin", []byte(`{}`))
		if rec.Code != 403 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("independent limited Admin %s = %d: %s", method, rec.Code, rec.Body.String())
		}
	}
}

func TestPolicyPreviewCookiePurposeCSRFAndRunnerSeparation(t *testing.T) {
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	adminSessions := auth.NewAdminSessionStore(0)
	admin, err := adminSessions.Create(&auth.AuthResult{Identity: "operator", TenantID: "tenant-a", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	reviewSessions := auth.NewReviewSessionStore(0)
	review, err := reviewSessions.CreateReview(&auth.AuthResult{Identity: "reviewer", TenantID: "tenant-a", Permissions: []string{"admin"}})
	if err != nil {
		t.Fatal(err)
	}
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: adminSessions, ReviewSessions: reviewSessions})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	body := previewAPIBody(t, source)
	cookieRequest := func(handler http.Handler, method, name, id, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, policyPreviewPath, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: name, Value: id})
		if csrf != "" {
			req.Header.Set(auth.HeaderCSRF, csrf)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	if rec := cookieRequest(h, http.MethodGet, auth.CookieAdminSession, admin.ID, ""); rec.Code != 200 {
		t.Fatalf("Admin cookie source = %d", rec.Code)
	}
	if rec := cookieRequest(h, http.MethodPost, auth.CookieAdminSession, admin.ID, ""); rec.Code != 403 {
		t.Fatalf("missing preview CSRF = %d", rec.Code)
	}
	previewAPIReport(t, cookieRequest(h, http.MethodPost, auth.CookieAdminSession, admin.ID, admin.CSRF))
	for _, name := range []string{auth.CookieReviewSession, auth.CookieAdminSession} {
		// Deliberately place the valid Review store in both slots to exercise
		// purpose checks even when an integration wires the wrong namespace.
		reviewHandler := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true, AdminSessions: reviewSessions, ReviewSessions: reviewSessions})
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			if rec := cookieRequest(reviewHandler, method, name, review.ID, review.CSRF); rec.Code != 401 {
				t.Fatalf("Review cookie %s %s = %d: %s", name, method, rec.Code, rec.Body.String())
			}
		}
	}
	t.Setenv(auth.EnvPrefix+"PYTHON_LANGGRAPH", "synthetic-preview-runner-token")
	runners := auth.LoadRunnerTokensFromEnv()
	if !runners.Validate("python-langgraph", "synthetic-preview-runner-token") {
		t.Fatal("invalid runner fixture")
	}
	runnerHandler := auth.MiddlewareWithOpts(previewAPIAdmin(), nil, runners, auth.MiddlewareOpts{StrictPermissions: true}, s.Handler())
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		req := httptest.NewRequest(method, policyPreviewPath, strings.NewReader(string(body)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(auth.HeaderRunnerKind, "python-langgraph")
		req.Header.Set(auth.HeaderRunnerToken, "synthetic-preview-runner-token")
		rec := httptest.NewRecorder()
		runnerHandler.ServeHTTP(rec, req)
		if rec.Code != 401 {
			t.Fatalf("runner credential on %s preview = %d", method, rec.Code)
		}
	}
}

// Each nil embedded interface panics on a call, including optional capabilities.
// Preview must use only the immutable active engine, without probing a backend.
type previewNoIOStore struct {
	state.Store
	state.PolicyOverlayStore
	policy.AuditStore
	state.ProtectedActionStore
	state.ActionDeliveryStore
}

type previewEffects struct{ audit, export, network atomic.Int64 }

func (e *previewEffects) WritePolicyDecision(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
	e.audit.Add(1)
	return errors.New("synthetic-private-audit-error")
}
func (e *previewEffects) ExportPolicyDecision(context.Context, policy.PolicyInput, policy.PolicyDecision) {
	e.export.Add(1)
}
func (e *previewEffects) RoundTrip(*http.Request) (*http.Response, error) {
	e.network.Add(1)
	return nil, errors.New("synthetic-private-network-error")
}

func TestPolicyPreviewDoesNotPerformLiveEffectsOrExposeProviderConfiguration(t *testing.T) {
	effects := &previewEffects{}
	transport := http.DefaultTransport
	http.DefaultTransport = effects
	t.Cleanup(func() { http.DefaultTransport = transport })
	engine := policy.New(policy.Config{ForceEnable: true, CacheTTL: time.Hour, AuditRequired: true, ActionEvidence: true, Auditor: effects, Exporter: effects,
		Grants:        []policy.Grant{{ID: "baseline", TenantID: "tenant-a", AgentID: "agent", Connector: "files"}},
		MandatoryHITL: []policy.MandatoryHITLRule{{ID: "baseline-review", TenantID: "tenant-a", Connector: "files", Tools: []string{"write"}}},
		Webhook:       &policy.WebhookConfig{URL: "https://synthetic-private-pdp.invalid/decision", Secret: "synthetic-private-signing-secret", Revision: "contract-fixture"},
	})
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(engine)
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	before := engine.Posture()
	source := previewAPISource(t, h, "synthetic-preview-admin")
	if !source.RemotePolicy || source.RemotePolicyRevision != "contract-fixture" {
		t.Fatalf("remote contract metadata missing: %+v", source)
	}
	request := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision,
		Candidate: policy.PreviewOverlaySet{Grants: []policy.Grant{}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		Cases: []policy.PreviewCase{
			{ID: "offline-pending", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture-principal", AgentID: "agent", Connector: "files", Tool: "write", Args: json.RawMessage(`{"private_argument":"synthetic-private-argument"}`)}, BaselineRemote: &policy.PreviewRemoteFixture{ContractRevision: "contract-fixture", Effect: policy.EffectAllow}, CandidateRemote: &policy.PreviewRemoteFixture{ContractRevision: "contract-fixture", Effect: policy.EffectAllow}},
			{ID: "unknown-live-pdp", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture-principal", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{}`)}},
		},
	}
	rec := previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", previewAPIMarshal(t, request))
	report := previewAPIReport(t, rec)
	if report.Cases[0].Baseline.Effect != policy.EffectPending || !report.Cases[0].Baseline.RemoteFixture || report.Cases[1].Baseline.Status != "indeterminate" || report.Cases[1].Baseline.Effect != "" {
		t.Fatalf("offline assumptions incorrectly became live outcomes: %+v", report.Cases)
	}
	if effects.audit.Load() != 0 || effects.export.Load() != 0 || effects.network.Load() != 0 {
		t.Fatalf("preview performed effects: audit=%d export=%d network=%d", effects.audit.Load(), effects.export.Load(), effects.network.Load())
	}
	if !reflect.DeepEqual(before, engine.Posture()) || engine.Revision() != source.PolicyRevision {
		t.Fatal("preview changed active policy or process audit observations")
	}
	if strings.Contains(rec.Body.String(), "synthetic-private") || strings.Contains(string(previewAPIMarshal(t, source)), "synthetic-private") {
		t.Fatalf("preview exposed private arguments/provider configuration: %s", rec.Body.String())
	}
}

func TestPolicyPreviewPreservesExactIdentityAndLargeArgumentNumbers(t *testing.T) {
	engine := policy.New(policy.Config{ForceEnable: true,
		Grants:     []policy.Grant{{ID: "padded", TenantID: " tenant-a ", AgentID: "agent", Connector: "files"}, {ID: "exact", TenantID: "tenant-a", AgentID: "agent", Connector: "files"}},
		Predicates: []policy.Predicate{{ID: "exact-number", TenantID: "tenant-a", AgentID: "agent", Connector: "files", Path: "amount", Op: "eq", Value: json.Number("9007199254740993"), Effect: policy.EffectDeny}},
	})
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(engine)
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	request := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision,
		Candidate: policy.PreviewOverlaySet{Grants: []policy.Grant{{ID: "candidate-padded", TenantID: " tenant-b ", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		Cases: []policy.PreviewCase{
			{ID: "large-exact", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{"amount":9007199254740993}`)}},
			{ID: "adjacent-integer", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{"amount":9007199254740992}`)}},
			{ID: "padded-exact", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: " tenant-b ", Principal: " fixture ", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{}`)}},
			{ID: "trimmed-neighbor", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-b", Principal: "fixture", AgentID: "agent", Connector: "files", Tool: "read", Args: json.RawMessage(`{}`)}},
		},
	}
	report := previewAPIReport(t, previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", previewAPIMarshal(t, request)))
	if report.Cases[0].Baseline.Effect != policy.EffectDeny || report.Cases[1].Baseline.Effect != policy.EffectAllow || report.Cases[2].Candidate.Effect != policy.EffectAllow || report.Cases[3].Candidate.Effect != policy.EffectDeny {
		t.Fatalf("POST normalized identities or rounded arguments: %+v", report.Cases)
	}
	if engine.Revision() != source.PolicyRevision {
		t.Fatal("candidate evaluation replaced active policy")
	}
}

func TestPolicyPreviewRejectsMalformedUnsupportedAndOversizedRequests(t *testing.T) {
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	body := string(previewAPIBody(t, source))
	cases := map[string]string{
		"duplicate root":    strings.Replace(body, `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1),
		"case alias":        strings.Replace(body, `"schema_version"`, `"Schema_Version"`, 1),
		"unknown root":      strings.Replace(body, `"schema_version":1`, `"schema_version":1,"synthetic_private_unknown":true`, 1),
		"null candidate":    strings.Replace(body, `"candidate":{"grants":[],"mandatory_hitl":[]}`, `"candidate":null`, 1),
		"null grants":       strings.Replace(body, `"grants":[]`, `"grants":null`, 1),
		"duplicate nested":  strings.Replace(body, `"tenant_id":"tenant-a"`, `"tenant_id":"tenant-a","tenant_id":"tenant-a"`, 1),
		"null input":        strings.Replace(body, `"input":{`, `"input":null,"unused":{`, 1),
		"unknown nested":    strings.Replace(body, `"stage":`, `"synthetic_private_unknown":true,"stage":`, 1),
		"trailing document": body + `{}`,
		"empty":             "",
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			rec := previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", []byte(input))
			if rec.Code != 422 || rec.Header().Get("Cache-Control") != "no-store" || strings.Contains(rec.Body.String(), "synthetic_private") {
				t.Fatalf("malformed request status = %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
	oversized := previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", []byte(strings.Repeat(" ", policy.MaxPreviewBytes+1)))
	if oversized.Code != 413 {
		t.Fatalf("oversized body = %d: %s", oversized.Code, oversized.Body.String())
	}
	if rec := previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", nil); rec.Code != 415 {
		t.Fatalf("missing JSON Content-Type = %d", rec.Code)
	}
	for _, engine := range []*policy.Engine{nil, policy.New(policy.Config{Overlays: []policy.Grant{{TenantID: "tenant-a", AgentID: "agent", Connector: "files"}}})} {
		s.SetPolicyEngine(engine)
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := previewAPIRequest(h, method, policyPreviewPath, "synthetic-preview-admin", []byte(body))
			if rec.Code != 409 {
				t.Fatalf("disabled/unsupported source %s = %d: %s", method, rec.Code, rec.Body.String())
			}
		}
	}
}

type previewSwapOnDeadline struct {
	context.Context
	once sync.Once
	swap func()
}

func (c *previewSwapOnDeadline) Deadline() (time.Time, bool) {
	c.once.Do(c.swap)
	return time.Time{}, false
}

func TestPolicyPreviewConflictsRecheckCurrentSourceAndEngine(t *testing.T) {
	for _, replaceEngine := range []bool{false, true} {
		t.Run(map[bool]string{false: "same engine changed", true: "replaced engine"}[replaceEngine], func(t *testing.T) {
			engine := policy.New(policy.Config{ForceEnable: true})
			s := NewServer(&previewNoIOStore{}, nil, nil, nil)
			s.SetPolicyEngine(engine)
			h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
			source := previewAPISource(t, h, "synthetic-preview-admin")
			body := previewAPIBody(t, source)
			swapped := false
			ctx := &previewSwapOnDeadline{Context: t.Context(), swap: func() {
				swapped = true
				if replaceEngine {
					s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
				} else {
					engine.ReplaceOverlays([]policy.Grant{{ID: "changed", TenantID: "tenant-a", AgentID: "agent", Connector: "files"}})
				}
			}}
			req := httptest.NewRequest(http.MethodPost, policyPreviewPath, strings.NewReader(string(body))).WithContext(ctx)
			req.Header.Set("Authorization", "Bearer synthetic-preview-admin")
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if !swapped || rec.Code != 409 || !strings.Contains(rec.Body.String(), "preview_source_changed") || strings.Contains(rec.Body.String(), "baseline_policy_revision") {
				t.Fatalf("source changed during computation returned %d (swapped %v): %s", rec.Code, swapped, rec.Body.String())
			}
			if !replaceEngine {
				// Reusing the previous editor source must also fail before evaluation.
				if stale := previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", body); stale.Code != 409 {
					t.Fatalf("stale source was accepted: %d", stale.Code)
				}
				fresh := previewAPISource(t, h, "synthetic-preview-admin")
				previewAPIReport(t, previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", previewAPIBody(t, fresh)))
			}
		})
	}
}

func TestPolicyPreviewUsesActiveSourceWithoutReadingOrPublishingSQL(t *testing.T) {
	db, err := sqlite.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := tenant.SystemContext(t.Context())
	if err := db.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "durable-newer", TenantID: "tenant-a", AgentID: "agent", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	before, err := db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	engine := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow, MandatoryHITL: []policy.MandatoryHITLRule{{ID: "configured-review", TenantID: "tenant-a", Connector: "files"}}})
	s := NewServer(db, nil, nil, nil)
	s.SetPolicyEngine(engine)
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	if len(source.Overlays.Grants) != 0 || len(before.Grants) != 1 {
		t.Fatal("GET silently refreshed active policy from the latest SQL rows")
	}
	request := policy.PreviewRequest{SchemaVersion: 1, ExpectedSourceDigest: source.SourceDigest, ExpectedPolicyRevision: source.PolicyRevision,
		Candidate: policy.PreviewOverlaySet{Grants: []policy.Grant{{ID: "draft-only", TenantID: "tenant-a", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []policy.MandatoryHITLRule{}},
		Cases:     []policy.PreviewCase{{ID: "pending-only", Input: policy.PreviewInput{Stage: policy.StageToolCall, TenantID: "tenant-a", Principal: "fixture-principal", AgentID: "agent", Connector: "files", Tool: "write", Args: json.RawMessage(`{}`)}}},
	}
	report := previewAPIReport(t, previewAPIRequest(h, http.MethodPost, policyPreviewPath, "synthetic-preview-admin", previewAPIMarshal(t, request)))
	if report.Cases[0].Candidate.Effect != policy.EffectPending {
		t.Fatalf("pending preview outcome missing: %+v", report.Cases)
	}
	after, err := db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("preview changed durable policy: before=%+v after=%+v err=%v", before, after, err)
	}
	pending, err := db.SearchPendingActions(ctx, &models.PendingActionSearchRequest{})
	if err != nil || len(pending) != 0 {
		t.Fatalf("preview created an approval: %+v (%v)", pending, err)
	}
	audit, err := db.SearchAuditEvents(ctx, &models.AuditSearchRequest{})
	if err != nil || len(audit) != 0 {
		t.Fatalf("preview wrote durable decisions: %+v (%v)", audit, err)
	}
	actions, err := db.SearchConnectorActions(ctx, &models.ConnectorActionSearchRequest{})
	if err != nil || len(actions) != 0 {
		t.Fatalf("preview recorded an execution action: %+v (%v)", actions, err)
	}
	if engine.Revision() != source.PolicyRevision {
		t.Fatal("preview published candidate to active engine")
	}
}

func TestPolicyPreviewHasNoOtherSurfaceOrPublicationMethods(t *testing.T) {
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	body := previewAPIBody(t, source)
	for _, path := range []string{"/review-api/policy-preview", "/internal/policy-preview", "/policy-preview"} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			rec := previewAPIRequest(h, method, path, "synthetic-preview-admin", body)
			if rec.Code == 200 || strings.Contains(rec.Body.String(), "source_digest") {
				t.Fatalf("%s analogue %s exposed preview: %d", method, path, rec.Code)
			}
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if rec := previewAPIRequest(h, method, policyPreviewPath, "synthetic-preview-admin", body); rec.Code != 405 {
			t.Fatalf("%s unexpectedly registered: %d", method, rec.Code)
		}
	}
	if got := previewAPISource(t, h, "synthetic-preview-admin"); got.SourceDigest != source.SourceDigest {
		t.Fatal("rejected publication methods changed the active source")
	}
}

type previewReadFailure struct{}

func (previewReadFailure) Read([]byte) (int, error) {
	return 0, errors.New("synthetic-private-body-error")
}
func (previewReadFailure) Close() error { return nil }

func TestPolicyPreviewReadAndCancellationFailuresAreSafe(t *testing.T) {
	s := NewServer(&previewNoIOStore{}, nil, nil, nil)
	s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true}))
	h := previewAPIHandler(s, previewAPIAdmin(), nil, auth.MiddlewareOpts{StrictPermissions: true})
	source := previewAPISource(t, h, "synthetic-preview-admin")
	req := httptest.NewRequest(http.MethodPost, policyPreviewPath, nil)
	req.Header.Set("Authorization", "Bearer synthetic-preview-admin")
	req.Header.Set("Content-Type", "application/json")
	req.Body = previewReadFailure{}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 422 || strings.Contains(rec.Body.String(), "synthetic-private") {
		t.Fatalf("body read error escaped: %d %s", rec.Code, rec.Body.String())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	req = httptest.NewRequest(http.MethodPost, policyPreviewPath, strings.NewReader(string(previewAPIBody(t, source)))).WithContext(ctx)
	req.Header.Set("Authorization", "Bearer synthetic-preview-admin")
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "baseline_policy_revision") {
		t.Fatalf("cancelled preview returned a result: %d %s", rec.Code, rec.Body.String())
	}
	var _ io.ReadCloser = previewReadFailure{}
}
