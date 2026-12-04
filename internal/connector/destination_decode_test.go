package connector

import (
	"encoding/json"
	"errors"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestDestinationEnvelopeDirectConnectorDecoding(t *testing.T) {
	for _, raw := range []string{
		`{"auth":{"type":"bearer"},"destination_policy":null,"destination_policy":null}`,
		`{"auth":{"type":"bearer"},"Destination_Policy":null}`,
		`{"auth":{"type":"bearer"},"destination_polciy":null}`,
		`{"auth":{"type":"bearer","destination_policy":null}}`,
	} {
		var cfg ConnectorConfig
		if err := json.Unmarshal([]byte(raw), &cfg); !errors.Is(err, ErrDestinationPolicy) {
			t.Fatalf("direct connector decoding lost reserved control: %v", err)
		}
	}
	var cfg ConnectorConfig
	raw := `{"auth":{"type":"bearer"},"destination_policy":null,"errors":{"destination_denied":"safe"},"x_application":{"destination_policy":"metadata"}}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DestinationPolicy != nil || cfg.Errors["destination_denied"] != "safe" {
		t.Fatal("unrelated JSON metadata semantics changed")
	}
	// A complete connector value alias resolves to one checked mapping. Policy
	// value aliases and profile-bearing merges remain rejected separately.
	rawYAML := "auth: &auth {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\nx_application: {destination_policy: metadata}\nerrors: {destination_denied: safe}\n"
	if err := yaml.Unmarshal([]byte(rawYAML), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Errors["destination_denied"] != "safe" {
		t.Fatal("unrelated YAML error mapping changed")
	}
}
