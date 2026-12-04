package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

var _ state.PolicyOverlayStore = (*Store)(nil)

// LoadPolicyOverlaySnapshot explicitly uses repeatable read so that a commit
// between the two SELECTs cannot create a mixed grant/review snapshot.
func (s *Store) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, fmt.Errorf("begin policy snapshot: %w", err)
	}
	// A committed read transaction is already closed; rollback is cleanup only.
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM policy_grants ORDER BY tenant_id ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("read policy snapshot grants: %w", err)
	}
	grants, err := scanPolicySnapshotGrants(rows)
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("scan policy snapshot grants: %w", err)
	}
	rows, err = tx.Query(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM mandatory_hitl_rules ORDER BY tenant_id ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("read policy snapshot review rules: %w", err)
	}
	rules, err := scanPolicySnapshotHITLRules(rows)
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("scan policy snapshot review rules: %w", err)
	}
	var head *models.PolicyPublicationHead
	if tenant.IsSystem(ctx) {
		head, err = s.completionDriver().ReadPolicyPublicationHeadInTx(ctx, completionTx{tx})
		if err != nil {
			return nil, fmt.Errorf("read policy snapshot ledger head: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit policy snapshot: %w", err)
	}
	return &models.PolicyOverlaySnapshot{Head: head, Grants: grants, MandatoryHITLRules: rules}, nil
}

func scanPolicySnapshotGrants(rows pgx.Rows) ([]*models.PolicyGrant, error) {
	out := []*models.PolicyGrant{}
	for rows.Next() {
		var grant models.PolicyGrant
		var raw []byte
		if err := rows.Scan(&grant.ID, &grant.TenantID, &grant.AgentID, &grant.Connector, &raw, &grant.CreatedAt, &grant.UpdatedAt); err != nil {
			return nil, err
		}
		if raw != nil {
			if err := json.Unmarshal(raw, &grant.Tools); err != nil {
				return nil, fmt.Errorf("grant %q tools: %w", grant.ID, err)
			}
		}
		if grant.Tools != nil && len(grant.Tools.Allow) == 0 && len(grant.Tools.Deny) == 0 {
			grant.Tools = nil
		}
		out = append(out, &grant)
	}
	return out, rows.Err()
}

func scanPolicySnapshotHITLRules(rows pgx.Rows) ([]*models.MandatoryHITLRule, error) {
	out := []*models.MandatoryHITLRule{}
	for rows.Next() {
		var rule models.MandatoryHITLRule
		var raw []byte
		if err := rows.Scan(&rule.ID, &rule.TenantID, &rule.AgentID, &rule.Connector, &raw, &rule.CreatedAt, &rule.UpdatedAt); err != nil {
			return nil, err
		}
		if raw != nil {
			if err := json.Unmarshal(raw, &rule.Tools); err != nil {
				return nil, fmt.Errorf("review rule %q tools: %w", rule.ID, err)
			}
		}
		if rule.Tools == nil {
			rule.Tools = []string{}
		}
		out = append(out, &rule)
	}
	return out, rows.Err()
}
