import assert from "node:assert/strict";
import { test } from "node:test";
import { startSecurityPostureReader, type SecurityPostureRead } from "./security-posture-reader.ts";

const fixture = (instance = "process-one") => ({ schema_version: 1, scope: "http_process", instance_id: instance, instance_started_at: "2026-12-04T07:00:00Z", sampled_at: "2026-12-04T07:05:00Z", overlays: { freshness_window_seconds: 60 }, policy: { configured: true, state: "active" } });
const response = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { "Content-Type": "application/json" } });
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>((yes) => { resolve = yes; }); return { promise, resolve }; }
async function flush() { for (let i = 0; i < 30; i++) await Promise.resolve(); }
function capture(fetcher: typeof fetch, options = {}) {
  const states: SecurityPostureRead[] = [];
  const reader = startSecurityPostureReader((state) => states.push(state), { fetcher, ...options });
  return { ...reader, states, current: () => states.at(-1)! };
}

test("posture reader makes one bounded read-only no-store Admin request", async () => {
  const calls: { url: unknown; init: RequestInit | undefined }[] = [];
  const reader = capture(async (url, init) => { calls.push({ url, init }); return response(fixture()); });
  await flush();
  assert.equal(reader.current().report?.instance_id, "process-one");
  assert.equal(reader.current().loading, false);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "/admin-api/security-posture");
  assert.equal(calls[0].init?.method, "GET");
  assert.equal(calls[0].init?.cache, "no-store");
  assert.equal(calls[0].init?.credentials, "include");
  assert.equal(calls[0].init?.redirect, "error");
  reader.stop();
});

test("authorization and unsupported responses clear prior global data and stop automatic polling", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  for (const status of [401, 403, 404, 501]) {
    let calls = 0;
    const reader = capture(async () => ++calls === 1 ? response(fixture()) : response({ message: "private upstream details" }, status), { pollMs: 100 });
    await flush();
    context.mock.timers.tick(100);
    await flush();
    assert.equal(reader.current().report, null);
    assert.equal(reader.current().receivedAt, null);
    assert.equal(reader.current().failure, status < 404 ? "access_denied" : "unsupported");
    context.mock.timers.tick(10000);
    await flush();
    assert.equal(calls, 2);
    assert.equal(JSON.stringify(reader.current()).includes("private upstream details"), false);
    reader.stop();
  }
});

test("a future schema clears previously displayed observations", async () => {
  let calls = 0;
  const reader = capture(async () => response(++calls === 1 ? fixture() : { ...fixture(), schema_version: 99 }));
  await flush(); reader.refresh(); await flush();
  assert.equal(reader.current().report, null);
  assert.equal(reader.current().failure, "unsupported");
  reader.stop();
});

test("transient failure retains only a stale whole report and recovery replaces every section", async () => {
  let calls = 0;
  const reader = capture(async () => {
    calls++;
    if (calls === 2) throw new Error("network unavailable");
    if (calls === 3) { const next = fixture("process-two"); return response({ ...next, policy: undefined }); }
    return response(fixture());
  });
  await flush(); const original = reader.current().report;
  reader.refresh(); await flush();
  assert.equal(reader.current().report, original);
  assert.equal(reader.current().failure, "unavailable");
  reader.refresh(); await flush();
  assert.equal(reader.current().failure, null);
  assert.equal(reader.current().report?.instance_id, "process-two");
  assert.equal(reader.current().report?.policy, undefined);
  reader.stop();
});

test("manual and automatic reads never overlap; unmount aborts and ignores a late result", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const pending = deferred<Response>();
  let calls = 0; let signal: AbortSignal | undefined;
  const reader = capture(async (_url, init) => { calls++; signal = init?.signal as AbortSignal; return pending.promise; });
  reader.refresh(); context.mock.timers.tick(1000); reader.refresh();
  assert.equal(calls, 1);
  const count = reader.states.length;
  reader.stop(); assert.equal(signal?.aborted, true);
  pending.resolve(response(fixture())); await flush();
  assert.equal(reader.states.length, count);
});

test("deadline bounds an ignored abort and a late forbidden response cannot erase a newer report", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const old = deferred<Response>(); let calls = 0; let signal: AbortSignal | undefined;
  const reader = capture(async (_url, init) => { calls++; if (calls === 1) { signal = init?.signal as AbortSignal; return old.promise; } return response(fixture("new-process")); }, { timeoutMs: 50 });
  context.mock.timers.tick(50); await flush();
  assert.equal(signal?.aborted, true);
  assert.equal(reader.current().loading, false);
  assert.equal(reader.current().failure, "unavailable");
  reader.refresh(); await flush();
  old.resolve(response({}, 403)); await flush();
  assert.equal(reader.current().report?.instance_id, "new-process");
  assert.equal(reader.current().failure, null);
  reader.stop();
});

test("oversized and malformed nested data never become a false healthy or disabled report", async () => {
  const reader = capture(async () => new Response(" ".repeat(65537)));
  await flush();
  assert.equal(reader.current().report, null);
  assert.equal(reader.current().failure, "unavailable");
  reader.stop();
});
