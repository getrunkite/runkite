package tracing

import (
	"bytes"
	"context"
	"encoding/hex"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	collectorpb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const otlpGRPCParent = "00-33333333333333333333333333333333-4444444444444444-01"

type otlpGRPCWireRequest struct {
	export            *collectorpb.ExportTraceServiceRequest
	metadata          metadata.MD
	hasDeadline       bool
	deadlineRemaining time.Duration
}

type otlpGRPCCollector struct {
	collectorpb.UnimplementedTraceServiceServer
	requests chan otlpGRPCWireRequest
	calls    atomic.Int32
}

func (c *otlpGRPCCollector) Export(ctx context.Context, request *collectorpb.ExportTraceServiceRequest) (*collectorpb.ExportTraceServiceResponse, error) {
	c.calls.Add(1)
	deadline, hasDeadline := ctx.Deadline()
	headers, _ := metadata.FromIncomingContext(ctx)
	received := otlpGRPCWireRequest{
		export:      proto.Clone(request).(*collectorpb.ExportTraceServiceRequest),
		metadata:    headers.Copy(),
		hasDeadline: hasDeadline,
	}
	if hasDeadline {
		received.deadlineRemaining = time.Until(deadline)
	}
	select {
	case <-ctx.Done():
		return nil, status.FromContextError(ctx.Err()).Err()
	case c.requests <- received:
		return &collectorpb.ExportTraceServiceResponse{}, nil
	default:
		return nil, status.Error(codes.ResourceExhausted, "fixture export limit reached")
	}
}

// Exercise production Init and its default protocol in a fresh process. The
// deliberately long batch schedule means explicit shutdown must flush the span.
func TestOTLPGRPCWire_DefaultProtocolFlushesOnShutdown(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	collector := &otlpGRPCCollector{requests: make(chan otlpGRPCWireRequest, 1)}
	server := grpc.NewServer(grpc.MaxRecvMsgSize(128 * 1024))
	collectorpb.RegisterTraceServiceServer(server, collector)
	go server.Serve(listener)
	defer server.Stop()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestOTLPGRPCEmitHelper$", "-test.count=1")
	// No inherited OTEL configuration, proxy, provider credentials or resource
	// attributes enter this process. Both protocol variables are absent on purpose.
	command.Env = []string{
		"RUNKITE_TEST_OTLP_GRPC_CHILD=1",
		"OTEL_EXPORTER_OTLP_ENDPOINT=http://" + listener.Addr().String(),
		"OTEL_EXPORTER_OTLP_HEADERS=x-runkite-fixture=grpc-wire",
		"OTEL_EXPORTER_OTLP_TIMEOUT=2000",
		"OTEL_BSP_SCHEDULE_DELAY=60000",
		"OTEL_BSP_EXPORT_TIMEOUT=4000",
		"OTEL_SERVICE_NAME=synthetic-grpc-service",
		"OTEL_RESOURCE_ATTRIBUTES=service.name=wrong-resource-service,fixture.kind=grpc-wire",
		"TMPDIR=" + t.TempDir(),
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("fresh default gRPC exporter process failed: %v\n%s", err, output)
	}
	var received otlpGRPCWireRequest
	select {
	case received = <-collector.requests:
	case <-ctx.Done():
		t.Fatal("shutdown did not flush an OTLP gRPC request before the fixture deadline")
	}
	if collector.calls.Load() != 1 {
		t.Fatal("expected exactly one gRPC export")
	}
	if !received.hasDeadline || received.deadlineRemaining <= 0 || received.deadlineRemaining > 3*time.Second {
		t.Fatal("gRPC export did not carry the configured bounded request deadline")
	}
	if values := received.metadata.Get("x-runkite-fixture"); len(values) != 1 || values[0] != "grpc-wire" {
		t.Fatal("gRPC export lost the configured synthetic metadata header")
	}
	resources := received.export.GetResourceSpans()
	if len(resources) != 1 || len(resources[0].GetScopeSpans()) != 1 || len(resources[0].GetScopeSpans()[0].GetSpans()) != 1 {
		t.Fatal("expected one decoded resource, instrumentation scope and span")
	}
	resource := resources[0]
	resourceAttributes := map[string]string{}
	for _, item := range resource.GetResource().GetAttributes() {
		resourceAttributes[item.GetKey()] = item.GetValue().GetStringValue()
	}
	if resourceAttributes["service.name"] != "synthetic-grpc-service" || resourceAttributes["fixture.kind"] != "grpc-wire" {
		t.Fatal("gRPC export lost service-name precedence or configured resource attributes")
	}
	scope := resource.GetScopeSpans()[0]
	if scope.GetScope().GetName() != tracerName {
		t.Fatal("gRPC export did not use the production tracer")
	}
	span := scope.GetSpans()[0]
	if span.GetName() != "run" || span.GetEndTimeUnixNano() <= span.GetStartTimeUnixNano() || len(span.GetSpanId()) != 8 || bytes.Equal(span.GetSpanId(), make([]byte, 8)) {
		t.Fatal("gRPC export lacks a completed span identity")
	}
	if hex.EncodeToString(span.GetTraceId()) != strings.Repeat("33", 16) || hex.EncodeToString(span.GetParentSpanId()) != strings.Repeat("44", 8) || span.GetTraceState() != "fixture=grpc" {
		t.Fatal("gRPC export lost W3C parent identity or tracestate")
	}
	attributes := map[string]string{}
	for _, item := range span.GetAttributes() {
		attributes[item.GetKey()] = item.GetValue().GetStringValue()
	}
	for key, value := range map[string]string{"run.id": "synthetic-run", "thread.id": "synthetic-thread", "graph.id": "synthetic-agent", "run.status": "success"} {
		if attributes[key] != value {
			t.Fatalf("gRPC export lost metadata attribute %s", key)
		}
	}
	if len(span.GetAttributes()) != 4 || len(span.GetEvents()) != 0 {
		t.Fatal("metadata fixture unexpectedly exported additional content or events")
	}
}

func TestOTLPGRPCEmitHelper(t *testing.T) {
	if os.Getenv("RUNKITE_TEST_OTLP_GRPC_CHILD") != "1" {
		t.Skip("only the isolated loopback gRPC wire test starts this helper")
	}
	rawEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	endpoint, err := url.Parse(rawEndpoint)
	if err != nil || endpoint.Scheme != "http" || endpoint.Hostname() != "127.0.0.1" || endpoint.User != nil || endpoint.Opaque != "" || endpoint.Path != "" || endpoint.RawQuery != "" || endpoint.ForceQuery || strings.Contains(rawEndpoint, "#") {
		t.Fatal("fixture requires a literal loopback HTTP endpoint without credentials or path")
	}
	_, port, err := net.SplitHostPort(endpoint.Host)
	number, portErr := strconv.Atoi(port)
	if err != nil || portErr != nil || number < 1 || number > 65535 {
		t.Fatal("fixture requires an explicit valid loopback port")
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL") != "" || os.Getenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL") != "" || os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") != "" {
		t.Fatal("fixture must exercise the default protocol and generic endpoint")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{
		"traceparent": otlpGRPCParent,
		"tracestate":  "fixture=grpc",
	})
	shutdown, err := Init(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = shutdown(cleanup)
	}()
	spanContext, span := Tracer().Start(ctx, "run", trace.WithAttributes(
		attribute.String("run.id", "synthetic-run"),
		attribute.String("thread.id", "synthetic-thread"),
		attribute.String("graph.id", "synthetic-agent"),
		attribute.String("run.status", "success"),
	))
	span.End()
	if !span.SpanContext().IsValid() || !span.SpanContext().IsSampled() || Traceparent(spanContext) != "00-"+span.SpanContext().TraceID().String()+"-"+span.SpanContext().SpanID().String()+"-01" {
		t.Fatal("fixture did not create a valid sampled span and continuation context")
	}
	flush, cancelFlush := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFlush()
	if err := shutdown(flush); err != nil {
		t.Fatalf("default gRPC exporter shutdown failed: %v", err)
	}
}
