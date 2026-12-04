package connector

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

// The enclosing object needs its own guard: decoding a strict policy pointer
// does not stop a later duplicate null from erasing that pointer. Unrelated
// legacy extension fields retain their existing ignored-field behavior.
func (cfg *ConnectorConfig) UnmarshalJSON(raw []byte) error {
	if err := CheckDestinationPolicyEnvelopeJSON(raw); err != nil {
		return err
	}
	type plain ConnectorConfig
	value := plain(*cfg)
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*cfg = ConnectorConfig(value)
	return nil
}

// CheckDestinationPolicyEnvelopeJSON is shared with config.ConnectorEntry so
// inline definitions and referenced connector files use the same reserved
// destination namespace before ordinary typed decoding can discard fields.
func CheckDestinationPolicyEnvelopeJSON(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	fields, err := destinationEnvelopeJSONFields(raw)
	if err != nil {
		return ErrDestinationPolicy
	}
	seen := false
	for _, field := range fields {
		if destinationEnvelopeKey(field.name) {
			if field.name != "destination_policy" || seen {
				return ErrDestinationPolicy
			}
			seen = true
		}
		if strings.EqualFold(field.name, "auth") || strings.EqualFold(field.name, "mcp") {
			nested, err := destinationEnvelopeJSONFields(field.raw)
			if bytes.Equal(bytes.TrimSpace(field.raw), []byte("null")) {
				continue
			}
			if err != nil {
				return ErrDestinationPolicy
			}
			for _, item := range nested {
				if destinationEnvelopeKey(item.name) {
					return ErrDestinationPolicy
				}
			}
		}
	}
	return nil
}

type destinationEnvelopeJSONField struct {
	name string
	raw  json.RawMessage
}

func destinationEnvelopeJSONFields(raw []byte) ([]destinationEnvelopeJSONField, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, ErrDestinationPolicy
	}
	var fields []destinationEnvelopeJSONField
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, ErrDestinationPolicy
		}
		key, ok := token.(string)
		if !ok {
			return nil, ErrDestinationPolicy
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, ErrDestinationPolicy
		}
		fields = append(fields, destinationEnvelopeJSONField{key, value})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, ErrDestinationPolicy
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, ErrDestinationPolicy
	}
	return fields, nil
}

// Reserve destination-like field names, including case, separator and common
// spelling variants beginning with destination. This is intentionally not universal
// strict decoding of existing connector extension metadata.
func destinationEnvelopeKey(key string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(key))
	return strings.EqualFold(key, "destination_policy") || strings.HasPrefix(normalized, "destination")
}

func (cfg *ConnectorConfig) UnmarshalYAML(node *yaml.Node) error {
	if err := checkDestinationPolicyEnvelopeYAML(node); err != nil {
		return err
	}
	type plain ConnectorConfig
	value := plain(*cfg)
	if err := node.Decode(&value); err != nil {
		return err
	}
	*cfg = ConnectorConfig(value)
	return nil
}

func checkDestinationPolicyEnvelopeYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content)%2 != 0 {
		return ErrDestinationPolicy
	}
	seen := false
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			return ErrDestinationPolicy
		}
		if key.Tag == "!!merge" {
			if destinationInYAMLNode(value, map[*yaml.Node]bool{}) {
				return ErrDestinationPolicy
			}
			continue
		}
		if destinationEnvelopeKey(key.Value) {
			if key.Value != "destination_policy" || seen || value.Kind == yaml.AliasNode {
				return ErrDestinationPolicy
			}
			seen = true
		}
		if strings.EqualFold(key.Value, "auth") || strings.EqualFold(key.Value, "mcp") {
			if destinationInYAMLNode(value, map[*yaml.Node]bool{}) {
				return ErrDestinationPolicy
			}
		}
	}
	return nil
}

// Profiles must be written directly. Legacy aliases/merges unrelated to the
// destination namespace remain supported, while a merged policy cannot be
// silently overridden by an explicit null at the receiving mapping.
func destinationInYAMLNode(node *yaml.Node, seen map[*yaml.Node]bool) bool {
	if node == nil || seen[node] {
		return false
	}
	seen[node] = true
	if node.Kind == yaml.AliasNode {
		return destinationInYAMLNode(node.Alias, seen)
	}
	if node.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if destinationEnvelopeKey(key.Value) {
				return true
			}
			// Error mappings and extension metadata have arbitrary keys. Only
			// merge chains and connector auth/MCP structural slots can move
			// a destination field into this typed configuration surface.
			if key.Tag == "!!merge" || strings.EqualFold(key.Value, "auth") || strings.EqualFold(key.Value, "mcp") {
				if destinationInYAMLNode(value, seen) {
					return true
				}
			}
		}
	} else {
		for _, child := range node.Content {
			if destinationInYAMLNode(child, seen) {
				return true
			}
		}
	}
	return false
}
