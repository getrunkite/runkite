package conformance

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/getrunkite/runkite/internal/models"
	"github.com/getrunkite/runkite/internal/tenant"
	"github.com/google/uuid"
)

// RunEmbeddedPendingPolicyRevision qualifies revision-bound embedded approvals
// through each SQL backend's public adapters. Legacy rows are represented only
// by test-only SQL, because new creation must never mint unbound authority.
func RunEmbeddedPendingPolicyRevision(t *testing.T, store PendingStore, mutateLegacy func(context.Context, string, string, string) error) {
	t.Helper()
	pending, ok := store.(interface {
		PendingStore
		FindOpenPendingAction(context.Context, string, string, string, int64, string, string, string, string, string, string, bool) (*models.PendingAction, error)
	})
	if !ok {
		t.Fatal("embedded pending lookup contract unavailable")
	}
	ctx := tenant.SystemContext(t.Context())
	runID := "embedded-policy-" + uuid.NewString()
	revisionA := "policy-v1-" + strings.Repeat("a", 64)
	revisionB := "policy-v1-" + strings.Repeat("b", 64)
	revisionC := "policy-v1-" + strings.Repeat("c", 64)
	expiry := time.Now().UTC().Add(time.Hour)
	makeRow := func(revision, digest string) *models.PendingAction {
		return &models.PendingAction{ID: "embedded-" + uuid.NewString(), TenantID: "embedded-tenant", AgentID: "app-agent", RunID: runID,
			Connector: "app-tool", Tool: "write", ArgsDigest: digest, ExpiresAt: &expiry,
			PolicyRevision: revision, RunIncarnationID: "untrusted-run", TargetRevision: "untrusted-target", ToolRevision: "untrusted-schema",
			RequesterIdentity: "app-user", RequiredApprovals: 1,
		}
	}
	first := makeRow(revisionA, "same-arguments")
	if err := pending.CreatePendingAction(ctx, first); err != nil {
		t.Fatal(err)
	}
	read, err := pending.GetPendingAction(ctx, first.ID)
	if err != nil || read.PolicyRevision != revisionA || first.PolicyRevision != revisionA || read.RunIncarnationID != "" || read.TargetRevision != "" || read.ToolRevision != "" {
		t.Fatalf("embedded revision was erased or acquired managed bindings: row=%+v err=%v", read, err)
	}
	duplicate := makeRow(revisionA, "same-arguments")
	if err := pending.CreatePendingAction(ctx, duplicate); err != nil || duplicate.ID != first.ID {
		t.Fatalf("same embedded policy did not deduplicate: first=%s duplicate=%s err=%v", first.ID, duplicate.ID, err)
	}
	changed := makeRow(revisionB, "same-arguments")
	if err := pending.CreatePendingAction(ctx, changed); err != nil || changed.ID == first.ID {
		t.Fatalf("changed embedded policy reused old approval: first=%s changed=%s err=%v", first.ID, changed.ID, err)
	}
	for _, row := range []*models.PendingAction{first, changed} {
		// Embedded calls ignore app-supplied managed target/schema fields while
		// retaining the plane's exact policy revision as the lookup authority.
		found, err := pending.FindOpenPendingAction(ctx, row.TenantID, row.AgentID, row.RunID, row.Generation, row.Connector, row.Tool, row.ArgsDigest, "app-target", row.PolicyRevision, "app-schema", true)
		if err != nil || found == nil || found.ID != row.ID || found.PolicyRevision != row.PolicyRevision {
			t.Fatalf("embedded lookup lost revision binding: found=%+v expected=%s err=%v", found, row.ID, err)
		}
	}
	if found, err := pending.FindOpenPendingAction(ctx, first.TenantID, first.AgentID, first.RunID, first.Generation, first.Connector, first.Tool, first.ArgsDigest, "", revisionC, "", true); err != nil || found != nil {
		t.Fatalf("unknown revision matched an existing approval: %+v err=%v", found, err)
	}
	for _, revision := range []string{"", "policy-v1-" + strings.Repeat("A", 64), "policy-v1-" + strings.Repeat("a", 63)} {
		bad := makeRow(revision, "invalid-"+uuid.NewString())
		if err := pending.CreatePendingAction(ctx, bad); err == nil {
			t.Fatal("fresh embedded action accepted absent or malformed policy authority")
		}
		if found, err := pending.FindOpenPendingAction(ctx, first.TenantID, first.AgentID, first.RunID, first.Generation, first.Connector, first.Tool, first.ArgsDigest, "", revision, "", true); err != nil || found != nil {
			t.Fatalf("malformed policy lookup returned authority: %+v err=%v", found, err)
		}
	}
	if err := pending.SetPendingActionApproved(ctx, first.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	read, err = pending.GetPendingAction(ctx, first.ID)
	if err != nil || read.Status != models.PendingStatusApproved || read.PolicyRevision != revisionA || read.ApprovalCount != 1 {
		t.Fatalf("valid embedded policy approval did not persist: %+v err=%v", read, err)
	}
	managedTarget := "target-v5-" + strings.Repeat("d", 64)
	managedTool := "tool-v1-" + strings.Repeat("e", 64)
	if consumed, err := pending.ConsumeApprovedAction(ctx, first.TenantID, first.AgentID, first.RunID, first.Generation, first.Connector, first.Tool, first.ArgsDigest, managedTarget, revisionA, managedTool); err != nil || consumed != "" {
		t.Fatalf("embedded approval crossed into managed consumption: %q err=%v", consumed, err)
	}
	for _, revision := range []string{"", "policy-v1-" + strings.Repeat("A", 64)} {
		legacy := makeRow(revisionC, "historical-"+uuid.NewString())
		if err := pending.CreatePendingAction(ctx, legacy); err != nil {
			t.Fatal(err)
		}
		legacy.PolicyRevision = revision
		if err := mutateLegacy(ctx, legacy.ID, revision, models.PendingActionKey(legacy)); err != nil {
			t.Fatal(err)
		}
		if err := pending.SetPendingActionApproved(ctx, legacy.ID, "reviewer"); err == nil {
			t.Fatal("historical unbound policy acquired new approval")
		}
		read, err := pending.GetPendingAction(ctx, legacy.ID)
		if err != nil || read.PolicyRevision != revision || read.Status != models.PendingStatusPending || read.ApprovalCount != 0 {
			t.Fatalf("rejected legacy authority changed retained evidence: %+v err=%v", read, err)
		}
		fresh := makeRow(revisionC, legacy.ArgsDigest)
		if err := pending.CreatePendingAction(ctx, fresh); err != nil || fresh.ID == legacy.ID {
			t.Fatalf("fresh revision reused historical embedded action: old=%s fresh=%s err=%v", legacy.ID, fresh.ID, err)
		}
	}
	// Managed calls keep their existing target, policy and schema tuple and
	// continue to consume exactly once. Embedded fencing must not erase it.
	managed := makeRow(revisionA, "managed-arguments")
	managed.ExpiresAt, managed.RunIncarnationID, managed.RequesterIdentity = nil, "", ""
	managed.TargetRevision, managed.ToolRevision = managedTarget, managedTool
	if err := pending.CreatePendingAction(ctx, managed); err != nil {
		t.Fatal(err)
	}
	read, err = pending.GetPendingAction(ctx, managed.ID)
	if err != nil || read.TargetRevision != managedTarget || read.PolicyRevision != revisionA || read.ToolRevision != managedTool || read.ExpiresAt != nil {
		t.Fatalf("embedded change damaged managed binding: %+v err=%v", read, err)
	}
	if err := pending.SetPendingActionApproved(ctx, managed.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{managed.ID, ""} {
		consumed, err := pending.ConsumeApprovedAction(ctx, managed.TenantID, managed.AgentID, managed.RunID, managed.Generation, managed.Connector, managed.Tool, managed.ArgsDigest, managed.TargetRevision, revisionA, managedTool)
		if err != nil || consumed != want {
			t.Fatalf("managed consume %d = %q, want %q, err=%v", i, consumed, want, err)
		}
	}
}
