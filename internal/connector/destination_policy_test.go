package connector

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func destinationCoreConfig() ConnectorConfig {
	return ConnectorConfig{Auth: AuthConfig{Type: "bearer"}, MCP: &MCPConfig{URL: "https://mcp.example.test/mcp"}, DestinationPolicy: &DestinationPolicy{
		Name: "approved-services", Revision: "2026-12-04", AllowedHosts: []string{"mcp.example.test"}, AllowedPorts: []int{443},
	}}
}

func TestDestinationPolicyStrictConfiguration(t *testing.T) {
	valid := `{"name":"approved-services","revision":"one","allowed_hosts":["mcp.example.test"],"allowed_ports":[443]}`
	for _, tc := range []struct{ name, raw string }{
		{"unknown", strings.Replace(valid, `"revision":"one"`, `"revision":"one","allow_private":true`, 1)},
		{"duplicate", strings.Replace(valid, `"revision":"one"`, `"revision":"one","revision":"two"`, 1)},
		{"case", strings.Replace(valid, `"allowed_ports"`, `"Allowed_ports"`, 1)},
		{"wrongport", strings.Replace(valid, `[443]`, `["443"]`, 1)},
		{"array", `[]`}, {"scalar", `true`}, {"trailing", valid + ` {}`},
	} {
		t.Run("json/"+tc.name, func(t *testing.T) {
			var value DestinationPolicy
			if err := json.Unmarshal([]byte(tc.raw), &value); err == nil || tc.name != "trailing" && !errors.Is(err, ErrDestinationPolicy) {
				t.Fatalf("invalid policy accepted or unsafe error: %v", err)
			}
		})
	}
	for _, raw := range []string{
		"name: approved\nrevision: one\nallowed_hosts: [mcp.example.test]\nallowed_ports: [443]\nmisspelled: true\n",
		"name: approved\nrevision: one\nrevision: two\nallowed_hosts: [mcp.example.test]\nallowed_ports: [443]\n",
		"name: approved\nrevision: one\nallowed_hosts: [mcp.example.test]\nallowed_ports: ['443']\n",
		"name: 123\nrevision: one\nallowed_hosts: [mcp.example.test]\nallowed_ports: [443]\n",
		"name: approved\nrevision: one\nallowed_hosts: &hosts [mcp.example.test]\nallowed_private_cidrs: *hosts\nallowed_ports: [443]\n",
	} {
		var value DestinationPolicy
		if err := yaml.Unmarshal([]byte(raw), &value); !errors.Is(err, ErrDestinationPolicy) {
			t.Fatalf("invalid YAML accepted or unsafe error: %v", err)
		}
	}
	var parsed DestinationPolicy
	if err := json.Unmarshal([]byte(valid), &parsed); err != nil {
		t.Fatal(err)
	}
	if _, err := compileDestinationPolicy(&parsed); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte("name: approved\nrevision: one\nallowed_hosts: [mcp.example.test]\nallowed_ports: [443]\n"), &parsed); err != nil {
		t.Fatal(err)
	}
	if _, err := compileDestinationPolicy(&parsed); err != nil {
		t.Fatal(err)
	}
}

func TestDestinationPolicyRejectsInvalidContractsAndEndpoints(t *testing.T) {
	for _, change := range []func(*ConnectorConfig){
		func(c *ConnectorConfig) { c.DestinationPolicy.Name = "" },
		func(c *ConnectorConfig) { c.DestinationPolicy.Revision = "" },
		func(c *ConnectorConfig) { c.DestinationPolicy.ProxyMode = "environment" },
		func(c *ConnectorConfig) { c.DestinationPolicy.Schemes = []string{"ftp"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPorts = nil },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPorts = []int{0} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPorts = []int{65536} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"*.example.test"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"https://mcp.example.test"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"127.1"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"2130706433"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"0x7f000001"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedHosts = []string{"fe80::1%eth0"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"0.0.0.0/0"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"100.64.0.0/10"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"127.0.0.0/8"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"169.254.0.0/16"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"fe80::/10"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"fc00::/6"} },
		func(c *ConnectorConfig) { c.DestinationPolicy.AllowedPrivateCIDRs = []string{"10.0.0.0/7"} },
		func(c *ConnectorConfig) { c.MCP.URL = "http://mcp.example.test/mcp" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://mcp.example.test:0443/mcp" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://other.example.test/mcp" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://mcp.example.test:444/mcp" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://user:synthetic-value@mcp.example.test/mcp" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://mcp.example.test/mcp?token=synthetic-value" },
		func(c *ConnectorConfig) { c.MCP.URL = "https://mcp.example.test/mcp#fragment" },
		func(c *ConnectorConfig) {
			c.Auth = AuthConfig{Type: "oauth2_client_credentials", TokenURL: "https://issuer.example.test/token"}
		},
	} {
		cfg := destinationCoreConfig()
		change(&cfg)
		if err := ValidateDestinationPolicy(cfg); !errors.Is(err, ErrDestinationPolicy) {
			t.Fatalf("invalid config accepted or unsafe error: %v", err)
		}
	}
	for _, raw := range []string{"https://2001:4860:4860::8888:443/mcp", "https://[2001:4860:4860::8888%zone]/mcp", "https://[2001:4860:4860::8888]invalid/mcp"} {
		cfg := destinationCoreConfig()
		cfg.DestinationPolicy.AllowedHosts = []string{"2001:4860:4860::8888"}
		cfg.MCP.URL = raw
		if err := ValidateDestinationPolicy(cfg); !errors.Is(err, ErrDestinationPolicy) {
			t.Fatalf("ambiguous IPv6 authority accepted: %v", err)
		}
	}
	cfg := destinationCoreConfig()
	cfg.DestinationPolicy.AllowedHosts = append(cfg.DestinationPolicy.AllowedHosts, "issuer.example.test")
	cfg.Auth = AuthConfig{Type: "oauth2_token_exchange", Issuer: "https://issuer.example.test/"}
	if err := ValidateDestinationPolicy(cfg); err != nil {
		t.Fatal(err)
	}
	cfg.MCP = nil
	cfg.Auth = AuthConfig{Type: "oauth2_client_credentials", TokenURL: "https://issuer.example.test/token"}
	if err := ValidateDestinationPolicy(cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDestinationPolicyAddressBoundaries(t *testing.T) {
	cfg := destinationCoreConfig()
	cfg.DestinationPolicy.AllowedPrivateCIDRs = []string{"10.20.0.0/16", "172.18.0.0/16", "192.168.3.0/24", "fc00::/7"}
	p, err := compileDestinationPolicy(cfg.DestinationPolicy)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ip      string
		allowed bool
	}{
		{"8.8.8.8", true}, {"1.1.1.1", true}, {"2001:4860:4860::8888", true},
		{"::ffff:8.8.8.8", true}, {"10.20.5.6", true}, {"::ffff:10.20.5.6", true}, {"172.18.1.1", true}, {"192.168.3.4", true}, {"fd12:3456::1", true},
		{"10.21.5.6", false}, {"172.17.1.1", false}, {"192.168.4.4", false},
		{"0.0.0.0", false}, {"0.2.3.4", false}, {"127.0.0.1", false}, {"::1", false}, {"::", false}, {"::ffff:127.0.0.1", false},
		{"169.254.169.254", false}, {"169.254.170.2", false}, {"100.100.100.200", false}, {"100.64.0.1", false}, {"100.127.255.254", false},
		{"192.0.0.9", false}, {"192.0.2.1", false}, {"192.88.99.2", false}, {"198.18.0.1", false}, {"198.51.100.1", false}, {"203.0.113.1", false},
		{"224.0.0.1", false}, {"240.0.0.1", false}, {"255.255.255.255", false},
		{"fd00:ec2::254", false}, {"fe80::1", false}, {"ff02::1", false}, {"64:ff9b::a14:102", false}, {"64:ff9b:1::a14:102", false},
		{"2001::1", false}, {"2001:db8::1", false}, {"2002:a14:102::1", false}, {"3fff::1", false}, {"5f00::1", false}, {"100:0:0:1::1", false},
	} {
		t.Run(tc.ip, func(t *testing.T) {
			if got := p.addressAllowed(netip.MustParseAddr(tc.ip)); got != tc.allowed {
				t.Fatalf("allowed=%v want=%v", got, tc.allowed)
			}
		})
	}
	if p.addressAllowed(netip.Addr{}) || p.addressAllowed(netip.MustParseAddr("fe80::1%eth0")) {
		t.Fatal("invalid or zoned address accepted")
	}
	cfg.DestinationPolicy.AllowedPrivateCIDRs = nil
	p, err = compileDestinationPolicy(cfg.DestinationPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if p.addressAllowed(netip.MustParseAddr("10.20.1.2")) || p.addressAllowed(netip.MustParseAddr("fd12:3456::1")) {
		t.Fatal("private access became default")
	}
}

func TestDestinationPolicyScopeOwnershipAndLegacy(t *testing.T) {
	cfg := destinationCoreConfig()
	ctx, cleanup, err := withDestinationPolicy(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	client := destinationHTTPClient(ctx)
	if client == httpClient {
		t.Fatal("hardened operation shared the legacy client")
	}
	nested, nestedCleanup, err := withDestinationPolicy(ctx, cfg)
	if err != nil || destinationHTTPClient(nested) != client {
		t.Fatal("nested scope did not reuse immutable client")
	}
	nestedCleanup()
	if _, _, err := withDestinationPolicy(ctx, ConnectorConfig{}); !errors.Is(err, ErrDestinationPolicy) {
		t.Fatal("nested legacy connector inherited another destination scope")
	}
	if ctx.Err() != nil {
		t.Fatal("nested cleanup canceled outer operation")
	}
	cfg.DestinationPolicy.AllowedHosts[0] = "changed.example.test"
	scope := ctx.Value(destinationScopeKey{}).(*destinationScope)
	if !reflect.DeepEqual(scope.policy.value.AllowedHosts, []string{"mcp.example.test"}) {
		t.Fatal("caller mutation widened the published profile")
	}
	cfg = destinationCoreConfig()
	cfg.DestinationPolicy.Revision = "different"
	if _, _, err := withDestinationPolicy(ctx, cfg); !errors.Is(err, ErrDestinationPolicy) {
		t.Fatal("mixed nested contracts accepted")
	}
	legacy, done, err := withDestinationPolicy(context.Background(), ConnectorConfig{})
	if err != nil || destinationHTTPClient(legacy) != httpClient {
		t.Fatal("legacy client behavior changed")
	}
	done()
	if destinationTokenCacheKey(legacy, AuthConfig{}) != "" {
		t.Fatal("legacy cache identity changed")
	}
}

func TestDestinationPolicyLiteralEndpointsKeepPrivateExceptionsNarrow(t *testing.T) {
	cfg := destinationCoreConfig()
	cfg.MCP.URL = "https://10.20.1.2:8443/mcp"
	cfg.DestinationPolicy.AllowedHosts = []string{"10.20.1.2"}
	cfg.DestinationPolicy.AllowedPorts = []int{8443}
	cfg.DestinationPolicy.AllowedPrivateCIDRs = []string{"10.20.0.0/16"}
	if err := ValidateDestinationPolicy(cfg); err != nil {
		t.Fatalf("explicit private service rejected: %v", err)
	}
	cfg.DestinationPolicy.AllowedPrivateCIDRs = nil
	if err := ValidateDestinationPolicy(cfg); !errors.Is(err, ErrDestinationPolicy) {
		t.Fatal("private literal became permitted without an exception")
	}
	cfg.DestinationPolicy.AllowedHosts = []string{"fd00:ec2::254"}
	cfg.MCP.URL = "https://[fd00:ec2::254]:8443/mcp"
	cfg.DestinationPolicy.AllowedPrivateCIDRs = []string{"fc00::/7"}
	if err := ValidateDestinationPolicy(cfg); !errors.Is(err, ErrDestinationPolicy) {
		t.Fatal("broad ULA exception permitted metadata")
	}
	cfg.DestinationPolicy.AllowedHosts = []string{"2001:4860:4860::8888"}
	cfg.MCP.URL = "https://[2001:4860:4860::8888]:8443/mcp"
	if err := ValidateDestinationPolicy(cfg); err != nil {
		t.Fatalf("valid bracketed public IPv6 service rejected: %v", err)
	}
}
