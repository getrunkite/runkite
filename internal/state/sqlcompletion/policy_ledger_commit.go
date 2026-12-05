package sqlcompletion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/google/uuid"
)

func ledgerConflict(reason string) error {
	return &state.ErrConflict{Resource: "policy_publication", Reason: reason}
}

func ledgerReason(reason string) bool {
	return strings.TrimSpace(reason) != "" && len(reason) <= 1024 && utf8.ValidString(reason) && !strings.ContainsFunc(reason, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t' })
}

func ledgerActor(ctx context.Context) (models.PolicyPublicationActor, error) {
	actor := state.PolicyPublicationActorFromContext(ctx)
	if actor.Source == "internal_unknown" && actor.Identity == "" && !actor.Verified {
		return actor, nil
	}
	if actor.Source != "verified_principal" || !actor.Verified || strings.TrimSpace(actor.Identity) == "" || !utf8.ValidString(actor.Identity) || strings.ContainsFunc(actor.Identity, unicode.IsControl) {
		return models.PolicyPublicationActor{}, state.ErrPolicyLedgerInvalid
	}
	return actor, nil
}

func validLedgerPrecondition(expected state.PolicyLedgerPrecondition) bool {
	if !models.ValidPolicyRowsFingerprint(expected.ExpectedRowsFingerprint) || expected.ExpectedGeneration < 0 {
		return false
	}
	if expected.ExpectedLineageID == "" || expected.ExpectedPublicationID == "" {
		return expected.ExpectedLineageID == "" && expected.ExpectedPublicationID == "" && expected.ExpectedGeneration == 0
	}
	return models.ValidPolicyPublicationID(expected.ExpectedLineageID) && models.ValidPolicyPublicationID(expected.ExpectedPublicationID) && expected.ExpectedGeneration >= 1
}

func ledgerRequestDigest(kind string, expected state.PolicyLedgerPrecondition, operationID, reason string, actor models.PolicyPublicationActor, candidate *models.PolicyOverlayContent, binding *models.PolicyPublicationBinding) (string, error) {
	value := struct {
		Kind                string
		Expected            state.PolicyLedgerPrecondition
		OperationID, Reason string
		Actor               models.PolicyPublicationActor
		Candidate           *models.PolicyOverlayContent
		PublicationBinding  *models.PolicyPublicationBinding `json:",omitempty"`
	}{kind, expected, operationID, reason, actor, candidate, binding}
	raw, err := json.Marshal(value)
	if err != nil || len(raw) > models.MaxPolicyCommitBytes {
		return "", state.ErrPolicyLedgerInvalid
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

type preparedPolicyCommit struct {
	candidate models.PolicyOverlayContent
	actor     models.PolicyPublicationActor
	digest    string
	binding   *models.PolicyPublicationBinding
}

// Keep commit and replay-only lookup on one validation/digest path. A lookup
// must never weaken intent or caller matching just because no write is needed.
func preparePolicyCommit(ctx context.Context, request state.PolicyCommitRequest) (*preparedPolicyCommit, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	binding := clonePublicationBinding(request.PublicationBinding)
	if !models.ValidPolicyPublicationID(request.OperationID) || !validLedgerPrecondition(request.PolicyLedgerPrecondition) || !ledgerReason(request.Reason) || models.ValidatePolicyOverlayContent(request.Candidate) != nil || !validPublicationBinding(binding) {
		return nil, state.ErrPolicyLedgerInvalid
	}
	actor, err := ledgerActor(ctx)
	if err != nil {
		return nil, err
	}
	if binding != nil && (!actor.Verified || actor.Source != "verified_principal") {
		return nil, state.ErrPolicyLedgerInvalid
	}
	candidate := models.CanonicalPolicyOverlayContent(request.Candidate)
	digest, err := ledgerRequestDigest("commit", request.PolicyLedgerPrecondition, request.OperationID, request.Reason, actor, &candidate, binding)
	if err != nil {
		return nil, err
	}
	return &preparedPolicyCommit{candidate: candidate, actor: actor, digest: digest, binding: binding}, nil
}

func (d Driver) CommitPolicyOverlaySet(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	prepared, err := preparePolicyCommit(ctx, request)
	if err != nil {
		return nil, err
	}
	return d.commitLedgerOperation(ctx, "commit", request.PolicyLedgerPrecondition, request.OperationID, request.Reason, prepared.digest, prepared.actor, &prepared.candidate, prepared.binding)
}

// FindPolicyCommitReceipt reads only the immutable operation record. Absence is
// not a reservation and authorizes no later commit. A caller must still check
// its current source before using the conditional writer for a fresh operation.
func (d Driver) FindPolicyCommitReceipt(ctx context.Context, request state.PolicyCommitRequest) (*models.PolicyCommitReceipt, error) {
	prepared, err := preparePolicyCommit(ctx, request)
	if err != nil {
		return nil, err
	}
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	prior, err := d.readPolicyPublication(ctx, tx, "operation_id", request.OperationID)
	if err != nil {
		return nil, err
	}
	if prior != nil && prior.RequestDigest != prepared.digest {
		return nil, ledgerConflict("operation identifier was already used for different input or caller")
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	if prior == nil {
		return nil, nil
	}
	return &models.PolicyCommitReceipt{Head: prior.Head, Replayed: true}, nil
}

func validPublicationBinding(binding *models.PolicyPublicationBinding) bool {
	return binding == nil || (ledgerBoundDigest(binding.SourceDigest, "preview-source-v1-") && ledgerBoundDigest(binding.PolicyRevision, "policy-v1-") && ledgerBoundDigest(binding.IntentDigest, "policy-publication-intent-v1-") && (binding.RestorePublicationID == "" || models.ValidPolicyPublicationID(binding.RestorePublicationID)))
}

func ledgerBoundDigest(value, prefix string) bool {
	return strings.HasPrefix(value, prefix) && len(value) == len(prefix)+64 && strings.Trim(value[len(prefix):], "0123456789abcdef") == ""
}

func clonePublicationBinding(binding *models.PolicyPublicationBinding) *models.PolicyPublicationBinding {
	if binding == nil {
		return nil
	}
	copy := *binding
	return &copy
}

func (d Driver) ReconcilePolicyOverlaySet(ctx context.Context, request state.PolicyReconcileRequest) (*models.PolicyCommitReceipt, error) {
	if err := policyLedgerAccess(ctx); err != nil {
		return nil, err
	}
	if !models.ValidPolicyPublicationID(request.OperationID) || !validLedgerPrecondition(request.PolicyLedgerPrecondition) || !ledgerReason(request.Reason) {
		return nil, state.ErrPolicyLedgerInvalid
	}
	actor, err := ledgerActor(ctx)
	if err != nil {
		return nil, err
	}
	digest, err := ledgerRequestDigest("reconcile", request.PolicyLedgerPrecondition, request.OperationID, request.Reason, actor, nil, nil)
	if err != nil {
		return nil, err
	}
	return d.commitLedgerOperation(ctx, "reconcile", request.PolicyLedgerPrecondition, request.OperationID, request.Reason, digest, actor, nil, nil)
}

func (d Driver) commitLedgerOperation(ctx context.Context, kind string, expected state.PolicyLedgerPrecondition, operationID, reason, digest string, actor models.PolicyPublicationActor, candidate *models.PolicyOverlayContent, binding *models.PolicyPublicationBinding) (*models.PolicyCommitReceipt, error) {
	tx, err := d.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := d.lockPolicyHead(ctx, tx); err != nil {
		return nil, err
	}
	// Lock first, then look up replay before testing the current expected head.
	// An old successful operation remains reconcilable after later commits.
	if prior, err := d.readPolicyPublication(ctx, tx, "operation_id", operationID); err != nil {
		return nil, err
	} else if prior != nil {
		if prior.RequestDigest != digest {
			return nil, ledgerConflict("operation identifier was already used for different input or caller")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return &models.PolicyCommitReceipt{Head: prior.Head, Replayed: true}, nil
	}
	head, err := d.readPolicyHead(ctx, tx)
	if err != nil {
		return nil, err
	}
	before, err := d.readLedgerRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	fingerprint := models.PolicyOverlaySnapshotFingerprint(before)
	if !ledgerExpectedHead(head, expected) || expected.ExpectedRowsFingerprint != fingerprint {
		return nil, ledgerConflict("expected policy head or observed rows changed")
	}
	if kind != "reconcile" && head != nil && head.RowsFingerprint != fingerprint {
		return nil, ledgerConflict("untracked policy row changes require explicit reconciliation")
	}
	if kind == "reconcile" && head != nil && head.RowsFingerprint == fingerprint {
		return nil, ledgerConflict("no untracked policy row changes require reconciliation")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	head, err = d.bootstrapPolicyLedger(ctx, tx, head, before, now)
	if err != nil {
		return nil, err
	}
	if candidate != nil {
		if err := d.replaceLedgerRows(ctx, tx, before, *candidate, now); err != nil {
			return nil, err
		}
	}
	after, err := d.readLedgerRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	publication, err := d.appendPolicyPublication(ctx, tx, head, before, after, kind, operationID, reason, digest, actor, binding, now)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, state.ErrPolicyCommitUnknown
	}
	return &models.PolicyCommitReceipt{Head: publication.Head}, nil
}

func ledgerExpectedHead(head *models.PolicyPublicationHead, expected state.PolicyLedgerPrecondition) bool {
	if head == nil {
		return expected.ExpectedLineageID == "" && expected.ExpectedPublicationID == "" && expected.ExpectedGeneration == 0
	}
	return head.LineageID == expected.ExpectedLineageID && head.PublicationID == expected.ExpectedPublicationID && head.Generation == expected.ExpectedGeneration
}

func (d Driver) bootstrapPolicyLedger(ctx context.Context, tx Tx, head *models.PolicyPublicationHead, rows *models.PolicyOverlaySnapshot, now time.Time) (*models.PolicyPublicationHead, error) {
	if head != nil {
		return head, nil
	}
	lineage, err := uuid.NewRandom()
	if err != nil {
		return nil, state.ErrPolicyLedgerInvalid
	}
	publicationID, err := uuid.NewRandom()
	if err != nil {
		return nil, state.ErrPolicyLedgerInvalid
	}
	operationID, err := uuid.NewRandom()
	if err != nil {
		return nil, state.ErrPolicyLedgerInvalid
	}
	after, err := models.PolicyOverlayArchiveFromSnapshot(rows)
	if err != nil {
		return nil, err
	}
	publication := &models.PolicyPublication{PolicyPublicationSummary: models.PolicyPublicationSummary{
		Head:        models.PolicyPublicationHead{LineageID: lineage.String(), Generation: 0, PublicationID: publicationID.String(), ContentDigest: after.ContentDigest, RowsFingerprint: after.RowsFingerprint, CommittedAt: now},
		OperationID: operationID.String(), Kind: "bootstrap", Actor: models.PolicyPublicationActor{Source: "bootstrap_unknown"}, Reason: "Imported existing SQL rows; their original writers are unknown.",
	}, After: after}
	publication.RequestDigest, err = ledgerBootstrapDigest(publication.Head)
	if err != nil {
		return nil, err
	}
	ledgerArchivePair(publication)
	if err := d.insertPolicyPublication(ctx, tx, publication); err != nil {
		return nil, err
	}
	return &publication.Head, nil
}

func ledgerBootstrapDigest(head models.PolicyPublicationHead) (string, error) {
	raw, err := json.Marshal(head)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func (d Driver) appendPolicyPublication(ctx context.Context, tx Tx, parent *models.PolicyPublicationHead, before, after *models.PolicyOverlaySnapshot, kind, operationID, reason, digest string, actor models.PolicyPublicationActor, binding *models.PolicyPublicationBinding, now time.Time) (*models.PolicyPublication, error) {
	if parent == nil || parent.Generation == math.MaxInt64 {
		return nil, ledgerConflict("policy generation cannot advance")
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return nil, state.ErrPolicyLedgerInvalid
	}
	beforeArchive, err := models.PolicyOverlayArchiveFromSnapshot(before)
	if err != nil {
		return nil, err
	}
	afterArchive, err := models.PolicyOverlayArchiveFromSnapshot(after)
	if err != nil {
		return nil, err
	}
	publication := &models.PolicyPublication{PolicyPublicationSummary: models.PolicyPublicationSummary{
		Head:                models.PolicyPublicationHead{LineageID: parent.LineageID, Generation: parent.Generation + 1, PublicationID: id.String(), ContentDigest: afterArchive.ContentDigest, RowsFingerprint: afterArchive.RowsFingerprint, CommittedAt: now},
		ParentPublicationID: parent.PublicationID, OperationID: operationID, RequestDigest: digest, Kind: kind, Actor: actor, Reason: reason, PublicationBinding: clonePublicationBinding(binding),
	}, Before: beforeArchive, After: afterArchive}
	ledgerArchivePair(publication)
	if err := d.insertPolicyPublication(ctx, tx, publication); err != nil {
		return nil, err
	}
	head := publication.Head
	if err := tx.Exec(ctx, d.query(`UPDATE policy_overlay_head SET lineage_id=?,generation=?,publication_id=?,content_digest=?,rows_fingerprint=?,committed_at=? WHERE singleton=1`), head.LineageID, head.Generation, head.PublicationID, head.ContentDigest, head.RowsFingerprint, d.now(head.CommittedAt)); err != nil {
		return nil, err
	}
	return publication, nil
}

func ledgerArchivePair(publication *models.PolicyPublication) {
	length := publication.After.ByteLength
	if publication.Before != nil {
		length += publication.Before.ByteLength
	}
	if length <= models.MaxPolicyArchiveBytes {
		return
	}
	publication.SnapshotMetadataOnly, publication.SnapshotReason = true, "size_limit"
	for _, archive := range []*models.PolicyOverlayArchive{publication.Before, publication.After} {
		if archive != nil {
			archive.Content = nil
			archive.MetadataOnly = true
		}
	}
}

func (d Driver) insertPolicyPublication(ctx context.Context, tx Tx, publication *models.PolicyPublication) error {
	summary, err := json.Marshal(publication.PolicyPublicationSummary)
	if err != nil {
		return err
	}
	after, err := json.Marshal(publication.After)
	if err != nil {
		return err
	}
	var before any
	if publication.Before != nil {
		raw, err := json.Marshal(publication.Before)
		if err != nil {
			return err
		}
		before = string(raw)
	}
	return tx.Exec(ctx, d.query(`INSERT INTO policy_overlay_commits(publication_id,lineage_id,generation,parent_publication_id,operation_id,request_digest,committed_at,summary,before_archive,after_archive) VALUES(?,?,?,?,?,?,?,?,?,?)`), publication.Head.PublicationID, publication.Head.LineageID, publication.Head.Generation, publication.ParentPublicationID, publication.OperationID, publication.RequestDigest, d.now(publication.Head.CommittedAt), string(summary), before, string(after))
}
