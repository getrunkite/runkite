package connector

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDestinationDialValidatesEveryAnswerBeforeConnecting(t *testing.T) {
	for _, answers := range [][]netip.Addr{
		{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("169.254.169.254")},
		{netip.MustParseAddr("::ffff:127.0.0.1"), netip.MustParseAddr("2001:4860:4860::8888")},
		{netip.MustParseAddr("8.8.8.8"), netip.Addr{}},
		nil,
	} {
		calls := 0
		cfg := destinationCoreConfig()
		ctx, cleanup, err := withDestinationPolicyDeps(context.Background(), cfg, destinationNetworkDeps{
			lookup: func(context.Context, string) ([]netip.Addr, error) { return answers, nil },
			dial: func(context.Context, string, string) (net.Conn, error) {
				calls++
				return nil, errors.New("unexpected connection")
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		transport := destinationHTTPClient(ctx).Transport.(*destinationTransport)
		_, err = transport.dialContext(context.Background(), "tcp", "mcp.example.test:443")
		cleanup()
		if !errors.Is(err, ErrDestinationDenied) || calls != 0 {
			t.Fatalf("bad answers caused a dial: calls=%d error=%v", calls, err)
		}
	}
}

func TestDestinationDialPinsResolvedIPWithoutRebinding(t *testing.T) {
	lookups := 0
	var dialed []string
	ctx, cleanup, err := withDestinationPolicyDeps(context.Background(), destinationCoreConfig(), destinationNetworkDeps{
		lookup: func(_ context.Context, host string) ([]netip.Addr, error) {
			lookups++
			if host != "mcp.example.test" {
				t.Fatal("unexpected DNS name")
			}
			if lookups > 1 {
				return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
			}
			return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
		},
		dial: func(_ context.Context, _ string, address string) (net.Conn, error) {
			dialed = append(dialed, address)
			client, server := net.Pipe()
			_ = server.Close()
			return client, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	transport := destinationHTTPClient(ctx).Transport.(*destinationTransport)
	conn, err := transport.dialContext(context.Background(), "tcp", "mcp.example.test:443")
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	if lookups != 1 || !reflect.DeepEqual(dialed, []string{"8.8.8.8:443"}) {
		t.Fatalf("lookup/dial contract: count=%d targets=%v", lookups, dialed)
	}
	_, err = transport.dialContext(context.Background(), "tcp", "mcp.example.test:443")
	if !errors.Is(err, ErrDestinationDenied) || len(dialed) != 1 {
		t.Fatal("new connection did not recheck changed DNS answers")
	}
}

func TestDestinationResolutionUsesCapturedOperationCancellation(t *testing.T) {
	for _, kind := range []string{"cancel", "deadline", "budget"} {
		t.Run(kind, func(t *testing.T) {
			parent, cancel := context.WithCancel(context.Background())
			defer cancel()
			if kind == "deadline" {
				var deadlineCancel context.CancelFunc
				parent, deadlineCancel = context.WithTimeout(parent, 40*time.Millisecond)
				defer deadlineCancel()
			}
			entered := make(chan struct{})
			var dials atomic.Int32
			deps := destinationNetworkDeps{
				lookup: func(ctx context.Context, _ string) ([]netip.Addr, error) {
					close(entered)
					<-ctx.Done()
					return nil, ctx.Err()
				},
				dial: func(context.Context, string, string) (net.Conn, error) {
					dials.Add(1)
					return nil, errors.New("unexpected dial")
				},
			}
			if kind == "budget" {
				deps.connectTimeout = 40 * time.Millisecond
			}
			ctx, cleanup, err := withDestinationPolicyDeps(parent, destinationCoreConfig(), deps)
			if err != nil {
				t.Fatal(err)
			}
			defer cleanup()
			result := make(chan error, 1)
			go func() {
				_, err := destinationHTTPClient(ctx).Transport.(*destinationTransport).dialContext(context.WithoutCancel(ctx), "tcp", "mcp.example.test:443")
				result <- err
			}()
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("lookup did not start")
			}
			if kind == "cancel" {
				cancel()
			}
			select {
			case err := <-result:
				if !errors.Is(err, ErrDestinationDenied) || !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) || dials.Load() != 0 {
					t.Fatalf("resolution cancellation escaped: error=%v dials=%d", err, dials.Load())
				}
			case <-time.After(2 * time.Second):
				t.Fatal("detached HTTP dial left DNS unbounded")
			}
		})
	}
}

func TestDestinationRoundTripIgnoresProxyAndPreservesAuthority(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:31313")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:31313")
	cfg := destinationCoreConfig()
	cfg.DestinationPolicy.Schemes = []string{"http"}
	cfg.DestinationPolicy.AllowedPorts = []int{80}
	cfg.MCP.URL = "http://mcp.example.test/mcp"
	observed := make(chan string, 1)
	var dialed string
	ctx, cleanup, err := withDestinationPolicyDeps(context.Background(), cfg, destinationNetworkDeps{
		lookup: func(context.Context, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
		},
		dial: func(_ context.Context, _ string, address string) (net.Conn, error) {
			dialed = address
			client, server := net.Pipe()
			go func() {
				defer server.Close()
				request, err := http.ReadRequest(bufio.NewReader(server))
				if err != nil {
					observed <- "parse failed"
					return
				}
				defer request.Body.Close()
				observed <- request.Host + "|" + request.Header.Get("Authorization")
				_, _ = io.WriteString(server, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}")
			}()
			return client, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.MCP.URL, strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer synthetic-test-value")
	response, err := destinationHTTPClient(ctx).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	_ = response.Body.Close()
	if got := <-observed; got != "mcp.example.test|Bearer synthetic-test-value" || dialed != "8.8.8.8:80" {
		t.Fatalf("authority/proxy failure: request=%q dial=%q", got, dialed)
	}
	guard := destinationHTTPClient(ctx).Transport.(*destinationTransport)
	if guard.next.Proxy != nil || guard.next.DialTLSContext != nil {
		t.Fatal("alternative proxy/TLS connection hook bypasses validation")
	}
}

func TestDestinationRoundTripRejectsAuthorityChangeBeforeDNS(t *testing.T) {
	cfg := destinationCoreConfig()
	cfg.DestinationPolicy.AllowedHosts = append(cfg.DestinationPolicy.AllowedHosts, "other.example.test")
	calls := 0
	ctx, cleanup, err := withDestinationPolicyDeps(context.Background(), cfg, destinationNetworkDeps{lookup: func(context.Context, string) ([]netip.Addr, error) { calls++; return nil, errors.New("unexpected DNS") }})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.MCP.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Host = "other.example.test"
	_, err = destinationHTTPClient(ctx).Transport.RoundTrip(request)
	if !errors.Is(err, ErrDestinationDenied) || calls != 0 {
		t.Fatalf("Host substitution reached DNS: calls=%d error=%v", calls, err)
	}
	request.Host = "mcp.example.test"
	request.URL.Scheme = "http"
	_, err = destinationHTTPClient(ctx).Transport.RoundTrip(request)
	if !errors.Is(err, ErrDestinationDenied) || calls != 0 {
		t.Fatal("request scheme downgrade reached DNS")
	}
}
