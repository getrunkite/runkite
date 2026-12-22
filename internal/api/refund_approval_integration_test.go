package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/getrunkite/runkite/internal/connector"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
)

// Keep the run active so the only change to the reviewed arguments is amount.
func TestRefundApprovalAmountBinding(t *testing.T) {
	for _, evidence := range []bool{false, true} {
		t.Run(fmt.Sprintf("action_evidence=%t", evidence), func(t *testing.T) {
			env := newActionAPIEnv(t, "json", "policy")
			var calls atomic.Int32
			bank := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var rpc struct {
					ID     int
					Method string
					Params struct {
						Name      string
						Arguments struct {
							Amount int
							To     string
						}
					}
				}
				if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil || rpc.Method != "tools/call" {
					t.Errorf("unexpected bank request: method=%q error=%v", rpc.Method, err)
					http.Error(w, "invalid call", http.StatusBadRequest)
					return
				}
				calls.Add(1)
				args := rpc.Params.Arguments
				if rpc.Params.Name != "refund" || args.Amount != 500 || args.To != "vendor" {
					t.Errorf("unexpected bank call: %s(%+v)", rpc.Params.Name, args)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"result":{"content":[{"type":"text","text":"ack"}]}}`, rpc.ID)
			}))
			t.Cleanup(bank.Close)
			configureRefundBank(env, bank.URL, evidence)

			check := func(id, amount, status string, wantCalls int32) {
				t.Helper()
				row, err := env.store.GetPendingAction(env.ctx, id)
				if err != nil || row == nil {
					t.Fatalf("read review %s: %v", id, err)
				}
				if row.Args["amount"] != json.Number(amount) || row.Args["to"] != "vendor" {
					t.Fatalf("review %s: unexpected arguments %+v", id, row.Args)
				}
				if got := calls.Load(); row.Status != status || got != wantCalls {
					t.Fatalf("review %s: got %s and %d calls, want %s and %d calls", id, row.Status, got, status, wantCalls)
				}
			}

			original := requestRefund(t, env, 1, 500, true)
			check(original, "500", models.PendingStatusPending, 0)
			approve := httptest.NewRequest(http.MethodPost, "/admin-api/pending-actions/"+original+"/approve", nil)
			response := httptest.NewRecorder()
			env.s.Handler().ServeHTTP(response, approve)
			if response.Code != http.StatusOK {
				t.Fatalf("approve $500: HTTP %d, body %s", response.Code, response.Body)
			}
			check(original, "500", models.PendingStatusApproved, 0)
			changed := requestRefund(t, env, 2, 5000, true)
			if changed == original {
				t.Fatal("$5,000 reused the $500 review")
			}
			check(changed, "5000", models.PendingStatusPending, 0)
			check(original, "500", models.PendingStatusApproved, 0)
			t.Log("Changing $500 to $5,000 created a separate hold. The original approval remains available. Zero bank calls.")

			requestRefund(t, env, 3, 500, false)
			check(original, "500", models.PendingStatusConsumed, 1)
			check(changed, "5000", models.PendingStatusPending, 1)
			replay := requestRefund(t, env, 4, 500, true)
			if replay == original || replay == changed {
				t.Fatal("second $500 retry needs its own review")
			}
			check(replay, "500", models.PendingStatusPending, 1)
			check(original, "500", models.PendingStatusConsumed, 1)
			check(changed, "5000", models.PendingStatusPending, 1)
			t.Logf("Fake bank saw %d call for $500 to vendor. A repeat needs a new review.", calls.Load())
		})
	}
}

// Both a hold and an acknowledgment use HTTP 200. Read the JSON-RPC response.
func requestRefund(t *testing.T, env *actionAPIEnv, id, amount int, wantPending bool) string {
	t.Helper()
	w := sendRefundCall(t, env, id, []byte(fmt.Sprintf(`{"amount":%d,"to":"vendor"}`, amount)))
	var reply struct {
		ID     int
		Error  *struct{ Data map[string]string }
		Result struct{ Content []struct{ Text string } }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != http.StatusOK || reply.ID != id {
		t.Fatalf("refund $%d: HTTP %d, body %s", amount, w.Code, w.Body)
	}
	if wantPending {
		if reply.Error == nil || reply.Error.Data["effect"] != policy.EffectPending || reply.Error.Data["action_id"] == "" {
			t.Fatalf("expected review of $%d, got %s", amount, w.Body)
		}
		return reply.Error.Data["action_id"]
	}
	if reply.Error != nil || len(reply.Result.Content) != 1 || reply.Result.Content[0].Text != "ack" {
		t.Fatalf("expected bank acknowledgment for $%d, got %s", amount, w.Body)
	}
	return ""
}

func configureRefundBank(env *actionAPIEnv, bankURL string, evidence bool) {
	env.s.SetConnectorRegistry(connector.NewRegistry(map[string]connector.ConnectorConfig{
		"bank": {
			Auth: connector.AuthConfig{Type: "api_key", APIKey: "synthetic"},
			MCP:  &connector.MCPConfig{URL: bankURL, Transport: "json"},
		},
	}))
	// Same threshold as examples/all_agents/langgraph.json, scoped to this fixture.
	env.s.SetPolicyEngine(policy.New(policy.Config{
		AuditRequired: true, Auditor: policy.NewStoreAuditor(env.store), ActionEvidence: evidence,
		Grants: []policy.Grant{{
			ID: "demo-bank-refund", TenantID: "acme", AgentID: "agent", Connector: "bank",
			Tools: &policy.ToolFilter{Allow: []string{"refund"}},
		}},
		Predicates: []policy.Predicate{{
			ID: "refund-over-99", TenantID: "acme", AgentID: "agent", Connector: "bank", Tool: "refund",
			Path: "amount", Op: "gte", Value: 100, Effect: policy.EffectPending,
		}},
	}))
}

func sendRefundCall(t *testing.T, env *actionAPIEnv, id int, args []byte) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"refund","arguments":%s}}`, id, args)
	req := httptest.NewRequest(http.MethodPost, "/internal/connectors/bank/mcp", strings.NewReader(body)).WithContext(env.ctx)
	req.SetPathValue("name", "bank")
	attachConnectorSession(t, env.s, env.binding, "bank", req)
	w := httptest.NewRecorder()
	env.s.handleProxyMCPRequest(w, req)
	return w
}
