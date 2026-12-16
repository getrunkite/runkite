/** Real default OTLP/gRPC export to an owned, bounded loopback receiver. */
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { createRequire } from "node:module";
import { test } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import * as grpc from "@grpc/grpc-js";
import * as protoLoader from "@grpc/proto-loader";
import { initTracing, makeRunCallbacks, setRunStatus, withRunSpan } from "./tracing.js";
import type { OTelCallbackHandler } from "./otelCallbacks.js";

const rpcPath = "/opentelemetry.proto.collector.trace.v1.TraceService/Export";
const traceId = "11".repeat(16);
const remoteParentId = "22".repeat(8);
const maxBody = 128 * 1024;

// Canonical OTLP field numbers, independent of the exporter implementation.
// Unasserted fields are deliberately omitted; this is a bounded wire subset.
function traceService(): grpc.ServiceDefinition {
  type Schema = Parameters<typeof protoLoader.fromJSON>[0];
  type Definition = NonNullable<Schema["nested"]>[string];
  const schema: Schema = { nested: {} };
  function define(namespace: string, name: string, definition: Definition): void {
    let target = schema;
    for (const part of namespace.split(".")) {
      const nested = (target.nested ??= {});
      target = (nested[part] ??= { nested: {} }) as Schema;
    }
    (target.nested ??= {})[name] = definition;
  }
  const repeated = (type: string, id: number) => ({ rule: "repeated" as const, type, id });
  const common = "opentelemetry.proto.common.v1";
  const resource = "opentelemetry.proto.resource.v1";
  const trace = "opentelemetry.proto.trace.v1";
  const collector = "opentelemetry.proto.collector.trace.v1";
  define(common, "AnyValue", { fields: { stringValue: { type: "string", id: 1 } } });
  define(common, "KeyValue", {
    fields: { key: { type: "string", id: 1 }, value: { type: `.${common}.AnyValue`, id: 2 } },
  });
  define(common, "InstrumentationScope", { fields: { name: { type: "string", id: 1 } } });
  define(resource, "Resource", { fields: { attributes: repeated(`.${common}.KeyValue`, 1) } });
  define(trace, "Status", {
    fields: { message: { type: "string", id: 2 }, code: { type: "int32", id: 3 } },
  });
  define(trace, "Span", {
    fields: {
      traceId: { type: "bytes", id: 1 },
      spanId: { type: "bytes", id: 2 },
      traceState: { type: "string", id: 3 },
      parentSpanId: { type: "bytes", id: 4 },
      name: { type: "string", id: 5 },
      startTimeUnixNano: { type: "fixed64", id: 7 },
      endTimeUnixNano: { type: "fixed64", id: 8 },
      attributes: repeated(`.${common}.KeyValue`, 9),
      status: { type: `.${trace}.Status`, id: 15 },
    },
  });
  define(trace, "ScopeSpans", {
    fields: {
      scope: { type: `.${common}.InstrumentationScope`, id: 1 },
      spans: repeated(`.${trace}.Span`, 2),
    },
  });
  define(trace, "ResourceSpans", {
    fields: {
      resource: { type: `.${resource}.Resource`, id: 1 },
      scopeSpans: repeated(`.${trace}.ScopeSpans`, 2),
    },
  });
  define(collector, "ExportTraceServiceRequest", {
    fields: { resourceSpans: repeated(`.${trace}.ResourceSpans`, 1) },
  });
  define(collector, "ExportTraceServiceResponse", { fields: {} });
  define(collector, "TraceService", {
    methods: {
      Export: {
        comment: "Synthetic OTLP collector fixture",
        requestType: `.${collector}.ExportTraceServiceRequest`,
        responseType: `.${collector}.ExportTraceServiceResponse`,
      },
    },
  });
  const loaded = grpc.loadPackageDefinition(
    protoLoader.fromJSON(schema, { longs: String, enums: Number, defaults: false, arrays: true }),
  ) as unknown as {
    opentelemetry: { proto: { collector: { trace: { v1: { TraceService: grpc.ServiceClientConstructor } } } } };
  };
  return loaded.opentelemetry.proto.collector.trace.v1.TraceService.service;
}

type Attribute = { key: string; value: { stringValue?: string } };
type WireSpan = {
  name: string;
  traceId: Buffer;
  spanId: Buffer;
  parentSpanId: Buffer;
  traceState?: string;
  startTimeUnixNano: string;
  endTimeUnixNano: string;
  attributes: Attribute[];
  status: { code: number };
};
type TraceRequest = {
  resourceSpans: {
    resource: { attributes: Attribute[] };
    scopeSpans: { scope: { name: string }; spans: WireSpan[] }[];
  }[];
};

function attributes(values: Attribute[]): Record<string, string | undefined> {
  return Object.fromEntries(values.map(({ key, value }) => [key, value.stringValue]));
}

async function emitSpans(): Promise<void> {
  assert.equal(process.env.OTEL_EXPORTER_OTLP_PROTOCOL, undefined);
  assert.equal(process.env.OTEL_EXPORTER_OTLP_TRACES_PROTOCOL, undefined);
  assert.equal(process.env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT, undefined);
  const shutdown = await initTracing();
  try {
    await withRunSpan(
      {
        runId: "grpc-wire-run",
        graphId: "synthetic-agent",
        threadId: "grpc-wire-thread",
        tenantId: "synthetic-tenant",
        traceContext: {
          traceparent: `00-${traceId}-${remoteParentId}-01`,
          tracestate: "wire=grpc",
          correlation_id: "grpc-wire-correlation",
        },
      },
      async (span) => {
        assert.ok(span, "real tracing initialization was disabled");
        const callbacks = makeRunCallbacks("grpc-wire-run");
        assert.equal(callbacks.length, 1);
        const handler = callbacks[0] as OTelCallbackHandler;
        handler.handleChatModelStart(
          { name: "model", lc: 1, type: "not_implemented", id: ["model"] },
          [[]],
          "grpc-llm",
          undefined,
          undefined,
          undefined,
          { ls_model_name: "synthetic-model" },
        );
        await new Promise<void>((resolve) => setImmediate(resolve));
        handler.handleToolStart(
          { name: "synthetic-tool", lc: 1, type: "not_implemented", id: ["tool"] },
          "synthetic-input",
          "grpc-tool",
          "grpc-llm",
        );
        await new Promise<void>((resolve) => setImmediate(resolve));
        handler.handleToolEnd("synthetic-output", "grpc-tool");
        handler.handleLLMEnd({ generations: [] }, "grpc-llm");
        setRunStatus(span, "success");
      },
    );
  } finally {
    // Three spans cannot fill the batch; the long schedule cannot expire first.
    await shutdown();
  }
}

function childEnvironment(port: number): NodeJS.ProcessEnv {
  const env: NodeJS.ProcessEnv = {};
  for (const key of ["PATH", "SYSTEMROOT", "TMPDIR"]) {
    if (process.env[key]) env[key] = process.env[key];
  }
  return Object.assign(env, {
    NO_PROXY: "127.0.0.1,localhost",
    TSX_DISABLE_CACHE: "1",
    LOG_LEVEL: "error",
    OTEL_SERVICE_NAME: "runkite-typescript-grpc-wire",
    OTEL_BSP_SCHEDULE_DELAY: "60000",
    OTEL_BSP_MAX_EXPORT_BATCH_SIZE: "512",
    OTEL_BSP_MAX_QUEUE_SIZE: "2048",
    OTEL_EXPORTER_OTLP_TIMEOUT: "2000",
    OTEL_EXPORTER_OTLP_ENDPOINT: `http://127.0.0.1:${port}`,
    OTEL_EXPORTER_OTLP_HEADERS: "x-runkite-wire=grpc-synthetic",
  });
}

async function runChild(env: NodeJS.ProcessEnv): Promise<void> {
  const loader = pathToFileURL(createRequire(import.meta.url).resolve("tsx")).href;
  const child = spawn(process.execPath, ["--import", loader, fileURLToPath(import.meta.url), "--emit"], {
    env,
    stdio: ["ignore", "pipe", "pipe"],
  });
  await new Promise<void>((resolve, reject) => {
    let failure: Error | undefined;
    let outputBytes = 0;
    function stop(message: string): void {
      failure ??= new Error(message);
      child.kill("SIGKILL");
    }
    const timer = setTimeout(() => stop("exporter subprocess exceeded its deadline"), 20_000);
    const drain = (chunk: Buffer) => {
      outputBytes += chunk.length;
      if (outputBytes > 32 * 1024) stop("exporter subprocess exceeded its diagnostic limit");
    };
    child.stdout.on("data", drain);
    child.stderr.on("data", drain);
    child.once("error", () => {
      failure ??= new Error("exporter subprocess could not start");
    });
    // Always observe close after kill/error before settling or closing the server.
    child.once("close", (code) => {
      clearTimeout(timer);
      if (failure) reject(failure);
      else if (code === 0) resolve();
      else reject(new Error("exporter subprocess failed"));
    });
  });
}

async function closeServer(server: grpc.Server): Promise<void> {
  await new Promise<void>((resolve, reject) => {
    let settled = false;
    const finish = (error?: Error) => {
      if (settled) return;
      settled = true;
      clearTimeout(timer);
      if (error) reject(error);
      else resolve();
    };
    const timer = setTimeout(() => {
      finish(new Error("capture server required forced shutdown"));
      server.forceShutdown();
    }, 2000);
    server.tryShutdown((error) => {
      if (error) server.forceShutdown();
      finish(error ? new Error("capture server shutdown failed") : undefined);
    });
  });
}

async function assertWire(): Promise<void> {
  const requests: { request: TraceRequest; header: (string | Buffer)[]; remaining: number }[] = [];
  const errors: string[] = [];
  const server = new grpc.Server({ "grpc.max_receive_message_length": maxBody });
  let bound = false;
  try {
    const service = traceService();
    const method = Object.keys(service).find((name) => service[name].path === rpcPath);
    assert.ok(method, "capture service does not expose the canonical OTLP RPC");
    server.addService(service, {
      [method]: (
        call: grpc.ServerUnaryCall<TraceRequest, Record<string, never>>,
        callback: grpc.sendUnaryData<Record<string, never>>,
      ) => {
        if (requests.length >= 4) {
          errors.push("capture exceeded its request limit");
          callback({ code: grpc.status.RESOURCE_EXHAUSTED, message: "capture request limit" });
          return;
        }
        requests.push({
          request: call.request,
          header: call.metadata.get("x-runkite-wire"),
          remaining: Number(call.getDeadline()) - Date.now(),
        });
        callback(null, {});
      },
    });
    const port = await new Promise<number>((resolve, reject) => {
      server.bindAsync("127.0.0.1:0", grpc.ServerCredentials.createInsecure(), (error, value) => {
        if (error) reject(new Error("capture server could not bind"));
        else resolve(value);
      });
    });
    bound = true;
    await runChild(childEnvironment(port));
  } finally {
    if (bound) await closeServer(server);
    else server.forceShutdown();
  }
  assert.deepEqual(errors, []);
  assert.ok(requests.length > 0, "shutdown did not deliver an OTLP gRPC request");
  const spans: WireSpan[] = [];
  for (const capture of requests) {
    assert.deepEqual(capture.header, ["grpc-synthetic"]);
    assert.ok(
      Number.isFinite(capture.remaining) && capture.remaining > 0 && capture.remaining <= 5000,
      "the exporter did not supply a bounded RPC deadline",
    );
    for (const resource of capture.request.resourceSpans) {
      assert.equal(attributes(resource.resource.attributes)["service.name"], "runkite-typescript-grpc-wire");
      for (const scope of resource.scopeSpans) {
        assert.equal(scope.scope.name, "runkite.runner");
        spans.push(...scope.spans);
      }
    }
  }
  assert.equal(spans.length, 3, "missing or duplicate exported spans");
  const selected = Object.fromEntries(spans.map((span) => [span.name, span]));
  assert.deepEqual(Object.keys(selected).sort(), ["runkite.llm", "runkite.run", "runkite.tool"]);
  for (const span of spans) {
    assert.equal(span.traceId.toString("hex"), traceId);
    assert.equal(span.spanId.length, 8);
    assert.notEqual(span.spanId.toString("hex"), "00".repeat(8));
    assert.ok(BigInt(span.endTimeUnixNano) > BigInt(span.startTimeUnixNano));
    assert.equal(span.status.code, 1);
    assert.equal(attributes(span.attributes)["run.id"], "grpc-wire-run");
  }
  const run = selected["runkite.run"];
  const llm = selected["runkite.llm"];
  const tool = selected["runkite.tool"];
  assert.equal(run.parentSpanId.toString("hex"), remoteParentId);
  assert.equal(run.traceState, "wire=grpc");
  assert.deepEqual(llm.parentSpanId, run.spanId);
  assert.deepEqual(tool.parentSpanId, llm.spanId);
  const values = attributes(run.attributes);
  assert.equal(values["graph.id"], "synthetic-agent");
  assert.equal(values["thread.id"], "grpc-wire-thread");
  assert.equal(values["tenant.id"], "synthetic-tenant");
  assert.equal(values["correlation.id"], "grpc-wire-correlation");
  assert.equal(values["run.status"], "success");
  assert.equal(attributes(llm.attributes)["llm.name"], "synthetic-model");
  assert.equal(attributes(tool.attributes)["tool.name"], "synthetic-tool");
}

if (process.argv[2] === "--emit") {
  await emitSpans();
} else {
  test("default OTLP gRPC exports parented callbacks and drains on shutdown", { timeout: 30_000 }, assertWire);
}
