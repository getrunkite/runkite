package connector

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Real HTTP over a trusted TLS net.Pipe exercises the production verifier and
// guarded dial contract without external DNS, listening ports or test roots in
// operator configuration. The injected dialer records the address it was given.
type integrationDestinationTLSFixture struct {
	t             *testing.T
	roots         *x509.CertPool
	certificate   tls.Certificate
	handler       http.Handler
	denied        atomic.Bool
	deniedLookups atomic.Int32
	mu            sync.Mutex
	servers       []*http.Server
	dials         []string
	hosts         []string
	requests      int
	names         []string
}

func newIntegrationDestinationTLSFixture(t *testing.T, handler http.Handler) *integrationDestinationTLSFixture {
	t.Helper()
	previous := httpClient
	t.Cleanup(func() { httpClient = previous })
	httpClient = &http.Client{Transport: regressionRoundTripper(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("guarded fixture attempted the legacy HTTP client")
	})}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic connector fixture"},
		DNSNames: []string{"mcp.test", "issuer.test"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	fixture := &integrationDestinationTLSFixture{t: t, roots: roots, certificate: tls.Certificate{Certificate: [][]byte{raw}, PrivateKey: key, Leaf: leaf}, handler: handler}
	t.Cleanup(func() {
		fixture.mu.Lock()
		servers := append([]*http.Server(nil), fixture.servers...)
		fixture.mu.Unlock()
		for _, server := range servers {
			_ = server.Close()
		}
	})
	return fixture
}

func (f *integrationDestinationTLSFixture) dependencies() destinationNetworkDeps {
	return destinationNetworkDeps{
		roots: f.roots,
		lookup: func(ctx context.Context, _ string) ([]netip.Addr, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if f.denied.Load() {
				f.deniedLookups.Add(1)
				return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("10.24.1.2")}, nil
		},
		dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if network != "tcp" || address != "10.24.1.2:443" {
				return nil, errors.New("unexpected fixture dial address")
			}
			client, peer := net.Pipe()
			listener := &integrationDestinationListener{connection: tls.Server(peer, &tls.Config{Certificates: []tls.Certificate{f.certificate}}), closed: make(chan struct{})}
			server := &http.Server{ReadHeaderTimeout: 5 * time.Second, ErrorLog: log.New(io.Discard, "", 0), Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				f.mu.Lock()
				f.requests++
				f.hosts = append(f.hosts, r.Host)
				if r.TLS != nil {
					f.names = append(f.names, r.TLS.ServerName)
				}
				f.mu.Unlock()
				// New connections make each following DNS result relevant, including SDK
				// initialization, tool discovery and the final session cleanup request.
				w.Header().Set("Connection", "close")
				f.handler.ServeHTTP(w, r)
			})}
			f.mu.Lock()
			f.servers = append(f.servers, server)
			f.dials = append(f.dials, address)
			f.mu.Unlock()
			go func() { _ = server.Serve(listener) }()
			return client, nil
		},
	}
}

func (f *integrationDestinationTLSFixture) scope(t *testing.T, cfg ConnectorConfig) context.Context {
	t.Helper()
	ctx, cleanup, err := withDestinationPolicyDeps(t.Context(), cfg, f.dependencies())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	return ctx
}

func integrationDestinationPolicy() *DestinationPolicy {
	return &DestinationPolicy{Name: "private-fixture", Revision: "1", AllowedHosts: []string{"mcp.test", "issuer.test"}, AllowedPorts: []int{443}, AllowedPrivateCIDRs: []string{"10.24.1.0/24"}}
}

type integrationDestinationListener struct {
	connection net.Conn
	accepted   atomic.Bool
	closed     chan struct{}
	close      sync.Once
}

func (l *integrationDestinationListener) Accept() (net.Conn, error) {
	if l.accepted.CompareAndSwap(false, true) {
		return l.connection, nil
	}
	<-l.closed
	return nil, net.ErrClosed
}
func (l *integrationDestinationListener) Close() error {
	l.close.Do(func() { close(l.closed) })
	return nil
}
func (l *integrationDestinationListener) Addr() net.Addr { return l.connection.LocalAddr() }

func integrationDestinationMCPHandler(t *testing.T, mode string, calls, lists, cleanups *atomic.Int32) http.Handler {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "destination-fixture", Version: "test"}, nil)
	server.AddTool(&mcp.Tool{Name: "write", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		calls.Add(1)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "fixture result"}}}, nil
	})
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{SessionTimeout: time.Minute})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-destination-token" {
			t.Error("configured authorization missing")
			w.WriteHeader(401)
			return
		}
		if r.Method == http.MethodDelete {
			cleanups.Add(1)
			streamable.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error("fixture could not read request")
			w.WriteHeader(400)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(body, &request) != nil {
			t.Error("fixture received invalid JSON")
			w.WriteHeader(400)
			return
		}
		if request.Method == "tools/list" {
			lists.Add(1)
		}
		if mode == "streamable_http" {
			// The stateful compatibility handshake ensures guarded DELETE cleanup is
			// exercised as well as tools/list and tools/call.
			if request.Method == "server/discover" {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "error": map[string]any{"code": -32601, "message": "fixture legacy handshake"}})
				return
			}
			streamable.ServeHTTP(w, r)
			return
		}
		result := any(map[string]any{})
		switch request.Method {
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "write", "inputSchema": map[string]any{"type": "object"}}}}
		case "tools/call":
			calls.Add(1)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "fixture result"}}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
	})
}

func TestDestinationIntegrationBothMCPTransportsUseTrustedPinnedScope(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			var calls, lists, cleanups atomic.Int32
			fixture := newIntegrationDestinationTLSFixture(t, integrationDestinationMCPHandler(t, mode, &calls, &lists, &cleanups))
			cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "bearer", BearerToken: "synthetic-destination-token"}, MCP: &MCPConfig{URL: "https://mcp.test/mcp", Transport: mode, PinTools: true}}
			registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
			ctx := fixture.scope(t, cfg)
			ctx, _, err := registry.BindMCPRequestTarget(ctx, "files")
			if err != nil {
				t.Fatal(err)
			}
			ctx, revision, err := registry.BindMCPToolRevision(ctx, "files", "write", nil)
			if err != nil || revision == "" {
				t.Fatalf("guarded discovery failed: %v", err)
			}
			result, err := registry.ProxyMCPRequest(ctx, "files", nil, toolCallRequest(1, "write"))
			if err != nil || result == nil || !strings.Contains(string(result.Body), "fixture result") {
				t.Fatalf("guarded call failed: %v", err)
			}
			if calls.Load() != 1 || lists.Load() < 2 {
				t.Fatalf("dispatch/discovery count: calls=%d lists=%d", calls.Load(), lists.Load())
			}
			if mode == "streamable_http" && cleanups.Load() == 0 {
				t.Fatal("stateful SDK cleanup did not use guarded transport")
			}
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if fixture.requests == 0 || len(fixture.names) != fixture.requests {
				t.Fatal("TLS requests were not verified")
			}
			for i, name := range fixture.names {
				if name != "mcp.test" || fixture.hosts[i] != "mcp.test" {
					t.Fatal("original TLS hostname or HTTP authority changed")
				}
			}
		})
	}
}

func TestDestinationIntegrationDeniedMCPDNSHasNoCredentialBearingRequest(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			var calls, lists, cleanups atomic.Int32
			fixture := newIntegrationDestinationTLSFixture(t, integrationDestinationMCPHandler(t, mode, &calls, &lists, &cleanups))
			cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "bearer", BearerToken: "synthetic-destination-token"}, MCP: &MCPConfig{URL: "https://mcp.test/mcp", Transport: mode}}
			registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
			ctx := fixture.scope(t, cfg)
			fixture.denied.Store(true)
			connector, _ := registry.Get("files")
			connector.breaker.mu.Lock()
			connector.breaker.state = stateOpen
			connector.breaker.openedAt = time.Now().Add(-time.Hour)
			connector.breaker.mu.Unlock()
			trace := NewMCPActionTrace(func(context.Context) error { return nil })
			_, err := registry.ProxyMCPRequest(WithMCPActionTrace(ctx, trace), "files", nil, toolCallRequest(1, "write"))
			if !errors.Is(err, ErrDestinationDenied) {
				t.Fatalf("forbidden DNS was not classified: %v", err)
			}
			if !connector.breaker.Allow() {
				t.Fatal("local destination denial stranded the provider health trial")
			}
			fixture.mu.Lock()
			requests, dials := fixture.requests, len(fixture.dials)
			fixture.mu.Unlock()
			if requests != 0 || dials != 0 || calls.Load() != 0 {
				t.Fatal("forbidden MCP destination received traffic")
			}
			if mode == "json" && !trace.Snapshot().DispatchStarted {
				t.Fatal("post-boundary failure was incorrectly changed to definitely not dispatched")
			}
			for _, secret := range []string{"mcp.test", "synthetic-destination-token", "127.0.0.1"} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("destination error exposed endpoint or credential")
				}
			}
		})
	}
}

func TestDestinationIntegrationStandaloneOAuthAndCacheBoundaries(t *testing.T) {
	for _, authType := range []string{"oauth2_client_credentials", "oauth2_token_exchange"} {
		t.Run(authType, func(t *testing.T) {
			var calls atomic.Int32
			fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.TLS.ServerName != "issuer.test" {
					t.Error("token TLS hostname was replaced by a pinned IP")
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"access_token":"synthetic-destination-token","expires_in":3600,"token_type":"Bearer"}`))
			}))
			cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: authType, TokenURL: "https://issuer.test/token", ClientID: "synthetic-client", ClientSecret: "synthetic-client-material", Scopes: []string{"files.read"}}}
			registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
			user := map[string]interface{}{"sso_token": "synthetic-subject"}
			connector, _ := registry.Get("files")
			connector.breaker.mu.Lock()
			connector.breaker.state = stateOpen
			connector.breaker.openedAt = time.Now().Add(-time.Hour)
			connector.breaker.mu.Unlock()
			fixture.denied.Store(true)
			if _, err := registry.GetSession(fixture.scope(t, cfg), "files", user); !errors.Is(err, ErrDestinationDenied) {
				t.Fatalf("standalone OAuth escaped destination policy: %v", err)
			}
			if calls.Load() != 0 {
				t.Fatal("forbidden token destination received client or subject credentials")
			}
			if !connector.breaker.Allow() {
				t.Fatal("local token destination denial stranded the provider health trial")
			}
			connector.breaker.abandonTrial()
			fixture.denied.Store(false)
			first, err := registry.GetSession(fixture.scope(t, cfg), "files", user)
			if err != nil || first.Credentials["access_token"] != "synthetic-destination-token" || calls.Load() != 1 {
				t.Fatalf("permitted token request failed: calls=%d err=%v", calls.Load(), err)
			}
			if authType == "oauth2_token_exchange" {
				cfg.Auth.TokenURL = ""
				cfg.Auth.Issuer = "https://issuer.test/base/"
				connector.Config = snapshotConnectorConfig(cfg)
				if _, err := registry.GetSession(fixture.scope(t, cfg), "files", user); err != nil || calls.Load() != 2 {
					t.Fatalf("issuer-derived token endpoint bypassed guarded OAuth path: %v", err)
				}
				return
			}
			// Cached authority can be reused only within the same profile/auth target.
			if _, err := registry.GetSession(fixture.scope(t, cfg), "files", nil); err != nil || calls.Load() != 1 {
				t.Fatal("same-scope cached token was not reused")
			}
			updates := []func(*ConnectorConfig){
				func(c *ConnectorConfig) { c.DestinationPolicy.Revision = "2" },
				func(c *ConnectorConfig) { c.Auth.TokenURL = "https://issuer.test/other-token" },
				func(c *ConnectorConfig) { c.Auth.ClientID = "synthetic-new-client" },
				func(c *ConnectorConfig) { c.Auth.Scopes = []string{"files.write"} },
			}
			for i, update := range updates {
				update(&cfg)
				connector.Config = snapshotConnectorConfig(cfg)
				if _, err := registry.GetSession(fixture.scope(t, cfg), "files", nil); err != nil || calls.Load() != int32(i+2) {
					t.Fatalf("changed profile/auth target reused a prior token: calls=%d err=%v", calls.Load(), err)
				}
			}
		})
	}
}

func TestDestinationIntegrationTrustedRootsStillRejectWrongTLSHostname(t *testing.T) {
	fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("HTTP request reached a certificate with the wrong hostname")
	}))
	cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "oauth2_client_credentials", TokenURL: "https://wrong.test/token", ClientID: "synthetic-client"}}
	cfg.DestinationPolicy.AllowedHosts = []string{"wrong.test"}
	registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
	if _, err := registry.GetSession(fixture.scope(t, cfg), "files", nil); err == nil || errors.Is(err, ErrDestinationDenied) {
		t.Fatalf("wrong TLS hostname accepted or misclassified: %v", err)
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if fixture.requests != 0 || len(fixture.dials) == 0 {
		t.Fatal("TLS identity check was not reached before refusing HTTP")
	}
}

func TestDestinationIntegrationRejectsUntrustedCertificate(t *testing.T) {
	fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("HTTP request reached an untrusted certificate")
	}))
	// Keep the valid hostname and permitted private address, but do not trust
	// this fixture's self-signed CA in the production TLS verifier.
	fixture.roots = nil
	cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "oauth2_client_credentials", TokenURL: "https://issuer.test/token", ClientID: "synthetic-client"}}
	registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
	if _, err := registry.GetSession(fixture.scope(t, cfg), "files", nil); err == nil || errors.Is(err, ErrDestinationDenied) {
		t.Fatalf("untrusted certificate accepted or misclassified: %v", err)
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if fixture.requests != 0 || len(fixture.dials) == 0 {
		t.Fatal("certificate trust check was not reached before refusing HTTP")
	}
}

func TestDestinationIntegrationNoPolicyPreservesLegacyCachedToken(t *testing.T) {
	cfg := ConnectorConfig{Auth: AuthConfig{Type: "oauth2_client_credentials", TokenURL: "https://legacy.test/token"}}
	registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
	connector, _ := registry.Get("files")
	connector.cachedToken = &CachedToken{AccessToken: "synthetic-legacy-token", ExpiresAt: time.Now().Add(time.Hour)}
	connector.breaker.RecordFailure()
	connector.breaker.mu.Lock()
	connector.breaker.state = stateOpen
	connector.breaker.mu.Unlock()
	result, err := registry.GetSession(t.Context(), "files", nil)
	if err != nil || result.Credentials["access_token"] != "synthetic-legacy-token" {
		t.Fatalf("legacy cached-token behavior changed: %v", err)
	}
}

func TestDestinationIntegrationPinnedDiscoveryRechecksDestinationBeforeDispatch(t *testing.T) {
	for _, mode := range []string{"json", "streamable_http"} {
		t.Run(mode, func(t *testing.T) {
			var calls, lists, cleanups atomic.Int32
			fixture := newIntegrationDestinationTLSFixture(t, integrationDestinationMCPHandler(t, mode, &calls, &lists, &cleanups))
			cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "bearer", BearerToken: "synthetic-destination-token"}, MCP: &MCPConfig{URL: "https://mcp.test/mcp", Transport: mode, PinTools: true}}
			registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
			ctx := fixture.scope(t, cfg)
			ctx, _, err := registry.BindMCPRequestTarget(ctx, "files")
			if err != nil {
				t.Fatal(err)
			}
			ctx, _, err = registry.BindMCPToolRevision(ctx, "files", "write", nil)
			if err != nil {
				t.Fatal(err)
			}
			fixture.mu.Lock()
			before := fixture.requests
			fixture.mu.Unlock()
			fixture.denied.Store(true)
			if _, err := registry.ProxyMCPRequest(ctx, "files", nil, toolCallRequest(1, "write")); !errors.Is(err, ErrDestinationDenied) {
				t.Fatalf("pinned discovery lost destination refusal: %v", err)
			}
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if fixture.requests != before || calls.Load() != 0 {
				t.Fatal("pinned recheck contacted a forbidden destination or dispatched a tool")
			}
		})
	}
}

func TestDestinationIntegrationSessionValidatesBeforeCredentialMaterialization(t *testing.T) {
	for _, authType := range []string{"api_key", "vault_database"} {
		t.Run(authType, func(t *testing.T) {
			profile := integrationDestinationPolicy()
			profile.AllowedHosts = []string{"169.254.169.254"}
			cfg := ConnectorConfig{DestinationPolicy: profile, Auth: AuthConfig{Type: authType, SecretRef: "env:RUNKITE_UNSET_DESTINATION_FIXTURE"}, MCP: &MCPConfig{URL: "https://169.254.169.254/mcp"}}
			registry := NewRegistry(map[string]ConnectorConfig{"files": cfg})
			if _, err := registry.GetSession(t.Context(), "files", nil); destinationRequestError(err) == nil {
				t.Fatalf("destination preflight did not precede credential handling: %v", err)
			}
		})
	}
}

// The SDK's cleanup context is detached. Exercise the same adapter directly so
// this refusal assertion does not depend on cleanup scheduling or socket reuse.
func TestDestinationIntegrationDetachedCleanupRetainsGuard(t *testing.T) {
	for _, endpoint := range []string{"https://mcp.test/mcp", "http://mcp.test/mcp", "https://forbidden.test/mcp"} {
		t.Run(endpoint, func(t *testing.T) {
			fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("forbidden cleanup reached HTTP") }))
			cfg := ConnectorConfig{DestinationPolicy: integrationDestinationPolicy(), Auth: AuthConfig{Type: "bearer", BearerToken: "synthetic-destination-token"}, MCP: &MCPConfig{URL: "https://mcp.test/mcp", Transport: "streamable_http"}}
			ctx := fixture.scope(t, cfg)
			fixture.denied.Store(true)
			var observed streamableDestinationFailure
			transport := mcpAuthTransport{next: destinationHTTPClient(ctx).Transport, authorization: "Bearer synthetic-destination-token", scope: ctx, destinationFailure: &observed}
			request, err := http.NewRequestWithContext(context.Background(), http.MethodDelete, endpoint, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := transport.RoundTrip(request); !errors.Is(err, ErrDestinationDenied) || !errors.Is(observed.err(), ErrDestinationDenied) {
				t.Fatalf("detached cleanup lost destination refusal: %v", err)
			}
			fixture.mu.Lock()
			defer fixture.mu.Unlock()
			if fixture.requests != 0 || len(fixture.dials) != 0 {
				t.Fatal("detached cleanup bypassed the destination guard")
			}
		})
	}
}
