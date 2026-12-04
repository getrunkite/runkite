package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/pagecursor"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

func (s *SQLiteStore) upMandatoryHITLRules(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS mandatory_hitl_rules (
			id         TEXT PRIMARY KEY,
			tenant_id  TEXT NOT NULL,
			agent_id   TEXT NOT NULL DEFAULT '',
			connector  TEXT NOT NULL,
			tools      TEXT NOT NULL DEFAULT '[]',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE (tenant_id, agent_id, connector)
		);
		CREATE INDEX IF NOT EXISTS idx_mandatory_hitl_rules_tenant ON mandatory_hitl_rules(tenant_id);
	`)
	return err
}

// ListMandatoryHITLRules returns every durable mandatory-HITL rule.
func (s *SQLiteStore) ListMandatoryHITLRules(ctx context.Context) ([]*models.MandatoryHITLRule, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM mandatory_hitl_rules ORDER BY tenant_id ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMandatoryHITLRules(rows)
}

// SearchMandatoryHITLRules lists rules with optional filters and keyset paging.
func (s *SQLiteStore) SearchMandatoryHITLRules(ctx context.Context, req *models.MandatoryHITLSearchRequest) ([]*models.MandatoryHITLRule, error) {
	if req == nil {
		req = &models.MandatoryHITLSearchRequest{}
	}
	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	query := `SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at FROM mandatory_hitl_rules`
	var args []interface{}
	var where []string
	if !tenant.IsSystem(ctx) {
		where = append(where, "tenant_id = ?")
		args = append(args, tenant.FromContext(ctx))
	} else if req.TenantID != "" {
		where = append(where, "tenant_id = ?")
		args = append(args, req.TenantID)
	}
	if req.AgentID != "" {
		where = append(where, "agent_id = ?")
		args = append(args, req.AgentID)
	}
	if req.Connector != "" {
		where = append(where, "connector = ?")
		args = append(args, req.Connector)
	}
	kc, err := pagecursor.DecodeKey(req.Cursor)
	if err != nil {
		return nil, err
	}
	if kc.ID != "" {
		where = append(where, "(tenant_id > ? OR (tenant_id = ? AND id > ?))")
		args = append(args, kc.Key, kc.Key, kc.ID)
	}
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	if kc.ID != "" {
		query += " ORDER BY tenant_id ASC, id ASC LIMIT ?"
		args = append(args, limit)
	} else {
		query += " ORDER BY tenant_id ASC, id ASC LIMIT ? OFFSET ?"
		args = append(args, limit, req.Offset)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanMandatoryHITLRules(rows)
}

// UpsertMandatoryHITLRule inserts or replaces a rule by id.
func (s *SQLiteStore) UpsertMandatoryHITLRule(ctx context.Context, r *models.MandatoryHITLRule) error {
	driver, ledgerCtx := s.policyLedgerLegacyDriver(ctx)
	return driver.UpsertMandatoryHITLRule(ledgerCtx, r)
}

// GetMandatoryHITLRule returns one rule by id.
func (s *SQLiteStore) GetMandatoryHITLRule(ctx context.Context, id string) (*models.MandatoryHITLRule, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, agent_id, connector, tools, created_at, updated_at
		FROM mandatory_hitl_rules WHERE id = ?`, id)
	r, err := scanMandatoryHITLRule(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, &state.ErrNotFound{Resource: "mandatory_hitl_rule", ID: id}
		}
		return nil, err
	}
	return r, nil
}

// DeleteMandatoryHITLRule removes a rule by id.
func (s *SQLiteStore) DeleteMandatoryHITLRule(ctx context.Context, id string) error {
	driver, ledgerCtx := s.policyLedgerLegacyDriver(ctx)
	return driver.DeleteMandatoryHITLRule(ledgerCtx, id)
}

func scanMandatoryHITLRule(row govScanner) (*models.MandatoryHITLRule, error) {
	var r models.MandatoryHITLRule
	var toolsRaw, createdRaw, updatedRaw string
	if err := row.Scan(&r.ID, &r.TenantID, &r.AgentID, &r.Connector, &toolsRaw, &createdRaw, &updatedRaw); err != nil {
		return nil, err
	}
	if t, err := parseTS(createdRaw); err == nil {
		r.CreatedAt = t
	}
	if t, err := parseTS(updatedRaw); err == nil {
		r.UpdatedAt = t
	}
	r.Tools = unmarshalHITLTools([]byte(toolsRaw))
	return &r, nil
}

func scanMandatoryHITLRules(rows *sql.Rows) ([]*models.MandatoryHITLRule, error) {
	out := []*models.MandatoryHITLRule{}
	for rows.Next() {
		r, err := scanMandatoryHITLRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func unmarshalHITLTools(raw []byte) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return []string{}
	}
	var tools []string
	if err := json.Unmarshal(raw, &tools); err != nil || tools == nil {
		return []string{}
	}
	return tools
}
