package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport"
)

func TestGovernanceDecideRejectsRetiredSameRevisionEngine(t *testing.T) {
	f := newEmbeddedPolicyFixture(t, nil)
	cfg := policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow, AuditRequired: true}
	replacement := policy.New(cfg)
	cfg.Auditor = embeddedPolicyAuditFunc(func(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
		f.server.SetPolicyEngine(replacement)
		return nil
	})
	original := policy.New(cfg)
	if original.Revision() != replacement.Revision() {
		t.Fatal("fixture must replace wiring without changing content authority")
	}
	f.server.SetPolicyEngine(original)
	response := f.request(t, http.MethodPost, "/governance/decide", "fixture-governance", `{"agent_id":"agent","connector":"files","tool":"read","args":{}}`)
	var got governanceDecideResponse
	if json.Unmarshal(response.Body.Bytes(), &got) != nil || response.Code != http.StatusOK || got.Effect != policy.EffectDeny || got.ReasonCode != "policy_revision_changed" {
		t.Fatalf("retired engine returned authority: %d %s", response.Code, response.Body.String())
	}
}

func TestUnrecordedMCPRejectsRetiredSameRevisionEngine(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			env := newActionAPIEnv(t, mode, "policy")
			cfg := policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow, AuditRequired: true}
			replacement := policy.New(cfg)
			swapped := false
			cfg.Auditor = embeddedPolicyAuditFunc(func(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
				swapped = true
				env.s.SetPolicyEngine(replacement)
				return nil
			})
			original := policy.New(cfg)
			if original.Revision() != replacement.Revision() || original.ActionEvidenceEnabled() {
				t.Fatal("fixture must use unrecorded mode and preserve content authority")
			}
			env.s.SetPolicyEngine(original)
			r := httptest.NewRequest(http.MethodPost, "/internal/connectors/fixture/mcp", strings.NewReader(recordedToolCall)).WithContext(env.ctx)
			r.SetPathValue("name", "fixture")
			attachConnectorSession(t, env.s, env.binding, "fixture", r)
			response := httptest.NewRecorder()
			env.s.handleProxyMCPRequest(response, r)
			if !swapped || response.Code != http.StatusConflict || env.effects.Load() != 0 {
				t.Fatalf("retired unrecorded engine dispatched tool: swapped=%v code=%d effects=%d body=%s", swapped, response.Code, env.effects.Load(), response.Body.String())
			}
		})
	}
}

func TestUnrecordedMCPRejectsPolicyEnableDuringCredentialPreparation(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			env := newActionAPIEnv(t, mode, "policy")
			env.s.SetPolicyEngine(nil)
			var enabled atomic.Bool
			issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				enabled.Store(true)
				env.s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"access_token":"synthetic-preparation-token","expires_in":3600}`))
			}))
			t.Cleanup(issuer.Close)
			entry, err := env.s.connectors.Get("fixture")
			if err != nil {
				t.Fatal(err)
			}
			cfg := entry.Config
			cfg.Auth = connector.AuthConfig{Type: "oauth2_client_credentials", TokenURL: issuer.URL, ClientID: "synthetic-client", ClientSecret: "synthetic-secret"}
			env.s.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": cfg}))
			r := httptest.NewRequest(http.MethodPost, "/internal/connectors/fixture/mcp", strings.NewReader(recordedToolCall)).WithContext(env.ctx)
			r.SetPathValue("name", "fixture")
			attachConnectorSession(t, env.s, env.binding, "fixture", r)
			response := httptest.NewRecorder()
			env.s.handleProxyMCPRequest(response, r)
			if !enabled.Load() || response.Code != http.StatusConflict || env.effects.Load() != 0 {
				t.Fatalf("late policy enable missed final handoff: enabled=%v code=%d effects=%d body=%s", enabled.Load(), response.Code, env.effects.Load(), response.Body.String())
			}
		})
	}
}

func TestDisabledPolicyMCPPreservesLegacyOpaqueResponse(t *testing.T) {
	env := newActionAPIEnv(t, "json", "policy")
	env.s.SetPolicyEngine(nil)
	env.setTool(func(w http.ResponseWriter, _ *http.Request, _ json.RawMessage) {
		_, _ = w.Write([]byte(`{"legacy":"opaque"}`))
	})
	r := httptest.NewRequest(http.MethodPost, "/internal/connectors/fixture/mcp", strings.NewReader(recordedToolCall)).WithContext(env.ctx)
	r.SetPathValue("name", "fixture")
	attachConnectorSession(t, env.s, env.binding, "fixture", r)
	response := httptest.NewRecorder()
	env.s.handleProxyMCPRequest(response, r)
	if response.Code != http.StatusOK || response.Body.String() != `{"legacy":"opaque"}` || env.effects.Load() != 1 {
		t.Fatalf("unchanged disabled policy altered legacy forwarding: %d %s", response.Code, response.Body.String())
	}
}

type governancePendingBoundaryStore struct {
	*sqlite.SQLiteStore
	afterExpire func()
	afterCreate func()
}

func (s *governancePendingBoundaryStore) ExpireGovernancePending(ctx context.Context, at time.Time) error {
	err := s.SQLiteStore.ExpireGovernancePending(ctx, at)
	if err == nil && s.afterExpire != nil {
		hook := s.afterExpire
		s.afterExpire = nil
		hook()
	}
	return err
}

func (s *governancePendingBoundaryStore) CreatePendingAction(ctx context.Context, row *models.PendingAction) error {
	err := s.SQLiteStore.CreatePendingAction(ctx, row)
	if err == nil && s.afterCreate != nil {
		hook := s.afterCreate
		s.afterCreate = nil
		hook()
	}
	return err
}

func TestGovernancePendingDoesNotReturnRetiredEngineAuthority(t *testing.T) {
	for _, boundary := range []string{"expire", "create"} {
		t.Run(boundary, func(t *testing.T) {
			f := newEmbeddedPolicyFixture(t, nil)
			original := f.engine
			replacement := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow,
				MandatoryHITL: []policy.MandatoryHITLRule{{ID: "initial-review", TenantID: "default", AgentID: "agent", Connector: "files", Tools: []string{"write"}}}})
			if original.Revision() != replacement.Revision() {
				t.Fatal("fixture must preserve revision while replacing the engine")
			}
			store := &governancePendingBoundaryStore{SQLiteStore: f.db}
			hook := func() { f.server.SetPolicyEngine(replacement) }
			if boundary == "expire" {
				store.afterExpire = hook
			} else {
				store.afterCreate = hook
			}
			f.server.store = store
			response := f.request(t, http.MethodPost, "/governance/decide", "fixture-governance", `{"agent_id":"agent","connector":"files","tool":"write","run_id":"app-operation","args":{}}`)
			var got governanceDecideResponse
			if json.Unmarshal(response.Body.Bytes(), &got) != nil || response.Code != http.StatusOK || got.Effect != policy.EffectDeny || got.ReasonCode != "policy_revision_changed" || got.ActionID != "" {
				t.Fatalf("delayed pending operation returned retired authority: %d %s", response.Code, response.Body.String())
			}
			rows, err := f.db.SearchPendingActions(tenant.SystemContext(t.Context()), &models.PendingActionSearchRequest{RunID: "app-operation"})
			if err != nil || (boundary == "expire" && len(rows) != 0) || (boundary == "create" && len(rows) != 1) {
				t.Fatalf("unexpected pending persistence at %s: count=%d err=%v", boundary, len(rows), err)
			}
			for _, row := range rows {
				if row.Status != models.PendingStatusPending || row.ApprovalCount != 0 {
					t.Fatal("late refusal created approval authority")
				}
			}
		})
	}
}

type actionAuthorityBoundaryQueue struct {
	transport.JobQueue
	afterLookup func()
}

func (q *actionAuthorityBoundaryQueue) LookupInflight(ctx context.Context, id string) (*transport.RunAssignment, error) {
	live, err := q.JobQueue.LookupInflight(ctx, id)
	if err == nil && q.afterLookup != nil {
		hook := q.afterLookup
		q.afterLookup = nil
		hook()
	}
	return live, err
}

type actionAuthorityBoundaryStore struct {
	*actionFailureStore
	afterPrepare func()
}

func (s *actionAuthorityBoundaryStore) PrepareConnectorActionDispatch(ctx context.Context, id string, version int64, approval, source string, deadline time.Time, mutation string) (*state.ConnectorActionDispatch, error) {
	receipt, err := s.actionFailureStore.PrepareConnectorActionDispatch(ctx, id, version, approval, source, deadline, mutation)
	if err == nil && receipt != nil && receipt.Applied && s.afterPrepare != nil {
		hook := s.afterPrepare
		s.afterPrepare = nil
		hook()
	}
	return receipt, err
}

func TestRecordedActionRejectsPolicyChangeDuringQueueOrPrepare(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		for _, boundary := range []string{"queue", "prepare"} {
			for _, change := range []string{"revision", "engine"} {
				t.Run(mode+"/"+boundary+"/"+change, func(t *testing.T) {
					env := newActionAPIEnv(t, mode, "approved")
					approval := env.approve(t)
					hook := func() {
						if change == "engine" {
							replacement := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow,
								AuditRequired: true, ActionEvidence: true, Auditor: policy.NewStoreAuditor(env.store),
								MandatoryHITL: []policy.MandatoryHITLRule{{ID: "review", TenantID: "acme", Connector: "fixture", Tools: []string{"write"}}}})
							if replacement.Revision() != env.s.policy.Revision() {
								t.Fatal("replacement fixture must preserve content authority")
							}
							env.s.SetPolicyEngine(replacement)
							return
						}
						if err := env.s.policy.ReplaceMandatoryHITL([]policy.MandatoryHITLRule{{ID: "new-review", TenantID: "acme", Connector: "fixture", Tools: []string{"write"}}}); err != nil {
							t.Fatal(err)
						}
					}
					if boundary == "queue" {
						env.s.queue = &actionAuthorityBoundaryQueue{JobQueue: env.queue, afterLookup: hook}
					} else {
						env.s.store = &actionAuthorityBoundaryStore{actionFailureStore: env.store, afterPrepare: hook}
					}
					response := env.call(t)
					if response.Code != http.StatusServiceUnavailable || env.effects.Load() != 0 {
						t.Fatalf("stale authority reached tools/call: code=%d effects=%d body=%s", response.Code, env.effects.Load(), response.Body.String())
					}
					row, err := env.store.GetConnectorAction(env.ctx, response.Header().Get(headerConnectorActionID))
					pending, pendingErr := env.store.GetPendingAction(env.ctx, approval)
					if err != nil || pendingErr != nil {
						t.Fatalf("read retained authority evidence: %v %v", err, pendingErr)
					}
					if boundary == "queue" {
						if row.State != models.ConnectorActionNotDispatched || row.DispatchID != "" || pending.Status != models.PendingStatusApproved {
							t.Fatal("pre-intent veto consumed approval or invented dispatch")
						}
					} else if row.State != models.ConnectorActionOutcomeUnknown || row.DispatchID == "" || pending.Status != models.PendingStatusConsumed || strings.Contains(response.Body.String(), "was not dispatched") {
						t.Fatalf("post-intent veto erased conservative evidence: state=%s dispatch=%s pending=%s body=%s", row.State, row.DispatchID, pending.Status, response.Body.String())
					}
				})
			}
		}
	}
}

func TestManagedApprovalDoesNotSurviveSQLPolicyABA(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			env := newActionAPIEnv(t, mode, "approved")
			ctx := tenant.SystemContext(t.Context())
			grant := &models.PolicyGrant{ID: "authority-grant", TenantID: "acme", AgentID: "agent", Connector: "fixture", Tools: &models.PolicyToolFilter{Allow: []string{"write"}}}
			if err := env.store.UpsertPolicyGrant(ctx, grant); err != nil {
				t.Fatal(err)
			}
			if err := env.s.ReloadPolicyOverlays(ctx); err != nil {
				t.Fatal(err)
			}
			before := env.s.policy.Revision()
			approval := env.approve(t)
			for _, tool := range []string{"read", "write"} {
				grant.Tools.Allow = []string{tool}
				if err := env.store.UpsertPolicyGrant(ctx, grant); err != nil {
					t.Fatal(err)
				}
			}
			if err := env.s.ReloadPolicyOverlays(ctx); err != nil {
				t.Fatal(err)
			}
			response := env.call(t)
			pending, err := env.store.GetPendingAction(env.ctx, approval)
			if env.s.policy.Revision() == before || response.Code != http.StatusOK || env.effects.Load() != 0 || err != nil || pending.Status != models.PendingStatusApproved {
				t.Fatalf("SQL ABA reused old approved authority: status=%d effects=%d pending=%+v err=%v", response.Code, env.effects.Load(), pending, err)
			}
			fresh := env.approve(t)
			if fresh == approval || env.call(t).Code != http.StatusOK || env.effects.Load() != 1 {
				t.Fatal("fresh generation could not obtain an independent exact approval")
			}
		})
	}
}

func TestEmbeddedApprovalAndSnapshotRestoreCannotReuseSQLPolicyABA(t *testing.T) {
	f := newEmbeddedPolicyFixture(t, nil)
	ctx := tenant.SystemContext(t.Context())
	grant := &models.PolicyGrant{ID: "authority-grant", TenantID: "default", AgentID: "agent", Connector: "files", Tools: &models.PolicyToolFilter{Allow: []string{"write"}}}
	if err := f.db.UpsertPolicyGrant(ctx, grant); err != nil {
		t.Fatal(err)
	}
	if err := f.server.ReloadPolicyOverlays(ctx); err != nil {
		t.Fatal(err)
	}
	oldSnapshot, err := f.db.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	id := f.hold(t)
	if response := f.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", ""); response.Code != http.StatusOK {
		t.Fatalf("approve initial policy: %d %s", response.Code, response.Body.String())
	}
	old := f.row(t, id)
	for _, tool := range []string{"read", "write"} {
		grant.Tools.Allow = []string{tool}
		if err := f.db.UpsertPolicyGrant(ctx, grant); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.server.ReloadPolicyOverlays(ctx); err != nil {
		t.Fatal(err)
	}
	f.assertPoll(t, id, "rejected", "policy_revision_changed")
	current := f.engine.Revision()
	if err := f.server.ApplyPolicyOverlaySnapshot(oldSnapshot); err == nil || current != f.engine.Revision() {
		t.Fatal("older saved snapshot restored old approval authority")
	}
	f.assertPoll(t, id, "rejected", "policy_revision_changed")
	if fresh := f.hold(t); fresh == id {
		t.Fatal("new generation reused old embedded review")
	}
	if got := f.row(t, id); got.Status != old.Status || got.ApprovalCount != old.ApprovalCount || got.PolicyRevision != old.PolicyRevision {
		t.Fatal("generation fencing rewrote old approval history")
	}
}
