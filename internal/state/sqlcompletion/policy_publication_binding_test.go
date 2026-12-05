package sqlcompletion

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
	"github.com/getrunkite/runkite/internal/tenant"
)

func boundLedgerRequest() state.PolicyCommitRequest {
	request := ledgerInitialRequest()
	request.PublicationBinding = &state.PolicyPublicationBinding{
		SourceDigest:   "preview-source-v1-" + strings.Repeat("a", 64),
		PolicyRevision: "policy-v1-" + strings.Repeat("b", 64),
		IntentDigest:   "policy-publication-intent-v1-" + strings.Repeat("c", 64),
	}
	return request
}

func boundLedgerActor(ctx context.Context) context.Context {
	return state.WithPolicyPublicationActor(ctx, models.PolicyPublicationActor{Identity: "operator", Verified: true, Source: "verified_principal"})
}

func TestUnboundPolicyCommitRequestDigestRemainsLegacyCompatible(t *testing.T) {
	request := ledgerInitialRequest()
	request.OperationID = "00000000-0000-4000-8000-000000000001"
	request.Reason = "legacy replay shape"
	actor := models.PolicyPublicationActor{Identity: "operator", Verified: true, Source: "verified_principal"}
	// Captured by running the B3 digest implementation before adding binding.
	const golden = "77a3516e1a814231a50eb6b725719ad7ad321e5d56d04bfcd30940e6dc896036"
	got, err := ledgerRequestDigest("commit", request.PolicyLedgerPrecondition, request.OperationID, request.Reason, actor, &request.Candidate, nil)
	if err != nil || got != golden {
		t.Fatalf("unbound replay identity changed: %s %v", got, err)
	}
	raw, err := json.Marshal(models.PolicyPublicationSummary{})
	if err != nil || strings.Contains(string(raw), "PublicationBinding") {
		t.Fatal("nil binding changed legacy summary JSON", string(raw), err)
	}
}

type receiptReadOnlyTx struct {
	Tx
	t       *testing.T
	queries *int
}

func (tx receiptReadOnlyTx) Exec(context.Context, string, ...interface{}) error {
	tx.t.Fatal("receipt lookup attempted a write or lock")
	return errors.New("forbidden receipt lookup write")
}

func (tx receiptReadOnlyTx) Row(ctx context.Context, query string, args ...interface{}) Row {
	tx.t.Helper()
	if !strings.Contains(query, "FROM policy_overlay_commits WHERE operation_id=") || strings.Contains(query, "FOR UPDATE") {
		tx.t.Fatalf("receipt lookup read mutable state or took a row lock: %s", query)
	}
	*tx.queries++
	return tx.Tx.Row(ctx, query, args...)
}

func TestPolicyCommitReceiptLookupDoesNotInitializeLockOrWrite(t *testing.T) {
	db, driver, ctx := ledgerSQLFixture(t)
	request := boundLedgerRequest()
	ctx = boundLedgerActor(ctx)
	queries := 0
	readOnly := driver
	readOnly.Begin = func(ctx context.Context) (Tx, error) {
		tx, err := driver.Begin(ctx)
		return receiptReadOnlyTx{Tx: tx, t: t, queries: &queries}, err
	}
	for range 2 {
		if got, err := readOnly.FindPolicyCommitReceipt(ctx, request); err != nil || got != nil {
			t.Fatal("missing receipt lookup changed state", got, err)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM policy_overlay_commits`).Scan(&count); err != nil || count != 0 {
		t.Fatal("receipt miss initialized history", count, err)
	}
	if head, err := driver.LoadPolicyPublicationHead(ctx); err != nil || head != nil || queries != 2 {
		t.Fatal("receipt miss invented authority", head, queries, err)
	}
}

func TestPolicyCommitReceiptLookupNeedsOnlyImmutableOperation(t *testing.T) {
	db, driver, ctx := ledgerSQLFixture(t)
	request := boundLedgerRequest()
	ctx = boundLedgerActor(ctx)
	committed, err := driver.CommitPolicyOverlaySet(ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	// A damaged/unavailable current head must not obscure a retained receipt.
	for _, query := range []string{`DROP TABLE policy_overlay_head`, `DROP TABLE policy_grants`, `DROP TABLE mandatory_hitl_rules`} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	queries := 0
	readOnly := driver
	readOnly.Begin = func(ctx context.Context) (Tx, error) {
		tx, err := driver.Begin(ctx)
		return receiptReadOnlyTx{Tx: tx, t: t, queries: &queries}, err
	}
	got, err := readOnly.FindPolicyCommitReceipt(ctx, request)
	if err != nil || got == nil || !got.Replayed || got.Head != committed.Head || queries != 1 {
		t.Fatal("receipt lookup depended on current head or rows", got, queries, err)
	}
	request.PublicationBinding.IntentDigest = "policy-publication-intent-v1-" + strings.Repeat("d", 64)
	var conflict *state.ErrConflict
	if got, err := readOnly.FindPolicyCommitReceipt(ctx, request); got != nil || !errors.As(err, &conflict) {
		t.Fatal("changed intent reconciled original receipt", got, err)
	}
}

func TestPolicyPublicationBindingValidationPrecedesSQL(t *testing.T) {
	driver := Driver{Begin: func(context.Context) (Tx, error) {
		t.Fatal("invalid or unverified binding reached SQL")
		return nil, nil
	}}
	for name, change := range map[string]func(*state.PolicyCommitRequest){
		"missing source": func(r *state.PolicyCommitRequest) { r.PublicationBinding.SourceDigest = "" },
		"wrong source prefix": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.SourceDigest = "policy-v1-" + strings.Repeat("a", 64)
		},
		"uppercase source": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.SourceDigest = "preview-source-v1-" + strings.Repeat("A", 64)
		},
		"bad revision":   func(r *state.PolicyCommitRequest) { r.PublicationBinding.PolicyRevision = "policy-v1-short" },
		"missing intent": func(r *state.PolicyCommitRequest) { r.PublicationBinding.IntentDigest = "" },
		"wrong intent prefix": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.IntentDigest = "policy-v1-" + strings.Repeat("c", 64)
		},
		"zero restore ID": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.RestorePublicationID = "00000000-0000-0000-0000-000000000000"
		},
		"noncanonical restore ID": func(r *state.PolicyCommitRequest) {
			r.PublicationBinding.RestorePublicationID = "urn:uuid:00000000-0000-4000-8000-000000000001"
		},
	} {
		t.Run(name, func(t *testing.T) {
			request := boundLedgerRequest()
			change(&request)
			ctx := boundLedgerActor(tenant.SystemContext(t.Context()))
			if _, err := driver.FindPolicyCommitReceipt(ctx, request); !errors.Is(err, state.ErrPolicyLedgerInvalid) {
				t.Fatal("invalid lookup binding accepted", err)
			}
			if _, err := driver.CommitPolicyOverlaySet(ctx, request); !errors.Is(err, state.ErrPolicyLedgerInvalid) {
				t.Fatal("invalid commit binding accepted", err)
			}
		})
	}
	request := boundLedgerRequest()
	if _, err := driver.FindPolicyCommitReceipt(tenant.SystemContext(t.Context()), request); !errors.Is(err, state.ErrPolicyLedgerInvalid) {
		t.Fatal("unknown actor acquired a public binding", err)
	}
	if _, err := driver.FindPolicyCommitReceipt(t.Context(), request); !errors.Is(err, state.ErrPolicyLedgerAccess) {
		t.Fatal("unscoped caller reached global receipt lookup", err)
	}
}

func TestPolicyPublicationSummaryRejectsInvalidOrMismatchedBinding(t *testing.T) {
	for _, variant := range []string{"bad_digest", "unknown_actor", "legacy_kind"} {
		t.Run(variant, func(t *testing.T) {
			db, driver, ctx := ledgerSQLFixture(t)
			ctx = boundLedgerActor(ctx)
			request := boundLedgerRequest()
			receipt, err := driver.CommitPolicyOverlaySet(ctx, request)
			if err != nil {
				t.Fatal(err)
			}
			publication, err := driver.GetPolicyPublication(ctx, receipt.Head.PublicationID)
			if err != nil || publication.PublicationBinding == nil || *publication.PublicationBinding != *request.PublicationBinding {
				t.Fatal("publication intent was not recorded", publication, err)
			}
			switch variant {
			case "bad_digest":
				publication.PublicationBinding.IntentDigest = "bad"
			case "unknown_actor":
				publication.Actor = models.PolicyPublicationActor{Source: "internal_unknown"}
			case "legacy_kind":
				publication.Kind = "legacy_grant_upsert"
			}
			raw, err := json.Marshal(publication.PolicyPublicationSummary)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`UPDATE policy_overlay_commits SET summary=? WHERE publication_id=?`, string(raw), receipt.Head.PublicationID); err != nil {
				t.Fatal(err)
			}
			if _, err := driver.GetPolicyPublication(ctx, receipt.Head.PublicationID); !errors.Is(err, state.ErrPolicyLedgerCorrupt) {
				t.Fatal("malformed bound summary was trusted", err)
			}
		})
	}
}
