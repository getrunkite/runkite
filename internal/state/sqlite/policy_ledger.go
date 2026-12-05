package sqlite

import (
	"context"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"

	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
)

func (s *SQLiteStore) upPolicyLedger(ctx context.Context) error {
	for _, statement := range sqlcompletion.PolicyLedgerSchema("sqlite") {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

var _ state.PolicyLedgerStore = (*SQLiteStore)(nil)

func (s *SQLiteStore) LoadPolicyPublicationHead(ctx context.Context) (*models.PolicyPublicationHead, error) {
	return s.completionDriver().LoadPolicyPublicationHead(ctx)
}

func (s *SQLiteStore) LoadPolicyPublicationState(ctx context.Context) (*models.PolicyPublicationState, error) {
	return s.completionDriver().LoadPolicyPublicationState(ctx)
}

func (s *SQLiteStore) CommitPolicyOverlaySet(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().CommitPolicyOverlaySet(ctx, request)
}

// FindPolicyCommitReceipt only reconciles an identical committed operation.
func (s *SQLiteStore) FindPolicyCommitReceipt(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().FindPolicyCommitReceipt(ctx, request)
}

func (s *SQLiteStore) GetPolicyPublication(ctx context.Context, id string) (*models.PolicyPublication, error) {
	return s.completionDriver().GetPolicyPublication(ctx, id)
}

func (s *SQLiteStore) ListPolicyPublications(ctx context.Context, request state.PolicyPublicationListRequest) (*models.PolicyPublicationPage, error) {
	return s.completionDriver().ListPolicyPublications(ctx, request)
}

func (s *SQLiteStore) ReconcilePolicyOverlaySet(ctx context.Context, request state.PolicyReconcileRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().ReconcilePolicyOverlaySet(ctx, request)
}

func (s *SQLiteStore) policyLedgerLegacyDriver(ctx context.Context) (sqlcompletion.Driver, context.Context) {
	return s.completionDriver(), tenant.SystemContext(ctx)
}
