package connector

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func revisionDestinationPolicy() *DestinationPolicy {
	return &DestinationPolicy{Name: "production", Revision: "r1", AllowedHosts: []string{"mcp.example.test", "issuer.example.test"}, AllowedPorts: []int{443, 8443}, AllowedPrivateCIDRs: []string{"10.42.0.0/16"}}
}

func TestDestinationTargetRevisionPreservesLegacyAndBindsRules(t *testing.T) {
	base := revisionFixture()
	legacy, err := TargetRevisionForConfig(base)
	if err != nil {
		t.Fatal(err)
	}
	profiled := snapshotConnectorConfig(base)
	profiled.DestinationPolicy = revisionDestinationPolicy()
	original, err := TargetRevisionForConfig(profiled)
	if err != nil || !strings.HasPrefix(original, "target-v5-") || original == legacy {
		t.Fatalf("profile revision: %q %v", original, err)
	}
	for name, change := range map[string]func(*ConnectorConfig){
		"name":     func(c *ConnectorConfig) { c.DestinationPolicy.Name = "staging" },
		"revision": func(c *ConnectorConfig) { c.DestinationPolicy.Revision = "r2" },
		"scheme":   func(c *ConnectorConfig) { c.DestinationPolicy.Schemes = []string{"https", "http"} },
		"host": func(c *ConnectorConfig) {
			c.DestinationPolicy.AllowedHosts = append(c.DestinationPolicy.AllowedHosts, "other.example.test")
		},
		"port": func(c *ConnectorConfig) {
			c.DestinationPolicy.AllowedPorts = append(c.DestinationPolicy.AllowedPorts, 9443)
		},
		"private_range": func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"10.42.0.0/15"} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := snapshotConnectorConfig(profiled)
			change(&cfg)
			got, err := TargetRevisionForConfig(cfg)
			if err != nil || got == original {
				t.Fatalf("policy change did not bind fresh authority: %q %v", got, err)
			}
		})
	}
	equivalent := snapshotConnectorConfig(profiled)
	equivalent.DestinationPolicy.Schemes = []string{"https"}
	equivalent.DestinationPolicy.ProxyMode = "direct"
	equivalent.DestinationPolicy.AllowedHosts = []string{"ISSUER.EXAMPLE.TEST.", "mcp.example.test", "mcp.example.test"}
	equivalent.DestinationPolicy.AllowedPorts = []int{8443, 443, 443}
	if got, err := TargetRevisionForConfig(equivalent); err != nil || got != original {
		t.Fatalf("equivalent policy changed binding: %q %v", got, err)
	}
	profiled.DestinationPolicy = nil
	if got, err := TargetRevisionForConfig(profiled); err != nil || got != legacy {
		t.Fatalf("profile removal reinterpreted legacy descriptor: %q %v", got, err)
	}
}

func TestDestinationRegistryOwnsPolicyAndRejectsOldBinding(t *testing.T) {
	cfg := revisionFixture()
	cfg.DestinationPolicy = revisionDestinationPolicy()
	registry := NewRegistry(map[string]ConnectorConfig{"fixture": cfg})
	original, err := registry.TargetRevision("fixture")
	if err != nil {
		t.Fatal(err)
	}
	cfg.DestinationPolicy.Revision = "caller-owned-change"
	cfg.DestinationPolicy.AllowedHosts[0] = "caller.example.test"
	if got, err := registry.TargetRevision("fixture"); err != nil || got != original {
		t.Fatalf("caller changed registered policy: %q %v", got, err)
	}
	current, _ := registry.Get("fixture")
	bound, _, err := registry.BindMCPRequestTarget(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	current.Config.DestinationPolicy.Revision = "registered-r2"
	// Request snapshots retain their original full policy, not caller-owned slices.
	target, err := registry.requestTarget(bound, "fixture")
	if err != nil || target.config.DestinationPolicy.Revision != "r1" {
		t.Fatal("bound policy mutated after binding")
	}
	ctx := WithExpectedTargetRevision(context.Background(), original)
	if _, err := registry.ProxyMCPRequest(ctx, "fixture", nil, toolCallRequest(1, "write")); !errors.Is(err, ErrTargetRevisionChanged) {
		t.Fatalf("old configured policy remained authority: %v", err)
	}
}

func TestDestinationTargetRevisionRejectsInvalidProfile(t *testing.T) {
	cfg := revisionFixture()
	cfg.DestinationPolicy = revisionDestinationPolicy()
	cfg.DestinationPolicy.AllowedHosts = []string{"other.example.test"}
	if _, err := TargetRevisionForConfig(cfg); !errors.Is(err, ErrTargetRevisionUnavailable) {
		t.Fatalf("unbound endpoint was approved: %v", err)
	}
}
