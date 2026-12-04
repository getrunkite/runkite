package models

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestEmbeddedPendingKeyBindsPolicyRevisionAndPlan(t *testing.T) {
	expiry := time.Now().Add(time.Hour)
	row := PendingAction{TenantID: "a", AgentID: "worker", RunID: "app-operation", Connector: "bank", Tool: "write", ArgsDigest: "exact-arguments", ExpiresAt: &expiry, PolicyRevision: "policy-v1-" + strings.Repeat("a", 64), RequesterIdentity: "operator", RequiredApprovals: 1}
	key := PendingActionKey(&row)
	for name, mutate := range map[string]func(*PendingAction){
		"policy":     func(a *PendingAction) { a.PolicyRevision = "policy-v1-" + strings.Repeat("b", 64) },
		"requester":  func(a *PendingAction) { a.RequesterIdentity = "other-operator" },
		"quorum":     func(a *PendingAction) { a.RequiredApprovals = 2 },
		"separation": func(a *PendingAction) { a.ExcludeRequester = true },
	} {
		t.Run(name, func(t *testing.T) {
			other := row
			mutate(&other)
			if PendingActionKey(&other) == key {
				t.Fatal("embedded authority variations share a pending key")
			}
		})
	}
	other := row
	other.RequiredApprovals = 0
	if PendingActionKey(&other) != key {
		t.Fatal("implicit default-one plan differs")
	}
	other.RunIncarnationID, other.TargetRevision, other.ToolRevision = "app-owned", "app-owned", "app-owned"
	if PendingActionKey(&other) != key {
		t.Fatal("app-owned approvals acquired managed target/run bindings")
	}
	legacy := row
	legacy.PolicyRevision = ""
	if PendingActionKey(&legacy) == key {
		t.Fatal("new embedded binding collided with an unbound historical row")
	}
}

func TestEmbeddedHistoricalPendingKeyRemainsReadable(t *testing.T) {
	expiry := time.Now().Add(time.Hour)
	for _, plan := range []bool{false, true} {
		row := PendingAction{TenantID: "a", AgentID: "worker", RunID: "app-operation", Connector: "bank", Tool: "write", ArgsDigest: "args", ExpiresAt: &expiry, RequiredApprovals: 1}
		parts := []any{row.TenantID, row.AgentID, true, row.RunID, row.Generation, row.Connector, row.Tool, row.ArgsDigest}
		if plan {
			row.RequesterIdentity, row.RequiredApprovals, row.ExcludeRequester = "operator", 2, true
			parts = append(parts, []any{"approval-plan-v1", row.RequesterIdentity, row.RequiredApprovals, row.ExcludeRequester})
		}
		raw, _ := json.Marshal(parts)
		digest := sha256.Sum256(raw)
		if PendingActionKey(&row) != hex.EncodeToString(digest[:]) {
			t.Fatal("historical embedded key was rewritten")
		}
	}
}
