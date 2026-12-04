import assert from "node:assert/strict";
import { test } from "node:test";
import { createPolicyPreviewController, type PolicyPreviewState } from "./policy-preview-controller.ts";
import { OMITTED_PREVIEW_GATES } from "../lib/policyPreview.ts";

const source = () => ({ schema_version: 1, source: "active_http_process_policy", instance_id: "source-process", sampled_at: "2026-12-04T10:00:00Z", preview_only: true, authorizes_execution: false, source_digest: "preview-source-v1-" + "a".repeat(64), policy_revision: "policy-v1-" + "a".repeat(64), overlay_digest: "preview-overlays-v1-" + "a".repeat(64), overlays: { grants: [], mandatory_hitl: [] }, remote_policy: false, remote_policy_revision: "" });
const result = () => { const base = source(), empty = { added: [], removed: [], changed: [] }; return { schema_version: 1, source: base.source, instance_id: "evaluation-process", sampled_at: base.sampled_at, preview: { schema_version: 1, preview_only: true, applied: false, authorizes_execution: false, evaluation_scope: "active_policy_evaluator", omitted_live_gates: [...OMITTED_PREVIEW_GATES], source_digest: base.source_digest, baseline_policy_revision: base.policy_revision, candidate_policy_revision: base.policy_revision, baseline_overlay_digest: base.overlay_digest, candidate_overlay_digest: base.overlay_digest, diff: { grants: empty, mandatory_hitl: empty }, cases: [{ id: "declared-read", baseline: { status: "determinate", effect: "deny", remote_fixture: false }, candidate: { status: "determinate", effect: "deny", remote_fixture: false } }] } }; };
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status });
async function flush() { for (let i = 0; i < 50; i++) await Promise.resolve(); }
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>((yes) => { resolve = yes; }); return { promise, resolve }; }
function capture(fetcher: typeof fetch, extra = {}) {
  const states: PolicyPreviewState[] = [];
  const controller = createPolicyPreviewController((value) => states.push(value), { fetcher, csrf: () => "synthetic-fixture-csrf", ...extra });
  return { ...controller, states, current: () => states.at(-1)! };
}

test("source and evaluation are explicit no-store Admin actions with normal POST CSRF and no auto-submit", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const calls: RequestInit[] = [];
  const reader = capture(async (url, init) => { assert.equal(url, "/admin-api/policy-preview"); calls.push(init!); return json(init?.method === "GET" ? source() : result()); });
  await flush(); assert.equal(calls.length, 0);
  reader.loadSource(); reader.loadSource(); await flush();
  assert.equal(calls.length, 1);
  reader.editCases(reader.current().cases.replace('"args": {}', '"args": {"amount":9007199254740993}'));
  reader.evaluate(); reader.evaluate(); await flush();
  assert.equal(calls.length, 2);
  assert.equal(calls[1].method, "POST");
  assert.equal(new Headers(calls[1].headers).get("X-CSRF-Token"), "synthetic-fixture-csrf");
  assert.equal(String(calls[1].body).includes("9007199254740993"), true);
  assert.equal(reader.current().result?.preview.applied, false);
  for (const call of calls) { assert.equal(call.cache, "no-store"); assert.equal(call.credentials, "include"); assert.equal(call.redirect, "error"); }
  context.mock.timers.tick(60000); await flush(); assert.equal(calls.length, 2);
  reader.stop();
});

test("draft changes abort and invalidate an in-flight preview and suppress its late completion", async () => {
  const old = deferred<Response>(); let signal: AbortSignal | undefined;
  const reader = capture(async (_url, init) => { if (init?.method === "GET") return json(source()); signal = init?.signal as AbortSignal; return old.promise; });
  reader.loadSource(); await flush(); reader.evaluate();
  reader.editCandidate('{"grants":[],"mandatory_hitl":[]}');
  assert.equal(signal?.aborted, true);
  old.resolve(json(result())); await flush();
  assert.equal(reader.current().result, null);
  assert.equal(reader.current().busy, null);
  reader.stop();
});

test("source conflicts preserve only draft text and require an explicit source reload", async () => {
  let calls = 0;
  const reader = capture(async (_url, init) => { calls++; return init?.method === "GET" ? json(source()) : json({ code: "preview_source_changed", message: "private detail" }, 409); });
  reader.loadSource(); await flush(); const draft = reader.current().candidate;
  reader.evaluate(); await flush();
  assert.equal(reader.current().source, null); assert.equal(reader.current().result, null);
  assert.equal(reader.current().candidate, draft); assert.equal(reader.current().failure, "conflict");
  reader.evaluate(); await flush(); assert.equal(calls, 2);
  assert.equal(JSON.stringify(reader.current()).includes("private detail"), false);
  reader.stop();
});

test("source unavailable is distinct from changed source without an automatic retry", async () => {
  const reader = capture(async () => json({ code: "preview_source_unavailable" }, 409));
  reader.loadSource(); await flush();
  assert.equal(reader.current().failure, "source_unavailable"); assert.equal(reader.current().source, null);
  reader.stop();
});

test("denied and unsupported responses erase all baseline, drafts and results", async () => {
  for (const status of [401, 403, 404, 501]) {
    const reader = capture(async (_url, init) => init?.method === "GET" ? json(source()) : json({}, status));
    reader.loadSource(); await flush(); reader.evaluate(); await flush();
    assert.equal(reader.current().source, null); assert.equal(reader.current().result, null);
    assert.equal(reader.current().candidate, ""); assert.equal(reader.current().cases, "");
    assert.equal(reader.current().failure, status < 404 ? "access" : "unsupported"); reader.stop();
  }
});

test("a deadline or unmount aborts the request and late old responses cannot erase a newer source", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const old = deferred<Response>(); let calls = 0, signal: AbortSignal | undefined;
  const reader = capture(async (_url, init) => { calls++; if (calls === 1) { signal = init?.signal as AbortSignal; return old.promise; } return json(source()); }, { timeoutMs: 50 });
  reader.loadSource(); context.mock.timers.tick(50); await flush();
  assert.equal(signal?.aborted, true); assert.equal(reader.current().failure, "unavailable");
  reader.loadSource(); await flush(); old.resolve(json({}, 403)); await flush();
  assert.equal(reader.current().source?.instance_id, "source-process");
  const updates = reader.states.length; reader.stop(); await flush(); assert.equal(reader.states.length, updates);
});

test("future response flags and source identities never become a usable result", async () => {
  const reader = capture(async (_url, init) => { if (init?.method === "GET") return json(source()); const next = result(); next.preview.authorizes_execution = true; return json(next); });
  reader.loadSource(); await flush(); reader.evaluate(); await flush();
  assert.equal(reader.current().source, null); assert.equal(reader.current().result, null); assert.equal(reader.current().failure, "unsupported");
  reader.stop();
});
