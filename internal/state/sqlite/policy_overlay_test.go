package sqlite

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	modernsqlite "modernc.org/sqlite"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
)

func seedPolicySnapshot(t *testing.T, s *SQLiteStore) context.Context {
	t.Helper()
	ctx := tenant.SystemContext(context.Background())
	if err := s.Init(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertPolicyGrant(ctx, &models.PolicyGrant{
		ID: "grant", TenantID: "Acme", AgentID: "agent", Connector: "workspace",
		Tools: &models.PolicyToolFilter{Allow: []string{"read"}, Deny: []string{"delete"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{
		ID: "review", TenantID: "Acme", AgentID: "agent", Connector: "workspace", Tools: []string{"write"},
	}); err != nil {
		t.Fatal(err)
	}
	return ctx
}

func TestLoadPolicyOverlaySnapshotSQLite(t *testing.T) {
	s, err := New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := seedPolicySnapshot(t, s)
	got, err := s.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grants) != 1 || len(got.MandatoryHITLRules) != 1 {
		t.Fatalf("incomplete snapshot: %+v", got)
	}
	grant, rule := got.Grants[0], got.MandatoryHITLRules[0]
	if grant.ID != "grant" || grant.TenantID != "Acme" || grant.AgentID != "agent" || grant.Connector != "workspace" ||
		grant.Tools == nil || !reflect.DeepEqual(grant.Tools.Allow, []string{"read"}) || !reflect.DeepEqual(grant.Tools.Deny, []string{"delete"}) {
		t.Fatalf("grant changed during snapshot: %+v", grant)
	}
	if rule.ID != "review" || rule.TenantID != "Acme" || !reflect.DeepEqual(rule.Tools, []string{"write"}) {
		t.Fatalf("review rule changed during snapshot: %+v", rule)
	}
	if grant.CreatedAt.IsZero() || grant.UpdatedAt.IsZero() || rule.CreatedAt.IsZero() || rule.UpdatedAt.IsZero() {
		t.Fatal("snapshot lost durable timestamps")
	}
}

func TestLoadPolicyOverlaySnapshotSQLiteRejectsIncompleteData(t *testing.T) {
	s, err := New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := seedPolicySnapshot(t, s)
	for _, tc := range []struct {
		name, table, raw, valid string
	}{
		{"malformed grant", "policy_grants", `{`, `{"allow":["read"]}`},
		{"wrong grant type", "policy_grants", `[]`, `{"allow":["read"]}`},
		{"wrong grant tools", "policy_grants", `{"allow":[42]}`, `{"allow":["read"]}`},
		{"malformed review", "mandatory_hitl_rules", `{`, `["write"]`},
		{"wrong review type", "mandatory_hitl_rules", `{}`, `["write"]`},
		{"wrong review tool", "mandatory_hitl_rules", `[42]`, `["write"]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := s.db.ExecContext(ctx, "UPDATE "+tc.table+" SET tools = ?", tc.raw); err != nil {
				t.Fatal(err)
			}
			got, err := s.LoadPolicyOverlaySnapshot(ctx)
			if err == nil || got != nil {
				t.Fatalf("invalid data published a snapshot: snapshot=%+v err=%v", got, err)
			}
			if _, err := s.db.ExecContext(ctx, "UPDATE "+tc.table+" SET tools = ?", tc.valid); err != nil {
				t.Fatal(err)
			}
			if got, err := s.LoadPolicyOverlaySnapshot(ctx); err != nil || got == nil {
				t.Fatalf("snapshot did not recover after repair: snapshot=%+v err=%v", got, err)
			}
		})
	}
	if _, err := s.db.ExecContext(ctx, "ALTER TABLE mandatory_hitl_rules RENAME TO unavailable_review_rules"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LoadPolicyOverlaySnapshot(ctx); err == nil || got != nil {
		t.Fatalf("second query failure published grants alone: snapshot=%+v err=%v", got, err)
	}
}

func TestLoadPolicyOverlaySnapshotSQLitePreservesEmptySemantics(t *testing.T) {
	s, err := New(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	ctx := seedPolicySnapshot(t, s)
	for _, tc := range []struct{ grant, review string }{{`null`, `null`}, {`{}`, `[]`}, {`{"allow":[],"deny":[]}`, `[]`}} {
		if _, err := s.db.ExecContext(ctx, "UPDATE policy_grants SET tools = ?", tc.grant); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.ExecContext(ctx, "UPDATE mandatory_hitl_rules SET tools = ?", tc.review); err != nil {
			t.Fatal(err)
		}
		got, err := s.LoadPolicyOverlaySnapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if got.Grants[0].Tools != nil || got.MandatoryHITLRules[0].Tools == nil || len(got.MandatoryHITLRules[0].Tools) != 0 {
			t.Fatalf("legacy empty semantics changed: grant=%+v review=%+v", got.Grants[0], got.MandatoryHITLRules[0])
		}
	}
}

func TestLoadPolicyOverlaySnapshotSQLiteConcurrentCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.db")
	writer, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { writer.Close() })
	ctx, cancel := context.WithTimeout(seedPolicySnapshot(t, writer), 10*time.Second)
	defer cancel()
	grantsRead, writerDone := make(chan struct{}), make(chan struct{})
	var release sync.Once
	defer release.Do(func() { close(writerDone) })
	connector := &policySnapshotConnector{
		dsn:        path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)",
		grantsRead: grantsRead, writerDone: writerDone,
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	reader := &SQLiteStore{db: db}
	type result struct {
		snapshot *models.PolicyOverlaySnapshot
		err      error
	}
	loaded := make(chan result, 1)
	go func() {
		got, err := reader.LoadPolicyOverlaySnapshot(ctx)
		loaded <- result{got, err}
	}()
	select {
	case <-grantsRead:
	case <-ctx.Done():
		t.Fatal("snapshot did not read grants before deadline")
	}
	// Commit both new collections after the first SELECT has completed. The
	// second SELECT must still see the original transaction snapshot.
	tx, err := writer.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE policy_grants SET tools = '{"allow":["write"]}'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE mandatory_hitl_rules SET tools = '["delete"]'`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("WAL writer could not commit while snapshot was open: %v", err)
	}
	release.Do(func() { close(writerDone) })
	select {
	case got := <-loaded:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if !reflect.DeepEqual(got.snapshot.Grants[0].Tools.Allow, []string{"read"}) ||
			!reflect.DeepEqual(got.snapshot.MandatoryHITLRules[0].Tools, []string{"write"}) {
			t.Fatalf("mixed policy from separate commits: %+v", got.snapshot)
		}
	case <-ctx.Done():
		t.Fatal("snapshot did not finish after concurrent commit")
	}
	next, err := reader.LoadPolicyOverlaySnapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(next.Grants[0].Tools.Allow, []string{"write"}) ||
		!reflect.DeepEqual(next.MandatoryHITLRules[0].Tools, []string{"delete"}) {
		t.Fatalf("next snapshot missed the committed policy: %+v", next)
	}
}

// The wrapper pauses only after real SQLite has finished the first query.
// Transactions, SQL execution and the concurrent writer use the actual driver.
type policySnapshotConnector struct {
	dsn        string
	grantsRead chan struct{}
	writerDone chan struct{}
	pause      sync.Once
}

func (c *policySnapshotConnector) Driver() driver.Driver { return &modernsqlite.Driver{} }
func (c *policySnapshotConnector) Connect(context.Context) (driver.Conn, error) {
	conn, err := c.Driver().Open(c.dsn)
	if err != nil {
		return nil, err
	}
	return &policySnapshotConn{Conn: conn, connector: c}, nil
}

type policySnapshotConn struct {
	driver.Conn
	connector *policySnapshotConnector
}

func (c *policySnapshotConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
}

func (c *policySnapshotConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	rows, err := c.Conn.(driver.QueryerContext).QueryContext(ctx, query, args)
	if err != nil || !strings.Contains(query, "FROM policy_grants") {
		return rows, err
	}
	return &policySnapshotRows{Rows: rows, ctx: ctx, connector: c.connector}, nil
}

type policySnapshotRows struct {
	driver.Rows
	ctx       context.Context
	connector *policySnapshotConnector
}

func (r *policySnapshotRows) Close() error {
	err := r.Rows.Close()
	r.connector.pause.Do(func() {
		close(r.connector.grantsRead)
		select {
		case <-r.connector.writerDone:
		case <-r.ctx.Done():
		}
	})
	return err
}
