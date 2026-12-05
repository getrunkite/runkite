package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCrashRecoveryConfigurationIsStrict(t *testing.T) {
	for _, raw := range []string{
		`{"graphs":{"a":"a.py:graph"}}`,
		`{"graphs":{"a":"a.py:graph"},"crash_recovery":{}}`,
		`{"graphs":{"a":"a.py:graph"},"crash_recovery":{"a":"reclaim"}}`,
		`{"graphs":{"a":"a.py:graph"},"crash_recovery":{"a":"reconcile"}}`,
	} {
		p := filepath.Join(t.TempDir(), "langgraph.json")
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadLangGraphJSON(p); err != nil {
			t.Fatalf("valid declaration: %v", err)
		}
	}
	for _, field := range []string{
		`"crash_recovery":null`, `"crash_recovery":[]`, `"crash_recovery":"reconcile"`,
		`"crash_recovery":{"a":null}`, `"crash_recovery":{"a":false}`,
		`"crash_recovery":{"a":""}`, `"crash_recovery":{"a":"retry_safe"}`,
		`"crash_recovery":{"a":"Reconcile"}`, `"crash_recovery":{"a":" reconcile"}`,
		`"crash_recovery":{"foreign":"reconcile"}`,
		`"crash_recovery":{"a":"reconcile","\u0061":"reclaim"}`,
		`"crash_recovery":{"a":"reconcile"},"crash_recovery":{"a":"reclaim"}`,
		`"CRASH_RECOVERY":{"a":"reclaim"}`,
		`"crash_recovery":{"a":"reconcile"},"Crash_Recovery":{"a":"reclaim"}`,
		`"crash_recovery":{"a":"\ud800"}`,
	} {
		p := filepath.Join(t.TempDir(), "langgraph.json")
		raw := `{"graphs":{"a":"a.py:graph"},` + field + `}`
		if err := os.WriteFile(p, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadLangGraphJSON(p); err == nil {
			t.Fatalf("accepted invalid declaration %s", field)
		}
	}
}
