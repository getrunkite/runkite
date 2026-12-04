package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/state/sqlcompletion"
	"github.com/getrunkite/runkite/internal/tenant"
)

var _ state.PolicyOverlayStore = (*Store)(nil)

// LoadPolicyOverlaySnapshot explicitly uses repeatable read. A default
// read-committed transaction could mix grants from one commit with review rules
// from a later commit, even though both reads used the same connection.
func (s *Store) LoadPolicyOverlaySnapshot(ctx context.Context) (*models.PolicyOverlaySnapshot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("begin policy snapshot: %w", err)
	}
	// A committed read transaction is already closed; rollback is cleanup only.
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM policy_grants`)
	if err != nil {
		return nil, fmt.Errorf("read policy snapshot grants: %w", err)
	}
	grants, err := scanPolicySnapshotGrants(rows)
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("scan policy snapshot grants: %w", err)
	}
	rows, err = tx.QueryContext(ctx, `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM mandatory_hitl_rules`)
	if err != nil {
		return nil, fmt.Errorf("read policy snapshot review rules: %w", err)
	}
	rules, err := scanPolicySnapshotHITLRules(rows)
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("scan policy snapshot review rules: %w", err)
	}
	// Sort already materialized rows in Go. Sorting full JSON payloads in MySQL
	// can exhaust its sort buffer for otherwise valid large legacy tool filters.
	sort.Slice(grants, func(i, j int) bool {
		if grants[i].TenantID != grants[j].TenantID {
			return grants[i].TenantID < grants[j].TenantID
		}
		return grants[i].ID < grants[j].ID
	})
	sort.Slice(rules, func(i, j int) bool {
		if rules[i].TenantID != rules[j].TenantID {
			return rules[i].TenantID < rules[j].TenantID
		}
		return rules[i].ID < rules[j].ID
	})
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

func scanPolicySnapshotGrants(rows *sql.Rows) ([]*models.PolicyGrant, error) {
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

func scanPolicySnapshotHITLRules(rows *sql.Rows) ([]*models.MandatoryHITLRule, error) {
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
