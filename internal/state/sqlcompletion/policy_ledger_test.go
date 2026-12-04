package sqlcompletion

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

func ledgerSQLFixture(t *testing.T) (*sql.DB, Driver, context.Context) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, schema := range append([]string{
		`CREATE TABLE policy_grants(id TEXT PRIMARY KEY,tenant_id TEXT NOT NULL,agent_id TEXT NOT NULL,connector TEXT NOT NULL,tools TEXT,created_at TEXT,updated_at TEXT,UNIQUE(tenant_id,agent_id,connector))`,
		`CREATE TABLE mandatory_hitl_rules(id TEXT PRIMARY KEY,tenant_id TEXT NOT NULL,agent_id TEXT NOT NULL,connector TEXT NOT NULL,tools TEXT,created_at TEXT,updated_at TEXT,UNIQUE(tenant_id,agent_id,connector))`,
	}, PolicyLedgerSchema("sqlite")...) {
		if _, err := db.Exec(schema); err != nil {
			t.Fatal(err)
		}
	}
	return db, DatabaseSQL(db, "sqlite"), tenant.SystemContext(t.Context())
}

func ledgerInitialRequest() state.PolicyCommitRequest {
	return state.PolicyCommitRequest{
		PolicyLedgerPrecondition: state.PolicyLedgerPrecondition{ExpectedRowsFingerprint: "g:0|m:0"},
		OperationID:              uuid.NewString(), Reason: "qualify a full pair transaction",
		Candidate: models.PolicyOverlayContent{Grants: []models.PolicyGrantContent{{ID: "grant", TenantID: "tenant", AgentID: "agent", Connector: "files"}}, MandatoryHITL: []models.PolicyHITLContent{}},
	}
}

// The SQL COMMIT succeeds but the caller loses its acknowledgment. A retry must
// recover the persisted receipt without applying an old candidate a second time.
type ledgerLostAckTx struct{ Tx }

func (tx ledgerLostAckTx) Commit(ctx context.Context) error {
	if err := tx.Tx.Commit(ctx); err != nil {
		return err
	}
	return errors.New("fixture: commit acknowledgment lost")
}
func (tx ledgerLostAckTx) ActionQuery(ctx context.Context, query string, args ...interface{}) (ActionRows, error) {
	return actionRows(ctx, tx.Tx, query, args...)
}

func TestPolicyLedgerLostCommitAcknowledgmentReplaysOriginalReceipt(t *testing.T) {
	db, driver, ctx := ledgerSQLFixture(t)
	request := ledgerInitialRequest()
	faulty := driver
	faulty.Begin = func(ctx context.Context) (Tx, error) {
		tx, err := driver.Begin(ctx)
		return ledgerLostAckTx{tx}, err
	}
	if receipt, err := faulty.CommitPolicyOverlaySet(ctx, request); !errors.Is(err, state.ErrPolicyCommitUnknown) || receipt != nil {
		t.Fatalf("lost commit acknowledgment did not report unknown outcome: %+v %v", receipt, err)
	}
	original, err := driver.LoadPolicyPublicationHead(ctx)
	if err != nil || original == nil || original.Generation != 1 {
		t.Fatalf("actual SQL commit was lost: %+v %v", original, err)
	}
	if err := driver.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{ID: "later", TenantID: "tenant", Connector: "files"}); err != nil {
		t.Fatal(err)
	}
	later, err := driver.LoadPolicyPublicationHead(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := driver.CommitPolicyOverlaySet(ctx, request)
	if err != nil || got == nil || !got.Replayed || got.Head != *original {
		t.Fatalf("retry did not recover exact original receipt: %+v %v", got, err)
	}
	after, err := driver.LoadPolicyPublicationHead(ctx)
	if err != nil || *after != *later {
		t.Fatal("replay replaced a later head", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM policy_overlay_commits`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("replay added history: %d %v", count, err)
	}
}

func TestPolicyLedgerRejectsCorruptAnchorAndSummaryMetadata(t *testing.T) {
	t.Run("dangling initialized head", func(t *testing.T) {
		db, driver, ctx := ledgerSQLFixture(t)
		request := ledgerInitialRequest()
		receipt, err := driver.CommitPolicyOverlaySet(ctx, request)
		if err != nil {
			t.Fatal(err)
		}
		badID := uuid.NewString()
		if _, err := db.Exec(`UPDATE policy_overlay_head SET publication_id=?`, badID); err != nil {
			t.Fatal(err)
		}
		if _, err := driver.LoadPolicyPublicationHead(ctx); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("dangling head was accepted", err)
		}
		if _, err := driver.LoadPolicyPublicationState(ctx); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("dangling head reported healthy current rows", err)
		}
		if _, err := driver.ListPolicyPublications(ctx, state.PolicyPublicationListRequest{}); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("dangling head entered history list", err)
		}
		badRequest := request
		badRequest.OperationID = uuid.NewString()
		badRequest.PolicyLedgerPrecondition = state.PolicyLedgerPrecondition{ExpectedLineageID: receipt.Head.LineageID, ExpectedGeneration: receipt.Head.Generation, ExpectedPublicationID: badID, ExpectedRowsFingerprint: receipt.Head.RowsFingerprint}
		if _, err := driver.CommitPolicyOverlaySet(ctx, badRequest); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("CAS appended a nonexistent parent", err)
		}
		if err := driver.UpsertMandatoryHITLRule(ctx, &models.MandatoryHITLRule{ID: "blocked", TenantID: "tenant", Connector: "files"}); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("legacy CRUD advanced corrupt head", err)
		}
		// A retained valid receipt can still resolve an earlier ambiguous commit.
		if got, err := driver.CommitPolicyOverlaySet(ctx, request); err != nil || got == nil || !got.Replayed || got.Head != receipt.Head {
			t.Fatal("head corruption prevented prior operation recovery", err)
		}
		var count int
		if err := db.QueryRow(`SELECT COUNT(*) FROM policy_overlay_commits`).Scan(&count); err != nil || count != 2 {
			t.Fatal("corrupt head added history", err)
		}
	})
	t.Run("partial anchor", func(t *testing.T) {
		db, driver, ctx := ledgerSQLFixture(t)
		if _, err := db.Exec(`UPDATE policy_overlay_head SET lineage_id=?`, uuid.NewString()); err != nil {
			t.Fatal(err)
		}
		if _, err := driver.LoadPolicyPublicationHead(ctx); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("partial head treated as uninitialized", err)
		}
	})
	t.Run("missing anchor", func(t *testing.T) {
		db, driver, ctx := ledgerSQLFixture(t)
		if _, err := db.Exec(`DELETE FROM policy_overlay_head`); err != nil {
			t.Fatal(err)
		}
		if _, err := driver.LoadPolicyPublicationHead(ctx); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("missing lock treated as uninitialized", err)
		}
	})
	t.Run("summary identity disagrees with SQL", func(t *testing.T) {
		db, driver, ctx := ledgerSQLFixture(t)
		receipt, err := driver.CommitPolicyOverlaySet(ctx, ledgerInitialRequest())
		if err != nil {
			t.Fatal(err)
		}
		publication, err := driver.GetPolicyPublication(ctx, receipt.Head.PublicationID)
		if err != nil {
			t.Fatal(err)
		}
		publication.Head.PublicationID = uuid.NewString()
		raw, err := json.Marshal(publication.PolicyPublicationSummary)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`UPDATE policy_overlay_commits SET summary=? WHERE publication_id=?`, string(raw), receipt.Head.PublicationID); err != nil {
			t.Fatal(err)
		}
		if _, err := driver.GetPolicyPublication(ctx, receipt.Head.PublicationID); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("detail trusted mismatched summary", err)
		}
		if _, err := driver.ListPolicyPublications(ctx, state.PolicyPublicationListRequest{}); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
			t.Fatal("list trusted mismatched summary", err)
		}
	})
}

func TestPolicyLedgerGlobalOperationsRejectScopedAccessBeforeSQL(t *testing.T) {
	driver := Driver{Begin: func(context.Context) (Tx, error) {
		t.Fatal("unauthorized global operation reached SQL")
		return nil, nil
	}}
	ctx := t.Context()
	checks := []func() error{
		func() error { _, err := driver.LoadPolicyPublicationHead(ctx); return err },
		func() error { _, err := driver.LoadPolicyPublicationState(ctx); return err },
		func() error {
			_, err := driver.ListPolicyPublications(ctx, state.PolicyPublicationListRequest{})
			return err
		},
		func() error { _, err := driver.GetPolicyPublication(ctx, uuid.NewString()); return err },
		func() error { _, err := driver.CommitPolicyOverlaySet(ctx, ledgerInitialRequest()); return err },
		func() error {
			_, err := driver.ReconcilePolicyOverlaySet(ctx, state.PolicyReconcileRequest{})
			return err
		},
		func() error { _, err := driver.ReadPolicyPublicationHeadInTx(ctx, nil); return err },
	}
	for _, check := range checks {
		if err := check(); !errors.Is(err, state.ErrPolicyLedgerAccess) {
			t.Fatal("global ledger access accepted without SystemContext", err)
		}
	}
}

func TestPolicyLedgerCombinedArchiveCapDoesNotReturnPartialPair(t *testing.T) {
	publication := &models.PolicyPublication{Before: &models.PolicyOverlayArchive{ByteLength: models.MaxPolicyArchiveBytes/2 + 1, Content: &models.PolicyOverlayContent{}}, After: &models.PolicyOverlayArchive{ByteLength: models.MaxPolicyArchiveBytes / 2, Content: &models.PolicyOverlayContent{}}}
	ledgerArchivePair(publication)
	if !publication.SnapshotMetadataOnly || publication.SnapshotReason != "size_limit" || publication.Before.Content != nil || publication.After.Content != nil || !publication.Before.MetadataOnly || !publication.After.MetadataOnly {
		t.Fatal("combined cap exposed a partial archive pair")
	}
}

func TestPolicyLedgerRowsKeepExactIdentityOrderingAfterSQLSortRemoval(t *testing.T) {
	db, driver, ctx := ledgerSQLFixture(t)
	for _, row := range []struct{ id, tenant string }{{"z", "z"}, {"b", "A"}, {"a", "A"}, {"utf8", "é"}} {
		for _, table := range []string{"policy_grants", "mandatory_hitl_rules"} {
			tools := "{}"
			if table == "mandatory_hitl_rules" {
				tools = "[]"
			}
			if _, err := db.Exec(`INSERT INTO `+table+`(id,tenant_id,agent_id,connector,tools) VALUES(?,?,?,?,?)`, row.id, row.tenant, row.id, "files", tools); err != nil {
				t.Fatal(err)
			}
		}
	}
	tx, err := driver.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	rows, err := driver.readLedgerRows(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	for index, expected := range []string{"a", "b", "z", "utf8"} {
		if rows.Grants[index].ID != expected || rows.MandatoryHITLRules[index].ID != expected {
			t.Fatal("row ordering depends on database scan order or collation")
		}
	}
}

func TestPolicyLedgerLegacyAttributionPreservesExistingPrincipalLengths(t *testing.T) {
	for _, length := range []int{256, 2048} {
		t.Run(strconv.Itoa(length), func(t *testing.T) {
			_, driver, system := ledgerSQLFixture(t)
			actor := models.PolicyPublicationActor{Identity: strings.Repeat("u", length), Verified: true, Source: "verified_principal"}
			ctx := state.WithPolicyPublicationActor(system, actor)
			if err := driver.UpsertPolicyGrant(ctx, &models.PolicyGrant{ID: "grant", TenantID: "tenant", AgentID: "agent", Connector: "files"}); err != nil {
				t.Fatalf("valid existing principal length regressed legacy CRUD: %v", err)
			}
			head, err := driver.LoadPolicyPublicationHead(system)
			if err != nil {
				t.Fatal(err)
			}
			publication, err := driver.GetPolicyPublication(system, head.PublicationID)
			if err != nil || publication.Actor != actor {
				t.Fatal("complete actor attribution was truncated", err)
			}
		})
	}
}
