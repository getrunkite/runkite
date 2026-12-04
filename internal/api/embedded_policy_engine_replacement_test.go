package api

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/policy"
)

func TestEmbeddedApprovalRejectsRetiredEngineWithSamePolicyRevision(t *testing.T) {
	fixture := newEmbeddedPolicyFixture(t, nil)
	config := policy.Config{
		ForceEnable: true, DefaultEffect: policy.EffectAllow, AuditRequired: true,
		MandatoryHITL: []policy.MandatoryHITLRule{{ID: "initial-review", TenantID: "default", AgentID: "agent", Connector: "files", Tools: []string{"write"}}},
	}
	replacementConfig := config
	replacementConfig.Auditor = embeddedPolicyAuditFunc(func(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
		return errors.New("replacement required auditor unavailable")
	})
	replacement := policy.New(replacementConfig)
	// Auditor attachment and availability are not part of the content revision.
	// Verify that the replacement really refuses authority before the race.
	probe := replacement.Decide(t.Context(), policy.PolicyInput{Stage: policy.StageToolCall, TenantID: "default", AgentID: "agent", Connector: "files", Tool: "write"})
	if !probe.AuditFailed || probe.Effect != policy.EffectDeny {
		t.Fatal("replacement fixture did not enforce required audit persistence")
	}
	armed := false
	config.Auditor = embeddedPolicyAuditFunc(func(context.Context, policy.PolicyInput, policy.PolicyDecision) error {
		if armed {
			armed = false
			fixture.server.SetPolicyEngine(replacement)
		}
		return nil
	})
	original := policy.New(config)
	if original.Revision() != replacement.Revision() {
		t.Fatal("fixture must replace provider wiring without changing policy content")
	}
	fixture.engine = original
	fixture.server.SetPolicyEngine(original)
	id := fixture.hold(t)
	armed = true
	response := fixture.request(t, http.MethodPost, "/admin-api/pending-actions/"+id+"/approve", "fixture-admin", "")
	if response.Code != http.StatusConflict {
		t.Fatalf("retired engine issued approval after replacement: %d %s", response.Code, response.Body.String())
	}
	row := fixture.row(t, id)
	if fixture.server.activePolicyEngine() != replacement || row.ApprovalCount != 0 || row.Status != models.PendingStatusPending {
		t.Fatalf("replaced engine contributed approval authority: votes=%d status=%q", row.ApprovalCount, row.Status)
	}
}
