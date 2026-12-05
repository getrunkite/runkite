package postgres

import (
	"context"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"

	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (s *Store) upPolicyLedger(ctx context.Context, conn *pgxpool.Conn) error {
	for _, statement := range sqlcompletion.PolicyLedgerSchema("postgres") {
		if _, err := conn.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

var _ state.PolicyLedgerStore = (*Store)(nil)

func (s *Store) LoadPolicyPublicationHead(ctx context.Context) (*models.PolicyPublicationHead, error) {
	return s.completionDriver().LoadPolicyPublicationHead(ctx)
}

func (s *Store) LoadPolicyPublicationState(ctx context.Context) (*models.PolicyPublicationState, error) {
	return s.completionDriver().LoadPolicyPublicationState(ctx)
}

func (s *Store) CommitPolicyOverlaySet(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().CommitPolicyOverlaySet(ctx, request)
}

// FindPolicyCommitReceipt only reconciles an identical committed operation.
func (s *Store) FindPolicyCommitReceipt(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().FindPolicyCommitReceipt(ctx, request)
}

func (s *Store) GetPolicyPublication(ctx context.Context, id string) (*models.PolicyPublication, error) {
	return s.completionDriver().GetPolicyPublication(ctx, id)
}

func (s *Store) ListPolicyPublications(ctx context.Context, request state.PolicyPublicationListRequest) (*models.PolicyPublicationPage, error) {
	return s.completionDriver().ListPolicyPublications(ctx, request)
}

func (s *Store) ReconcilePolicyOverlaySet(ctx context.Context, request state.PolicyReconcileRequest) (*models.PolicyCommitReceipt, error) {
	return s.completionDriver().ReconcilePolicyOverlaySet(ctx, request)
}

// Legacy writes retain the old opt-in RLS scope while their metadata transaction
// sees the global ledger. The shared writer checks both the existing row owner
// and the submitted tenant before modifying anything under the head lock.
func (s *Store) policyLedgerLegacyDriver(ctx context.Context) (sqlcompletion.Driver, context.Context) {
	driver := s.completionDriver()
	if s.rlsEnabled && !tenant.IsSystem(ctx) {
		callerTenant := tenant.FromContext(ctx)
		driver.PolicyLedgerWriteTenant = &callerTenant
	}
	return driver, tenant.SystemContext(ctx)
}
