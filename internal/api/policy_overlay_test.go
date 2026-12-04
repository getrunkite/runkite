package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

type policySnapshotFaultStore struct {
	*sqlite.SQLiteStore
	fail        bool
	nilSnapshot bool
	headless    bool
}

func (s *policySnapshotFaultStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	if s.fail {
		return nil, errors.New("injected snapshot read failure")
	}
	if s.nilSnapshot {
		return nil, nil
	}
	snapshot, err := s.SQLiteStore.LoadPolicyOverlaySnapshot(ctx)
	if snapshot != nil && s.headless {
		snapshot.Head = nil
	}
	return snapshot, err
}

func policySnapshotAPI(t *testing.T) (*Server, *policySnapshotFaultStore, *policy.Engine) {
	t.Helper()
	db, err := sqlite.New("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Init(t.Context()); err != nil {
		t.Fatal(err)
	}
	store := &policySnapshotFaultStore{SQLiteStore: db}
	engine := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny,
		Grants: []policy.Grant{{ID: "baseline", TenantID: "a", AgentID: "agent", Connector: "files"}},
	})
	server := NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetPolicyEngine(engine)
	return server, store, engine
}

func TestPolicySnapshotReloadFailurePreservesAuthorityAndRetries(t *testing.T) {
	server, store, engine := policySnapshotAPI(t)
	input := policy.PolicyInput{Stage: policy.StageToolCall, TenantID: "a", AgentID: "agent", Connector: "files", Tool: "write"}
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	revision := engine.Revision()
	if err := store.UpsertMandatoryHITLRule(t.Context(), &models.MandatoryHITLRule{ID: "review", TenantID: "a", Connector: "files", Tools: []string{"write"}}); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"error", "nil"} {
		t.Run(mode, func(t *testing.T) {
			store.fail, store.nilSnapshot = mode == "error", mode == "nil"
			if err := server.ReloadMandatoryHITL(t.Context()); err == nil {
				t.Fatal("incomplete load reported success")
			}
			if engine.Revision() != revision || engine.Decide(t.Context(), input).Effect != policy.EffectAllow {
				t.Fatal("failed load changed previously applied authority")
			}
		})
	}
	store.fail, store.nilSnapshot = false, false
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatal(err)
	}
	if engine.Decide(t.Context(), input).Effect != policy.EffectPending {
		t.Fatal("unchanged stored restriction did not recover")
	}
}

func TestPolicySnapshotRefreshUsesActualAppliedIdentity(t *testing.T) {
	server, store, engine := policySnapshotAPI(t)
	// An explicitly unversioned provider retains the original repair behavior.
	store.headless = true
	rule := &models.MandatoryHITLRule{ID: "review", TenantID: "a", Connector: "files", Tools: []string{"write"}}
	if err := store.UpsertMandatoryHITLRule(t.Context(), rule); err != nil {
		t.Fatal(err)
	}
	current, changed, err := server.RefreshPolicyOverlays(t.Context())
	if err != nil || !changed || current == "" {
		t.Fatalf("first refresh: %q %v %v", current, changed, err)
	}
	// Simulate a late, older external snapshot after the poll acknowledged B.
	if err := server.ApplyPolicyOverlaySnapshot(&models.PolicyOverlaySnapshot{}); err != nil {
		t.Fatal(err)
	}
	next, changed, err := server.RefreshPolicyOverlays(t.Context())
	if err != nil || !changed || next != current {
		t.Fatalf("unchanged SQL skipped after late apply: %q %v %v", next, changed, err)
	}
	input := policy.PolicyInput{Stage: policy.StageToolCall, TenantID: "a", AgentID: "agent", Connector: "files", Tool: "write"}
	if engine.Decide(t.Context(), input).Effect != policy.EffectPending {
		t.Fatal("late snapshot left restriction unapplied")
	}
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || changed {
		t.Fatalf("unchanged applied snapshot reloaded: %v %v", changed, err)
	}
	// Replacing an engine must invalidate the server's applied identity.
	replacement := policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow})
	server.SetPolicyEngine(replacement)
	if _, changed, err := server.RefreshPolicyOverlays(t.Context()); err != nil || !changed {
		t.Fatalf("replacement engine skipped: %v %v", changed, err)
	}
	if replacement.Decide(t.Context(), input).Effect != policy.EffectPending {
		t.Fatal("replacement engine did not receive restriction")
	}
}

type noPolicySnapshotStore struct{ state.Store }

func TestPolicySnapshotUnsupportedAndDisabled(t *testing.T) {
	server, _, _ := policySnapshotAPI(t)
	server.store = noPolicySnapshotStore{Store: server.store}
	if err := server.ReloadPolicyOverlays(t.Context()); err == nil {
		t.Fatal("enabled unsupported backend reported success")
	}
	if err := server.ApplyPolicyOverlaySnapshot(nil); err == nil {
		t.Fatal("nil snapshot reported success")
	}
	server.SetPolicyEngine(nil)
	if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
		t.Fatalf("disabled reload: %v", err)
	}
	if err := server.ApplyPolicyOverlaySnapshot(nil); err != nil {
		t.Fatalf("disabled apply: %v", err)
	}
}

func TestAdminPolicyMutationReportsCommittedButPendingReload(t *testing.T) {
	for _, surface := range []string{"policy-grants", "mandatory-hitl"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
			t.Run(surface+"/"+method, func(t *testing.T) {
				server, store, engine := policySnapshotAPI(t)
				old := &models.PolicyGrant{ID: "overlay", TenantID: "b", AgentID: "agent", Connector: "files"}
				rule := &models.MandatoryHITLRule{ID: "overlay", TenantID: "a", Connector: "files", Tools: []string{"read"}}
				if method != http.MethodPost {
					var err error
					if surface == "policy-grants" {
						err = store.UpsertPolicyGrant(t.Context(), old)
					} else {
						err = store.UpsertMandatoryHITLRule(t.Context(), rule)
					}
					if err != nil {
						t.Fatal(err)
					}
				}
				if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
					t.Fatal(err)
				}
				revision := engine.Revision()
				store.fail = true
				body := `{"id":"overlay","tenant_id":"b","agent_id":"agent","connector":"files","tools":{"allow":["write"]}}`
				if surface == "mandatory-hitl" {
					body = `{"id":"overlay","tenant_id":"a","connector":"files","tools":["write"]}`
				}
				path := "/admin-api/" + surface
				if method != http.MethodPost {
					path += "/overlay"
				}
				request := httptest.NewRequest(method, path, strings.NewReader(body))
				response := httptest.NewRecorder()
				server.Handler().ServeHTTP(response, request)
				want := map[string]int{http.MethodPost: 201, http.MethodPut: 200, http.MethodDelete: 204}[method]
				if response.Code != want || response.Header().Get("X-Runkite-Policy-Reload") != "pending" {
					t.Fatalf("mutation: %d %v %s", response.Code, response.Header(), response.Body)
				}
				if engine.Revision() != revision {
					t.Fatal("failed refresh changed engine")
				}
				// The HTTP success represents a durable mutation, even though reload failed.
				var present bool
				if surface == "policy-grants" {
					row, err := store.GetPolicyGrant(t.Context(), "overlay")
					present = err == nil && row != nil
					if present && method != http.MethodDelete && (row.Tools == nil || len(row.Tools.Allow) != 1 || row.Tools.Allow[0] != "write") {
						t.Fatal("grant mutation was not persisted")
					}
				} else {
					row, err := store.GetMandatoryHITLRule(t.Context(), "overlay")
					present = err == nil && row != nil
					if present && method != http.MethodDelete && (len(row.Tools) != 1 || row.Tools[0] != "write") {
						t.Fatal("review mutation was not persisted")
					}
				}
				if present != (method != http.MethodDelete) {
					t.Fatalf("persisted presence=%v for %s", present, method)
				}
				store.fail = false
				if err := server.ReloadPolicyOverlays(t.Context()); err != nil {
					t.Fatal(err)
				}
				if engine.Revision() == revision {
					t.Fatal("retry did not apply committed mutation")
				}
			})
		}
	}
}

func TestAdminPolicyReloadHeaderAppliedAndDisabled(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		server, store, _ := policySnapshotAPI(t)
		if err := store.UpsertPolicyGrant(t.Context(), &models.PolicyGrant{ID: "overlay", TenantID: "b", AgentID: "agent", Connector: "files"}); err != nil {
			t.Fatal(err)
		}
		if disabled {
			server.SetPolicyEngine(nil)
		}
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodDelete, "/admin-api/policy-grants/overlay", nil))
		want := "applied"
		if disabled {
			want = "disabled"
		}
		if response.Code != 204 || response.Header().Get("X-Runkite-Policy-Reload") != want {
			t.Fatalf("disabled=%v response=%d %v", disabled, response.Code, response.Header())
		}
	}
}
