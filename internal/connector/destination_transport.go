package connector

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const destinationConnectTimeout = 10 * time.Second

type destinationNetworkDeps struct {
	lookup         func(context.Context, string) ([]netip.Addr, error)
	dial           func(context.Context, string, string) (net.Conn, error)
	roots          *x509.CertPool
	connectTimeout time.Duration
}

type destinationScopeKey struct{}
type destinationScope struct {
	identity string
	policy   *compiledDestinationPolicy
	client   *http.Client
}

func destinationHTTPClient(ctx context.Context) *http.Client {
	if ctx != nil {
		if scope, ok := ctx.Value(destinationScopeKey{}).(*destinationScope); ok {
			return scope.client
		}
	}
	return httpClient
}

func withDestinationPolicy(ctx context.Context, cfg ConnectorConfig) (context.Context, func(), error) {
	return withDestinationPolicyDeps(ctx, cfg, destinationNetworkDeps{})
}

// Dependencies are private and supplied directly by network tests. Configuration
// cannot substitute a resolver, dialer or certificate roots.
func withDestinationPolicyDeps(ctx context.Context, cfg ConnectorConfig, deps destinationNetworkDeps) (context.Context, func(), error) {
	noop := func() {}
	if cfg.DestinationPolicy == nil {
		if ctx != nil {
			if _, present := ctx.Value(destinationScopeKey{}).(*destinationScope); present {
				return ctx, noop, ErrDestinationPolicy
			}
		}
		return ctx, noop, nil
	}
	if err := ValidateDestinationPolicy(cfg); err != nil {
		return ctx, noop, err
	}
	compiled, err := compileDestinationPolicy(cfg.DestinationPolicy)
	if err != nil {
		return ctx, noop, err
	}
	if existing, ok := ctx.Value(destinationScopeKey{}).(*destinationScope); ok {
		if existing.identity != compiled.identity {
			return ctx, noop, ErrDestinationPolicy
		}
		return ctx, noop, nil
	}
	if deps.lookup == nil {
		deps.lookup = func(ctx context.Context, host string) ([]netip.Addr, error) {
			return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		}
	}
	if deps.dial == nil {
		deps.dial = (&net.Dialer{Timeout: destinationConnectTimeout, KeepAlive: 30 * time.Second}).DialContext
	}
	if deps.connectTimeout <= 0 || deps.connectTimeout > destinationConnectTimeout {
		deps.connectTimeout = destinationConnectTimeout
	}
	operation, cancel := context.WithCancel(ctx)
	guard := &destinationTransport{policy: compiled, operation: operation, deps: deps}
	// A fresh transport isolates pools and excludes alternate TLS/proxy dial
	// hooks. Ordinary TLS derives SNI and certificate identity from the URL host.
	transport := &http.Transport{
		DialContext:       guard.dialContext,
		ForceAttemptHTTP2: true,
		MaxIdleConns:      8, MaxIdleConnsPerHost: 4,
		IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second, ExpectContinueTimeout: time.Second,
	}
	if deps.roots != nil {
		transport.TLSClientConfig = &tls.Config{RootCAs: deps.roots}
	}
	guard.next = transport
	client := &http.Client{Timeout: 30 * time.Second, Transport: guard, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	scope := &destinationScope{identity: compiled.identity, policy: compiled, client: client}
	cleanup := func() { cancel(); transport.CloseIdleConnections() }
	return context.WithValue(operation, destinationScopeKey{}, scope), cleanup, nil
}

type destinationTransport struct {
	policy    *compiledDestinationPolicy
	operation context.Context
	deps      destinationNetworkDeps
	next      *http.Transport
}

func (t *destinationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil || t.policy.endpointAllowed(req.URL) != nil {
		return nil, ErrDestinationDenied
	}
	if req.Host != "" {
		authority := &url.URL{Scheme: req.URL.Scheme, Host: req.Host}
		if t.policy.endpointAllowed(authority) != nil {
			return nil, ErrDestinationDenied
		}
		requestHost, _ := canonicalDestinationHost(req.URL.Hostname())
		host, _ := canonicalDestinationHost(authority.Hostname())
		requestPort, _ := destinationURLPort(req.URL)
		port, _ := destinationURLPort(authority)
		if host != requestHost || port != requestPort {
			return nil, ErrDestinationDenied
		}
	}
	if err := t.operation.Err(); err != nil {
		return nil, errors.Join(ErrDestinationDenied, err)
	}
	response, err := t.next.RoundTrip(req)
	if err != nil {
		if errors.Is(err, ErrDestinationDenied) {
			return nil, destinationDeniedCause(err)
		}
		return nil, safeConnectorRequestError(req.Context(), "connector destination request failed", err)
	}
	return response, nil
}

func destinationDeniedCause(err error) error {
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, cause) {
			return errors.Join(ErrDestinationDenied, cause)
		}
	}
	return ErrDestinationDenied
}

func (t *destinationTransport) dialContext(dialCtx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return nil, ErrDestinationDenied
	}
	rawHost, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		return nil, ErrDestinationDenied
	}
	host, err := canonicalDestinationHost(rawHost)
	if err != nil {
		return nil, ErrDestinationDenied
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || strconv.Itoa(port) != rawPort || !destinationContainsPort(t.policy, port) || !destinationContainsHost(t.policy, host) {
		return nil, ErrDestinationDenied
	}
	// net/http detaches dial cancellation from request cancellation. Combine its
	// context with this operation explicitly, and bound DNS plus every attempt
	// by a single deadline rather than starting a new timeout after resolution.
	ctx, cancel := context.WithTimeout(dialCtx, t.deps.connectTimeout)
	defer cancel()
	stop := context.AfterFunc(t.operation, cancel)
	defer stop()
	if deadline, ok := t.operation.Deadline(); ok {
		var deadlineCancel context.CancelFunc
		ctx, deadlineCancel = context.WithDeadline(ctx, deadline)
		defer deadlineCancel()
	}
	if t.operation.Err() != nil {
		return nil, destinationDeniedCause(t.operation.Err())
	}
	var addresses []netip.Addr
	if literal, parseErr := netip.ParseAddr(host); parseErr == nil {
		addresses = []netip.Addr{literal}
	} else {
		addresses, err = t.deps.lookup(ctx, host)
		if err != nil {
			return nil, destinationDeniedCause(err)
		}
	}
	if len(addresses) == 0 || len(addresses) > 256 {
		return nil, ErrDestinationDenied
	}
	for _, ip := range addresses {
		if !t.policy.addressAllowed(ip) {
			return nil, ErrDestinationDenied
		}
	}
	seen := map[netip.Addr]bool{}
	var lastError error
	for _, ip := range addresses {
		ip = ip.Unmap()
		if seen[ip] || network == "tcp4" && !ip.Is4() || network == "tcp6" && !ip.Is6() {
			continue
		}
		seen[ip] = true
		if ctx.Err() != nil {
			return nil, destinationDeniedCause(ctx.Err())
		}
		connection, err := t.deps.dial(ctx, network, net.JoinHostPort(ip.String(), rawPort))
		if err == nil {
			if connection == nil {
				return nil, ErrDestinationDenied
			}
			if ctx.Err() != nil || t.operation.Err() != nil {
				_ = connection.Close()
				return nil, destinationDeniedCause(errors.Join(ctx.Err(), t.operation.Err()))
			}
			return connection, nil
		}
		lastError = err
	}
	if lastError == nil {
		return nil, ErrDestinationDenied
	}
	return nil, safeConnectorRequestError(ctx, "connector destination connection failed", lastError)
}

func destinationContainsHost(p *compiledDestinationPolicy, host string) bool {
	for _, allowed := range p.value.AllowedHosts {
		if allowed == host {
			return true
		}
	}
	return false
}
func destinationContainsPort(p *compiledDestinationPolicy, port int) bool {
	for _, allowed := range p.value.AllowedPorts {
		if allowed == port {
			return true
		}
	}
	return false
}

// A token obtained through another destination contract must not silently
// become the result of a new profile. Resolved credentials never enter the key.
func destinationTokenCacheKey(ctx context.Context, auth AuthConfig) string {
	if ctx == nil {
		return ""
	}
	scope, ok := ctx.Value(destinationScopeKey{}).(*destinationScope)
	if !ok {
		return ""
	}
	endpoint := auth.TokenURL
	if endpoint == "" && auth.Type == "oauth2_token_exchange" {
		endpoint = strings.TrimRight(auth.Issuer, "/") + "/oauth2/token"
	}
	digest := sha256.New()
	for _, value := range []string{"destination-token-v1", scope.identity, auth.Type, auth.Issuer, endpoint, auth.ClientID, auth.SecretRef, auth.CredentialBinding, auth.CredentialBindingRevision} {
		destinationHashField(digest, value)
	}
	scopes := targetSet(auth.Scopes)
	destinationHashField(digest, strconv.Itoa(len(scopes)))
	for _, value := range scopes {
		destinationHashField(digest, value)
	}
	return "destination-token-v1-" + hex.EncodeToString(digest.Sum(nil))
}

func destinationHashField(digest hash.Hash, value string) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = digest.Write(size[:])
	_, _ = digest.Write([]byte(value))
}
