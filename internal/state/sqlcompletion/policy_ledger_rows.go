package sqlcompletion

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

// Existing snapshot readers treat malformed legacy timestamps as unknown. Keep
// that row fingerprint contract rather than silently changing runtime loading.
type ledgerRowTime struct{ time.Time }

func (t *ledgerRowTime) Scan(value any) error {
	var stamp storedTime
	if stamp.Scan(value) == nil {
		t.Time = stamp.Time
	}
	return nil
}

func (d Driver) lockPolicyHead(ctx context.Context, tx Tx) error {
	var singleton int
	if err := tx.Row(ctx, `SELECT singleton FROM policy_overlay_head WHERE singleton=1`+d.lock()).Scan(&singleton); err != nil {
		return err
	}
	if singleton != 1 {
		return state.ErrPolicyLedgerCorrupt
	}
	return nil
}

func (d Driver) readLedgerRows(ctx context.Context, tx Tx) (*models.PolicyOverlaySnapshot, error) {
	result := &models.PolicyOverlaySnapshot{Grants: []*models.PolicyGrant{}, MandatoryHITLRules: []*models.MandatoryHITLRule{}}
	rows, err := actionRows(ctx, tx, `SELECT id,tenant_id,agent_id,connector,tools,created_at,updated_at FROM policy_grants`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var row models.PolicyGrant
		var raw []byte
		var created, updated ledgerRowTime
		if err := rows.Scan(&row.ID, &row.TenantID, &row.AgentID, &row.Connector, &raw, &created, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &row.Tools); err != nil {
				rows.Close()
				return nil, state.ErrPolicyLedgerCorrupt
			}
		}
		if row.Tools != nil && len(row.Tools.Allow) == 0 && len(row.Tools.Deny) == 0 {
			row.Tools = nil
		}
		row.CreatedAt, row.UpdatedAt = created.Time, updated.Time
		result.Grants = append(result.Grants, &row)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = actionRows(ctx, tx, `SELECT id,tenant_id,agent_id,connector,tools,created_at,updated_at FROM mandatory_hitl_rules`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var row models.MandatoryHITLRule
		var raw []byte
		var created, updated ledgerRowTime
		if err := rows.Scan(&row.ID, &row.TenantID, &row.AgentID, &row.Connector, &raw, &created, &updated); err != nil {
			rows.Close()
			return nil, err
		}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &row.Tools); err != nil {
				rows.Close()
				return nil, state.ErrPolicyLedgerCorrupt
			}
		}
		if row.Tools == nil {
			row.Tools = []string{}
		}
		row.CreatedAt, row.UpdatedAt = created.Time, updated.Time
		result.MandatoryHITLRules = append(result.MandatoryHITLRules, &row)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	// Sort decoded identities in Go. Sorting a projection containing large JSON
	// values can exhaust MySQL's filesort buffer even for a single legacy row.
	sort.Slice(result.Grants, func(i, j int) bool {
		a, b := result.Grants[i], result.Grants[j]
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		return a.ID < b.ID
	})
	sort.Slice(result.MandatoryHITLRules, func(i, j int) bool {
		a, b := result.MandatoryHITLRules[i], result.MandatoryHITLRules[j]
		if a.TenantID != b.TenantID {
			return a.TenantID < b.TenantID
		}
		return a.ID < b.ID
	})
	return result, nil
}

func ledgerGrant(snapshot *models.PolicyOverlaySnapshot, id string) *models.PolicyGrant {
	for _, row := range snapshot.Grants {
		if row.ID == id {
			return row
		}
	}
	return nil
}
func ledgerHITL(snapshot *models.PolicyOverlaySnapshot, id string) *models.MandatoryHITLRule {
	for _, row := range snapshot.MandatoryHITLRules {
		if row.ID == id {
			return row
		}
	}
	return nil
}

func (d Driver) writeLedgerGrant(ctx context.Context, tx Tx, row *models.PolicyGrant, exists bool) error {
	raw, err := json.Marshal(row.Tools)
	if err != nil {
		return state.ErrPolicyLedgerInvalid
	}
	if string(raw) == "null" {
		raw = []byte("{}")
	}
	var query string
	var args []any
	if exists {
		query = `UPDATE policy_grants SET tenant_id=?,agent_id=?,connector=?,tools=?,updated_at=? WHERE id=?`
		args = []any{row.TenantID, row.AgentID, row.Connector, string(raw), d.now(row.UpdatedAt), row.ID}
	} else {
		query = `INSERT INTO policy_grants(id,tenant_id,agent_id,connector,tools,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`
		args = []any{row.ID, row.TenantID, row.AgentID, row.Connector, string(raw), d.now(row.CreatedAt), d.now(row.UpdatedAt)}
	}
	return ledgerRowWriteError(tx.Exec(ctx, d.query(query), args...), "policy_grant")
}

func (d Driver) writeLedgerHITL(ctx context.Context, tx Tx, row *models.MandatoryHITLRule, exists bool) error {
	tools := row.Tools
	if tools == nil {
		tools = []string{}
	}
	raw, err := json.Marshal(tools)
	if err != nil {
		return state.ErrPolicyLedgerInvalid
	}
	var query string
	var args []any
	if exists {
		query = `UPDATE mandatory_hitl_rules SET tenant_id=?,agent_id=?,connector=?,tools=?,updated_at=? WHERE id=?`
		args = []any{row.TenantID, row.AgentID, row.Connector, string(raw), d.now(row.UpdatedAt), row.ID}
	} else {
		query = `INSERT INTO mandatory_hitl_rules(id,tenant_id,agent_id,connector,tools,created_at,updated_at) VALUES(?,?,?,?,?,?,?)`
		args = []any{row.ID, row.TenantID, row.AgentID, row.Connector, string(raw), d.now(row.CreatedAt), d.now(row.UpdatedAt)}
	}
	return ledgerRowWriteError(tx.Exec(ctx, d.query(query), args...), "mandatory_hitl_rule")
}

func ledgerRowWriteError(err error, resource string) error {
	if err != nil {
		message := strings.ToLower(err.Error())
		if strings.Contains(message, "unique") || strings.Contains(message, "duplicate") {
			return &state.ErrConflict{Resource: resource, Reason: "row identity or scope conflicts"}
		}
	}
	return err
}

func (d Driver) replaceLedgerRows(ctx context.Context, tx Tx, before *models.PolicyOverlaySnapshot, content models.PolicyOverlayContent, now time.Time) error {
	if err := tx.Exec(ctx, `DELETE FROM policy_grants`); err != nil {
		return err
	}
	if err := tx.Exec(ctx, `DELETE FROM mandatory_hitl_rules`); err != nil {
		return err
	}
	for _, spec := range content.Grants {
		row := &models.PolicyGrant{ID: spec.ID, TenantID: spec.TenantID, AgentID: spec.AgentID, Connector: spec.Connector, Tools: spec.Tools, CreatedAt: now, UpdatedAt: now}
		if old := ledgerGrant(before, spec.ID); old != nil {
			row.CreatedAt = old.CreatedAt
		}
		if err := d.writeLedgerGrant(ctx, tx, row, false); err != nil {
			return err
		}
	}
	for _, spec := range content.MandatoryHITL {
		row := &models.MandatoryHITLRule{ID: spec.ID, TenantID: spec.TenantID, AgentID: spec.AgentID, Connector: spec.Connector, Tools: spec.Tools, CreatedAt: now, UpdatedAt: now}
		if old := ledgerHITL(before, spec.ID); old != nil {
			row.CreatedAt = old.CreatedAt
		}
		if err := d.writeLedgerHITL(ctx, tx, row, false); err != nil {
			return err
		}
	}
	return nil
}
