package config

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/getrunkite/runkite/internal/connector"
)

func (entry *ConnectorEntry) UnmarshalJSON(raw []byte) error {
	if err := checkDestinationConnectorReference(raw); err != nil {
		return err
	}
	if err := connector.CheckDestinationPolicyEnvelopeJSON(raw); err != nil {
		return err
	}
	type plain ConnectorEntry
	value := plain(*entry)
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*entry = ConnectorEntry(value)
	return nil
}

// The reference selects the entire connector contract. Reject ambiguity before
// a later empty, null or alternate reference can discard a guarded file.
func checkDestinationConnectorReference(raw []byte) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil
	}
	fields, err := destinationConfigJSONFields(raw)
	if err != nil {
		return err
	}
	seen := false
	for _, field := range fields {
		normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(field.name))
		if normalized != "configref" && !strings.EqualFold(field.name, "config_ref") {
			continue
		}
		if field.name != "config_ref" || seen {
			return connector.ErrDestinationPolicy
		}
		seen = true
	}
	return nil
}

// Guard only connector definitions here. Other existing configuration fields
// keep their decoding behavior, including ignored application extensions.
func (cfg *LangGraphConfig) UnmarshalJSON(raw []byte) error {
	if err := checkDestinationConnectorDefinitions(raw); err != nil {
		return err
	}
	type plain LangGraphConfig
	value := plain(*cfg)
	if err := json.Unmarshal(raw, &value); err != nil {
		return err
	}
	*cfg = LangGraphConfig(value)
	return nil
}

func checkDestinationConnectorDefinitions(raw []byte) error {
	fields, err := destinationConfigJSONFields(raw)
	if err != nil {
		return err
	}
	seen := false
	for _, field := range fields {
		normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(field.name))
		if strings.EqualFold(field.name, "destination_policy") || strings.HasPrefix(normalized, "destination") {
			return connector.ErrDestinationPolicy
		}
		if normalized != "connectors" && !strings.EqualFold(field.name, "connectors") {
			continue
		}
		if field.name != "connectors" || seen {
			return connector.ErrDestinationPolicy
		}
		seen = true
		if bytes.Equal(bytes.TrimSpace(field.raw), []byte("null")) {
			continue
		}
		entries, err := destinationConfigJSONFields(field.raw)
		if err != nil {
			return err
		}
		names := map[string]bool{}
		for _, entry := range entries {
			if names[entry.name] {
				return connector.ErrDestinationPolicy
			}
			names[entry.name] = true
		}
	}
	return nil
}

type destinationConfigJSONField struct {
	name string
	raw  json.RawMessage
}

func destinationConfigJSONFields(raw []byte) ([]destinationConfigJSONField, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return nil, connector.ErrDestinationPolicy
	}
	var fields []destinationConfigJSONField
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, connector.ErrDestinationPolicy
		}
		name, ok := token.(string)
		if !ok {
			return nil, connector.ErrDestinationPolicy
		}
		var value json.RawMessage
		if decoder.Decode(&value) != nil {
			return nil, connector.ErrDestinationPolicy
		}
		fields = append(fields, destinationConfigJSONField{name, value})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, connector.ErrDestinationPolicy
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, connector.ErrDestinationPolicy
	}
	return fields, nil
}
