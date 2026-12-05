package api_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/api"
	"github.com/getrunkite/runkite/internal/bridge"
	pb "github.com/getrunkite/runkite/internal/bridge/runnerpb"
	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/transport"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type terminalRaceStore struct {
	state.Store
	arm bool
}

func (s *terminalRaceStore) BeginRunAttempt(ctx context.Context, id, original string, generation int64) (bool, error) {
	if s.arm {
		s.arm = false
		result, err := s.CompleteRun(ctx, &state.RunCompletion{TrustedSystem: true, RecoveryRequired: true, RunID: id, ExpectedIncarnationID: original, Generation: generation, Status: models.RunStatusError, Error: "reconciliation required"})
		if err != nil || !result.Applied {
			return false, errors.New("fixture failed to commit competing result")
		}
	}
	return s.Store.BeginRunAttempt(ctx, id, original, generation)
}

type terminalRaceBroker struct{ transport.EventBroker }

func (b terminalRaceBroker) Close(string, string) error {
	return errors.New("fixture unavailable finalization")
}
func TestReviewFalseAttemptCASRetainsUnfinalizedTerminalReceipt(t *testing.T) {
	store, q, b, c := completionFixture(t, recoveryPolicyMetadata(models.CrashRecoveryReconcile))
	fault := &terminalRaceStore{Store: store}
	plane := api.NewServer(fault, q, terminalRaceBroker{b}, c)
	rpc := bridge.NewServer(q, b, c, nil)
	rpc.SetRunLifecycle(plane.BeginRunAttempt, plane.CompleteRun)
	recoveryGet(t, rpc, true)
	original := originalRunIdentity(t, store, "run")
	if err := q.Nack(context.Background(), "run", original, 1); err != nil {
		t.Fatal(err)
	}
	fault.arm = true
	response, err := rpc.GetJob(context.Background(), &pb.GetJobRequest{RunnerKind: "kind", TimeoutSeconds: 1, AssignmentIdentityVersion: 1})
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("unfinalized terminal race discarded its recovery handle: response=%+v error=%v", response, err)
	}
	next, err := q.Dequeue(context.Background(), "kind", time.Second)
	if err != nil || next == nil {
		t.Fatalf("unfinalized result has no retryable queue handle: %+v %v", next, err)
	}
}
