/** App-owned native AI SDK factory loaded by the freshly npm-installed worker. */
import { jsonSchema, tool } from "ai";
import { MockLanguageModelV4 } from "ai/test";
import { ConnectorError, proxyConnectorMcp } from "runkite-runner";

function controlUrl() {
  const endpoint = new URL(process.env.RUNKITE_MILESTONE_CONTROL);
  if (
    endpoint.protocol !== "http:" ||
    !["127.0.0.1", "[::1]", "localhost"].includes(endpoint.hostname)
  ) {
    throw new Error("The milestone controller must be a local HTTP endpoint");
  }
  if (
    endpoint.username ||
    endpoint.password ||
    endpoint.search ||
    endpoint.hash
  ) {
    throw new Error(
      "The milestone controller must not contain credentials, query or fragment",
    );
  }
  return endpoint.href.replace(/\/$/, "");
}

async function control(endpoint, route, value, signal) {
  const response = await fetch(endpoint + route, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(value),
    redirect: "error",
    signal: AbortSignal.any([signal, AbortSignal.timeout(120_000)]),
  });
  if (!response.ok)
    throw new Error(`Milestone controller ${route}: HTTP ${response.status}`);
  return response.json();
}

async function exerciseContract(context) {
  const endpoint = controlUrl();
  for (let step = 0; step < 32; step++) {
    const request = { run_id: context.runId, step };
    const command = await control(endpoint, "/next", request, context.signal);
    if (
      typeof command.tool !== "string" ||
      !command.tool ||
      !command.arguments ||
      typeof command.arguments !== "object" ||
      Array.isArray(command.arguments)
    ) {
      throw new Error("Invalid milestone connector command");
    }
    let response;
    try {
      response = await proxyConnectorMcp(
        context.runkiteConfig,
        "fixture",
        {
          jsonrpc: "2.0",
          id: step + 1,
          method: "tools/call",
          params: { name: command.tool, arguments: command.arguments },
        },
        { timeoutMs: 120_000, signal: context.signal },
      );
    } catch (error) {
      if (!(error instanceof ConnectorError)) throw error;
      // Preserve both pre-dispatch HTTP failures and JSON-RPC policy decisions.
      response = { transport_error: error.message };
    }
    const observed = await control(
      endpoint,
      "/result",
      { ...request, response },
      context.signal,
    );
    if (JSON.stringify(observed) !== '{"ok":true}') {
      throw new Error(
        "The milestone controller did not acknowledge the observation",
      );
    }
  }
  throw new Error("The milestone contract exceeded its bounded phase count");
}

export function agent(context) {
  let calls = 0;
  return {
    model: new MockLanguageModelV4({
      modelId: "milestone-offline-native-ai-sdk",
      doStream: async () => {
        if (calls++ !== 0)
          throw new Error(
            "The held milestone tool unexpectedly returned to the model",
          );
        return {
          stream: new ReadableStream({
            start(controller) {
              for (const part of [
                { type: "stream-start", warnings: [] },
                {
                  type: "tool-call",
                  toolCallId: "milestone-contract",
                  toolName: "exercise_contract",
                  input: "{}",
                },
                {
                  type: "finish",
                  finishReason: { unified: "tool-calls", raw: "tool-calls" },
                  usage: {
                    inputTokens: {
                      total: 1,
                      noCache: 1,
                      cacheRead: 0,
                      cacheWrite: 0,
                    },
                    outputTokens: { total: 1, text: 1, reasoning: 0 },
                  },
                },
              ])
                controller.enqueue(part);
              controller.close();
            },
          }),
        };
      },
    }),
    maxRetries: 0,
    tools: {
      exercise_contract: tool({
        description:
          "Exercise the local milestone policy contract through the configured connector.",
        inputSchema: jsonSchema({
          type: "object",
          properties: {},
          additionalProperties: false,
        }),
        execute: async () => exerciseContract(context),
      }),
    },
  };
}
