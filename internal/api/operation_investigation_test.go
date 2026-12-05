package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/investigation"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

func investigationPath(kind, id, scope string) string {
	return "/admin-api/operation-investigations/" + kind + "/" + url.PathEscape(id) + "?tenant_id=" + url.QueryEscape(scope)
}
func investigationResult(t *testing.T, h http.Handler, path string) investigation.Summary {
	t.Helper()
	w := connectorActionAdminGet(h, path, "fixture-admin")
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("investigation failed: %d %s", w.Code, w.Body.String())
	}
	var out investigation.Summary
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"synthetic-sensitive", "synthetic-credential", "requester_identity", "decided_by", "credential_ref", "\"args\":", "\"metadata\":"} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("projection exposed forbidden content %q", secret)
		}
	}
	return out
}

func TestOperationInvestigationSQLiteApprovalAndSeparateAttempts(t *testing.T) {
	env := newActionAPIEnv(t, "json", "approved")
	// The first actual call persists an approval_required invocation attempt.
	blocked := env.call(t)
	if env.effects.Load() != 0 {
		t.Fatal("held call executed")
	}
	first, err := env.store.GetConnectorAction(env.ctx, blocked.Header().Get(headerConnectorActionID))
	if err != nil || first.PendingActionID == "" {
		t.Fatalf("missing pending attempt: %v", err)
	}
	if err := env.store.SetPendingActionApproved(env.ctx, first.PendingActionID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	h := connectorActionAdminHandler(env.s)
	path := investigationPath(investigation.PendingActions, first.PendingActionID, "acme")
	before := investigationResult(t, h, path)
	if before.Approval == nil || before.Approval.EffectiveStatus != "approved" || len(before.Attempts) != 1 || before.Attempts[0].EvidenceState != "approved_awaiting_caller" || env.effects.Load() != 0 {
		t.Fatalf("approval incorrectly projected: %+v", before)
	}
	// Reinvocation, not the investigation GET, creates the second attempt.
	called := env.call(t)
	if called.Code != http.StatusOK || env.effects.Load() != 1 {
		t.Fatalf("managed fixture call failed: %d", called.Code)
	}
	secondID := called.Header().Get(headerConnectorActionID)
	after := investigationResult(t, h, path)
	if len(after.Attempts) != 2 || after.Approval.RecordedStatus != "consumed" {
		t.Fatalf("separate attempts lost: %+v", after)
	}
	states := map[string]string{}
	for _, attempt := range after.Attempts {
		states[attempt.ActionID] = attempt.EvidenceState
	}
	if states[first.ID] != "unsupported" || states[secondID] != "response_observed" {
		t.Fatalf("approval became execution or history collapsed: %+v", states)
	}
	anchored := investigationResult(t, h, investigationPath(investigation.ConnectorActions, secondID, "acme"))
	if len(anchored.Attempts) != 2 || anchored.Attempts[0].ActionID != secondID || anchored.NextStep.Code != "response_observed_effect_unverified" {
		t.Fatalf("action anchor lost: %+v", anchored)
	}
}

func TestOperationInvestigationUnknownIsStableReadOnly(t *testing.T) {
	env := newActionAPIEnv(t, "json", "policy")
	env.setTool(func(w http.ResponseWriter, _ *http.Request, _ json.RawMessage) {
		_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":"different","result":{}}`))
	})
	call := env.call(t)
	id := call.Header().Get(headerConnectorActionID)
	before, err := env.store.GetConnectorAction(env.ctx, id)
	if err != nil || before.State != models.ConnectorActionOutcomeUnknown {
		t.Fatalf("unknown fixture failed: %+v %v", before, err)
	}
	beforeRun, _ := env.store.GetRun(env.ctx, "run")
	beforeEvents, _ := env.store.ListConnectorActionEvents(env.ctx, id, 0, 200)
	h := connectorActionAdminHandler(env.s)
	for i := 0; i < 2; i++ {
		out := investigationResult(t, h, investigationPath(investigation.ConnectorActions, id, "acme"))
		if len(out.Attempts) != 1 || out.Attempts[0].EvidenceState != "outcome_unknown" || out.NextStep.Owner != "operator" {
			t.Fatalf("unknown lost: %+v", out)
		}
	}
	after, _ := env.store.GetConnectorAction(env.ctx, id)
	afterRun, _ := env.store.GetRun(env.ctx, "run")
	afterEvents, _ := env.store.ListConnectorActionEvents(env.ctx, id, 0, 200)
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(beforeRun, afterRun) || !reflect.DeepEqual(beforeEvents, afterEvents) || env.effects.Load() != 1 {
		t.Fatal("GET mutated state or repeated external effect")
	}
}

type investigationReadStore struct {
	state.Store
	pending                   *models.PendingAction
	pendingErr                error
	action                    *models.ConnectorAction
	actionErr                 error
	rows                      []*models.ConnectorAction
	searchErr                 error
	run                       *models.Run
	runErr                    error
	runReads, searches, reads int
	hook                      func()
	t                         *testing.T
}

func (s *investigationReadStore) check(ctx context.Context) {
	s.t.Helper()
	if tenant.IsSystem(ctx) || tenant.FromContext(ctx) != "acme" {
		s.t.Fatal("source read escaped exact tenant scope")
	}
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 5*time.Second {
		s.t.Fatal("missing bounded source context")
	}
	s.reads++
}
func (s *investigationReadStore) GetPendingAction(ctx context.Context, _ string) (*models.PendingAction, error) {
	s.check(ctx)
	return s.pending, s.pendingErr
}
func (s *investigationReadStore) GetConnectorAction(ctx context.Context, _ string) (*models.ConnectorAction, error) {
	s.check(ctx)
	return s.action, s.actionErr
}
func (s *investigationReadStore) SearchConnectorActions(ctx context.Context, req *models.ConnectorActionSearchRequest) ([]*models.ConnectorAction, error) {
	s.check(ctx)
	s.searches++
	if req.TenantID != "acme" || req.RunID != "run" || req.AgentID != "agent" || req.Connector != "fixture" || req.Limit != 101 || req.Offset != 0 || req.Cursor != "" {
		s.t.Fatalf("unbounded or unscoped scan: %+v", req)
	}
	if s.hook != nil {
		s.hook()
	}
	return s.rows, s.searchErr
}
func (s *investigationReadStore) GetRun(ctx context.Context, _ string) (*models.Run, error) {
	s.check(ctx)
	s.runReads++
	return s.run, s.runErr
}

func investigationReadFixture(t *testing.T) (*actionAPIEnv, *investigationReadStore, string) {
	t.Helper()
	env := newActionAPIEnv(t, "json", "approved")
	pendingID := env.approve(t)
	pending, _ := env.store.GetPendingAction(env.ctx, pendingID)
	run, _ := env.store.GetRun(env.ctx, "run")
	store := &investigationReadStore{Store: env.store, pending: pending, run: run, t: t}
	env.s.store = store
	return env, store, pendingID
}

func TestOperationInvestigationAppCorrelationNeverReadsManagedRun(t *testing.T) {
	env, store, id := investigationReadFixture(t)
	expires := time.Now().Add(-time.Hour)
	store.pending.ExpiresAt, store.pending.Generation = &expires, 0
	store.pending.RunIncarnationID, store.pending.TargetRevision, store.pending.ToolRevision = "", "", ""
	// This correlation matches an existing real managed run. It must be ignored.
	store.pending.Status = models.PendingStatusPending
	out := investigationResult(t, connectorActionAdminHandler(env.s), investigationPath(investigation.PendingActions, id, "acme"))
	if store.runReads != 0 || store.searches != 0 || out.Ownership != "app_owned" || out.OriginalRun.State != "not_applicable" || out.Approval.EffectiveStatus != "expired" {
		t.Fatalf("app namespace borrowed managed run: %+v reads=%d searches=%d", out, store.runReads, store.searches)
	}
	if store.pending.Status != models.PendingStatusPending {
		t.Fatal("GET persisted expiry")
	}
}

func TestOperationInvestigationSecondaryFailuresAndBoundedScan(t *testing.T) {
	env, store, id := investigationReadFixture(t)
	h := connectorActionAdminHandler(env.s)
	path := investigationPath(investigation.PendingActions, id, "acme")
	store.searchErr, store.runErr = errors.New("synthetic-sensitive-provider-text"), errors.New("synthetic-sensitive-run-error")
	out := investigationResult(t, h, path)
	if out.Coverage.Attempts != "unavailable" || out.OriginalRun.State != "unavailable" || out.NextStep.Owner != "operator" {
		t.Fatalf("secondary error became absence or retry: %+v", out)
	}
	store.searchErr, store.runErr = nil, nil
	store.rows = make([]*models.ConnectorAction, 101)
	out = investigationResult(t, h, path)
	if out.Coverage.Attempts != "partial" || out.Coverage.CandidatesObserved != 100 || out.Coverage.AttemptsReturned != 0 {
		t.Fatalf("scan cap hidden: %+v", out.Coverage)
	}
	store.pendingErr = errors.New("synthetic-sensitive-db-error")
	w := connectorActionAdminGet(h, path, "fixture-admin")
	if w.Code != 503 || strings.Contains(w.Body.String(), "synthetic-sensitive") {
		t.Fatal("anchor source failure leaked or returned success")
	}
	store.pendingErr = &state.ErrNotFound{Resource: "pending", ID: id}
	if w := connectorActionAdminGet(h, path, "fixture-admin"); w.Code != 404 {
		t.Fatalf("missing anchor: %d", w.Code)
	}
}

func TestOperationInvestigationPolicyAndTargetChangeDuringRead(t *testing.T) {
	for _, change := range []string{"policy", "target"} {
		t.Run(change, func(t *testing.T) {
			env, store, id := investigationReadFixture(t)
			store.hook = func() {
				if change == "policy" {
					env.s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
				} else {
					env.s.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{}))
				}
			}
			out := investigationResult(t, connectorActionAdminHandler(env.s), investigationPath(investigation.PendingActions, id, "acme"))
			if change == "policy" && out.Coverage.CurrentPolicy != "unavailable" || change == "target" && out.Coverage.CurrentTarget != "unavailable" || out.Coverage.CurrentTool != "not_checked" {
				t.Fatalf("changed source called current: %+v", out.Coverage)
			}
		})
	}
}

func TestOperationInvestigationAdminScopeAndMethodBoundary(t *testing.T) {
	env, store, id := investigationReadFixture(t)
	path := investigationPath(investigation.PendingActions, id, "acme")
	// Invoke without middleware to verify the handler's own boundary in open mode.
	request := httptest.NewRequest("GET", path, nil)
	request.SetPathValue("id", id)
	w := httptest.NewRecorder()
	env.s.handleAdminInvestigatePending(w, request)
	if w.Code != 403 || store.reads != 0 {
		t.Fatal("open mode exposed investigation")
	}
	h := connectorActionAdminHandler(env.s)
	for _, key := range []string{"", "wrong", "fixture-reader", "fixture-empty"} {
		w := connectorActionAdminGet(h, path, key)
		if (w.Code != 401 && w.Code != 403) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("prehandler denial cached or authorized: key=%q status=%d", key, w.Code)
		}
	}
	mutation := httptest.NewRequest("POST", path, nil)
	mutation.Header.Set("Authorization", "Bearer fixture-admin")
	refusal := httptest.NewRecorder()
	h.ServeHTTP(refusal, mutation)
	if refusal.Code != 405 || refusal.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("mux method refusal lost no-store")
	}
	for _, suffix := range []string{"", "?tenant_id=", "?tenant_id=acme&tenant_id=acme", "?tenant_id=acme&limit=1000", "?tenant_id=%zz", "?tenant_id=" + strings.Repeat("x", 256)} {
		w := connectorActionAdminGet(h, strings.Split(path, "?")[0]+suffix, "fixture-admin")
		if w.Code != 400 {
			t.Fatalf("query accepted %q: %d", suffix, w.Code)
		}
	}
	if store.reads != 0 {
		t.Fatal("invalid scopes reached storage")
	}
	store.pending.TenantID = "foreign"
	if w := connectorActionAdminGet(h, path, "fixture-admin"); w.Code != 404 {
		t.Fatalf("foreign anchor exposed: %d", w.Code)
	}
	for _, id := range []string{"", ".", "..", "a/b", "a\\b", "a\n", strings.Repeat("x", 257)} {
		if validInvestigationID(id) {
			t.Fatalf("invalid ID accepted: %q", id)
		}
	}
	if !validInvestigationID("historical-opaque-id") {
		t.Fatal("opaque ID restricted to UUID")
	}
}

func TestOperationInvestigationReviewTenantAndPermissions(t *testing.T) {
	fixture := newReviewFixture(t)
	pending := fixture.pending["a"][0]
	action := fixture.actions["a"][0]
	for _, tc := range []struct {
		path, key string
		status    int
	}{
		{"pending-actions/" + pending, "read-a", 200}, {"connector-actions/" + action, "read-a", 200},
		{"pending-actions/" + fixture.pending["b"][0], "read-a", 404},
		{"pending-actions/" + pending + "?tenant_id=b", "read-a", 403},
		{"pending-actions/" + pending + "?tenant_id=a&tenant_id=a", "read-a", 400},
		{"pending-actions/" + pending + "?tenant_id=a", "read-a", 200},
		{"pending-actions/" + pending, "ordinary", 403}, {"pending-actions/" + pending, "unscoped", 403},
	} {
		w := reviewRequest(fixture.handler, "GET", "/review-api/operation-investigations/"+tc.path, tc.key, "", nil, "")
		if w.Code != tc.status {
			t.Fatalf("review scope %q key=%s code=%d want=%d body=%s", tc.path, tc.key, w.Code, tc.status, w.Body.String())
		}
	}
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		w := reviewRequest(fixture.handler, method, "/review-api/operation-investigations/pending-actions/"+pending, "approve-a", "{}", nil, "")
		if w.Code != 403 {
			t.Fatalf("review mutation accepted: %s %d", method, w.Code)
		}
	}
}

func TestOperationInvestigationDoesNotProbeLiveConnectorSchemas(t *testing.T) {
	env, store, id := investigationReadFixture(t)
	var requests atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer upstream.Close()
	registry := connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": {MCP: &connector.MCPConfig{URL: upstream.URL, Transport: "json"}}})
	env.s.SetConnectorRegistry(registry)
	revision, err := registry.TargetRevision("fixture")
	if err != nil {
		t.Fatal(err)
	}
	store.pending.TargetRevision = revision
	out := investigationResult(t, connectorActionAdminHandler(env.s), investigationPath(investigation.PendingActions, id, "acme"))
	if out.Coverage.CurrentTarget != "complete" || out.Coverage.CurrentTool != "not_checked" || requests.Load() != 0 {
		t.Fatalf("read-only investigation contacted upstream: calls=%d coverage=%+v", requests.Load(), out.Coverage)
	}
}
