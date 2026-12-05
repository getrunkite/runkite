package sqlcompletion

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/google/uuid"
)

func (d Driver) UpsertPolicyGrant(ctx context.Context, row *models.PolicyGrant) error {
	if row == nil {
		return nil
	}
	copy := *row
	if row.Tools != nil {
		copy.Tools = &models.PolicyToolFilter{Allow: append([]string(nil), row.Tools.Allow...), Deny: append([]string(nil), row.Tools.Deny...)}
	}
	result, err := d.legacyPolicyMutation(ctx, "legacy_grant_upsert", copy.ID, copy.TenantID, func(tx Tx, before *models.PolicyOverlaySnapshot, now time.Time) error {
		old := ledgerGrant(before, copy.ID)
		copy.UpdatedAt = now
		if old != nil {
			copy.CreatedAt = old.CreatedAt
		} else if copy.CreatedAt.IsZero() {
			copy.CreatedAt = now
		}
		return d.writeLedgerGrant(ctx, tx, &copy, old != nil)
	})
	if err == nil && result != nil {
		if actual := ledgerGrant(result, copy.ID); actual != nil {
			row.CreatedAt, row.UpdatedAt = actual.CreatedAt, actual.UpdatedAt
		}
	}
	return err
}

func (d Driver) DeletePolicyGrant(ctx context.Context, id string) error {
	_, err := d.legacyPolicyMutation(ctx, "legacy_grant_delete", id, "", func(tx Tx, _ *models.PolicyOverlaySnapshot, _ time.Time) error {
		return tx.Exec(ctx, d.query(`DELETE FROM policy_grants WHERE id=?`), id)
	})
	return err
}

func (d Driver) UpsertMandatoryHITLRule(ctx context.Context, row *models.MandatoryHITLRule) error {
	if row == nil {
		return nil
	}
	copy := *row
	copy.Tools = append([]string(nil), row.Tools...)
	result, err := d.legacyPolicyMutation(ctx, "legacy_hitl_upsert", copy.ID, copy.TenantID, func(tx Tx, before *models.PolicyOverlaySnapshot, now time.Time) error {
		old := ledgerHITL(before, copy.ID)
		copy.UpdatedAt = now
		if old != nil {
			copy.CreatedAt = old.CreatedAt
		} else if copy.CreatedAt.IsZero() {
			copy.CreatedAt = now
		}
		return d.writeLedgerHITL(ctx, tx, &copy, old != nil)
	})
	if err == nil && result != nil {
		if actual := ledgerHITL(result, copy.ID); actual != nil {
			row.CreatedAt, row.UpdatedAt = actual.CreatedAt, actual.UpdatedAt
		}
	}
	return err
}

func (d Driver) DeleteMandatoryHITLRule(ctx context.Context, id string) error {
	_, err := d.legacyPolicyMutation(ctx, "legacy_hitl_delete", id, "", func(tx Tx, _ *models.PolicyOverlaySnapshot, _ time.Time) error {
		return tx.Exec(ctx, d.query(`DELETE FROM mandatory_hitl_rules WHERE id=?`), id)
	})
	return err
}

// Legacy writes keep their existing row validation/size behavior. The PostgreSQL
// adapter may supply an original tenant fence before using its metadata role.
func (d Driver) legacyPolicyMutation(ctx context.Context, kind, id, newTenant string, mutate func(Tx, *models.PolicyOverlaySnapshot, time.Time) error) (*models.PolicyOverlaySnapshot, error) {
	actor, err := ledgerActor(ctx)
	if err != nil {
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
	head, err := d.readPolicyHead(ctx, tx)
	if err != nil {
		return nil, err
	}
	before, err := d.readLedgerRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	var exists bool
	var owner string
	grantKind := kind == "legacy_grant_upsert" || kind == "legacy_grant_delete"
	if grantKind {
		if row := ledgerGrant(before, id); row != nil {
			exists, owner = true, row.TenantID
		}
	} else {
		if row := ledgerHITL(before, id); row != nil {
			exists, owner = true, row.TenantID
		}
	}
	deleting := kind == "legacy_grant_delete" || kind == "legacy_hitl_delete"
	if deleting && (!exists || (d.PolicyLedgerWriteTenant != nil && owner != *d.PolicyLedgerWriteTenant)) {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if d.PolicyLedgerWriteTenant != nil && (newTenant != *d.PolicyLedgerWriteTenant || (exists && owner != *d.PolicyLedgerWriteTenant)) && !deleting {
		return nil, state.ErrPolicyLedgerAccess
	}
	fingerprint := models.PolicyOverlaySnapshotFingerprint(before)
	if head != nil && head.RowsFingerprint != fingerprint {
		return nil, ledgerConflict("untracked policy row changes require explicit reconciliation")
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	head, err = d.bootstrapPolicyLedger(ctx, tx, head, before, now)
	if err != nil {
		return nil, err
	}
	if err := mutate(tx, before, now); err != nil {
		return nil, err
	}
	after, err := d.readLedgerRows(ctx, tx)
	if err != nil {
		return nil, err
	}
	operationID, err := uuid.NewRandom()
	if err != nil {
		return nil, state.ErrPolicyLedgerInvalid
	}
	raw, err := json.Marshal(struct {
		Kind, ID, Before, After string
		Actor                   models.PolicyPublicationActor
	}{kind, id, fingerprint, models.PolicyOverlaySnapshotFingerprint(after), actor})
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(raw)
	if _, err := d.appendPolicyPublication(ctx, tx, head, before, after, kind, operationID.String(), "Legacy row mutation through the state store.", hex.EncodeToString(digest[:]), actor, nil, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, state.ErrPolicyCommitUnknown
	}
	return after, nil
}
