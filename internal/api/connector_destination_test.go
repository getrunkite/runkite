package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
)

func apiDestinationConnector() connector.ConnectorConfig {
	return connector.ConnectorConfig{
		Auth:              connector.AuthConfig{Type: "bearer", BearerToken: "synthetic-destination-fixture"},
		MCP:               &connector.MCPConfig{URL: "https://mcp.example.test/private-resource"},
		DestinationPolicy: &connector.DestinationPolicy{Name: "outbound", Revision: "r1", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443}, AllowedPrivateCIDRs: []string{"10.42.0.0/16"}},
	}
}

func TestConnectorDestinationMetadataDoesNotProbeOrExposeTargets(t *testing.T) {
	var resolutions atomic.Int32
	original := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		resolutions.Add(1)
		return nil, errors.New("unexpected fixture DNS probe")
	}}
	t.Cleanup(func() { net.DefaultResolver = original })
	server := NewServer(nil, inprocess.NewQueue(), inprocess.NewBroker(), inprocess.NewCancelBus())
	server.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": apiDestinationConnector(), "legacy": {Auth: connector.AuthConfig{Type: "bearer"}}}))
	handler := server.Handler()
	for _, prefix := range []string{"/admin-api", "/internal"} {
		for _, suffix := range []string{"", "/fixture"} {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, prefix+"/connectors"+suffix, nil))
			if response.Code != 200 {
				t.Fatalf("metadata response %d %s", response.Code, response.Body)
			}
			body := response.Body.String()
			for _, private := range []string{"mcp.example.test", "private-resource", "10.42.0.0/16", "synthetic-destination-fixture", "allowed_hosts", "allowed_private_cidrs", "reachable", "healthy"} {
				if strings.Contains(body, private) {
					t.Fatalf("metadata leaked private target or invented status %q", private)
				}
			}
			var item map[string]any
			if suffix == "" {
				var list []map[string]any
				if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil {
					t.Fatal(err)
				}
				if len(list) != 2 {
					t.Fatal("unexpected connector list")
				}
				item = list[0]
				if _, present := list[1]["destination_policy"]; present {
					t.Fatal("legacy connector acquired reported destination policy")
				}
			} else {
				if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil {
					t.Fatal(err)
				}
			}
			meta, ok := item["destination_policy"].(map[string]any)
			if !ok || len(meta) != 4 || meta["name"] != "outbound" || meta["revision"] != "r1" || meta["proxy_mode"] != "direct" || meta["scope"] != "mcp_oauth_http" {
				t.Fatalf("unsupported metadata shape: %+v", meta)
			}
			if item["mcp"] != "/internal/connectors/fixture/mcp" {
				t.Fatal("metadata bypassed proxy URL")
			}
		}
	}
	if resolutions.Load() != 0 {
		t.Fatal("configuration metadata performed network health probing")
	}
}

func TestConnectorDestinationUnsupportedMetadataIsNotAdvertised(t *testing.T) {
	cfg := apiDestinationConnector()
	cfg.DestinationPolicy.ProxyMode = "environment"
	if got := connectorDestinationSummary(cfg); got != nil {
		t.Fatalf("invalid policy advertised as supported: %+v", got)
	}
}

func TestDestinationPolicyManagedApprovalRequiresFreshReview(t *testing.T) {
	for _, capture := range []bool{false, true} {
		for _, surface := range []string{"admin", "review"} {
			for _, alreadyApproved := range []bool{false, true} {
				t.Run(fmt.Sprintf("capture_%v/%s/approved_%v", capture, surface, alreadyApproved), func(t *testing.T) {
					env := newActionAPIEnv(t, "json", "approved")
					env.s.SetPolicyEngine(policy.New(policy.Config{ForceEnable: true, DefaultEffect: policy.EffectAllow, AuditRequired: true, ActionEvidence: capture, Auditor: policy.NewStoreAuditor(env.store), MandatoryHITL: []policy.MandatoryHITLRule{{TenantID: "acme", Connector: "fixture", Tools: []string{"write"}}}}))
					cfg := apiDestinationConnector()
					env.s.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": cfg}))
					id := pendingTargetFixture(t, callTargetFixture(t, env, env.s))
					old, err := env.store.GetPendingAction(env.ctx, id)
					if err != nil || !strings.HasPrefix(old.TargetRevision, "target-v5-") {
						t.Fatalf("new profile did not bind managed authority: %+v %v", old, err)
					}
					if alreadyApproved {
						if response := approveTargetFixture(t, env, env.s, id, surface); response.Code != http.StatusOK {
							t.Fatalf("approve original profile: %d %s", response.Code, response.Body)
						}
					}
					changed := *cfg.DestinationPolicy
					changed.Revision = "r2"
					cfg.DestinationPolicy = &changed
					env.s.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{"fixture": cfg}))
					if !alreadyApproved {
						response := approveTargetFixture(t, env, env.s, id, surface)
						if response.Code != http.StatusConflict {
							t.Fatalf("changed profile approved: %d %s", response.Code, response.Body)
						}
					}
					freshID := pendingTargetFixture(t, callTargetFixture(t, env, env.s))
					retained, err := env.store.GetPendingAction(env.ctx, id)
					if err != nil {
						t.Fatal(err)
					}
					want := models.PendingStatusPending
					if alreadyApproved {
						want = models.PendingStatusApproved
					}
					if retained.Status != want || freshID == id || env.effects.Load() != 0 {
						t.Fatalf("profile change reused or consumed old authority: old=%+v fresh=%q effects=%d", retained, freshID, env.effects.Load())
					}
					fresh, err := env.store.GetPendingAction(env.ctx, freshID)
					if err != nil || fresh.TargetRevision == retained.TargetRevision || fresh.Status != models.PendingStatusPending {
						t.Fatalf("fresh review did not bind new profile: %+v %v", fresh, err)
					}
				})
			}
		}
	}
}
