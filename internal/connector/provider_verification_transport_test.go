package connector

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestProviderVerificationFactoryRequiresRegisteredHTTPSOrigin(t *testing.T) {
	for _, address := range []string{"", "http://mcp.test", "https://mcp.test/path", "https://mcp.test?", "https://mcp.test#", "https://mcp.test?x=1", "https://mcp.test/#x", "https://user@mcp.test", "https://mcp.test/%2f", "https://mcp.test:444", "https://other.test", "https://mcp.test:"} {
		t.Run(address, func(t *testing.T) {
			factory, identity, err := NewProviderVerificationClientFactory(address, integrationDestinationPolicy())
			if err == nil || factory != nil || identity != "" {
				t.Fatal("non-origin or unregistered destination accepted")
			}
		})
	}
	if _, _, err := NewProviderVerificationClientFactory("https://mcp.test", nil); err == nil {
		t.Fatal("missing policy accepted")
	}
	for _, address := range []string{"https://mcp.test", "https://mcp.test/", "https://MCP.test:443"} {
		factory, identity, err := NewProviderVerificationClientFactory(address, integrationDestinationPolicy())
		if err != nil || factory == nil || !strings.HasPrefix(identity, "destination-v1-") {
			t.Fatalf("registered origin rejected: %v", err)
		}
	}
}

func TestProviderVerificationFactorySnapshotsAndLimitsExactOrigin(t *testing.T) {
	var lookups atomic.Int32
	policy := integrationDestinationPolicy()
	factory, identity, err := newProviderVerificationClientFactoryDeps("https://mcp.test", policy, destinationNetworkDeps{lookup: func(context.Context, string) ([]netip.Addr, error) {
		lookups.Add(1)
		return nil, errors.New("no network in this test")
	}})
	if err != nil {
		t.Fatal(err)
	}
	policy.AllowedHosts[0] = "changed.test"
	policy.AllowedPorts[0] = 444
	client, cleanup, err := factory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	transport := client.Transport.(*providerVerificationTransport)
	if transport.next.policy.identity != identity || !destinationContainsHost(transport.next.policy, "mcp.test") || !destinationContainsPort(transport.next.policy, 443) {
		t.Fatal("caller mutated captured policy")
	}
	for _, target := range []string{"https://issuer.test/v1/auth/token/lookup-self", "https://mcp.test:444/v1/auth/token/lookup-self", "http://mcp.test/v1/auth/token/lookup-self"} {
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		if _, err := client.Transport.RoundTrip(req); !errors.Is(err, ErrDestinationDenied) {
			t.Fatalf("alternate origin accepted: %v", err)
		}
	}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://mcp.test/v1/auth/token/lookup-self", nil)
	req.Host = "issuer.test"
	if _, err := client.Transport.RoundTrip(req); !errors.Is(err, ErrDestinationDenied) || lookups.Load() != 0 {
		t.Fatal("authority substitution reached DNS")
	}
	if client.Timeout != 10*time.Second || !transport.next.next.DisableKeepAlives || transport.next.next.ForceAttemptHTTP2 || transport.next.next.Proxy != nil || transport.next.next.DialTLSContext != nil || transport.next.next.TLSNextProto == nil {
		t.Fatal("verification transport permits proxy, reuse or alternate TLS handling")
	}
	if got := transport.next.next.TLSClientConfig.NextProtos; len(got) != 1 || got[0] != "http/1.1" {
		t.Fatal("HTTP/2 negotiation was not disabled")
	}
	second, secondCleanup, err := factory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer secondCleanup()
	if second.Transport == client.Transport {
		t.Fatal("operations share a transport")
	}
	if _, _, err := factory(nil); err == nil {
		t.Fatal("nil operation context accepted")
	}
	nested := context.WithValue(t.Context(), destinationScopeKey{}, &destinationScope{identity: identity, client: client})
	if _, _, err := factory(nested); err == nil {
		t.Fatal("an inherited connector scope supplied the verification transport")
	}
}

func TestProviderVerificationHTTPSPinsDNSAndDoesNotFollowRedirect(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:31313")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:31313")
	var calls atomic.Int32
	fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.TLS == nil || r.TLS.ServerName != "mcp.test" || r.Host != "mcp.test" || r.Header.Get("X-Vault-Token") != "synthetic-test-token" {
			t.Error("TLS identity or captured token changed")
		}
		w.Header().Set("Location", "https://issuer.test/redirected")
		w.WriteHeader(http.StatusTemporaryRedirect)
	}))
	factory, _, err := newProviderVerificationClientFactoryDeps("https://mcp.test", integrationDestinationPolicy(), fixture.dependencies())
	if err != nil {
		t.Fatal(err)
	}
	client, cleanup, err := factory(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://mcp.test/v1/auth/token/lookup-self", nil)
	req.Header.Set("X-Vault-Token", "synthetic-test-token")
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if response.StatusCode != 307 || calls.Load() != 1 {
		t.Fatal("redirect followed or lookup retried")
	}
	fixture.denied.Store(true)
	if _, err := client.Do(req.Clone(t.Context())); !errors.Is(err, ErrDestinationDenied) || calls.Load() != 1 {
		t.Fatal("DNS rebinding bypassed pinned destination validation")
	}
	fixture.mu.Lock()
	defer fixture.mu.Unlock()
	if len(fixture.dials) != 1 || fixture.dials[0] != "10.24.1.2:443" {
		t.Fatal("dial did not use the approved literal IP")
	}
}

func TestProviderVerificationRejectsUnsafeDNSBeforeAnyDial(t *testing.T) {
	for _, answers := range [][]netip.Addr{
		{netip.MustParseAddr("10.24.1.2"), netip.MustParseAddr("169.254.169.254")},
		{netip.MustParseAddr("127.0.0.1")},
		{netip.MustParseAddr("10.25.1.2")},
		nil,
	} {
		var dials atomic.Int32
		factory, _, err := newProviderVerificationClientFactoryDeps("https://mcp.test", integrationDestinationPolicy(), destinationNetworkDeps{
			lookup: func(context.Context, string) ([]netip.Addr, error) { return answers, nil },
			dial: func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.New("unexpected dial")
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		client, cleanup, err := factory(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://mcp.test/v1/auth/token/lookup-self", nil)
		_, err = client.Do(req)
		cleanup()
		if !errors.Is(err, ErrDestinationDenied) || dials.Load() != 0 {
			t.Fatal("unsafe DNS response caused a connection")
		}
	}
}

func TestProviderVerificationRetainsTLSCertificateChecks(t *testing.T) {
	fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("untrusted TLS request reached application") }))
	for _, mode := range []string{"untrusted roots", "wrong server identity"} {
		t.Run(mode, func(t *testing.T) {
			deps := fixture.dependencies()
			address := "https://mcp.test"
			policy := integrationDestinationPolicy()
			if mode == "untrusted roots" {
				deps.roots = nil
			} else {
				address = "https://wrong.test"
				policy.AllowedHosts = append(policy.AllowedHosts, "wrong.test")
			}
			factory, _, err := newProviderVerificationClientFactoryDeps(address, policy, deps)
			if err != nil {
				t.Fatal(err)
			}
			client, cleanup, err := factory(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, address+"/v1/auth/token/lookup-self", nil)
			if _, err := client.Do(req); err == nil {
				t.Fatal("TLS trust failure accepted")
			}
		})
	}
}

func TestProviderVerificationCancellationAndCleanupStopDNS(t *testing.T) {
	for _, stop := range []string{"cancel", "deadline", "cleanup"} {
		t.Run(stop, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if stop == "deadline" {
				var cancelDeadline context.CancelFunc
				ctx, cancelDeadline = context.WithTimeout(ctx, 30*time.Millisecond)
				defer cancelDeadline()
			}
			entered := make(chan struct{})
			factory, _, err := newProviderVerificationClientFactoryDeps("https://mcp.test", integrationDestinationPolicy(), destinationNetworkDeps{lookup: func(ctx context.Context, _ string) ([]netip.Addr, error) {
				close(entered)
				<-ctx.Done()
				return nil, ctx.Err()
			}})
			if err != nil {
				t.Fatal(err)
			}
			client, cleanup, err := factory(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			result := make(chan error, 1)
			go func() {
				req, _ := http.NewRequestWithContext(context.WithoutCancel(ctx), http.MethodGet, "https://mcp.test/v1/auth/token/lookup-self", nil)
				_, err := client.Do(req)
				result <- err
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("DNS lookup did not begin")
			}
			switch stop {
			case "cancel":
				cancel()
			case "cleanup":
				cleanup()
			}
			select {
			case err := <-result:
				if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("cancellation lost: %v", err)
				}
			case <-time.After(time.Second):
				t.Fatal("operation leaked detached DNS work")
			}
		})
	}
}

func TestProviderVerificationCleanupStopsDetachedRequestAndBody(t *testing.T) {
	for _, phase := range []string{"headers", "body"} {
		t.Run(phase, func(t *testing.T) {
			entered := make(chan struct{})
			fixture := newIntegrationDestinationTLSFixture(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if phase == "body" {
					w.Header().Set("Content-Length", "1")
					w.WriteHeader(200)
					w.(http.Flusher).Flush()
				}
				close(entered)
				<-r.Context().Done()
			}))
			factory, _, err := newProviderVerificationClientFactoryDeps("https://mcp.test", integrationDestinationPolicy(), fixture.dependencies())
			if err != nil {
				t.Fatal(err)
			}
			client, cleanup, err := factory(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			result := make(chan error, 1)
			go func() {
				req, _ := http.NewRequestWithContext(context.WithoutCancel(t.Context()), http.MethodGet, "https://mcp.test/v1/auth/token/lookup-self", nil)
				response, err := client.Do(req)
				if err == nil {
					_, err = io.ReadAll(response.Body)
					_ = response.Body.Close()
				}
				result <- err
			}()
			select {
			case <-entered:
			case <-time.After(time.Second):
				t.Fatal("request did not reach the synthetic TLS peer")
			}
			cleanup()
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("unfinished response reported success after cleanup")
				}
			case <-time.After(time.Second):
				t.Fatal("operation cleanup did not cancel the detached HTTP request")
			}
		})
	}
}
