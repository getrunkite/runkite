package connector

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrNotFound is returned when a connector name is not registered.
var ErrNotFound = errors.New("connector not found")

// Registry manages connector configurations and session creation.
type Registry struct {
	connectors map[string]*Connector
	mu         sync.RWMutex
}

// Connector is a single registered external-service connector.
type Connector struct {
	Name   string
	Config ConnectorConfig
	// cached token + expiry for client_credentials (shared across requests)
	cachedToken *CachedToken
	// Only opted-in destination scopes add an identity. Empty retains the
	// historical no-policy cache contract for existing connector integrations.
	cachedDestinationTokenKey string
	tokenMu                   sync.Mutex
	// breaker guards the actual network call in oauth2_* token fetches --
	// a per-connector circuit breaker with configurable thresholds.
	// api_key/bearer never touch it -- they don't make network calls.
	breaker *CircuitBreaker
}

// CachedToken holds an active credential set with its expiry.
type CachedToken struct {
	AccessToken  string
	RefreshToken string
	ExpiresAt    time.Time
	InstanceURL  string // for Salesforce-style connectors
}

// SessionResponse is the runner-facing credential payload.
type SessionResponse struct {
	Credentials map[string]string `json:"credentials"`
	ExpiresAt   string            `json:"expires_at"`
	// SessionToken is a short-lived capability for MCP proxy calls
	// (HeaderConnectorSession). Set by the HTTP session handler for MCP
	// connectors only — not minted during run pre-warm into assignment
	// Context (those would expire in the queue).
	SessionToken string      `json:"session_token,omitempty"`
	MCP          *MCPSession `json:"mcp,omitempty"`
}

// MCPSession describes a ready-to-use MCP connection.
type MCPSession struct {
	// URL is a path relative to the control plane's own HTTP base
	// (which the runner already knows -- RUNKITE_HTTP_URL/--http-address),
	// NOT the connector's raw downstream MCP server URL. It points at
	// this control plane's own MCP proxy (mcpproxy.go), which forwards
	// requests to the real server while actually enforcing the tool
	// allow/deny filter (tools/call is gated, tools/list is filtered) --
	// see mcpproxy.go's doc comment for why a proxy is what makes that
	// enforcement real instead of advisory. Was the raw downstream URL
	// before this existed; every caller of this field needed no changes
	// since it was already treated as an opaque endpoint to connect to.
	URL string `json:"url"`
	// Tools is a best-effort preview of what tools/list through URL
	// will return, computed WITHOUT calling the downstream server (see
	// allowedToolsForConfig's comment for why this can't represent a
	// deny-only filter correctly) -- an agent that needs the accurate,
	// fully-filtered list should call tools/list through URL itself
	// rather than relying on this field alone.
	Tools []string `json:"tools,omitempty"`
}

// NewRegistry creates a Registry from a map of connector configs.
// Environment variables in auth fields are expanded at registration time.
func NewRegistry(configs map[string]ConnectorConfig) *Registry {
	r := &Registry{connectors: make(map[string]*Connector, len(configs))}
	for name, cfg := range configs {
		cfg = snapshotConnectorConfig(cfg)
		expandAuthConfig(&cfg.Auth)
		r.connectors[name] = &Connector{Name: name, Config: cfg, breaker: NewCircuitBreaker(cfg.CircuitBreaker)}
	}
	return r
}

// Get returns a connector by name or ErrNotFound.
func (r *Registry) Get(name string) (*Connector, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.connectors[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return c, nil
}

// List returns registered connector names in sorted order.
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.connectors))
	for name := range r.connectors {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// GetSession performs the auth flow for a connector and returns ready-to-use credentials.
func (r *Registry) GetSession(ctx context.Context, name string, userCtx map[string]interface{}) (*SessionResponse, error) {
	c, err := r.Get(name)
	if err != nil {
		return nil, err
	}
	cfg := snapshotConnectorConfig(c.Config)
	ctx, releaseDestination, err := withDestinationPolicy(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer releaseDestination()

	if cfg.Auth.Type == "vault_database" {
		if cfg.MCP == nil || cfg.Auth.CredentialBinding == "" || cfg.Auth.CredentialBindingRevision == "" {
			return nil, ErrDatabaseCredentialsUnavailable
		}
		if _, err := mcpAuthorization(ctx, c, cfg, nil, "tools/list"); err != nil {
			return nil, err
		}
		return &SessionResponse{ExpiresAt: time.Now().Add(ConnectorSessionTTL).UTC().Format(time.RFC3339), MCP: &MCPSession{URL: "/internal/connectors/" + name + "/mcp", Tools: allowedToolsForConfig(cfg)}}, nil
	}
	token, err := c.getTokenForAuth(ctx, userCtx, true, cfg.Auth)
	if err != nil {
		return nil, fmt.Errorf("connector %s: %w", name, err)
	}

	resp := &SessionResponse{
		ExpiresAt: token.ExpiresAt.Format(time.RFC3339),
	}

	// Raw downstream credentials are ONLY included for connectors with no
	// MCP endpoint configured. Found on review: handing out both the proxy path AND the raw access_token
	// defeated the whole point of the proxy -- a misbehaving or
	// compromised agent could just take this token and call the
	// downstream server directly with it, bypassing tool allow/deny
	// enforcement entirely, regardless of how well the proxy itself
	// enforced the filter. Once MCP is configured, the proxy (mcpproxy.go)
	// injects this same credential server-side, so the runner has no
	// legitimate use for it -- handing it out anyway is a pure liability.
	if cfg.MCP == nil {
		resp.Credentials = map[string]string{
			"access_token": token.AccessToken,
		}
		if token.InstanceURL != "" {
			resp.Credentials["instance_url"] = token.InstanceURL
		}
		if token.RefreshToken != "" {
			resp.Credentials["refresh_token"] = token.RefreshToken
		}
	}

	// Attach MCP info if configured. URL points at this control plane's
	// own MCP proxy, not c.Config.MCP.URL directly -- see MCPSession.URL's
	// doc comment for why.
	if cfg.MCP != nil {
		resp.MCP = &MCPSession{URL: "/internal/connectors/" + name + "/mcp"}
		if cfg.Tools != nil {
			resp.MCP.Tools = allowedToolsForConfig(cfg)
		}
	}

	return resp, nil
}

// BreakerState reports a connector's circuit breaker state ("closed",
// "open", "half_open"), for status/debugging endpoints. Returns "" for an
// unknown connector name.
func (r *Registry) BreakerState(name string) string {
	r.mu.RLock()
	c, ok := r.connectors[name]
	r.mu.RUnlock()
	if !ok {
		return ""
	}
	return c.breaker.State()
}

// IsToolAllowed checks if a specific tool is permitted for a connector.
func (r *Registry) IsToolAllowed(name string, tool string) bool {
	r.mu.RLock()
	c, ok := r.connectors[name]
	r.mu.RUnlock()
	if !ok {
		return false
	}
	return isAllowed(c.Config.Tools, tool)
}

// getTokenForAuth materializes only its request-local auth configuration.
// A proxy call already owns the connector breaker admission until its MCP
// request completes. Nested OAuth admission would reject that same half-open
// probe, and nested success would release it before the MCP request finished.
// Standalone GetSession calls continue to manage their own OAuth admission.
func (c *Connector) getTokenForAuth(ctx context.Context, userCtx map[string]interface{}, manageBreaker bool, auth AuthConfig) (*CachedToken, error) {
	if err := ValidateTokenExchangeConfig(auth); err != nil {
		return nil, err
	}
	var constrainedSubject string
	if auth.TokenExchange != nil {
		var err error
		constrainedSubject, err = constrainedSubjectToken(ctx, userCtx)
		if err != nil {
			return nil, err
		}
		if auth.SecretRef != "" {
			if auth.ClientSecret != "" {
				return nil, errExchangeContract
			}
			value, err := resolveExchangeSecret(ctx, auth.SecretRef, auth.AllowInsecureLoopback)
			if err != nil {
				return nil, errExchangeContract
			}
			if value == "" || len(value) > 16384 || strings.ContainsAny(value, "\r\n\x00") {
				return nil, errExchangeContract
			}
			auth.ClientSecret = value
			auth.SecretRef = ""
		}
	}
	if err := materializeAuthSecret(ctx, &auth); err != nil {
		return nil, err
	}

	switch auth.Type {
	case "api_key":
		return &CachedToken{
			AccessToken: auth.APIKey,
			ExpiresAt:   time.Now().Add(StaticCredentialSessionTTL),
		}, nil

	case "bearer":
		return &CachedToken{
			AccessToken: auth.BearerToken,
			ExpiresAt:   time.Now().Add(StaticCredentialSessionTTL),
		}, nil

	case "oauth2_client_credentials":
		return c.getClientCredentialsToken(ctx, auth, manageBreaker)

	case "oauth2_token_exchange":
		ssoToken, _ := userCtx["sso_token"].(string)
		if auth.TokenExchange != nil {
			ssoToken = constrainedSubject
		}
		if ssoToken == "" {
			return nil, errors.New("sso_token required for token_exchange")
		}
		// Every token_exchange call is a real network call (no cache --
		// each exchange is tied to a specific user's sso_token), so the
		// breaker guards it directly, unlike client_credentials which only
		// needs guarding on its cache-miss path (see getClientCredentialsToken).
		if manageBreaker && !c.breaker.Allow() {
			return nil, &ErrCircuitOpen{Connector: c.Name}
		}
		token, err := oauth2TokenExchange(ctx, auth, ssoToken)
		if err != nil {
			if manageBreaker {
				if destinationRequestError(err) != nil {
					c.breaker.abandonTrial()
				} else {
					c.breaker.RecordFailure()
				}
			}
			return nil, err
		}
		if manageBreaker {
			c.breaker.RecordSuccess()
		}
		return token, nil

	default:
		return nil, fmt.Errorf("unsupported auth type: %s", auth.Type)
	}
}

// getClientCredentialsToken returns a cached token or fetches a new one.
func (c *Connector) getClientCredentialsToken(ctx context.Context, auth AuthConfig, manageBreaker bool) (*CachedToken, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	// Return cached token if still valid (with 60s buffer) -- the breaker
	// only guards the network call below, not this fast path, so a
	// previously-fetched token keeps working fine even while the breaker
	// is open on a since-broken endpoint.
	cacheKey := destinationTokenCacheKey(ctx, auth)
	if c.cachedToken != nil && c.cachedDestinationTokenKey == cacheKey && time.Now().Add(60*time.Second).Before(c.cachedToken.ExpiresAt) {
		return c.cachedToken, nil
	}

	if manageBreaker && !c.breaker.Allow() {
		return nil, &ErrCircuitOpen{Connector: c.Name}
	}
	token, err := oauth2ClientCredentials(ctx, auth)
	if err != nil {
		if manageBreaker {
			if destinationRequestError(err) != nil {
				c.breaker.abandonTrial()
			} else {
				c.breaker.RecordFailure()
			}
		}
		return nil, err
	}
	if manageBreaker {
		c.breaker.RecordSuccess()
	}
	c.cachedToken = token
	c.cachedDestinationTokenKey = cacheKey
	return token, nil
}

// allowedToolsForConfig returns a best-effort preview of a connector's allowed
// tools, computed statically at session-creation time WITHOUT calling
// the downstream MCP server -- only usable for an allow-list ("only
// exactly these tools"), never for a deny-only filter ("everything
// except these"), since correctly representing the latter needs the
// downstream server's own real tool list, which this function doesn't
// have. A deny-only connector's SessionResponse.MCP.Tools is empty as a
// result -- NOT "no tools are allowed," just "this preview can't
// represent that filter shape." The proxy (mcpproxy.go's
// filterToolsListResponse) applies deny-only filters correctly, because
// it filters the real tools/list response instead of guessing.
func allowedToolsForConfig(cfg ConnectorConfig) []string {
	if cfg.Tools == nil {
		return nil
	}
	if len(cfg.Tools.Allow) > 0 {
		return cfg.Tools.Allow
	}
	return nil
}

// isAllowed checks a tool name against allow/deny filters.
func isAllowed(filter *ToolFilter, tool string) bool {
	if filter == nil {
		return true // no filter = all allowed
	}
	// Deny list takes precedence
	for _, d := range filter.Deny {
		if d == tool {
			return false
		}
	}
	// If allow list exists, tool must be in it
	if len(filter.Allow) > 0 {
		for _, a := range filter.Allow {
			if a == tool {
				return true
			}
		}
		return false
	}
	return true
}
