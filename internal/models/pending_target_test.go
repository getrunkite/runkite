package models

import (
	"strings"
	"testing"
	"time"
)

func TestPendingTargetRevisionValidationAndNamespace(t *testing.T) {
	a := "target-v1-" + strings.Repeat("a", 64)
	b := "target-v1-" + strings.Repeat("b", 64)
	if !ValidConnectorTargetRevision(a) || !ValidConnectorTargetRevision(b) || !ValidConnectorTargetRevision("target-v2-"+strings.Repeat("a", 64)) {
		t.Fatal("valid target revision refused")
	}
	if !ValidConnectorTargetRevision("target-v3-" + strings.Repeat("a", 64)) {
		t.Fatal("constrained delegation target must be recognized")
	}
	if !ValidConnectorTargetRevision("target-v4-" + strings.Repeat("a", 64)) {
		t.Fatal("tools-only target must be recognized")
	}
	if !ValidConnectorTargetRevision("target-v5-" + strings.Repeat("a", 64)) {
		t.Fatal("destination policy target must be recognized")
	}
	for _, value := range []string{"", "target-v1-" + strings.Repeat("A", 64), "target-v1-" + strings.Repeat("a", 63), a + "a", "target-v6-" + strings.Repeat("a", 64), "target-v1-" + strings.Repeat("g", 64)} {
		if ValidConnectorTargetRevision(value) {
			t.Fatalf("invalid target revision accepted: %q", value)
		}
	}
	row := &PendingAction{TenantID: "tenant", AgentID: "agent", RunID: "run", Generation: 1, Connector: "files", Tool: "write", ArgsDigest: "digest", RunIncarnationID: "incarnation", TargetRevision: a}
	first := PendingActionKey(row)
	row.TargetRevision = b
	if PendingActionKey(row) == first {
		t.Fatal("managed pending key merges different targets")
	}
	row.TargetRevision = "target-v4-" + strings.Repeat("a", 64)
	if PendingActionKey(row) == first {
		t.Fatal("managed pending key merges tools-only and legacy targets")
	}
	row.TargetRevision = b

	old := *row
	old.RunIncarnationID = b
	old.TargetRevision = ""
	unbound := *row
	unbound.RunIncarnationID = ""
	unbound.TargetRevision = b
	if PendingActionKey(&old) == PendingActionKey(&unbound) {
		t.Fatal("target suffix collided with historical incarnation namespace")
	}
	expiry := time.Now().Add(time.Hour)
	row.ExpiresAt = &expiry
	embedded := PendingActionKey(row)
	row.TargetRevision = a
	if PendingActionKey(row) != embedded {
		t.Fatal("embedded operation namespace changed with managed target")
	}
	row.TargetRevision = ""
	if PendingActionKey(row) != embedded {
		t.Fatal("legacy embedded operation namespace changed")
	}
}
