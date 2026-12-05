package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/getrunkite/runkite/internal/jsonvalue"
	"github.com/getrunkite/runkite/internal/models"
)

// CrashRecoveryConfig accepts only explicit supported operator declarations.
// A malformed declaration must never become the compatibility default.
type CrashRecoveryConfig map[string]string

func (c *CrashRecoveryConfig) UnmarshalJSON(data []byte) error {
	value, err := jsonvalue.DecodeUnique(data)
	if err != nil {
		return fmt.Errorf("invalid crash_recovery object")
	}
	fields, ok := value.(map[string]interface{})
	if !ok {
		return fmt.Errorf("crash_recovery must be an object")
	}
	result := make(CrashRecoveryConfig, len(fields))
	for id, raw := range fields {
		mode, ok := raw.(string)
		if !ok || (mode != models.CrashRecoveryReclaim && mode != models.CrashRecoveryReconcile) {
			return fmt.Errorf("crash_recovery mode must be reclaim or reconcile")
		}
		result[id] = mode
	}
	*c = result
	return nil
}

// Keep the existing config decoder for unrelated fields while refusing
// duplicate or case-variant declarations of this new security-sensitive key.
func validateCrashRecoverySection(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	start, err := decoder.Token()
	if err != nil || start != json.Delim('{') {
		return fmt.Errorf("configuration must be an object")
	}
	found := false
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return fmt.Errorf("invalid configuration object")
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return fmt.Errorf("invalid configuration value")
		}
		name, _ := key.(string)
		if strings.EqualFold(name, "crash_recovery") {
			if found || name != "crash_recovery" {
				return fmt.Errorf("crash_recovery must appear once with its exact field name")
			}
			found = true
		}
	}
	return nil
}
