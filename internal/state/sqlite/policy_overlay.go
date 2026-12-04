package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/getrunkite/runkite/internal/tenant"
)

var _ state.PolicyOverlayStore = (*SQLiteStore)(nil)

// LoadPolicyOverlaySnapshot keeps both SELECTs on one SQLite read transaction.
// Its snapshot starts at the first read and remains unchanged until commit.
func (s *SQLiteStore) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin policy snapshot: %w", err)
	}
	// A committed read transaction is already closed; rollback is cleanup only.
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM policy_grants ORDER BY tenant_id ASC, id ASC`)
	if err != nil {
		return nil, fmt.Errorf("read policy snapshot grants: %w", err)
	}
	grants, err := scanPolicySnapshotGrants(rows)
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("scan policy snapshot grants: %w", err)
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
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
		head, err = s.completionDriver().ReadPolicyPublicationHeadInTx(ctx, sqlcompletion.WrapSQLTransaction(tx))
		if err != nil {
			return nil, fmt.Errorf("read policy snapshot ledger head: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit policy snapshot: %w", err)
	}
	return &models.PolicyOverlaySnapshot{Head: head, Grants: grants, MandatoryHITLRules: rules}, nil
}

// Snapshot decoding must not turn a malformed filter into an unrestricted
// grant, or acknowledge review rules that were not decoded successfully.
func scanPolicySnapshotGrants(rows *sql.Rows) ([]*models.PolicyGrant, error) {
	out := []*models.PolicyGrant{}
	for rows.Next() {
		var grant models.PolicyGrant
		var raw, created, updated string
		if err := rows.Scan(&grant.ID, &grant.TenantID, &grant.AgentID, &grant.Connector, &raw, &created, &updated); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &grant.Tools); err != nil {
			return nil, fmt.Errorf("grant %q tools: %w", grant.ID, err)
		}
		if grant.Tools != nil && len(grant.Tools.Allow) == 0 && len(grant.Tools.Deny) == 0 {
			grant.Tools = nil
		}
		grant.CreatedAt, _ = parseTS(created)
		grant.UpdatedAt, _ = parseTS(updated)
		out = append(out, &grant)
	}
	return out, rows.Err()
}

func scanPolicySnapshotHITLRules(rows *sql.Rows) ([]*models.MandatoryHITLRule, error) {
	out := []*models.MandatoryHITLRule{}
	for rows.Next() {
		var rule models.MandatoryHITLRule
		var raw, created, updated string
		if err := rows.Scan(&rule.ID, &rule.TenantID, &rule.AgentID, &rule.Connector, &raw, &created, &updated); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(raw), &rule.Tools); err != nil {
			return nil, fmt.Errorf("review rule %q tools: %w", rule.ID, err)
		}
		if rule.Tools == nil {
			rule.Tools = []string{}
		}
		rule.CreatedAt, _ = parseTS(created)
		rule.UpdatedAt, _ = parseTS(updated)
		out = append(out, &rule)
	}
	return out, rows.Err()
}
