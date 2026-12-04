package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/mysql"
	"github.com/getrunkite/runkite/internal/state/postgres"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
	"github.com/google/uuid"
)

type policyReplicaSQLStore interface {
	state.Store
	state.PolicyOverlayStore
	policyGrantStore
	mandatoryHITLStore
	pendingActionStore
}

type policyReplicaFaultStore struct {
	policyReplicaSQLStore
	fail atomic.Bool
}

func (s *policyReplicaFaultStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	if s.fail.Load() {
		return nil, errors.New("injected replica snapshot outage")
	}
	return s.policyReplicaSQLStore.LoadPolicyOverlaySnapshot(ctx)
}

// Two independent HTTP handlers and engines share SQL. A lost refresh must not
// require another policy mutation or a timestamp change to recover.
func TestPolicySnapshotSQLReplicaRecovery(t *testing.T) {
	backends := []struct {
		name, variable string
		open           func(context.Context, string) (policyReplicaSQLStore, error)
	}{
		{"postgres", "POSTGRES_DSN", func(ctx context.Context, dsn string) (policyReplicaSQLStore, error) { return postgres.New(ctx, dsn) }},
		{"postgres-rls", "POSTGRES_DSN", func(ctx context.Context, dsn string) (policyReplicaSQLStore, error) {
			return postgres.New(ctx, dsn, postgres.WithRLS(true))
		}},
		{"mysql", "MYSQL_DSN", func(ctx context.Context, dsn string) (policyReplicaSQLStore, error) { return mysql.New(ctx, dsn) }},
	}
	for _, backend := range backends {
		t.Run(backend.name, func(t *testing.T) {
			dsn := os.Getenv(backend.variable)
			if dsn == "" {
				t.Skip(backend.variable + " not configured")
			}
			first, err := backend.open(t.Context(), dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = first.Close() })
			if err := first.Init(t.Context()); err != nil {
				t.Fatal(err)
			}
			second, err := backend.open(t.Context(), dsn)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = second.Close() })
			sys := tenant.SystemContext(t.Context())
			agent := "snapshot-" + uuid.NewString()
			tenantID := agent
			grantID, reviewID := agent+"-grant", agent+"-review"
			t.Cleanup(func() {
				ctx := tenant.SystemContext(context.Background())
				_ = first.DeleteMandatoryHITLRule(ctx, reviewID)
				_ = first.DeletePolicyGrant(ctx, grantID)
			})
			if err := first.UpsertPolicyGrant(sys, &models.PolicyGrant{ID: grantID, TenantID: tenantID, AgentID: agent, Connector: "files"}); err != nil {
				t.Fatal(err)
			}
			makeReplica := func(store state.Store) (*Server, *httptest.Server) {
				server := NewServer(store, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
				server.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectDeny}))
				if err := server.ReloadPolicyOverlays(sys); err != nil {
					t.Fatal(err)
				}
				handler := server.Handler()
				httpServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					handler.ServeHTTP(w, r.WithContext(tenant.ScopedContext(r.Context(), tenantID)))
				}))
				t.Cleanup(httpServer.Close)
				return server, httpServer
			}
			_, writerHTTP := makeReplica(first)
			fault := &policyReplicaFaultStore{policyReplicaSQLStore: second}
			sibling, siblingHTTP := makeReplica(fault)
			decide := func(server *httptest.Server, want string) {
				t.Helper()
				body := fmt.Sprintf(`{"agent_id":%q,"connector":"files","tool":"write","run_id":%q}`, agent, agent)
				response, err := server.Client().Post(server.URL+"/governance/decide", "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				var result governanceDecideResponse
				if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
					t.Fatal(err)
				}
				if response.StatusCode != 200 || result.Effect != want {
					t.Fatalf("decision status=%d effect=%q want=%q reason=%q", response.StatusCode, result.Effect, want, result.Reason)
				}
			}
			decide(writerHTTP, policy.EffectAllow)
			decide(siblingHTTP, policy.EffectAllow)
			fault.fail.Store(true)
			body := fmt.Sprintf(`{"id":%q,"tenant_id":%q,"agent_id":%q,"connector":"files","tools":["write"]}`, reviewID, tenantID, agent)
			response, err := writerHTTP.Client().Post(writerHTTP.URL+"/admin-api/mandatory-hitl", "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if response.StatusCode != http.StatusCreated || response.Header.Get("X-Runkite-Policy-Reload") != "applied" {
				t.Fatalf("writer response=%d reload=%q", response.StatusCode, response.Header.Get("X-Runkite-Policy-Reload"))
			}
			decide(writerHTTP, policy.EffectPending)
			before, err := first.GetMandatoryHITLRule(sys, reviewID)
			if err != nil {
				t.Fatal(err)
			}
			if err := sibling.ReloadPolicyOverlays(sys); err == nil {
				t.Fatal("replica outage was not reported")
			}
			// The explicitly documented stale-state behavior, rather than an invented
			// fleet-wide immediate-revocation guarantee, is part of this assertion.
			decide(siblingHTTP, policy.EffectAllow)
			fault.fail.Store(false)
			if err := sibling.ReloadPolicyOverlays(sys); err != nil {
				t.Fatal(err)
			}
			decide(siblingHTTP, policy.EffectPending)
			after, err := first.GetMandatoryHITLRule(sys, reviewID)
			if err != nil {
				t.Fatal(err)
			}
			if !before.UpdatedAt.Equal(after.UpdatedAt) {
				t.Fatal("recovery unexpectedly required a new stored mutation")
			}
		})
	}
}
