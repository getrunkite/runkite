package policy

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/google/uuid"
)

type authorityAuditFunc func(context.Context, PolicyInput, PolicyDecision) error

func (f authorityAuditFunc) WritePolicyDecision(ctx context.Context, in PolicyInput, dec PolicyDecision) error {
	return f(ctx, in, dec)
}

type authorityExportFunc func(context.Context, PolicyInput, PolicyDecision)

func (f authorityExportFunc) ExportPolicyDecision(ctx context.Context, in PolicyInput, dec PolicyDecision) {
	f(ctx, in, dec)
}

func TestAuthorityChangeDuringAuditOrExportCannotReturnAllow(t *testing.T) {
	for _, authority := range []string{"content", "sql_generation"} {
		for _, boundary := range []string{"audit", "export", "failed_audit"} {
			t.Run(authority+"/"+boundary, func(t *testing.T) {
				var engine *Engine
				calls := 0
				change := func() {
					calls++
					if authority == "sql_generation" {
						if _, _, err := engine.ApplyPolicyOverlaySnapshot(callbackAuthoritySnapshot(t, 2)); err != nil {
							t.Fatal(err)
						}
						return
					}
					if err := engine.ReplaceMandatoryHITL([]MandatoryHITLRule{{TenantID: "a", Connector: "files", Tools: []string{"write"}}}); err != nil {
						t.Fatal(err)
					}
				}
				cfg := Config{ForceEnable: true, DefaultEffect: EffectAllow, AuditRequired: true,
					Auditor: authorityAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error { return nil })}
				if boundary == "export" {
					cfg.Exporter = authorityExportFunc(func(context.Context, PolicyInput, PolicyDecision) { change() })
				} else {
					cfg.Auditor = authorityAuditFunc(func(context.Context, PolicyInput, PolicyDecision) error {
						change()
						if boundary == "failed_audit" {
							return errors.New("synthetic required audit failure")
						}
						return nil
					})
				}
				engine = New(cfg)
				if authority == "sql_generation" {
					if _, _, err := engine.ApplyPolicyOverlaySnapshot(callbackAuthoritySnapshot(t, 1)); err != nil {
						t.Fatal(err)
					}
				}
				before := engine.Revision()
				got := engine.Decide(t.Context(), PolicyInput{Stage: StageToolCall, TenantID: "a", AgentID: "agent", Connector: "files", Tool: "write"})
				if before == engine.Revision() || calls != 1 {
					t.Fatalf("callback was not evaluated exactly once: calls=%d", calls)
				}
				if got.Effect != EffectDeny || got.PolicyRevision != before {
					t.Fatalf("callback returned stale authority or relabeled its captured revision: %+v", got)
				}
				if boundary == "failed_audit" {
					if !got.AuditFailed {
						t.Fatal("late revision veto erased the required-audit failure")
					}
				} else if got.ReasonCode != "policy_revision_changed" {
					t.Fatalf("late revision change was not reported: %+v", got)
				}
			})
		}
	}
}

func callbackAuthoritySnapshot(t *testing.T, generation int64) *models.PolicyOverlaySnapshot {
	t.Helper()
	snapshot := &models.PolicyOverlaySnapshot{Grants: []*models.PolicyGrant{}, MandatoryHITLRules: []*models.MandatoryHITLRule{}}
	content, err := models.PolicyOverlayContentFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := models.PolicyOverlayContentDigest(content)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Head = &models.PolicyPublicationHead{
		LineageID: "01010101-0101-4101-8101-010101010101", PublicationID: uuid.NewString(), Generation: generation,
		ContentDigest: digest, RowsFingerprint: models.PolicyOverlaySnapshotFingerprint(snapshot), CommittedAt: time.Unix(1000+generation, 0).UTC(),
	}
	return snapshot
}
