package sqlcompletion

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func (d Driver) LoadPolicyPublicationState(ctx context.Context) (*models.PolicyPublicationState, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := d.lockPolicyHead(ctx, tx); err != nil {
		return nil, err
	}
	result, err := d.policyPublicationStateInTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (d Driver) policyPublicationStateInTx(ctx context.Context, tx Tx) (*models.PolicyPublicationState, error) {
	head, err := d.readPolicyHead(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := d.readLedgerRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	fp := models.PolicyOverlaySnapshotFingerprint(rows)
	return &models.PolicyPublicationState{Head: head, CurrentRowsFingerprint: fp, Drift: head != nil && head.RowsFingerprint != fp}, nil
}

func validLedgerHead(head models.PolicyPublicationHead) bool {
	return models.ValidPolicyPublicationID(head.LineageID) && head.Generation >= 0 && models.ValidPolicyPublicationID(head.PublicationID) && models.ValidPolicyContentDigest(head.ContentDigest) && models.ValidPolicyRowsFingerprint(head.RowsFingerprint) && !head.CommittedAt.IsZero()
}

func validLedgerSummary(summary models.PolicyPublicationSummary) bool {
	if !validPublicationBinding(summary.PublicationBinding) || (summary.PublicationBinding != nil && (summary.Kind != "commit" || !summary.Actor.Verified || summary.Actor.Source != "verified_principal")) {
		return false
	}
	if !validLedgerHead(summary.Head) || !models.ValidPolicyPublicationID(summary.OperationID) || len(summary.RequestDigest) != 64 || strings.Trim(summary.RequestDigest, "0123456789abcdef") != "" || !ledgerReason(summary.Reason) {
		return false
	}
	if summary.Head.Generation == 0 {
		if summary.Kind != "bootstrap" || summary.ParentPublicationID != "" || summary.Actor.Source != "bootstrap_unknown" || summary.Actor.Identity != "" || summary.Actor.Verified {
			return false
		}
	} else if !models.ValidPolicyPublicationID(summary.ParentPublicationID) {
		return false
	}
	switch summary.Kind {
	case "bootstrap", "commit", "reconcile", "legacy_grant_upsert", "legacy_grant_delete", "legacy_hitl_upsert", "legacy_hitl_delete":
	default:
		return false
	}
	if (summary.Kind == "bootstrap") != (summary.Head.Generation == 0) {
		return false
	}
	if summary.Kind != "bootstrap" {
		if _, err := ledgerActor(state.WithPolicyPublicationActor(context.Background(), summary.Actor)); err != nil {
			return false
		}
	}
	return (summary.SnapshotMetadataOnly && summary.SnapshotReason == "size_limit") || (!summary.SnapshotMetadataOnly && summary.SnapshotReason == "")
}

func (d Driver) readPolicyPublication(ctx context.Context, tx Tx, column, value string) (*models.PolicyPublication, error) {
	if column != "publication_id" && column != "operation_id" {
		return nil, state.ErrPolicyLedgerInvalid
	}
	var id, lineage, parent, operation, digest string
	var generation int64
	var committed nullablePendingTime
	var summary, before, after []byte
	err := tx.Row(ctx, d.query(`SELECT publication_id,lineage_id,generation,parent_publication_id,operation_id,request_digest,committed_at,summary,before_archive,after_archive FROM policy_overlay_commits WHERE `+column+`=?`), value).Scan(&id, &lineage, &generation, &parent, &operation, &digest, &committed, &summary, &before, &after)
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var publication models.PolicyPublication
	if json.Unmarshal(summary, &publication.PolicyPublicationSummary) != nil || !validLedgerSummary(publication.PolicyPublicationSummary) || publication.Head.PublicationID != id || publication.Head.LineageID != lineage || publication.Head.Generation != generation || publication.OperationID != operation || publication.RequestDigest != digest || publication.ParentPublicationID != parent || !publication.Head.CommittedAt.Equal(committed.Time) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	if len(before) > 0 && string(before) != "null" {
		if json.Unmarshal(before, &publication.Before) != nil {
			return nil, state.ErrPolicyLedgerCorrupt
		}
	}
	if json.Unmarshal(after, &publication.After) != nil || publication.After == nil || !validLedgerArchive(publication.After) || (publication.Before != nil && !validLedgerArchive(publication.Before)) || publication.After.ContentDigest != publication.Head.ContentDigest || publication.After.RowsFingerprint != publication.Head.RowsFingerprint {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	if publication.SnapshotMetadataOnly {
		if !publication.After.MetadataOnly || (publication.Before != nil && !publication.Before.MetadataOnly) {
			return nil, state.ErrPolicyLedgerCorrupt
		}
	} else if publication.After.MetadataOnly || (publication.Before != nil && publication.Before.MetadataOnly) {
		return nil, state.ErrPolicyLedgerCorrupt
	}
	return &publication, nil
}

func validLedgerArchive(archive *models.PolicyOverlayArchive) bool {
	if archive.ByteLength < 0 || archive.GrantCount < 0 || archive.MandatoryHITLCount < 0 || !models.ValidPolicyContentDigest(archive.ContentDigest) || !models.ValidPolicyRowsFingerprint(archive.RowsFingerprint) {
		return false
	}
	if archive.MetadataOnly {
		return archive.Content == nil
	}
	if archive.Content == nil || archive.Content.Grants == nil || archive.Content.MandatoryHITL == nil || len(archive.Content.Grants) != archive.GrantCount || len(archive.Content.MandatoryHITL) != archive.MandatoryHITLCount {
		return false
	}
	raw, err := json.Marshal(archive.Content)
	if err != nil || int64(len(raw)) != archive.ByteLength || len(raw) > models.MaxPolicyArchiveBytes {
		return false
	}
	digest, err := models.PolicyOverlayContentDigest(*archive.Content)
	return err == nil && digest == archive.ContentDigest
}

func (d Driver) GetPolicyPublication(ctx context.Context, id string) (*models.PolicyPublication, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	if !models.ValidPolicyPublicationID(id) {
		return nil, state.ErrPolicyLedgerInvalid
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	result, err := d.readPolicyPublication(ctx, tx, "publication_id", id)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, &state.ErrNotFound{Resource: "policy_publication", ID: id}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return result, nil
}

func (d Driver) ListPolicyPublications(ctx context.Context, request state.PolicyPublicationListRequest) (*models.PolicyPublicationPage, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	if request.Limit < 0 || request.Limit > 100 || (request.UpperGeneration != nil && *request.UpperGeneration < 0) || (request.BeforeGeneration != nil && *request.BeforeGeneration < 0) || (request.LineageID != "" && !models.ValidPolicyPublicationID(request.LineageID)) || ((request.UpperGeneration != nil || request.BeforeGeneration != nil) && request.LineageID == "") {
		return nil, state.ErrPolicyLedgerInvalid
	}
	limit := request.Limit
	if limit == 0 {
		limit = 50
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := d.lockPolicyHead(ctx, tx); err != nil {
		return nil, err
	}
	head, err := d.readPolicyHead(ctx, tx)
	if err != nil {
		return nil, err
	}
	page := &models.PolicyPublicationPage{Items: []models.PolicyPublicationSummary{}}
	if head == nil {
		if request.LineageID != "" {
			return nil, ledgerConflict("policy lineage changed")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return page, nil
	}
	if request.LineageID != "" && request.LineageID != head.LineageID {
		return nil, ledgerConflict("policy lineage changed")
	}
	upper := head.Generation
	if request.UpperGeneration != nil {
		upper = *request.UpperGeneration
	}
	if upper > head.Generation {
		return nil, ledgerConflict("policy history upper generation is unavailable")
	}
	current, err := d.policyPublicationStateInTx(ctx, tx)
	if err != nil {
		return nil, err
	}
	page.State = *current
	page.LineageID, page.UpperGeneration = head.LineageID, upper
	query := `SELECT publication_id,generation,committed_at,summary FROM policy_overlay_commits WHERE lineage_id=? AND generation<=?`
	args := []any{head.LineageID, upper}
	if request.BeforeGeneration != nil {
		query += ` AND generation<?`
		args = append(args, *request.BeforeGeneration)
	}
	query += ` ORDER BY generation DESC LIMIT ?`
	args = append(args, limit+1)
	rows, err := actionRows(ctx, tx, d.query(query), args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var generation int64
		var committed nullablePendingTime
		var raw []byte
		if err := rows.Scan(&id, &generation, &committed, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		var summary models.PolicyPublicationSummary
		if json.Unmarshal(raw, &summary) != nil || !validLedgerSummary(summary) || summary.Head.LineageID != head.LineageID || summary.Head.Generation > upper || summary.Head.PublicationID != id || summary.Head.Generation != generation || !summary.Head.CommittedAt.Equal(committed.Time) {
			rows.Close()
			return nil, state.ErrPolicyLedgerCorrupt
		}
		page.Items = append(page.Items, summary)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(page.Items) > limit {
		page.HasMore = true
		page.Items = page.Items[:limit]
		before := page.Items[len(page.Items)-1].Head.Generation
		page.NextBeforeGeneration = &before
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return page, nil
}
