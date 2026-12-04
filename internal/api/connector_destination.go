package api

import "github.com/getrunkite/runkite/internal/connector"

// This is configuration metadata, not a health probe or fleet acknowledgement.
// Keep actual destination addresses and credential-provider details private.
type connectorDestinationInfo struct {
	Name      string `json:"name"`
	Revision  string `json:"revision"`
	ProxyMode string `json:"proxy_mode"`
	Scope     string `json:"scope"`
}

func connectorDestinationSummary(cfg connector.ConnectorConfig) *connectorDestinationInfo {
	if cfg.DestinationPolicy == nil || connector.ValidateDestinationPolicy(cfg) != nil {
		return nil
	}
	mode := cfg.DestinationPolicy.ProxyMode
	if mode == "" {
		mode = "direct"
	}
	return &connectorDestinationInfo{
		Name: cfg.DestinationPolicy.Name, Revision: cfg.DestinationPolicy.Revision,
		ProxyMode: mode, Scope: "mcp_oauth_http",
	}
}
