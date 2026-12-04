package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getrunkite/runkite/internal/connector"
)

const destinationConnectorJSON = `{"auth":{"type":"bearer"},"mcp":{"url":"https://mcp.example.test/tools"},"destination_policy":{"name":"payments","revision":"r1","allowed_hosts":["mcp.example.test"],"allowed_ports":[443],"allowed_private_cidrs":["10.42.0.0/16"]}}`

func TestConnectorDestinationPolicyInlineAndReference(t *testing.T) {
	dir := t.TempDir()
	var entry ConnectorEntry
	if err := json.Unmarshal([]byte(destinationConnectorJSON), &entry); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": entry}, dir)
	if err != nil || got["fixture"].DestinationPolicy == nil || got["fixture"].DestinationPolicy.Revision != "r1" {
		t.Fatalf("inline policy lost: %+v %v", got, err)
	}
	for _, item := range []struct{ name, content string }{
		{"fixture.json", destinationConnectorJSON},
		{"fixture.yaml", "auth:\n  type: bearer\nmcp:\n  url: https://mcp.example.test/tools\ndestination_policy:\n  name: payments\n  revision: r1\n  allowed_hosts: [mcp.example.test]\n  allowed_ports: [443]\n  allowed_private_cidrs: [10.42.0.0/16]\n"},
	} {
		if err := os.WriteFile(filepath.Join(dir, item.name), []byte(item.content), 0600); err != nil {
			t.Fatal(err)
		}
		loaded, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: item.name}}, dir)
		if err != nil || loaded["fixture"].DestinationPolicy == nil || loaded["fixture"].DestinationPolicy.Name != "payments" {
			t.Fatalf("reference policy lost: %+v %v", loaded, err)
		}
	}
}

func TestConnectorDestinationPolicyRejectedBeforeServing(t *testing.T) {
	for name, profile := range map[string]*connector.DestinationPolicy{
		"wrong_host":     {Name: "outbound", Revision: "r1", AllowedHosts: []string{"other.example.test"}, AllowedPorts: []int{443}},
		"metadata_range": {Name: "outbound", Revision: "r1", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443}, AllowedPrivateCIDRs: []string{"169.254.0.0/16"}},
		"broad_range":    {Name: "outbound", Revision: "r1", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443}, AllowedPrivateCIDRs: []string{"0.0.0.0/0"}},
		"implicit_proxy": {Name: "outbound", Revision: "r1", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443}, ProxyMode: "environment"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {Auth: &connector.AuthConfig{Type: "bearer"}, MCP: &connector.MCPConfig{URL: "https://mcp.example.test/tools"}, DestinationPolicy: profile}}, t.TempDir())
			if err == nil {
				t.Fatal("invalid destination contract accepted")
			}
		})
	}
}

func TestConnectorDestinationPolicyUnknownKeyIsNotSilentlyDropped(t *testing.T) {
	for _, raw := range []string{
		`{"auth":{"type":"bearer"},"destination_policy":{"name":"outbound","revision":"r1","allowed_host":["mcp.example.test"],"allowed_ports":[443]}}`,
		`{"auth":{"type":"bearer"},"destination_policy":{"name":"outbound","name":"other","revision":"r1","allowed_hosts":["mcp.example.test"],"allowed_ports":[443]}}`,
	} {
		var entry ConnectorEntry
		if err := json.Unmarshal([]byte(raw), &entry); err == nil {
			t.Fatal("malformed policy keys silently accepted")
		}
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(path, []byte("auth:\n  type: bearer\ndestination_policy:\n  name: outbound\n  revision: r1\n  allowed_host: [mcp.example.test]\n  allowed_ports: [443]\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: "bad.yaml"}}, dir); err == nil {
		t.Fatal("misspelled YAML policy field accepted")
	}
}

func TestConnectorDestinationPolicyWithConfigRefIsNotIgnored(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ref.yaml"), []byte("auth:\n  type: bearer\nmcp:\n  url: https://mcp.example.test/tools\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: "ref.yaml", DestinationPolicy: &connector.DestinationPolicy{Name: "outbound", Revision: "r1", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443}}}}, dir)
	if err == nil {
		t.Fatal("inline destination restriction was silently ignored by config_ref")
	}
}

func loadDestinationLangGraphFixture(t *testing.T, raw string) (*LangGraphConfig, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "langgraph.json")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	return LoadLangGraphJSON(path)
}

func TestConnectorDestinationEnvelopeCannotErasePolicy(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate_to_null":    strings.TrimSuffix(destinationConnectorJSON, "}") + `,"destination_policy":null}`,
		"unicode_fold_erasure": strings.TrimSuffix(destinationConnectorJSON, "}") + `,"de\u017ftination_policy":null}`,
		"duplicate_from_null":  strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"destination_policy":null,"destination_policy":`, 1),
		"case_variant":         strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"Destination_Policy":`, 1),
		"camel_case":           strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"destinationPolicy":`, 1),
		"misspelled":           strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"destination_polciy":`, 1),
		"misplaced_in_mcp":     strings.Replace(destinationConnectorJSON, `"mcp":{"url":`, `"mcp":{"destination_policy":null,"url":`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loadDestinationLangGraphFixture(t, `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":`+body+`}}`)
			if err == nil {
				t.Fatal("ambiguous destination policy was accepted by the actual langgraph loader")
			}
		})
	}
}

func TestConnectorDestinationDefinitionsCannotBeShadowed(t *testing.T) {
	legacy := `{"auth":{"type":"bearer"},"mcp":{"url":"https://mcp.example.test/tools"}}`
	for name, raw := range map[string]string{
		"duplicate_connector":        `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":` + destinationConnectorJSON + `,"fixture":` + legacy + `}}`,
		"unicode_connectors_erasure": `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":` + destinationConnectorJSON + `},"connector\u017f":null}`,
		"duplicate_legacy_connector": `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":` + legacy + `,"fixture":null}}`,
		"duplicate_connectors_field": `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":` + destinationConnectorJSON + `},"connectors":{}}`,
		"case_connectors_field":      `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":` + destinationConnectorJSON + `},"Connectors":{}}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := loadDestinationLangGraphFixture(t, raw); err == nil {
				t.Fatal("duplicate connector definition silently replaced a destination restriction")
			}
		})
	}
}

func TestConnectorDestinationReferenceEnvelopeRejectsAmbiguity(t *testing.T) {
	policyYAML := "name: payments\nrevision: r1\nallowed_hosts: [mcp.example.test]\nallowed_ports: [443]\n"
	for name, raw := range map[string]string{
		"json_case.json":             strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"Destination_Policy":`, 1),
		"json_typo.json":             strings.Replace(destinationConnectorJSON, `"destination_policy":`, `"destination_polciy":`, 1),
		"json_duplicate.json":        strings.TrimSuffix(destinationConnectorJSON, "}") + `,"destination_policy":null}`,
		"yaml_case.yaml":             "auth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\nDestination_Policy:\n  " + strings.ReplaceAll(policyYAML, "\n", "\n  "),
		"yaml_typo.yaml":             "auth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\ndestination_polciy:\n  " + strings.ReplaceAll(policyYAML, "\n", "\n  "),
		"yaml_merged_erase.yaml":     "base: &base\n  destination_policy:\n    " + strings.ReplaceAll(policyYAML, "\n", "\n    ") + "\nauth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\n<<: *base\ndestination_policy: null\n",
		"yaml_policy_alias.yaml":     "profile_template: &profile\n  " + strings.ReplaceAll(policyYAML, "\n", "\n  ") + "\nauth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\ndestination_policy: *profile\n",
		"yaml_transitive_merge.yaml": "restriction: &restriction\n  destination_policy:\n    " + strings.ReplaceAll(policyYAML, "\n", "\n    ") + "\nbase: &base\n  <<: *restriction\n<<: *base\nauth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\ndestination_policy: null\n",
		"yaml_merge_cycle.yaml":      "base: &base\n  <<: *base\n<<: *base\nauth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: name}}, dir); err == nil {
				t.Fatal("reference parser silently discarded a destination restriction")
			}
		})
	}
}

func TestConnectorDestinationEnvelopePreservesUnrelatedLegacyExtensions(t *testing.T) {
	body := strings.TrimSuffix(destinationConnectorJSON, "}") + `,"x_application":{"arbitrary":"metadata"},"desktop_ui":true,"destroy_after":123}`
	loaded, err := loadDestinationLangGraphFixture(t, `{"graphs":{"fixture":"agent.py:agent"},"desktop_ui":true,"destroy_after":123,"x_application":{"arbitrary":"metadata"},"connectors":{"fixture":`+body+`}}`)
	if err != nil {
		t.Fatal(err)
	}
	configs, err := LoadConnectorConfigs(loaded.Connectors, t.TempDir())
	if err != nil || configs["fixture"].DestinationPolicy == nil {
		t.Fatalf("unrelated extension compatibility changed: %v", err)
	}
	// A single explicit null remains the documented absence of this opt-in.
	body = `{"auth":{"type":"bearer"},"destination_policy":null,"x_application":true}`
	loaded, err = loadDestinationLangGraphFixture(t, `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":`+body+`}}`)
	if err != nil {
		t.Fatal(err)
	}
	configs, err = LoadConnectorConfigs(loaded.Connectors, t.TempDir())
	if err != nil || configs["fixture"].DestinationPolicy != nil {
		t.Fatalf("single explicit null stopped being absent: %v", err)
	}
	dir := t.TempDir()
	raw := "defaults: &legacy\n  auth: {type: bearer}\n  mcp: {url: https://mcp.example.test/tools}\n  errors: {destination_denied: safe message}\n  x_application: {destination_policy: irrelevant metadata}\n<<: *legacy\nx_application: {arbitrary: metadata}\n"
	if err := os.WriteFile(filepath.Join(dir, "legacy.yaml"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	configs, err = LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: "legacy.yaml"}}, dir)
	if err != nil || configs["fixture"].MCP == nil || configs["fixture"].Errors["destination_denied"] != "safe message" {
		t.Fatalf("legacy merge unrelated to destination namespace changed: %v", err)
	}
}

func TestConnectorDestinationGlobalPolicyIsNotIgnored(t *testing.T) {
	for _, field := range []string{"destination_policy", "Destination_Policy", "destinationPolicy", "destination_polciy"} {
		raw := `{"graphs":{"fixture":"agent.py:agent"},"` + field + `":{"name":"outbound","revision":"r1","allowed_hosts":["mcp.example.test"],"allowed_ports":[443]}}`
		if _, err := loadDestinationLangGraphFixture(t, raw); err == nil {
			t.Fatal("misplaced global destination control was silently ignored")
		}
	}
}

func TestConnectorDestinationConfigReferenceCannotBeReplacedDuringDecode(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "guarded.yaml"), []byte(destinationConnectorJSON), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "legacy.yaml"), []byte("auth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"guarded.yaml", "legacy.yaml"} {
		loaded, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: ref}}, dir)
		if err != nil {
			t.Fatal(err)
		}
		if (loaded["fixture"].DestinationPolicy != nil) != (ref == "guarded.yaml") {
			t.Fatal("reference fixture did not establish its expected policy")
		}
	}
	for name, body := range map[string]string{
		"replace_with_legacy":   `{"config_ref":"guarded.yaml","config_ref":"legacy.yaml"}`,
		"replace_with_empty":    `{"config_ref":"guarded.yaml","config_ref":"","auth":{"type":"bearer"},"mcp":{"url":"https://mcp.example.test/tools"}}`,
		"replace_with_null":     `{"config_ref":"guarded.yaml","config_ref":null,"auth":{"type":"bearer"},"mcp":{"url":"https://mcp.example.test/tools"}}`,
		"replace_case_alias":    `{"config_ref":"guarded.yaml","Config_Ref":"legacy.yaml"}`,
		"ignored_camel_control": `{"config_ref":"legacy.yaml","configRef":"guarded.yaml"}`,
		"ignored_dash_control":  `{"config_ref":"legacy.yaml","config-ref":"guarded.yaml"}`,
		"single_case_alias":     `{"Config_Ref":"guarded.yaml"}`,
		"replace_from_empty":    `{"config_ref":"","config_ref":"guarded.yaml"}`,
		"replace_from_null":     `{"config_ref":null,"config_ref":"guarded.yaml"}`,
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := loadDestinationLangGraphFixture(t, `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":`+body+`}}`)
			if err == nil {
				_, err = LoadConnectorConfigs(parsed.Connectors, dir)
			}
			if err == nil {
				t.Fatal("ambiguous reference could replace or discard a policy-bearing connector file")
			}
		})
	}
	parsed, err := loadDestinationLangGraphFixture(t, `{"graphs":{"fixture":"agent.py:agent"},"connectors":{"fixture":{"config_ref":"guarded.yaml","x_application":{"arbitrary":"metadata"}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConnectorConfigs(parsed.Connectors, dir)
	if err != nil || loaded["fixture"].DestinationPolicy == nil {
		t.Fatalf("ordinary reference or extension compatibility changed: %v", err)
	}
}

func TestConnectorDestinationReferenceMustContainExactlyOneDocument(t *testing.T) {
	legacyYAML := "auth: {type: bearer}\nmcp: {url: https://mcp.example.test/tools}\n"
	legacyJSON := `{"auth":{"type":"bearer"},"mcp":{"url":"https://mcp.example.test/tools"}}`
	for name, raw := range map[string]string{
		"multi.yaml":          legacyYAML + "\n---\n" + destinationConnectorJSON,
		"multi.json":          legacyJSON + "\n---\n" + destinationConnectorJSON,
		"trailing.json":       legacyJSON + "\n" + destinationConnectorJSON,
		"empty-document.yaml": legacyYAML + "\n---\n",
		"garbage.yaml":        legacyYAML + "\n---\n[unterminated",
		"garbage.json":        legacyJSON + "\nunparsed trailing data",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: name}}, dir); err == nil {
				t.Fatal("reference loader ignored a trailing document or value")
			}
		})
	}
	for _, tc := range []struct {
		name, raw string
		policy    bool
	}{
		{"legacy.yaml", legacyYAML + "\n# trailing comment\n  \n", false},
		{"profile.json", destinationConnectorJSON + "\n# trailing YAML comment accepted by the documented YAML/JSON reader\n\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, tc.name), []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			loaded, err := LoadConnectorConfigs(map[string]ConnectorEntry{"fixture": {ConfigRef: tc.name}}, dir)
			if err != nil || (loaded["fixture"].DestinationPolicy != nil) != tc.policy {
				t.Fatalf("trailing comments/whitespace changed an ordinary single document: %v", err)
			}
		})
	}
}
