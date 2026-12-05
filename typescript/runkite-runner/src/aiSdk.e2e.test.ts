/** Real Go plane and packaged Node runner. Offline model, SQLite or Postgres/Redis. */
import assert from "node:assert/strict";
import { execFile, spawn, type ChildProcess } from "node:child_process";
import { createHash } from "node:crypto";
import { once } from "node:events";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { createServer as createHttpServer } from "node:http";
import { createServer } from "node:net";
import path from "node:path";
import { tmpdir } from "node:os";
import { setTimeout as delay } from "node:timers/promises";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const binary = process.env.RUNKITE_TEST_BINARY;
const seedBinary = process.env.RUNKITE_TEST_SEED_BINARY;
const testPostgresDsn = process.env.RUNKITE_TEST_POSTGRES_DSN;
const testRedisUrl = process.env.RUNKITE_TEST_REDIS_URL;
const profile = testPostgresDsn && testRedisUrl ? "Postgres + Redis" : "SQLite + in-process";
const sourceDirectory = path.dirname(fileURLToPath(import.meta.url));
const runnerDirectory = path.dirname(sourceDirectory);
const packedRunner = process.env.RUNKITE_TEST_PACKED_RUNNER === "1";
const execFileAsync = promisify(execFile);

async function installPackedRunner(
  directory: string,
): Promise<{ cli: string; version: string; files: number; sha256: string }> {
  const artifacts = path.join(directory, "artifacts");
  await mkdir(artifacts);
  const { stdout } = await execFileAsync(
    "npm",
    ["pack", "--ignore-scripts", "--json", "--pack-destination", artifacts],
    {
      cwd: runnerDirectory,
      maxBuffer: 8_000_000,
      timeout: 60_000,
    },
  );
  const [artifact] = JSON.parse(stdout) as Array<{ filename: string; files: Array<{ path: string }> }>;
  const manifest = JSON.parse(await readFile(path.join(runnerDirectory, "package.json"), "utf8"));
  await writeFile(path.join(directory, "package.json"), JSON.stringify({ private: true, type: "module" }));
  await execFileAsync(
    "npm",
    [
      "install",
      "--ignore-scripts",
      "--no-audit",
      "--no-fund",
      "--package-lock=false",
      "--save-exact",
      path.join(artifacts, artifact.filename),
      `ai@${manifest.devDependencies.ai}`,
    ],
    { cwd: directory, maxBuffer: 8_000_000, timeout: 180_000 },
  );
  const installed = path.join(directory, "node_modules", "runkite-runner");
  const installedManifest = JSON.parse(await readFile(path.join(installed, "package.json"), "utf8"));
  assert.equal(installedManifest.name, manifest.name);
  assert.equal(installedManifest.version, manifest.version);
  let verified = 0;
  for (const file of artifact.files) {
    if (!file.path.startsWith("dist/") && !file.path.startsWith("proto/")) continue;
    const [expected, actual] = await Promise.all([
      readFile(path.join(runnerDirectory, file.path)),
      readFile(path.join(installed, file.path)),
    ]);
    assert.equal(
      createHash("sha256").update(actual).digest("hex"),
      createHash("sha256").update(expected).digest("hex"),
      `Installed package differs from built distribution: ${file.path}`,
    );
    verified++;
  }
  assert.ok(verified > 0, "packed runner contained no runtime distribution files");
  assert.ok(artifact.files.some((file) => file.path === "dist/cli.js"));
  assert.ok(artifact.files.some((file) => file.path.startsWith("proto/")));
  return {
    cli: path.join(installed, "dist", "cli.js"),
    version: installedManifest.version,
    files: verified,
    sha256: createHash("sha256")
      .update(await readFile(path.join(artifacts, artifact.filename)))
      .digest("hex"),
  };
}

type ProcessHandle = { child: ChildProcess; log: () => string; stop: () => Promise<void> };

function launch(command: string, args: string[], cwd: string, env: NodeJS.ProcessEnv): ProcessHandle {
  const child = spawn(command, args, { cwd, env, stdio: ["ignore", "pipe", "pipe"] });
  let output = "";
  const append = (chunk: Buffer) => {
    output = (output + chunk.toString()).slice(-64_000);
  };
  child.stdout?.on("data", append);
  child.stderr?.on("data", append);
  child.on("error", (error) => {
    output += `\nspawn failed: ${error.message}`;
  });
  return {
    child,
    log: () => output,
    async stop() {
      if (!child.pid || child.exitCode !== null || child.signalCode !== null) return;
      const exited = once(child, "exit").catch(() => {});
      child.kill("SIGTERM");
      await Promise.race([exited, delay(1500)]);
      if (child.exitCode === null && child.signalCode === null) {
        child.kill("SIGKILL");
        await exited;
      }
    },
  };
}

async function freePort(): Promise<number> {
  const server = createServer();
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  const address = server.address();
  assert.ok(address && typeof address !== "string");
  await new Promise<void>((resolve, reject) => server.close((error) => (error ? reject(error) : resolve())));
  return address.port;
}

async function waitFor<T>(description: string, operation: () => Promise<T | false>, timeout = 15_000): Promise<T> {
  const deadline = Date.now() + timeout;
  let lastError: unknown;
  while (Date.now() < deadline) {
    try {
      const value = await operation();
      if (value !== false) return value;
    } catch (error) {
      lastError = error;
    }
    await delay(40);
  }
  throw new Error(`Timed out waiting for ${description}`, { cause: lastError });
}

const modelFactorySource = `
import { appendFileSync, existsSync } from 'node:fs';
import { tool, jsonSchema } from 'ai';
import { MockLanguageModelV4 } from 'ai/test';

const usage = {
  inputTokens: { total: 10, noCache: 10, cacheRead: 0, cacheWrite: 0 },
  outputTokens: { total: 2, text: 2, reasoning: 0 },
};
function stream(parts, stall = false) {
  return { stream: new ReadableStream({ start(controller) {
    for (const part of parts) controller.enqueue(part);
    if (!stall) controller.close();
  } }) };
}
function textParts(text) {
  return [
    { type: 'stream-start', warnings: [] },
    { type: 'text-start', id: 'text' },
    { type: 'text-delta', id: 'text', delta: text },
    { type: 'text-end', id: 'text' },
    { type: 'finish', finishReason: { unified: 'stop', raw: 'stop' }, usage },
  ];
}
function heldStream(parts, signal) {
  let cancelled = false;
  return { stream: new ReadableStream({
    async start(controller) {
      for (const part of parts.slice(0, 3)) controller.enqueue(part);
      while (!existsSync(process.env.E2E_RELEASE_FILE) && !cancelled && !signal.aborted) {
        await new Promise(resolve => setTimeout(resolve, 20));
      }
      if (cancelled) return;
      if (!signal.aborted) for (const part of parts.slice(3)) controller.enqueue(part);
      controller.close();
    },
    cancel() { cancelled = true; },
  }) };
}
function buildAgent(context: { runId: string; signal: AbortSignal }, hold = false, holdEffect = false) {
  appendFileSync(process.env.E2E_FACTORIES_FILE, JSON.stringify({ runId: context.runId }) + '\\n');
  let step = 0;
  return {
    model: new MockLanguageModelV4({ modelId: 'e2e-offline-model', doStream: async (options) => {
      const roles = options.prompt.map(message => message.role);
      appendFileSync(process.env.E2E_CALLS_FILE, JSON.stringify({ runId: context.runId, roles }) + '\\n');
      if (step++ === 0) return stream([
        { type: 'stream-start', warnings: [] },
        { type: 'tool-input-start', id: 'note-call', toolName: 'createNote' },
        { type: 'tool-input-delta', id: 'note-call', delta: '{"title":"The original note"}' },
        { type: 'tool-input-end', id: 'note-call' },
        { type: 'tool-call', toolCallId: 'note-call', toolName: 'createNote', input: '{"title":"The original note"}' },
        { type: 'finish', finishReason: { unified: 'tool-calls', raw: 'tool-calls' }, usage },
      ]);
      const users = roles.filter(role => role === 'user').length;
      const parts = textParts(users > 1 ? 'The answer (history has ' + users + ' user messages)' : 'The answer');
      return hold ? heldStream(parts, context.signal) : stream(parts);
    } }),
    maxRetries: 0,
    tools: { createNote: tool({
      inputSchema: jsonSchema({ type: 'object', properties: { title: { type: 'string' } }, required: ['title'] }),
      execute: async ({ title }) => {
        appendFileSync(process.env.E2E_EFFECTS_FILE, JSON.stringify({ runId: context.runId, title }) + '\\n');
        if (holdEffect) {
          // Do not return to the SDK. The externally observed effect exists,
          // but neither a native turn receipt nor a terminal event can follow.
          await new Promise(() => {});
        }
        return { noteId: 'note-one' };
      },
    }) },
  };
}
export function agent(context: { runId: string; signal: AbortSignal }) {
  return buildAgent(context);
}
export function reconcile(context: { runId: string; signal: AbortSignal }) {
  return buildAgent(context, false, true);
}
export function reconnect(context: { runId: string; signal: AbortSignal }) {
  context.signal.addEventListener('abort', () => {
    appendFileSync(process.env.E2E_CANCEL_FILE, context.runId + '\\n');
  }, { once: true });
  return buildAgent(context, true);
}
export function agui(context: { runId: string; signal: AbortSignal }) {
  return {
    model: new MockLanguageModelV4({ modelId: 'e2e-offline-model', doStream: async () => {
      appendFileSync(process.env.E2E_CALLS_FILE, JSON.stringify({ runId: context.runId, agui: true }) + '\\n');
      return stream(textParts('AG-UI text 🌍 e\\u0301 भारत'));
    } }),
    maxRetries: 0,
  };
}
export function slow(context: { runId: string; signal: AbortSignal }) {
  context.signal.addEventListener('abort', () => {
    appendFileSync(process.env.E2E_CANCEL_FILE, context.runId + '\\n');
  }, { once: true });
  return {
    model: new MockLanguageModelV4({ modelId: 'e2e-offline-model', doStream: async () => {
      appendFileSync(process.env.E2E_CALLS_FILE, JSON.stringify({ runId: context.runId, slow: true }) + '\\n');
      return stream([
        { type: 'stream-start', warnings: [] },
        { type: 'text-start', id: 'slow' },
        { type: 'text-delta', id: 'slow', delta: 'Waiting for cancellation' },
      ], true);
    } }),
    maxRetries: 0,
  };
}
`;

test(
  `managed AI SDK runs through a real control plane and packaged runner (${profile})`,
  {
    skip: binary ? false : "Set RUNKITE_TEST_BINARY to a built runkite binary for subprocess integration coverage",
    timeout: packedRunner ? 360_000 : 180_000,
  },
  async (t) => {
    assert.equal(
      Boolean(testPostgresDsn),
      Boolean(testRedisUrl),
      "Set RUNKITE_TEST_POSTGRES_DSN and RUNKITE_TEST_REDIS_URL together for the dedicated external test profile",
    );
    const directory = await mkdtemp(path.join(packedRunner ? tmpdir() : runnerDirectory, ".ai-sdk-e2e-"));
    let plane: ProcessHandle | undefined;
    let runner: ProcessHandle | undefined;
    t.after(async () => {
      await runner?.stop();
      await plane?.stop();
      await rm(directory, { recursive: true, force: true });
    });
    const installed = packedRunner ? await installPackedRunner(directory) : undefined;
    const runnerCli = installed?.cli ?? path.join(runnerDirectory, "dist", "cli.js");
    t.diagnostic(
      installed
        ? `Installed runner ${installed.version}: ${installed.files} runtime files match, tarball SHA-256 ${installed.sha256}`
        : "Consumer uses built checkout distribution",
    );
    const callsFile = path.join(directory, "calls.jsonl");
    const factoriesFile = path.join(directory, "factories.jsonl");
    const effectsFile = path.join(directory, "effects.jsonl");
    const cancelFile = path.join(directory, "cancelled.txt");
    const releaseFile = path.join(directory, "release-model");
    await writeFile(path.join(directory, "agent.ts"), modelFactorySource);
    const config = path.join(directory, "runkite.json");
    await writeFile(
      config,
      JSON.stringify({
        runner_kind: "typescript-ai-sdk",
        graphs: {
          e2e_agent: "./agent.ts:agent",
          e2e_slow: "./agent.ts:slow",
          e2e_denied: "./agent.ts:agent",
          e2e_reconnect: "./agent.ts:reconnect",
          e2e_agui: "./agent.ts:agui",
          e2e_reconcile: "./agent.ts:reconcile",
          e2e_reconcile_receipt: "./agent.ts:agent",
        },
        crash_recovery: { e2e_reconcile: "reconcile", e2e_reconcile_receipt: "reconcile" },
        allowed_tools: { e2e_denied: [] },
        auth: {
          type: "api_key",
          keys: {
            "local-e2e-key": { permissions: ["admin"] },
            "agui-e2e-key": { permissions: ["read", "write"] },
            "acme-e2e-key": { tenant_id: "acme雪", permissions: ["read", "write"] },
          },
        },
      }),
    );
    const [httpPort, grpcPort] = await Promise.all([freePort(), freePort()]);
    const baseUrl = `http://127.0.0.1:${httpPort}`;
    // Deliberately omit inherited DB, provider, auth and telemetry configuration.
    const environment: NodeJS.ProcessEnv = {
      PATH: process.env.PATH,
      LANG: process.env.LANG ?? "C.UTF-8",
      TMPDIR: process.env.TMPDIR,
      DATABASE_PATH: path.join(directory, "state.db"),
      LOG_FORMAT: "json",
      RUNKITE_ALLOW_INSECURE_SERVE: "1",
      RUNNER_TOKEN_TYPESCRIPT_AI_SDK: "e2e-runner-token",
      RUNNER_TENANTS_TYPESCRIPT_AI_SDK: "default,acme雪",
      RUNKITE_HTTP_URL: baseUrl,
      E2E_CALLS_FILE: callsFile,
      E2E_FACTORIES_FILE: factoriesFile,
      E2E_EFFECTS_FILE: effectsFile,
      E2E_CANCEL_FILE: cancelFile,
      E2E_RELEASE_FILE: releaseFile,
    };
    plane = launch(
      path.resolve(binary!),
      ["dev", "--config", config, "--port", String(httpPort), "--grpc-port", String(grpcPort)],
      directory,
      {
        ...environment,
        ...(testPostgresDsn && testRedisUrl ? { POSTGRES_DSN: testPostgresDsn, REDIS_URL: testRedisUrl } : {}),
      },
    );
    const previousRunnerLogs: string[] = [];
    const logs = () =>
      `Control plane:\n${plane?.log()}\nRunner:\n${[...previousRunnerLogs, runner?.log() ?? ""].join("\n")}`;
    let failed = false;
    const runCase = async (name: string, operation: () => Promise<void>) => {
      if (failed) {
        await t.test(name, { skip: "An earlier subprocess assertion failed" });
        return;
      }
      await t.test(name, async (subtest) => {
        let timer: ReturnType<typeof setTimeout> | undefined;
        try {
          await Promise.race([
            operation(),
            new Promise<never>((_resolve, reject) => {
              timer = setTimeout(() => reject(new Error(`Subprocess scenario timed out: ${name}`)), 25_000);
            }),
          ]);
        } catch (error) {
          failed = true;
          subtest.diagnostic(logs());
          throw error;
        } finally {
          if (timer) clearTimeout(timer);
        }
      });
    };
    const request = async (route: string, body?: unknown, apiKey = "local-e2e-key") => {
      const response = await fetch(baseUrl + route, {
        method: body === undefined ? "GET" : "POST",
        headers: { Authorization: `Bearer ${apiKey}`, "Content-Type": "application/json" },
        body: body === undefined ? undefined : JSON.stringify(body),
        signal: AbortSignal.timeout(15_000),
      });
      const text = await response.text();
      assert.ok(response.ok, `${route}: HTTP ${response.status} ${text}`);
      return text ? JSON.parse(text) : undefined;
    };
    const startRunner = async (httpAddress = baseUrl) => {
      runner = launch(
        process.execPath,
        [
          runnerCli,
          "--framework",
          "ai-sdk",
          "--config",
          config,
          "--grpc-address",
          `127.0.0.1:${grpcPort}`,
          "--http-address",
          httpAddress,
        ],
        directory,
        { ...environment, RUNKITE_HTTP_URL: httpAddress, RUNNER_TOKEN: "e2e-runner-token" },
      );
      await waitFor("runner startup", async () => {
        assert.equal(runner!.child.exitCode, null, `runner exited: ${runner!.log()}`);
        return runner!.log().includes("Worker ready") || false;
      });
    };
    const createThread = async () => (await request("/threads", {})).thread_id as string;
    const createRun = async (threadId: string, agentId: string, content: string) =>
      request(`/threads/${threadId}/runs`, {
        agent_id: agentId,
        input: { messages: [{ role: "user", content }] },
        stream_mode: ["messages", "values", "custom"],
      });
    const completedRun = async (threadId: string, runId: string, apiKey = "local-e2e-key") =>
      waitFor("durable run completion", async () => {
        const run = await request(
          `/threads/${encodeURIComponent(threadId)}/runs/${encodeURIComponent(runId)}`,
          undefined,
          apiKey,
        );
        return ["success", "error", "interrupted"].includes(run.status) ? run : false;
      });
    const readJsonLines = async (file: string) => {
      try {
        return (await readFile(file, "utf8"))
          .trim()
          .split("\n")
          .filter(Boolean)
          .map((line) => JSON.parse(line));
      } catch (error) {
        if ((error as NodeJS.ErrnoException).code === "ENOENT") return [];
        throw error;
      }
    };
    try {
      await waitFor("control plane readiness", async () => {
        const response = await fetch(`${baseUrl}/readyz`, { signal: AbortSignal.timeout(500) });
        return response.ok || false;
      });
      if (seedBinary) {
        const seed = launch(path.resolve(seedBinary), [config, "acme雪"], directory, {
          ...environment,
          ...(testPostgresDsn ? { POSTGRES_DSN: testPostgresDsn } : {}),
        });
        const [code] = await once(seed.child, "exit");
        assert.equal(code, 0, seed.log());
      }
      await startRunner();
      const threadId = await createThread();
      let firstRunId = "";

      await runCase("dispatch, persisted output, Admin visibility, custom UI events and usage", async () => {
        const created = await createRun(threadId, "e2e_agent", "Create the first note");
        assert.equal(created.metadata.run_manifest.crash_recovery, "reclaim");
        firstRunId = created.run_id;
        const final = await completedRun(threadId, firstRunId);
        assert.equal(final.status, "success", JSON.stringify(final));
        assert.equal(final.output.usage.prompt_tokens, 20);
        assert.equal(final.output.usage.completion_tokens, 4);
        assert.equal(final.output.messages.at(-1).content[0].text, "The answer");
        const thread = await request(`/threads/${threadId}`);
        assert.deepEqual(thread.values, final.output);
        const runs = await request("/admin-api/runs");
        assert.ok(runs.some((run: { run_id: string }) => run.run_id === firstRunId));
        const threads = await request("/admin-api/threads");
        assert.ok(threads.some((row: { thread_id: string }) => row.thread_id === threadId));
        const adminRun = await request(`/admin-api/runs/${firstRunId}`);
        assert.equal(adminRun.status, "success");
        const stream = await fetch(`${baseUrl}/threads/${threadId}/runs/${firstRunId}/stream`, {
          headers: { Authorization: "Bearer local-e2e-key" },
          signal: AbortSignal.timeout(5000),
        });
        assert.equal(stream.ok, true);
        const events = await stream.text();
        assert.match(events, /custom:ai_sdk/);
        assert.match(events, /tool-output-available/);
        assert.match(events, /The answer/);
        assert.match(events, /"type":"finish"/);
      });

      await runCase(
        "a fresh runner restores native tool history for the next turn without billing old usage",
        async () => {
          await runner!.stop();
          previousRunnerLogs.push(runner!.log());
          await startRunner();
          const created = await createRun(threadId, "e2e_agent", "Remember the first note and create another");
          const final = await completedRun(threadId, created.run_id);
          assert.equal(final.status, "success", JSON.stringify(final));
          assert.equal(final.output.messages.at(-1).content[0].text, "The answer (history has 2 user messages)");
          const calls = await readJsonLines(callsFile);
          const restored = calls.find((call) => call.runId === created.run_id);
          assert.deepEqual(restored.roles, ["user", "assistant", "tool", "assistant", "user"]);
          assert.equal(final.output.usage.total_tokens, 24);
          // Run status commits before retryable usage finalization. Observe
          // settlement instead of racing that independent durable write.
          await waitFor("both turns' settled usage", async () => {
            const summary = await request("/admin-api/usage/summary?agent_id=e2e_agent");
            assert.equal(summary.length, 1);
            assert.equal(summary[0].tokens_in, 40);
            assert.equal(summary[0].tokens_out, 8);
            assert.equal(summary[0].run_count, 2);
            return true;
          });
          const effects = await readJsonLines(effectsFile);
          assert.equal(effects.length, 2);
        },
      );

      await runCase("cancel propagates through WatchCancels into the active model", async () => {
        const slowThread = await createThread();
        const created = await createRun(slowThread, "e2e_slow", "Wait until cancelled");
        await waitFor("slow agent execution", async () => {
          const calls = await readJsonLines(callsFile);
          return calls.some((call) => call.runId === created.run_id && call.slow === true) || false;
        });
        await request(`/threads/${slowThread}/runs/${created.run_id}/cancel`, {});
        await waitFor("runner abort signal", async () => {
          try {
            return (await readFile(cancelFile, "utf8")).includes(created.run_id) || false;
          } catch {
            return false;
          }
        });
        assert.match(runner!.log(), new RegExp(`Cancel signal received via gRPC for run ${created.run_id}`));
        const final = await completedRun(slowThread, created.run_id);
        assert.equal(final.status, "interrupted");
        await waitFor(
          "thread released after cancel",
          async () => (await request(`/threads/${slowThread}`)).status !== "busy" || false,
        );
      });

      await runCase("the plane's allowed_tools assignment blocks native tool side effects", async () => {
        const effectsBefore = (await readJsonLines(effectsFile)).length;
        const deniedThread = await createThread();
        const created = await createRun(deniedThread, "e2e_denied", "Try the blocked tool");
        const final = await completedRun(deniedThread, created.run_id);
        assert.equal(final.status, "error", JSON.stringify(final));
        assert.equal((await readJsonLines(effectsFile)).length, effectsBefore);
      });

      await runCase("native AI SDK chat transport consumes the real managed run", async () => {
        const helper = await import(
          new URL("../../../examples/managed_ai_sdk/bridge.e2e-helper.ts", import.meta.url).href
        );
        await helper.verifyManagedBridge({ baseUrl, threadId: await createThread(), agentId: "e2e_agent" });
      });

      await runCase(
        "reconcile refuses another native execution after an external effect before checkpoint commit",
        async () => {
          const recoveryThread = await createThread();
          const before = await request(`/threads/${recoveryThread}`);
          const created = await createRun(recoveryThread, "e2e_reconcile", "Hold after an uncertain external write");
          assert.equal(created.metadata.run_manifest.crash_recovery, "reconcile");
          await waitFor("native external effect before receipt", async () => {
            const effects = (await readJsonLines(effectsFile)).filter((row) => row.runId === created.run_id);
            return effects.length === 1;
          });
          const dispatched = await request(`/threads/${recoveryThread}/runs/${created.run_id}`);
          const dispatchedGeneration = dispatched.metadata._runkite_attempt_generation;
          assert.ok(Number.isSafeInteger(dispatchedGeneration) && dispatchedGeneration >= 1);
          const crashed = runner!;
          const exited = once(crashed.child, "exit");
          crashed.child.kill("SIGKILL");
          await exited;
          previousRunnerLogs.push(crashed.log());
          await startRunner();
          const final = await completedRun(recoveryThread, created.run_id);
          assert.equal(final.status, "error", JSON.stringify(final));
          assert.equal(final.metadata.run_manifest.crash_recovery, "reconcile");
          const { observed_at: observedAt, ...evidence } = final.metadata._runkite_crash_recovery;
          assert.deepEqual(evidence, {
            schema_version: 1,
            mode: "reconcile",
            disposition: "reconciliation_required",
            outcome: "unknown",
            attempt_generation: String(dispatchedGeneration),
            reason: "prior_dispatch_may_have_executed",
          });
          assert.equal(typeof observedAt, "string");
          assert.equal(final.metadata._runkite_attempt_generation, dispatchedGeneration);
          assert.ok(!Number.isNaN(Date.parse(observedAt)));
          assert.ok(!("messages" in (final.output ?? {})), "uncertain business output was promoted");
          assert.deepEqual((await request(`/threads/${recoveryThread}`)).values, before.values);
          assert.equal(
            (await readJsonLines(factoriesFile)).filter((row) => row.runId === created.run_id).length,
            1,
            "replacement invoked the native agent factory",
          );
          assert.equal(
            (await readJsonLines(callsFile)).filter((row) => row.runId === created.run_id).length,
            1,
            "replacement repeated native model work",
          );
          assert.equal(
            (await readJsonLines(effectsFile)).filter((row) => row.runId === created.run_id).length,
            1,
            "replacement repeated the uncertain external effect",
          );
        },
      );

      if (process.env.RUNKITE_TEST_AG_UI === "1") {
        await runCase("official AG-UI client renders and replaces a retained real managed text run", async () => {
          const helper = await import(
            new URL("../../../examples/managed_ag_ui/bridge.e2e-helper.ts", import.meta.url).href
          );
          const aguiThread = await createThread();
          const runId = await helper.verifyManagedAGUI({
            baseUrl,
            threadId: aguiThread,
            agentId: "e2e_agui",
            apiKey: "agui-e2e-key",
          });
          const runs = await request(`/threads/${aguiThread}/runs`);
          assert.equal(runs.length, 1);
          assert.equal(runs[0].run_id, runId);
          assert.equal((await readJsonLines(callsFile)).filter((call) => call.runId === runId).length, 1);
          assert.equal((await readJsonLines(effectsFile)).filter((effect) => effect.runId === runId).length, 0);
        });
        await runCase("AG-UI detach and running replay preserve execution until explicit app Stop", async () => {
          const helper = await import(
            new URL("../../../examples/managed_ag_ui/bridge.e2e-helper.ts", import.meta.url).href
          );
          const aguiThread = await createThread();
          const runId = await helper.verifyManagedAGUIDetachAndStop({
            baseUrl,
            threadId: aguiThread,
            agentId: "e2e_slow",
            apiKey: "agui-e2e-key",
            assertDetached: async (activeRunId: string) => {
              const run = await request(`/threads/${aguiThread}/runs/${activeRunId}`);
              assert.ok(["pending", "running"].includes(run.status));
              assert.equal((await readJsonLines(callsFile)).filter((call) => call.runId === activeRunId).length, 1);
              try {
                assert.equal((await readFile(cancelFile, "utf8")).includes(activeRunId), false);
              } catch (error) {
                if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
              }
            },
          });
          await waitFor("AG-UI Stop reaches the real detached model", async () => {
            try {
              return (await readFile(cancelFile, "utf8")).includes(runId) || false;
            } catch {
              return false;
            }
          });
          assert.equal((await completedRun(aguiThread, runId)).status, "interrupted");
          assert.equal((await request(`/threads/${aguiThread}/runs`)).length, 1);
          assert.equal((await readJsonLines(callsFile)).filter((call) => call.runId === runId).length, 1);
          assert.equal((await readJsonLines(effectsFile)).filter((effect) => effect.runId === runId).length, 0);
        });
      }

      await runCase(
        "detached managed chat attaches to its running and completed run without another execution",
        async () => {
          const helper = await import(
            new URL("../../../examples/managed_ai_sdk/bridge.e2e-helper.ts", import.meta.url).href
          );
          const reconnectThread = await createThread();
          const threadIds = (rows: Array<{ thread_id: string }>) => rows.map((row) => row.thread_id).sort();
          const beforeThreads = threadIds(await request("/admin-api/threads"));
          const usageTotals = (rows: Array<{ run_count: number; tokens_in: number; tokens_out: number }>) =>
            rows.reduce(
              (total, row) => ({
                runs: total.runs + row.run_count,
                input: total.input + row.tokens_in,
                output: total.output + row.tokens_out,
              }),
              { runs: 0, input: 0, output: 0 },
            );
          const beforeUsage = usageTotals(await request("/admin-api/usage/summary?agent_id=e2e_reconnect"));
          const runId = await helper.verifyManagedReconnectBridge({
            baseUrl,
            threadId: reconnectThread,
            agentId: "e2e_reconnect",
            assertDetached: async (activeRunId: string) => {
              const run = await request(`/threads/${reconnectThread}/runs/${activeRunId}`);
              assert.ok(["pending", "running"].includes(run.status), "detaching must not settle the running model");
              const calls = (await readJsonLines(callsFile)).filter((call) => call.runId === activeRunId);
              const effects = (await readJsonLines(effectsFile)).filter((effect) => effect.runId === activeRunId);
              assert.equal(calls.length, 2, "the one agent execution has reached its second model step");
              assert.equal(effects.length, 1, "the native tool executes once before disconnect");
              try {
                assert.equal((await readFile(cancelFile, "utf8")).includes(activeRunId), false);
              } catch (error) {
                if ((error as NodeJS.ErrnoException).code !== "ENOENT") throw error;
              }
            },
            release: async () => {
              await writeFile(releaseFile, "complete this one model execution");
            },
          });
          const final = await completedRun(reconnectThread, runId);
          assert.equal(final.status, "success");
          const runs = await request(`/threads/${reconnectThread}/runs`);
          assert.equal(runs.length, 1, "reattaching must not create another managed run");
          assert.equal(runs[0].run_id, runId);
          assert.deepEqual(threadIds(await request("/admin-api/threads")), beforeThreads);
          assert.equal((await readJsonLines(callsFile)).filter((call) => call.runId === runId).length, 2);
          assert.equal((await readJsonLines(effectsFile)).filter((effect) => effect.runId === runId).length, 1);
          await waitFor("one usage settlement after every attach", async () => {
            assert.deepEqual(usageTotals(await request("/admin-api/usage/summary?agent_id=e2e_reconnect")), {
              runs: beforeUsage.runs + 1,
              input: beforeUsage.input + 20,
              output: beforeUsage.output + 4,
            });
            return true;
          });
        },
      );

      await runCase("an explicitly stopped detached chat cancels its existing managed run", async () => {
        const helper = await import(
          new URL("../../../examples/managed_ai_sdk/bridge.e2e-helper.ts", import.meta.url).href
        );
        const detachedThread = await createThread();
        const runId = await helper.verifyManagedExplicitCancelBridge({
          baseUrl,
          threadId: detachedThread,
          agentId: "e2e_slow",
        });
        await waitFor("explicit stop reaches the detached model", async () => {
          try {
            return (await readFile(cancelFile, "utf8")).includes(runId) || false;
          } catch {
            return false;
          }
        });
        const final = await completedRun(detachedThread, runId);
        assert.equal(final.status, "interrupted");
        const runs = await request(`/threads/${detachedThread}/runs`);
        assert.equal(runs.length, 1);
        assert.equal(runs[0].run_id, runId);
        assert.equal((await readJsonLines(callsFile)).filter((call) => call.runId === runId).length, 1);
        assert.equal((await readJsonLines(effectsFile)).filter((effect) => effect.runId === runId).length, 0);
      });

      for (const [recoveryAgent, mode] of [
        ["e2e_agent", "reclaim"],
        ["e2e_reconcile_receipt", "reconcile"],
      ]) {
        await runCase(
          `crash after native state commit respects ${mode} without repeating model or tool work`,
          async () => {
            const recoveryThread = await createThread();
            const usageTotals = (rows: Array<{ run_count: number; tokens_in: number; tokens_out: number }>) =>
              rows.reduce(
                (total, row) => ({
                  runs: total.runs + row.run_count,
                  input: total.input + row.tokens_in,
                  output: total.output + row.tokens_out,
                }),
                { runs: 0, input: 0, output: 0 },
              );
            const beforeUsage = usageTotals(await request(`/admin-api/usage/summary?agent_id=${recoveryAgent}`));
            let committed:
              { runId: string; generation: string; receipt: { completed: { run_id: string } } } | undefined;
            let relayError: unknown;
            const statePath = `/internal/checkpoints/${encodeURIComponent(recoveryThread)}/adapter-state`;
            const relay = createHttpServer((incoming, outgoing) => {
              void (async () => {
                const parts: Buffer[] = [];
                for await (const part of incoming) parts.push(Buffer.from(part));
                const body = Buffer.concat(parts);
                const headers = new Headers();
                for (const [name, value] of Object.entries(incoming.headers)) {
                  if (
                    value !== undefined &&
                    !["host", "connection", "content-length", "transfer-encoding"].includes(name)
                  ) {
                    headers.set(name, Array.isArray(value) ? value.join(", ") : value);
                  }
                }
                const upstream = await fetch(baseUrl + incoming.url, {
                  method: incoming.method,
                  headers,
                  body: body.length ? body : undefined,
                  signal: AbortSignal.timeout(10_000),
                });
                const responseBody = Buffer.from(await upstream.arrayBuffer());
                if (incoming.method === "PUT" && incoming.url === statePath && upstream.ok && !committed) {
                  // Go has committed the receipt, but the runner has not received
                  // any successful response and therefore cannot publish success.
                  const crashed = runner!;
                  const exited = once(crashed.child, "exit");
                  crashed.child.kill("SIGKILL");
                  await exited;
                  previousRunnerLogs.push(crashed.log());
                  outgoing.destroy();
                  committed = {
                    runId: headers.get("X-Runkite-Run-Id") ?? "",
                    generation: headers.get("X-Runkite-Generation") ?? "",
                    receipt: JSON.parse(body.toString("utf8")),
                  };
                  return;
                }
                outgoing.writeHead(upstream.status, Object.fromEntries(upstream.headers));
                outgoing.end(responseBody);
              })().catch((error) => {
                relayError = error;
                outgoing.destroy();
              });
            });
            relay.listen(0, "127.0.0.1");
            await once(relay, "listening");
            const relayAddress = relay.address();
            assert.ok(relayAddress && typeof relayAddress !== "string");
            try {
              await runner!.stop();
              previousRunnerLogs.push(runner!.log());
              await startRunner(`http://127.0.0.1:${relayAddress.port}`);
              const created = await createRun(
                recoveryThread,
                recoveryAgent,
                "Create exactly one note despite a runner crash",
              );
              const saved = await waitFor("native receipt committed before runner crash", async () => {
                if (relayError) throw relayError;
                return committed ?? false;
              });
              assert.equal(saved.runId, created.run_id);
              assert.equal(saved.receipt.completed.run_id, created.run_id);
              assert.match(saved.generation, /^[1-9][0-9]*$/);
              const unfinished = await request(`/threads/${recoveryThread}/runs/${created.run_id}`);
              assert.notEqual(unfinished.status, "success", "the crashed runner never confirmed completion");
              await startRunner();
              const final = await completedRun(recoveryThread, created.run_id);
              if (mode === "reconcile") {
                assert.equal(final.status, "error", JSON.stringify(final));
                assert.equal(final.metadata.run_manifest.crash_recovery, "reconcile");
                assert.equal(final.metadata._runkite_crash_recovery.outcome, "unknown");
                assert.equal(final.metadata._runkite_crash_recovery.disposition, "reconciliation_required");
                assert.equal(final.metadata._runkite_crash_recovery.attempt_generation, saved.generation);
                assert.equal(String(final.metadata._runkite_attempt_generation), saved.generation);
                assert.ok(!("messages" in (final.output ?? {})), "adapter receipt became business output");
                assert.equal(
                  (await readJsonLines(callsFile)).filter((call) => call.runId === created.run_id).length,
                  2,
                );
                assert.equal(
                  (await readJsonLines(effectsFile)).filter((effect) => effect.runId === created.run_id).length,
                  1,
                );
                return;
              }
              assert.equal(final.status, "success", JSON.stringify(final));
              assert.ok(final.metadata._runkite_attempt_generation >= 2);
              assert.ok(final.metadata._runkite_completion_generation >= 2);
              assert.equal(final.output.ai_sdk.generation, final.metadata._runkite_completion_generation);
              assert.equal(final.output.usage.prompt_tokens, 20);
              assert.equal(final.output.usage.completion_tokens, 4);
              const calls = (await readJsonLines(callsFile)).filter((call) => call.runId === created.run_id);
              const effects = (await readJsonLines(effectsFile)).filter((effect) => effect.runId === created.run_id);
              assert.equal(calls.length, 2, "receipt replay must not invoke either model step again");
              assert.equal(effects.length, 1, "receipt replay must not repeat the native tool");
              await waitFor("recovered turn's settled usage", async () => {
                assert.deepEqual(usageTotals(await request(`/admin-api/usage/summary?agent_id=${recoveryAgent}`)), {
                  runs: beforeUsage.runs + 1,
                  input: beforeUsage.input + 20,
                  output: beforeUsage.output + 4,
                });
                return true;
              });
              const thread = await request(`/threads/${recoveryThread}`);
              assert.deepEqual(thread.values, final.output);
            } finally {
              relay.closeAllConnections();
              await new Promise<void>((resolve, reject) => relay.close((error) => (error ? reject(error) : resolve())));
            }
          },
        );
      }
      if (seedBinary) {
        await runCase("non-default tenant and Unicode run ID retain exact status and checkpoint binding", async () => {
          const key = "acme-e2e-key";
          const thread = await request("/threads", {}, key);
          const runId = `tenant/雪?#%${thread.thread_id}`;
          await request(
            `/threads/${thread.thread_id}/runs`,
            {
              run_id: runId,
              agent_id: "e2e_agent",
              input: { messages: [{ role: "user", content: "Create a tenant note" }] },
            },
            key,
          );
          const final = await completedRun(thread.thread_id, runId, key);
          assert.equal(final.status, "success");
          assert.equal(final.run_id, runId);
          assert.equal((await readJsonLines(effectsFile)).filter((row) => row.runId === runId).length, 1);
          const denied = await fetch(`${baseUrl}/threads/${thread.thread_id}/runs/${encodeURIComponent(runId)}`, {
            headers: { Authorization: "Bearer local-e2e-key" },
            signal: AbortSignal.timeout(5_000),
          });
          assert.equal(denied.status, 404);
        });
      }
    } catch (error) {
      t.diagnostic(logs());
      throw error;
    }
  },
);
