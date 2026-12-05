package api

import (
	"testing"

	"github.com/getrunkite/runkite/internal/models"
)

func mustBuildRunManifest(t *testing.T, in runManifestInput) models.RunManifest {
	t.Helper()
	m, err := buildRunManifest(in)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBuildRunManifestCrashRecovery(t *testing.T) {
	for _, mode := range []string{models.CrashRecoveryReclaim, models.CrashRecoveryReconcile} {
		m, err := buildRunManifest(runManifestInput{agent: &models.Agent{Metadata: map[string]interface{}{"crash_recovery": mode}}})
		if err != nil || m.CrashRecovery != mode {
			t.Fatalf("mode %q: %+v %v", mode, m, err)
		}
	}
	m, err := buildRunManifest(runManifestInput{})
	if err != nil || m.CrashRecovery != models.CrashRecoveryReclaim {
		t.Fatal(m, err)
	}
	for _, value := range []interface{}{nil, "", true, "retry_safe", map[string]interface{}{"mode": "reconcile"}} {
		if _, err := buildRunManifest(runManifestInput{agent: &models.Agent{Metadata: map[string]interface{}{"crash_recovery": value}}}); err == nil {
			t.Fatalf("accepted malformed recovery %T", value)
		}
	}
}
