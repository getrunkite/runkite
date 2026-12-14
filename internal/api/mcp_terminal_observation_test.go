package api

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlite"
	"github.com/getrunkite/runkite/internal/transport"
	"github.com/getrunkite/runkite/internal/transport/inprocess"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A real SQL terminal transaction can commit before its request is cancelled
// during finalization. No terminal event or broker close is then available.
type cancelTerminalFinalizationStore struct {
	*sqlite.SQLiteStore
	cancel context.CancelFunc
	once   atomic.Bool
}

func (s *cancelTerminalFinalizationStore) ReleaseRunUsageHold(ctx context.Context, id, incarnation string) error {
	if s.once.CompareAndSwap(true, false) {
		s.cancel()
		return ctx.Err()
	}
	return s.SQLiteStore.ReleaseRunUsageHold(ctx, id, incarnation)
}

type terminalObservationBroker struct {
	*inprocess.Broker
	subscribed chan context.Context
	closes     atomic.Int32
}

func (b *terminalObservationBroker) Subscribe(ctx context.Context, id, incarnation string) (<-chan *transport.RunEvent, error) {
	stream, err := b.Broker.Subscribe(ctx, id, incarnation)
	if err == nil {
		b.subscribed <- ctx
	}
	return stream, err
}

func (b *terminalObservationBroker) Close(id, incarnation string) error {
	b.closes.Add(1)
	return b.Broker.Close(id, incarnation)
}

type initialMCPOutcome struct {
	result *mcp.CallToolResult
	err    error
}

type replacingObservationStore struct {
	*sqlite.SQLiteStore
	mu sync.RWMutex
}

func (s *replacingObservationStore) GetRun(ctx context.Context, id string) (*models.Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.SQLiteStore.GetRun(ctx, id)
}

func startInitialMCPObservation(t *testing.T, f *mcpRetryFixture, id string) (context.Context, context.CancelFunc, *terminalObservationBroker, *mcp.CallToolRequest, *transport.RunAssignment, <-chan initialMCPOutcome) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	broker := &terminalObservationBroker{Broker: f.broker, subscribed: make(chan context.Context, 1)}
	f.plane.broker = broker
	request := f.request(t, map[string]any{"message": "one uncertain operation", "run_id": id})
	result := make(chan initialMCPOutcome, 1)
	go func() {
		response, err := f.plane.mcpToolHandler("mcp-agent", "default", nil)(ctx, request)
		result <- initialMCPOutcome{result: response, err: err}
	}()
	assignment, err := f.queue.Dequeue(ctx, "python-langgraph", time.Second)
	if err != nil || assignment == nil {
		t.Fatalf("initial assignment: %+v %v", assignment, err)
	}
	return ctx, cancel, broker, request, assignment, result
}

func requireInitialMCPResult(t *testing.T, result <-chan initialMCPOutcome) *mcp.CallToolResult {
	t.Helper()
	select {
	case got := <-result:
		if got.err != nil || got.result == nil {
			t.Fatalf("initial MCP observation: %+v %v", got.result, got.err)
		}
		return got.result
	case <-time.After(2 * time.Second):
		t.Fatal("initial MCP call did not observe the durable outcome without a broker signal")
		return nil
	}
}

func TestMCPInitialWaiterObservesUnknownAfterFinalizationCancellation(t *testing.T) {
	f := newMCPRetryFixture(t)
	if err := f.store.UpsertAgent(context.Background(), &models.Agent{AgentID: "mcp-agent", Name: "mcp-agent", Metadata: map[string]any{"crash_recovery": models.CrashRecoveryReconcile}}); err != nil {
		t.Fatal(err)
	}
	completionCtx, cancelCompletion := context.WithCancel(context.Background())
	defer cancelCompletion()
	fault := &cancelTerminalFinalizationStore{SQLiteStore: f.store, cancel: cancelCompletion}
	fault.once.Store(true)
	f.plane.store = fault
	ctx, _, broker, request, assignment, result := startInitialMCPObservation(t, f, "mcp-initial-unknown")
	subscription := <-broker.subscribed
	if accepted, err := f.plane.BeginRunAttempt(ctx, assignment.RunID, assignment.RunIncarnationID, assignment.Generation); err != nil || !accepted {
		t.Fatalf("begin original attempt: %v %v", accepted, err)
	}
	message := "Crash recovery requires reconciliation: a prior dispatch may have executed; external outcome is unknown."
	accepted, err := f.plane.CompleteRun(completionCtx, &state.RunCompletion{TrustedSystem: true, RecoveryRequired: true, RunID: assignment.RunID, ExpectedIncarnationID: assignment.RunIncarnationID, Generation: assignment.Generation, Status: models.RunStatusError, Error: message})
	if !accepted || !errors.Is(err, context.Canceled) || broker.closes.Load() != 0 {
		t.Fatalf("expected a committed SQL result and interrupted finalization: accepted=%v err=%v closes=%d", accepted, err, broker.closes.Load())
	}
	saved, err := f.store.GetRun(ctx, assignment.RunID)
	if err != nil || saved.Status != models.RunStatusError || saved.Error != message {
		t.Fatal("terminal SQL result was not committed", saved, err)
	}
	recovery, ok := saved.Metadata[state.CrashRecoveryKey].(map[string]any)
	if !ok || recovery["outcome"] != "unknown" || recovery["disposition"] != "reconciliation_required" {
		t.Fatal("unknown outcome was not durable", saved.Metadata)
	}
	first := requireInitialMCPResult(t, result)
	if !first.IsError || !strings.Contains(mcpRetryText(t, first), message) {
		t.Fatalf("uncertainty became success or lost its durable reason: %+v", first)
	}
	select {
	case <-subscription.Done():
	case <-time.After(time.Second):
		t.Fatal("completed initial observation retained its broker subscription")
	}
	retry, err := f.plane.mcpToolHandler("mcp-agent", "default", nil)(ctx, request)
	if err != nil || !retry.IsError || mcpRetryText(t, retry) != mcpRetryText(t, first) || f.queue.enqueued.Load() != 1 {
		t.Fatalf("retained unknown retry changed outcome or dispatched again: %+v %v assignments=%d", retry, err, f.queue.enqueued.Load())
	}
	// Finalization is separately retryable. The waiter must not manufacture an
	// acknowledgement, a new assignment or known external success to progress.
	if executable, err := f.plane.BeginRunAttempt(ctx, assignment.RunID, assignment.RunIncarnationID, assignment.Generation); err != nil || executable || broker.closes.Load() != 1 || f.queue.enqueued.Load() != 1 {
		t.Fatalf("terminal finalization retry changed execution: executable=%v err=%v closes=%d", executable, err, broker.closes.Load())
	}
}

func TestMCPInitialWaiterRefusesReplacementWithoutBrokerSignal(t *testing.T) {
	f := newMCPRetryFixture(t)
	store := &replacingObservationStore{SQLiteStore: f.store}
	f.plane.store = store
	ctx, _, broker, _, assignment, result := startInitialMCPObservation(t, f, "mcp-initial-replaced")
	subscription := <-broker.subscribed
	// Keep this test about an existing replacement, rather than racing a read
	// with the deliberately brief absence between DeleteRun and CreateRun.
	store.mu.Lock()
	if err := f.store.DeleteRun(ctx, assignment.RunID); err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := f.store.CreateRun(ctx, &models.Run{RunID: assignment.RunID, ThreadID: assignment.ThreadID, AgentID: "mcp-agent", Status: models.RunStatusSuccess, Output: []byte(`{"messages":[{"role":"ai","content":"replacement-private-output"}]}`), Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now}); err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	store.mu.Unlock()
	got := requireInitialMCPResult(t, result)
	text := mcpRetryText(t, got)
	if !got.IsError || !strings.Contains(text, "retained run incarnation changed") || strings.Contains(text, "replacement-private-output") || f.queue.enqueued.Load() != 1 {
		t.Fatalf("observation crossed the original physical row: %+v assignments=%d", got, f.queue.enqueued.Load())
	}
	select {
	case <-subscription.Done():
	case <-time.After(time.Second):
		t.Fatal("rejected observation retained its broker subscription")
	}
}

func TestMCPInitialWaiterCancellationReleasesSubscription(t *testing.T) {
	f := newMCPRetryFixture(t)
	_, cancel, broker, _, _, result := startInitialMCPObservation(t, f, "mcp-initial-cancel")
	subscription := <-broker.subscribed
	cancel()
	got := requireInitialMCPResult(t, result)
	if !got.IsError || !strings.Contains(mcpRetryText(t, got), "context canceled") || f.queue.enqueued.Load() != 1 {
		t.Fatalf("caller cancellation was not preserved: %+v assignments=%d", got, f.queue.enqueued.Load())
	}
	select {
	case <-subscription.Done():
	case <-time.After(time.Second):
		t.Fatal("cancelled observation retained its broker subscription")
	}
}
