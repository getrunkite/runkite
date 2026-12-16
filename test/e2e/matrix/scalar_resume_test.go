package matrix

import "testing"

// A real worker process must restore the saved native interrupt from the
// plane, receive literal false through the public SDK alias and stop the
// example's synthetic action. This is deliberately a SQLite/proxy profile.
func TestTypeScriptFalseResumeAfterRestart(t *testing.T) {
	for _, backend := range backends {
		if backend.Name != "sqlite_inprocess" {
			continue
		}
		for _, runner := range runners {
			if runner.Name == "typescript-langgraphjs" {
				c := startCell(t, backend, runner)
				scenarioHITLRestartResponse(t, c, false)
				return
			}
		}
	}
	t.Fatal("required TypeScript SQLite fixture was not found")
}
