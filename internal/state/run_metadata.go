package state

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// DecodeRunMetadata preserves the established decoding of ordinary metadata,
// while reading the two durable generation fences without a float64 round trip.
// Valid legacy integer strings retain their stored representation.
func DecodeRunMetadata(raw []byte) (map[string]interface{}, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var metadata map[string]interface{}
	if err := json.Unmarshal(raw, &metadata); err != nil {
		return nil, err
	}
	if metadata == nil {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		key, _ := token.(string)
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		if key != AttemptGenerationKey && key != CompletionGenerationKey {
			continue
		}
		if seen[key] {
			return nil, fmt.Errorf("duplicate run generation metadata %q", key)
		}
		seen[key] = true
		value = bytes.TrimSpace(value)
		var literal string
		quoted := len(value) > 0 && value[0] == '"'
		if quoted {
			if err := json.Unmarshal(value, &literal); err != nil {
				return nil, fmt.Errorf("invalid run generation metadata %q", key)
			}
		} else {
			literal = string(value)
		}
		generation, err := strconv.ParseInt(literal, 10, 64)
		if err != nil || generation < 0 {
			return nil, fmt.Errorf("invalid run generation metadata %q", key)
		}
		if !quoted {
			metadata[key] = generation
		}
	}
	return metadata, nil
}
