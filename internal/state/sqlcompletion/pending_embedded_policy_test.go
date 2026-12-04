package sqlcompletion

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/state"
)

func embeddedBindingFixture() *models.PendingAction {
	expiry := time.Now().Add(time.Hour)
	return &models.PendingAction{ID: "pending-v2-embedded", TenantID: "a", AgentID: "worker", RunID: "app-operation", Connector: "bank", Tool: "write", ArgsDigest: "arguments", ExpiresAt: &expiry, PolicyRevision: "policy-v1-" + strings.Repeat("a", 64), RequesterIdentity: "requester", RequiredApprovals: 1, Status: models.PendingStatusPending, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
}

func TestBindEmbeddedPendingPreservesPolicyWithoutManagedAuthority(t *testing.T) {
	row := embeddedBindingFixture()
	row.RunIncarnationID, row.TargetRevision, row.ToolRevision = "app-run", "app-target", "app-tool"
	row.ApprovalCount = 10
	row.Approvals = []models.PendingActionApproval{{ReviewerIdentity: "caller-supplied-vote"}}
	revision := row.PolicyRevision
	driver := Driver{Begin: func(context.Context) (Tx, error) {
		t.Fatal("app-owned binding must not look up a managed run")
		return nil, nil
	}}
	if err := driver.BindPendingAction(t.Context(), row); err != nil {
		t.Fatal(err)
	}
	if row.PolicyRevision != revision || row.RunIncarnationID != "" || row.TargetRevision != "" || row.ToolRevision != "" || row.ApprovalCount != 0 || len(row.Approvals) != 0 {
		t.Fatalf("app-owned binding lost policy or retained managed/caller-supplied authority: %+v", row)
	}
}

func TestBindEmbeddedPendingRejectsLegacyAndMalformedPolicy(t *testing.T) {
	for _, revision := range []string{"", "unverified", "policy-v1-" + strings.Repeat("A", 64), "policy-v2-" + strings.Repeat("a", 64)} {
		row := embeddedBindingFixture()
		row.PolicyRevision = revision
		err := (Driver{}).BindPendingAction(t.Context(), row)
		var conflict *state.ErrConflict
		if !errors.As(err, &conflict) {
			t.Errorf("legacy/malformed embedded binding accepted: revision=%q err=%v", revision, err)
		}
	}
}

// A small transactional adapter exercises the shared vote boundary without
// relying on backend-specific fixtures. Real SQL behavior is qualified separately.
type embeddedApprovalTx struct {
	action    *models.PendingAction
	execs     int
	committed bool
}

func (tx *embeddedApprovalTx) Exec(context.Context, string, ...interface{}) error {
	tx.execs++
	return nil
}
func (tx *embeddedApprovalTx) Commit(context.Context) error   { tx.committed = true; return nil }
func (tx *embeddedApprovalTx) Rollback(context.Context) error { return nil }
func (tx *embeddedApprovalTx) Row(_ context.Context, query string, _ ...interface{}) Row {
	if strings.HasPrefix(query, "SELECT COUNT(*) FROM pending_action_approvals") {
		return embeddedApprovalRow{values: []any{1}}
	}
	if !strings.Contains(query, "FROM pending_actions WHERE id=") {
		return embeddedApprovalRow{err: fmt.Errorf("unexpected managed or other query")}
	}
	a := tx.action
	var expiry any
	if a.ExpiresAt != nil {
		expiry = *a.ExpiresAt
	}
	return embeddedApprovalRow{values: []any{a.ID, a.RunID, a.Generation, a.TenantID, a.AgentID, a.Connector, a.Tool,
		a.RuleID, a.Reason, a.ReasonCode, a.Status, a.CreatedAt, a.UpdatedAt, a.ArgsDigest, models.MarshalPendingArgs(a.Args), a.DecidedBy, expiry,
		a.RunIncarnationID, a.TargetRevision, a.PolicyRevision, a.ToolRevision, a.RequesterIdentity, a.RequiredApprovals, a.ExcludeRequester, a.ApprovalCount}}
}

type embeddedApprovalRow struct {
	values []any
	err    error
}

func (row embeddedApprovalRow) Scan(dest ...interface{}) error {
	if row.err != nil {
		return row.err
	}
	if len(dest) != len(row.values) {
		return fmt.Errorf("unexpected pending projection length")
	}
	for i, value := range row.values {
		if scanner, ok := dest[i].(interface{ Scan(any) error }); ok {
			if err := scanner.Scan(value); err != nil {
				return err
			}
			continue
		}
		target := reflect.ValueOf(dest[i]).Elem()
		if value == nil {
			target.SetZero()
		} else {
			target.Set(reflect.ValueOf(value))
		}
	}
	return nil
}

func TestSharedEmbeddedApprovalRefusesLegacyBeforeAnyVote(t *testing.T) {
	for _, revision := range []string{"", "arbitrary", "policy-v1-" + strings.Repeat("A", 64)} {
		row := embeddedBindingFixture()
		row.PolicyRevision = revision
		tx := &embeddedApprovalTx{action: row}
		driver := Driver{Dialect: "sqlite", Begin: func(context.Context) (Tx, error) { return tx, nil }}
		err := driver.ApprovePendingAction(t.Context(), row.ID, "reviewer")
		var conflict *state.ErrConflict
		if !errors.As(err, &conflict) || tx.execs != 0 || tx.committed {
			t.Errorf("historical embedded approval acquired a vote: revision=%q err=%v writes=%d committed=%v", revision, err, tx.execs, tx.committed)
		}
	}
}

func TestSharedEmbeddedApprovalRetainsBoundPolicyBehavior(t *testing.T) {
	tx := &embeddedApprovalTx{action: embeddedBindingFixture()}
	driver := Driver{Dialect: "sqlite", Begin: func(context.Context) (Tx, error) { return tx, nil }}
	if err := driver.ApprovePendingAction(t.Context(), tx.action.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if tx.execs != 2 || !tx.committed {
		t.Fatalf("policy-bound embedded vote did not commit: writes=%d committed=%v", tx.execs, tx.committed)
	}
}
