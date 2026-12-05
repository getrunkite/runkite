package mysql

import (
	"context"
	"database/sql"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"

	"github.com/getrunkite/runkite/internal/state/migrate"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
)

func (s *Store) upPolicyLedger(ctx context.Context, db migrate.DB) error {
	for _, statement := range sqlcompletion.PolicyLedgerSchema("mysql") {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	return nil
}

var _ state.PolicyLedgerStore = (*Store)(nil)

func (s *Store) LoadPolicyPublicationHead(ctx context.Context) (*models.PolicyPublicationHead, error) {
	return s.policyLedgerDriver().LoadPolicyPublicationHead(ctx)
}

func (s *Store) LoadPolicyPublicationState(ctx context.Context) (*models.PolicyPublicationState, error) {
	return s.policyLedgerDriver().LoadPolicyPublicationState(ctx)
}

func (s *Store) CommitPolicyOverlaySet(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.policyLedgerDriver().CommitPolicyOverlaySet(ctx, request)
}

// FindPolicyCommitReceipt only reconciles an identical committed operation.
func (s *Store) FindPolicyCommitReceipt(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	return s.policyLedgerDriver().FindPolicyCommitReceipt(ctx, request)
}

func (s *Store) GetPolicyPublication(ctx context.Context, id string) (*models.PolicyPublication, error) {
	return s.policyLedgerDriver().GetPolicyPublication(ctx, id)
}

func (s *Store) ListPolicyPublications(ctx context.Context, request state.PolicyPublicationListRequest) (*models.PolicyPublicationPage, error) {
	return s.policyLedgerDriver().ListPolicyPublications(ctx, request)
}

func (s *Store) ReconcilePolicyOverlaySet(ctx context.Context, request state.PolicyReconcileRequest) (*models.PolicyCommitReceipt, error) {
	return s.policyLedgerDriver().ReconcilePolicyOverlaySet(ctx, request)
}

func (s *Store) policyLedgerLegacyDriver(ctx context.Context) (sqlcompletion.Driver, context.Context) {
	return s.policyLedgerDriver(), tenant.SystemContext(ctx)
}

// A waiter must observe an operation receipt committed before it acquired the
// head lock. Read committed avoids retaining an older InnoDB snapshot.
func (s *Store) policyLedgerDriver() sqlcompletion.Driver {
	driver := s.completionDriver()
	driver.Begin = func(ctx context.Context) (sqlcompletion.Tx, error) {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return nil, err
		}
		return sqlcompletion.WrapSQLTransaction(tx), nil
	}
	return driver
}
