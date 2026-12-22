package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
)

func TestRefundDroppedResponseReconciliation(t *testing.T) {
	type refund struct {
		Amount int    `json:"amount"`
		To     string `json:"to"`
		Key    string `json:"idempotency_key"`
	}
	type receipt struct {
		Refund       refund
		ID, PostedAt string
	}
	request := refund{Amount: 500, To: "vendor", Key: "RF-0044"}
	var calls, writes, lookups atomic.Int32
	var ledger sync.Map
	mux := http.NewServeMux()
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var rpc struct {
			Method string
			Params struct {
				Name      string
				Arguments refund
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil || rpc.Method != "tools/call" || rpc.Params.Name != "refund" || rpc.Params.Arguments != request {
			t.Errorf("unexpected refund call: %+v, error=%v", rpc, err)
			http.Error(w, "invalid refund", http.StatusBadRequest)
			return
		}
		// Count dispatches separately so deduplication cannot hide a second call.
		entry := receipt{Refund: rpc.Params.Arguments, ID: "B-44", PostedAt: "10:05 UTC"}
		if _, loaded := ledger.LoadOrStore(entry.Refund.Key, entry); !loaded {
			writes.Add(1)
		}
		// The bank has committed, but the client never sees a response.
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	})
	mux.HandleFunc("GET /refunds/{key}", func(w http.ResponseWriter, r *http.Request) {
		lookups.Add(1)
		entry, ok := ledger.Load(r.PathValue("key"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(entry); err != nil {
			t.Error(err)
		}
	})
	bank := httptest.NewServer(mux)
	t.Cleanup(bank.Close)

	env := newActionAPIEnv(t, "json", "policy")
	configureRefundBank(env, bank.URL+"/mcp", true)
	args, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	id := pendingTargetFixture(t, sendRefundCall(t, env, 1, args))
	pending, err := env.store.GetPendingAction(env.ctx, id)
	if err != nil || pending == nil || pending.Status != models.PendingStatusPending || pending.Args["idempotency_key"] != request.Key {
		t.Fatalf("missing request reference before approval: %+v, error=%v", pending, err)
	}
	if approved := approveTargetFixture(t, env, env.s, id, "admin"); approved.Code != http.StatusOK || calls.Load() != 0 {
		t.Fatalf("approval: HTTP %d, bank calls=%d", approved.Code, calls.Load())
	}
	response := sendRefundCall(t, env, 2, args)
	action, err := env.store.GetConnectorAction(env.ctx, response.Header().Get(headerConnectorActionID))
	if err != nil || response.Code != http.StatusBadGateway || action == nil || action.State != models.ConnectorActionOutcomeUnknown || action.PendingActionID != id {
		t.Fatalf("dropped response: HTTP %d, action=%+v, error=%v", response.Code, action, err)
	}
	consumed, err := env.store.GetPendingAction(env.ctx, id)
	if err != nil || consumed == nil || consumed.Status != models.PendingStatusConsumed || calls.Load() != 1 || writes.Load() != 1 {
		t.Fatalf("approval=%+v, calls=%d, writes=%d, error=%v", consumed, calls.Load(), writes.Load(), err)
	}
	t.Log("The fake bank posted one refund. Runkite recorded an unknown outcome after the connection closed.")

	// The application checks the provider's own record by business reference.
	// This does not change the evidence from the original call.
	for i := 1; i <= 2; i++ {
		resp, err := bank.Client().Get(bank.URL + "/refunds/" + request.Key)
		if err != nil {
			t.Fatal(err)
		}
		var got receipt
		err = json.NewDecoder(resp.Body).Decode(&got)
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK || got.Refund != request || got.ID != "B-44" || got.PostedAt != "10:05 UTC" {
			t.Fatalf("lookup %d: HTTP %d receipt=%+v, error=%v", i, resp.StatusCode, got, err)
		}
		t.Logf("Lookup %d confirmed %s with receipt %s at %s.", i, got.Refund.Key, got.ID, got.PostedAt)
	}
	after, err := env.store.GetConnectorAction(env.ctx, action.ID)
	if err != nil || !reflect.DeepEqual(after, action) || calls.Load() != 1 || writes.Load() != 1 || lookups.Load() != 2 {
		t.Fatalf("unexpected reconciliation: calls=%d writes=%d lookups=%d action=%+v error=%v", calls.Load(), writes.Load(), lookups.Load(), after, err)
	}
}
