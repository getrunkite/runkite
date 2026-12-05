package models

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLegacyManifestEncodingRetainsOriginalBytes(t *testing.T) {
	manifest := RunManifest{SchemaVersion: 1, TenantID: "tenant", AgentID: "agent", RunnerKind: "python-langgraph"}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	const original = `{"schema_version":1,"captured_at":"0001-01-01T00:00:00Z","tenant_id":"tenant","agent_id":"agent","runner_kind":"python-langgraph","policy_fail_closed":false}`
	if string(raw) != original {
		t.Fatalf("legacy manifest encoding changed: %s", raw)
	}
	for _, mode := range []string{CrashRecoveryReclaim, CrashRecoveryReconcile} {
		manifest.CrashRecovery = mode
		raw, err := json.Marshal(manifest)
		if err != nil || !strings.Contains(string(raw), `"crash_recovery":"`+mode+`"`) {
			t.Fatalf("normalized policy was not captured: %s error=%v", raw, err)
		}
	}
}
