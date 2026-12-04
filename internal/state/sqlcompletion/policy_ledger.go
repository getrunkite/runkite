package sqlcompletion

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

// PolicyLedgerSchema installs an identity-free singleton lock row. Durable
// lineage/bootstrap history is initialized atomically by the first real write.
func PolicyLedgerSchema(dialect string) []string {
	id, digest, fingerprint, stamp, payload, suffix := "TEXT", "TEXT", "TEXT", "TEXT", "TEXT", ""
	if dialect == "postgres" {
		stamp, payload = "TIMESTAMPTZ", "JSONB"
	}
	if dialect == "mysql" {
		id = "VARCHAR(36) CHARACTER SET ascii COLLATE ascii_bin"
		digest = "VARCHAR(128) CHARACTER SET ascii COLLATE ascii_bin"
		fingerprint = "VARCHAR(140) CHARACTER SET ascii COLLATE ascii_bin"
		stamp, payload, suffix = "DATETIME(6)", "JSON", " ENGINE=InnoDB CHARSET=utf8mb4 COLLATE=utf8mb4_0900_bin"
	}
	insert := `INSERT INTO policy_overlay_head(singleton,lineage_id,generation,publication_id,content_digest,rows_fingerprint) VALUES(1,'',0,'','','') ON CONFLICT(singleton) DO NOTHING`
	if dialect == "mysql" {
		insert = `INSERT INTO policy_overlay_head(singleton,lineage_id,generation,publication_id,content_digest,rows_fingerprint) VALUES(1,'',0,'','','') ON DUPLICATE KEY UPDATE singleton=singleton`
	}
	return []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS policy_overlay_head (
 singleton INTEGER PRIMARY KEY CHECK(singleton=1),lineage_id %s NOT NULL,generation BIGINT NOT NULL,
 publication_id %s NOT NULL,content_digest %s NOT NULL,rows_fingerprint %s NOT NULL,committed_at %s NULL)%s`, id, id, digest, fingerprint, stamp, suffix),
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS policy_overlay_commits (
 publication_id %s PRIMARY KEY,lineage_id %s NOT NULL,generation BIGINT NOT NULL,
 parent_publication_id %s NOT NULL,operation_id %s NOT NULL UNIQUE,request_digest %s NOT NULL,
 committed_at %s NOT NULL,summary %s NOT NULL,before_archive %s NULL,after_archive %s NOT NULL,
 UNIQUE(lineage_id,generation))%s`, id, id, id, id, digest, stamp, payload, payload, payload, suffix),
		insert,
	}
}

func policyLedgerAccess(ctx context.Context) error {
	if !tenant.IsSystem(ctx) {
		return state.ErrPolicyLedgerAccess
	}
	return nil
}

// ReadPolicyPublicationHeadInTx performs no initialization and takes no lock,
// allowing existing repeatable-read snapshot loaders to reuse their transaction.
func (d Driver) ReadPolicyPublicationHeadInTx(ctx context.Context, tx Tx) (*models.PolicyPublicationHead, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	return d.readPolicyHead(ctx, tx)
}

func (d Driver) LoadPolicyPublicationHead(ctx context.Context) (*models.PolicyPublicationHead, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	head, err := d.readPolicyHead(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return head, nil
}

func (d Driver) readPolicyHead(ctx context.Context, tx Tx) (*models.PolicyPublicationHead, error) {
	var head models.PolicyPublicationHead
	var at nullablePendingTime
	err := tx.Row(ctx, `SELECT lineage_id,generation,publication_id,content_digest,rows_fingerprint,committed_at FROM policy_overlay_head WHERE singleton=1`).Scan(&head.LineageID, &head.Generation, &head.PublicationID, &head.ContentDigest, &head.RowsFingerprint, &at)
	if isNoRows(err) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	if err != nil {
		return nil, err
	}
	if head.PublicationID == "" {
		if head.LineageID != "" || head.Generation != 0 || head.ContentDigest != "" || head.RowsFingerprint != "" || !at.IsZero() {
			return nil, state.ErrPolicyLedgerCorrupt
		}
		return nil, nil
	}
	head.CommittedAt = at.Time
	if head.Generation < 1 || !validLedgerHead(head) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	// The singleton is a current pointer, not an independent source of history.
	// Validate its referenced immutable record without loading archive contents.
	var lineage string
	var generation int64
	var committed nullablePendingTime
	var raw []byte
	err = tx.Row(ctx, d.query(`SELECT lineage_id,generation,committed_at,summary FROM policy_overlay_commits WHERE publication_id=?`), head.PublicationID).Scan(&lineage, &generation, &committed, &raw)
	if isNoRows(err) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	if err != nil {
		return nil, err
	}
	var summary models.PolicyPublicationSummary
	if json.Unmarshal(raw, &summary) != nil || !validLedgerSummary(summary) || lineage != head.LineageID || generation != head.Generation || !committed.Equal(head.CommittedAt) || !ledgerHeadsEqual(summary.Head, head) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	return &head, nil
}

func ledgerHeadsEqual(a, b models.PolicyPublicationHead) bool {
	return a.LineageID == b.LineageID && a.Generation == b.Generation && a.PublicationID == b.PublicationID && a.ContentDigest == b.ContentDigest && a.RowsFingerprint == b.RowsFingerprint && a.CommittedAt.Equal(b.CommittedAt)
}
