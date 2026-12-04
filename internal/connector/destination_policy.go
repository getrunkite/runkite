package connector

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	ErrDestinationPolicy = errors.New("connector destination policy is invalid")
	ErrDestinationDenied = errors.New("connector destination is not permitted")
)

// DestinationPolicy is an operator-owned, opt-in MCP and OAuth destination
// contract. It does not constrain worker networking or global Vault clients.
type DestinationPolicy struct {
	Name                string   `json:"name" yaml:"name"`
	Revision            string   `json:"revision" yaml:"revision"`
	Schemes             []string `json:"schemes,omitempty" yaml:"schemes,omitempty"`
	AllowedHosts        []string `json:"allowed_hosts" yaml:"allowed_hosts"`
	AllowedPorts        []int    `json:"allowed_ports" yaml:"allowed_ports"`
	AllowedPrivateCIDRs []string `json:"allowed_private_cidrs,omitempty" yaml:"allowed_private_cidrs,omitempty"`
	ProxyMode           string   `json:"proxy_mode,omitempty" yaml:"proxy_mode,omitempty"`
}

var destinationPolicyFields = []string{"name", "revision", "schemes", "allowed_hosts", "allowed_ports", "allowed_private_cidrs", "proxy_mode"}

// Reject misspelled policy fields and duplicate keys rather than silently
// turning a requested restriction into the zero value of another option.
func (p *DestinationPolicy) UnmarshalJSON(raw []byte) error {
	if len(raw) > 32768 {
		return ErrDestinationPolicy
	}
	fields, err := strictRPCObject(raw, destinationPolicyFields)
	if err != nil {
		return ErrDestinationPolicy
	}
	for name := range fields {
		if !slices.Contains(destinationPolicyFields, name) {
			return ErrDestinationPolicy
		}
	}
	type plain DestinationPolicy
	var value plain
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&value) != nil {
		return ErrDestinationPolicy
	}
	if _, err := decoder.Token(); err != io.EOF {
		return ErrDestinationPolicy
	}
	*p = DestinationPolicy(value)
	return nil
}

func (p *DestinationPolicy) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content)%2 != 0 || len(node.Content) > 2*len(destinationPolicyFields) {
		return ErrDestinationPolicy
	}
	seen := map[string]bool{}
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" || seen[key.Value] || !slices.Contains(destinationPolicyFields, key.Value) {
			return ErrDestinationPolicy
		}
		seen[key.Value] = true
		if value.Tag == "!!null" {
			continue
		}
		if key.Value == "name" || key.Value == "revision" || key.Value == "proxy_mode" {
			if value.Kind != yaml.ScalarNode || value.Tag != "!!str" {
				return ErrDestinationPolicy
			}
		} else {
			if value.Kind != yaml.SequenceNode || len(value.Content) > 64 {
				return ErrDestinationPolicy
			}
			tag := "!!str"
			if key.Value == "allowed_ports" {
				tag = "!!int"
			}
			for _, item := range value.Content {
				if item.Kind != yaml.ScalarNode || item.Tag != tag {
					return ErrDestinationPolicy
				}
			}
		}
	}
	type plain DestinationPolicy
	var value plain
	if node.Decode(&value) != nil {
		return ErrDestinationPolicy
	}
	*p = DestinationPolicy(value)
	return nil
}

func cloneDestinationPolicy(p *DestinationPolicy) *DestinationPolicy {
	if p == nil {
		return nil
	}
	value := *p
	value.Schemes = append([]string(nil), p.Schemes...)
	value.AllowedHosts = append([]string(nil), p.AllowedHosts...)
	value.AllowedPorts = append([]int(nil), p.AllowedPorts...)
	value.AllowedPrivateCIDRs = append([]string(nil), p.AllowedPrivateCIDRs...)
	return &value
}

type compiledDestinationPolicy struct {
	value    DestinationPolicy
	identity string
	private  []netip.Prefix
}

func destinationPolicyIdentity(p *DestinationPolicy) (string, error) {
	if p == nil {
		return "", nil
	}
	compiled, err := compileDestinationPolicy(p)
	if err != nil {
		return "", err
	}
	return compiled.identity, nil
}

func compileDestinationPolicy(p *DestinationPolicy) (*compiledDestinationPolicy, error) {
	if p == nil {
		return nil, ErrDestinationPolicy
	}
	value := cloneDestinationPolicy(p)
	if !destinationLabel(value.Name) || !destinationLabel(value.Revision) || len(value.Schemes) > 2 || len(value.AllowedHosts) == 0 || len(value.AllowedHosts) > 64 || len(value.AllowedPorts) == 0 || len(value.AllowedPorts) > 64 || len(value.AllowedPrivateCIDRs) > 64 {
		return nil, ErrDestinationPolicy
	}
	if len(value.Schemes) == 0 {
		value.Schemes = []string{"https"}
	}
	for _, scheme := range value.Schemes {
		if scheme != "https" && scheme != "http" {
			return nil, ErrDestinationPolicy
		}
	}
	if value.ProxyMode == "" {
		value.ProxyMode = "direct"
	}
	if value.ProxyMode != "direct" {
		return nil, ErrDestinationPolicy
	}
	for i, host := range value.AllowedHosts {
		canonical, err := canonicalDestinationHost(host)
		if err != nil {
			return nil, ErrDestinationPolicy
		}
		value.AllowedHosts[i] = canonical
	}
	for _, port := range value.AllowedPorts {
		if port < 1 || port > 65535 {
			return nil, ErrDestinationPolicy
		}
	}
	var private []netip.Prefix
	for i, raw := range value.AllowedPrivateCIDRs {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || prefix.Addr().Zone() != "" || prefix.Addr().Is4In6() {
			return nil, ErrDestinationPolicy
		}
		prefix = prefix.Masked()
		allowed := false
		for _, base := range destinationPrivateRanges {
			if prefix.Bits() >= base.Bits() && base.Contains(prefix.Addr()) {
				allowed = true
				break
			}
		}
		if !allowed {
			return nil, ErrDestinationPolicy
		}
		value.AllowedPrivateCIDRs[i] = prefix.String()
		private = append(private, prefix)
	}
	slices.Sort(value.Schemes)
	value.Schemes = slices.Compact(value.Schemes)
	slices.Sort(value.AllowedHosts)
	value.AllowedHosts = slices.Compact(value.AllowedHosts)
	slices.Sort(value.AllowedPorts)
	value.AllowedPorts = slices.Compact(value.AllowedPorts)
	slices.Sort(value.AllowedPrivateCIDRs)
	value.AllowedPrivateCIDRs = slices.Compact(value.AllowedPrivateCIDRs)
	descriptor := struct {
		Semantics string
		Policy    *DestinationPolicy
	}{"direct-pinned-destination-v1", value}
	raw, err := json.Marshal(descriptor)
	if err != nil {
		return nil, ErrDestinationPolicy
	}
	digest := sha256.Sum256(raw)
	return &compiledDestinationPolicy{value: *value, private: private, identity: "destination-v1-" + hex.EncodeToString(digest[:])}, nil
}

func destinationLabel(value string) bool {
	if len(value) == 0 || len(value) > 128 || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}

func canonicalDestinationHost(raw string) (string, error) {
	if raw == "" || len(raw) > 253 || strings.TrimSpace(raw) != raw {
		return "", ErrDestinationPolicy
	}
	if address, err := netip.ParseAddr(raw); err == nil {
		if address.Zone() != "" {
			return "", ErrDestinationPolicy
		}
		return address.Unmap().String(), nil
	}
	host := strings.ToLower(strings.TrimSuffix(raw, "."))
	if _, err := netip.ParseAddr(host); err == nil {
		return "", ErrDestinationPolicy
	}
	if strings.HasPrefix(host, "0x") && !strings.Contains(host, ".") {
		return "", ErrDestinationPolicy
	}
	labels := strings.Split(host, ".")
	lastNumeric := true
	for _, c := range labels[len(labels)-1] {
		if c < '0' || c > '9' {
			lastNumeric = false
			break
		}
	}
	if lastNumeric {
		return "", ErrDestinationPolicy
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", ErrDestinationPolicy
		}
		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
				return "", ErrDestinationPolicy
			}
		}
	}
	return host, nil
}

func (p *compiledDestinationPolicy) endpointAllowed(u *url.URL) error {
	// URL authorities require brackets around IPv6 literals. net/url can
	// otherwise interpret the final component of an unbracketed address as a port.
	if u != nil {
		if address, err := netip.ParseAddr(u.Hostname()); err == nil && address.Is6() && !strings.HasPrefix(u.Host, "[") {
			return ErrDestinationDenied
		}
	}
	if u == nil || u.Opaque != "" || u.User != nil || u.Fragment != "" || u.Host == "" || !slices.Contains(p.value.Schemes, u.Scheme) {
		return ErrDestinationDenied
	}
	host, err := canonicalDestinationHost(u.Hostname())
	if err != nil || !slices.Contains(p.value.AllowedHosts, host) {
		return ErrDestinationDenied
	}
	port, err := destinationURLPort(u)
	if err != nil || !slices.Contains(p.value.AllowedPorts, port) {
		return ErrDestinationDenied
	}
	if address, err := netip.ParseAddr(host); err == nil && !p.addressAllowed(address) {
		return ErrDestinationDenied
	}
	return nil
}

func destinationURLPort(u *url.URL) (int, error) {
	if strings.HasSuffix(u.Host, ":") {
		return 0, ErrDestinationDenied
	}
	raw := u.Port()
	if raw == "" {
		if u.Scheme == "https" {
			return 443, nil
		}
		if u.Scheme == "http" {
			return 80, nil
		}
		return 0, ErrDestinationDenied
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != raw {
		return 0, ErrDestinationDenied
	}
	return port, nil
}

// ValidateDestinationPolicy validates configured endpoints without resolving DNS.
// Runtime resolution and each request retain their own enforcement checks.
func ValidateDestinationPolicy(cfg ConnectorConfig) error {
	if cfg.DestinationPolicy == nil {
		return nil
	}
	p, err := compileDestinationPolicy(cfg.DestinationPolicy)
	if err != nil {
		return err
	}
	var endpoints []string
	if cfg.MCP != nil {
		endpoints = append(endpoints, cfg.MCP.URL)
	}
	switch cfg.Auth.Type {
	case "oauth2_client_credentials":
		endpoints = append(endpoints, cfg.Auth.TokenURL)
	case "oauth2_token_exchange":
		endpoint := cfg.Auth.TokenURL
		if endpoint == "" && cfg.Auth.Issuer != "" {
			endpoint = strings.TrimRight(cfg.Auth.Issuer, "/") + "/oauth2/token"
		}
		endpoints = append(endpoints, endpoint)
	}
	if len(endpoints) == 0 {
		return ErrDestinationPolicy
	}
	for _, endpoint := range endpoints {
		if !nonsecretTargetURL(endpoint) {
			return ErrDestinationPolicy
		}
		u, err := url.Parse(endpoint)
		if err != nil || p.endpointAllowed(u) != nil {
			return ErrDestinationPolicy
		}
	}
	return nil
}
