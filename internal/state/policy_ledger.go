package state

import (
	"context"
	"errors"

	"github.com/getrunkite/runkite/internal/models"
)

var (
	ErrPolicyLedgerAccess  = errors.New("global policy metadata requires system context")
	ErrPolicyLedgerInvalid = errors.New("invalid policy ledger operation")
	ErrPolicyLedgerCorrupt = errors.New("policy ledger metadata is inconsistent")
	ErrPolicyCommitUnknown = errors.New("policy commit outcome is unknown; retry the same operation identifier")
)

type PolicyLedgerPrecondition struct {
	ExpectedLineageID       string
	ExpectedGeneration      int64
	ExpectedPublicationID   string
	ExpectedRowsFingerprint string
}

type PolicyPublicationBinding = models.PolicyPublicationBinding

type PolicyCommitRequest struct {
	PolicyLedgerPrecondition
	OperationID        string
	Reason             string
	Candidate          models.PolicyOverlayContent
	PublicationBinding *PolicyPublicationBinding
}

type PolicyReconcileRequest struct {
	PolicyLedgerPrecondition
	OperationID string
	Reason      string
}

type PolicyPublicationListRequest struct {
	LineageID        string
	UpperGeneration  *int64
	BeforeGeneration *int64
	Limit            int
}

// All methods are global metadata operations and require SystemContext.
// Public HTTP publication validates its source separately before calling commit.
// Receipt lookup is read-only and never substitutes for that fresh-source gate.
type PolicyLedgerStore interface {
	LoadPolicyPublicationHead(context.Context) (*models.PolicyPublicationHead, error)
	LoadPolicyPublicationState(context.Context) (*models.PolicyPublicationState, error)
	CommitPolicyOverlaySet(context.Context, PolicyCommitRequest) (*models.PolicyCommitReceipt, error)
	FindPolicyCommitReceipt(context.Context, PolicyCommitRequest) (*models.PolicyCommitReceipt, error)
	GetPolicyPublication(context.Context, string) (*models.PolicyPublication, error)
	ListPolicyPublications(context.Context, PolicyPublicationListRequest) (*models.PolicyPublicationPage, error)
	ReconcilePolicyOverlaySet(context.Context, PolicyReconcileRequest) (*models.PolicyCommitReceipt, error)
}

type policyPublicationActorKey struct{}

func WithPolicyPublicationActor(ctx context.Context, actor models.PolicyPublicationActor) context.Context {
	return context.WithValue(ctx, policyPublicationActorKey{}, actor)
}

func PolicyPublicationActorFromContext(ctx context.Context) models.PolicyPublicationActor {
	actor, ok := ctx.Value(policyPublicationActorKey{}).(models.PolicyPublicationActor)
	if !ok {
		return models.PolicyPublicationActor{Source: "internal_unknown"}
	}
	return actor
}
