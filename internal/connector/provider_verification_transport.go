package connector

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// NewProviderVerificationClientFactory captures an immutable, registered HTTPS
// origin and destination policy. Each call creates a fresh direct, DNS-pinned
// client. It performs no network requests and cannot configure lifecycle clients.
func NewProviderVerificationClientFactory(address string, policy *DestinationPolicy) (func(context.Context) (*http.Client, func(), error), string, error) {
	return newProviderVerificationClientFactoryDeps(address, policy, destinationNetworkDeps{})
}

func newProviderVerificationClientFactoryDeps(address string, policy *DestinationPolicy, deps destinationNetworkDeps) (func(context.Context) (*http.Client, func(), error), string, error) {
	if policy == nil {
		return nil, "", ErrDestinationPolicy
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Host == "" || strings.HasSuffix(u.Host, ":") || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || u.RawPath != "" || u.Path != "" && u.Path != "/" || strings.ContainsAny(address, "?#") {
		return nil, "", ErrDestinationPolicy
	}
	host, err := canonicalDestinationHost(u.Hostname())
	if err != nil {
		return nil, "", ErrDestinationPolicy
	}
	port, err := destinationURLPort(u)
	if err != nil {
		return nil, "", ErrDestinationPolicy
	}
	cfg := ConnectorConfig{MCP: &MCPConfig{URL: address}, DestinationPolicy: cloneDestinationPolicy(policy)}
	if err := ValidateDestinationPolicy(cfg); err != nil {
		return nil, "", err
	}
	identity, err := destinationPolicyIdentity(cfg.DestinationPolicy)
	if err != nil {
		return nil, "", err
	}
	factory := func(ctx context.Context) (*http.Client, func(), error) {
		noop := func() {}
		if ctx == nil {
			return nil, noop, ErrDestinationPolicy
		}
		// This factory must own its transport, even when its caller is already in
		// a connector destination scope. A nested scope cannot supply a client.
		if _, nested := ctx.Value(destinationScopeKey{}).(*destinationScope); nested {
			return nil, noop, ErrDestinationPolicy
		}
		operation, cancel := context.WithTimeout(ctx, 10*time.Second)
		scoped, cleanup, err := withDestinationPolicyDeps(operation, cfg, deps)
		if err != nil {
			cancel()
			return nil, noop, err
		}
		client := destinationHTTPClient(scoped)
		guard := client.Transport.(*destinationTransport)
		// GET verification must not be replayed on a reused connection or an
		// HTTP/2 stream retry. The core separately captures a single token.
		guard.next.DisableKeepAlives = true
		guard.next.ForceAttemptHTTP2 = false
		guard.next.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		if guard.next.TLSClientConfig == nil {
			guard.next.TLSClientConfig = &tls.Config{}
		} else {
			guard.next.TLSClientConfig = guard.next.TLSClientConfig.Clone()
		}
		guard.next.TLSClientConfig.NextProtos = []string{"http/1.1"}
		guard.next.ResponseHeaderTimeout = 10 * time.Second
		client.Timeout = 10 * time.Second
		client.Transport = &providerVerificationTransport{host: host, port: port, next: guard}
		return client, func() { cancel(); cleanup() }, nil
	}
	return factory, identity, nil
}

type providerVerificationTransport struct {
	host string
	port int
	next *destinationTransport
}

func (t *providerVerificationTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil || req.URL.Scheme != "https" {
		return nil, ErrDestinationDenied
	}
	host, err := canonicalDestinationHost(req.URL.Hostname())
	if err != nil || host != t.host {
		return nil, ErrDestinationDenied
	}
	port, err := destinationURLPort(req.URL)
	if err != nil || port != t.port {
		return nil, ErrDestinationDenied
	}
	requestCtx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(t.next.operation, cancel)
	release := func() { stop(); cancel() }
	response, err := t.next.RoundTrip(req.Clone(requestCtx))
	if err != nil {
		release()
		return nil, err
	}
	if response.Body == nil {
		release()
	} else {
		response.Body = &providerVerificationBody{ReadCloser: response.Body, release: release}
	}
	return response, nil
}

// Keep the operation cancellation attached until the bounded consumer has read
// or closed the body, rather than releasing it when headers arrive.
type providerVerificationBody struct {
	io.ReadCloser
	release func()
}

func (body *providerVerificationBody) Read(p []byte) (int, error) {
	n, err := body.ReadCloser.Read(p)
	if err != nil {
		body.release()
	}
	return n, err
}

func (body *providerVerificationBody) Close() error {
	defer body.release()
	return body.ReadCloser.Close()
}
