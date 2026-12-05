package api

import (
	"fmt"

	"github.com/getrunkite/runkite/internal/models"
)

func agentCrashRecovery(agent *models.Agent) (string, error) {
	if agent == nil {
		return models.CrashRecoveryReclaim, nil
	}
	value, present := agent.Metadata["crash_recovery"]
	if !present {
		return models.CrashRecoveryReclaim, nil
	}
	mode, ok := value.(string)
	if !ok || (mode != models.CrashRecoveryReclaim && mode != models.CrashRecoveryReconcile) {
		return "", fmt.Errorf("invalid registered agent crash recovery policy")
	}
	return mode, nil
}
