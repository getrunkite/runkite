import assert from "node:assert/strict";
import test from "node:test";
import { createPolicyPublicationController, type PolicyPublicationState } from "./policy-publication-controller.ts";
import { policyPublicationSelection } from "../lib/policyPublication.ts";
import { operationID, restoreID, source, preview, receipt } from "../../tests/policyPublicationFixtures.ts";

const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status });
async function flush() { for (let i = 0; i < 80; i++) await Promise.resolve(); }
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>((yes) => { resolve = yes; }); return { promise, resolve }; }
function capture(fetcher: typeof fetch, extra = {}) {
  const states: PolicyPublicationState[] = [], calls: { url: string; init?: RequestInit }[] = [];
  let uuids = 0;
  const controller = createPolicyPublicationController((state) => states.push(state), { fetcher: async (url, init) => { calls.push({ url: String(url), init }); return fetcher(url, init); }, csrf: () => "synthetic-publication-csrf", uuid: () => { uuids++; return operationID; }, ...extra });
  return { ...controller, states, calls, current: () => states.at(-1)!, uuidCount: () => uuids };
}
async function prepare(reader: ReturnType<typeof capture>, restore: string | null = null) { reader.loadSource(restore); await flush(); reader.evaluate(); await flush(); reader.editReason("Deliberate operator-reviewed fixture change"); reader.confirm(true); }
const normal = (url: Parameters<typeof fetch>[0]) => String(url).startsWith("/admin-api/policy-publication") ? json(source()) : json(preview());

test("publication reads, preview and writes are explicit separate actions using CSRF without automatic work", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : json(receipt()));
  await flush(); assert.equal(reader.calls.length, 0);
  reader.loadSource(); reader.loadSource(); await flush();
  reader.editCases(reader.current().cases.replace('"args": {}', '"args": {"amount":9007199254740993}'));
  reader.publish(); assert.equal(reader.calls.length, 1);
  reader.evaluate(); await flush(); reader.editReason("Review exact data"); reader.publish(); assert.equal(reader.calls.length, 2);
  reader.confirm(true); reader.publish(); reader.publish(); await flush();
  assert.equal(reader.calls.length, 3); assert.equal(reader.uuidCount(), 1);
  assert.equal(String(reader.calls[2].init?.body).includes("9007199254740993"), true);
  assert.equal(reader.current().receipt?.receipt.operation_id, operationID);
  assert.equal(reader.current().pending, null); assert.equal(reader.current().source, null);
  for (const { init } of reader.calls) { assert.equal(init?.cache, "no-store"); assert.equal(init?.redirect, "error"); assert.equal(init?.credentials, "include"); if (init.method === "POST") assert.equal(new Headers(init.headers).get("X-CSRF-Token"), "synthetic-publication-csrf"); }
  context.mock.timers.tick(60000); await flush(); reader.publish(); reader.retry(); assert.equal(reader.calls.length, 3); reader.stop();
});

test("restore navigation only selects a read target and the immutable selection is retained through publication", async () => {
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source(restoreID)) : String(url).endsWith("policy-preview") ? json(preview()) : json(receipt(restoreID)));
  await prepare(reader, restoreID);
  assert.equal(reader.calls[0].url, `/admin-api/policy-publication?restore_from_publication_id=${restoreID}`);
  assert.equal(reader.calls.length, 2);
  reader.publish(); await flush();
  assert.equal(JSON.parse(String(reader.calls[2].init?.body)).restore_from_publication_id, restoreID);
  assert.equal(reader.current().receipt?.receipt.restore_from_publication_id, restoreID); reader.stop();
});

test("a failed publication retains one exact body and operation ID, blocks edits, and retries only explicitly", async () => {
  let writes = 0;
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : ++writes === 1 ? json({ code: "publication_commit_unknown", message: "private backend detail" }, 503) : json({ ...receipt(), receipt: { ...receipt().receipt, replayed: true } }));
  await prepare(reader); reader.publish(); await flush();
  const pending = reader.current().pending!, body = pending.body, candidate = reader.current().candidate;
  assert.equal(reader.current().unknown, true); assert.equal(reader.current().failure, "unknown");
  reader.editCandidate("{}"); reader.normalizeCandidate(); reader.editCases("[]"); reader.editReason("different"); reader.loadSource(); reader.evaluate(); reader.publish(); await flush();
  assert.equal(reader.calls.length, 3); assert.equal(reader.current().candidate, candidate); assert.equal(reader.current().pending?.body, body); assert.equal(reader.uuidCount(), 1);
  assert.equal(JSON.stringify(reader.current()).includes("private backend detail"), false);
  reader.retry(); reader.retry(); await flush();
  assert.equal(reader.calls.length, 4); assert.equal(reader.calls[3].init?.body, body); assert.equal(reader.uuidCount(), 1);
  assert.equal(reader.current().receipt?.receipt.replayed, true); assert.equal(reader.current().pending, null); reader.stop();
});

test("deadline keeps a possibly committed operation and ignores a late original response", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  const late = deferred<Response>(); let signal: AbortSignal | undefined;
  const reader = capture(async (url, init) => { if (init?.method === "GET") return json(source()); if (String(url).endsWith("policy-preview")) return json(preview()); signal = init?.signal as AbortSignal; return late.promise; }, { timeoutMs: 50 });
  await prepare(reader); reader.publish(); const body = reader.current().pending?.body;
  context.mock.timers.tick(50); await flush();
  assert.equal(signal?.aborted, true); assert.equal(reader.current().unknown, true); assert.equal(reader.current().pending?.body, body);
  late.resolve(json(receipt())); await flush(); assert.equal(reader.current().receipt, null);
  reader.stop();
});

test("same-body conflict after an unknown result cannot claim the earlier operation rolled back", async () => {
  let writes = 0;
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : ++writes === 1 ? json({}, 503) : json({ code: "publication_operation_conflict" }, 409));
  await prepare(reader); reader.publish(); await flush(); const body = reader.current().pending?.body;
  reader.retry(); await flush(); assert.equal(reader.current().unknown, true); assert.equal(reader.current().pending?.body, body); assert.equal(reader.current().failure, "operation_conflict");
  reader.loadSource(); await flush(); assert.equal(reader.calls.length, 4);
  reader.finishManualReconciliation(); assert.equal(reader.current().pending, null); assert.equal(reader.current().source, null); reader.stop();
});

test("fresh rejected publication clears its intent but requires a new source and preview", async () => {
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : json({ code: "publication_conflict" }, 409));
  await prepare(reader); const draft = reader.current().candidate, cases = reader.current().cases; reader.publish(); await flush();
  assert.equal(reader.current().pending, null); assert.equal(reader.current().unknown, false); assert.equal(reader.current().source, null); assert.equal(reader.current().preview, null);
  assert.equal(reader.current().candidate, draft); assert.equal(reader.current().cases, cases);
  reader.publish(); reader.retry(); assert.equal(reader.calls.length, 3); reader.stop();
});

test("access loss erases global source, drafts, receipts and retained body, keeping only uncertain user operation ID", async () => {
  for (const status of [401, 403]) {
    let writes = 0;
    const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : ++writes === 1 ? json({}, 503) : json({ code: "publication_admin_required" }, status));
    await prepare(reader); reader.publish(); await flush(); reader.retry(); await flush();
    assert.equal(reader.current().failure, "access"); assert.equal(reader.current().unresolvedOperationID, operationID);
    assert.equal(reader.current().pending, null); assert.equal(reader.current().candidate, ""); assert.equal(reader.current().cases, ""); assert.equal(reader.current().reason, ""); assert.equal(reader.current().source, null); assert.equal(reader.current().receipt, null);
    reader.loadSource(); reader.publish(); reader.retry(); assert.equal(reader.calls.length, 4); reader.stop();
  }
});

test("first access denial or unsupported source never becomes writable", async () => {
  for (const status of [403, 404, 501]) {
    const reader = capture(async () => json({}, status)); reader.loadSource(); await flush(); reader.evaluate(); reader.confirm(true); reader.publish();
    assert.equal(reader.current().source, null); assert.equal(reader.current().pending, null); assert.equal(reader.calls.length, 1); assert.equal(reader.uuidCount(), 0); reader.stop();
  }
});

test("draft edits abort stale previews and a changed or normalized draft needs evaluation and confirmation again", async () => {
  const late = deferred<Response>(); let wait = true, signal: AbortSignal | undefined;
  const reader = capture(async (url, init) => { if (init?.method === "GET") return json(source()); if (String(url).endsWith("policy-preview") && wait) { signal = init?.signal as AbortSignal; return late.promise; } return json(preview()); });
  reader.loadSource(); await flush(); reader.evaluate(); reader.editCandidate('{"grants":[],"mandatory_hitl":[]}');
  assert.equal(signal?.aborted, true); late.resolve(json(preview())); await flush(); assert.equal(reader.current().preview, null);
  wait = false; reader.evaluate(); await flush(); reader.editReason("reason"); reader.confirm(true); reader.normalizeCandidate();
  assert.equal(reader.current().preview, null); assert.equal(reader.current().confirmed, false); reader.publish(); assert.equal(reader.uuidCount(), 0); reader.stop();
});

test("a malformed success or mismatched receipt retains unknown outcome rather than inventing a commit or failure", async () => {
  for (const response of [() => new Response("not JSON", { status: 200 }), () => json({ ...receipt(), authorizes_execution: true }), () => json({ ...receipt(), receipt: { ...receipt().receipt, operation_id: restoreID } })]) {
    const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : response());
    await prepare(reader); reader.publish(); await flush(); assert.equal(reader.current().unknown, true); assert.ok(reader.current().pending); assert.equal(reader.current().receipt, null); reader.stop();
  }
});

test("invalid normalization, oversized publication or absent confirmation sends no new write", async () => {
  const reader = capture(async (url) => normal(url)); await prepare(reader);
  reader.editCandidate('{"grants":[],"grants":[],"mandatory_hitl":[]}'); reader.normalizeCandidate(); reader.confirm(true); reader.publish();
  assert.equal(reader.current().failure, "invalid"); assert.equal(reader.calls.length, 2); assert.equal(reader.uuidCount(), 0); reader.stop();
});

test("teardown aborts and late publication completion cannot update a new authenticated context", async () => {
  const late = deferred<Response>(); const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : late.promise);
  await prepare(reader); reader.publish(); const updates = reader.states.length; reader.stop(); late.resolve(json(receipt())); await flush(); assert.equal(reader.states.length, updates);
});


test("a late aborted response-body failure cannot overwrite a recovered receipt", async (context) => {
  context.mock.timers.enable({ apis: ["setTimeout"] });
  let held!: ReadableStreamDefaultController<Uint8Array>, writes = 0;
  const body = new ReadableStream<Uint8Array>({ start(controller) { held = controller; } });
  const reader = capture(async (url, init) => init?.method === "GET" ? json(source()) : String(url).endsWith("policy-preview") ? json(preview()) : ++writes === 1 ? new Response(body, { status: 200 }) : json(receipt()), { timeoutMs: 50 });
  await prepare(reader); reader.publish(); await flush(); context.mock.timers.tick(50); await flush();
  assert.equal(reader.current().unknown, true); reader.retry(); await flush();
  assert.equal(reader.current().receipt?.receipt.operation_id, operationID);
  held.error(new Error("synthetic late body failure")); await flush();
  assert.equal(reader.current().receipt?.receipt.operation_id, operationID); assert.equal(reader.current().unknown, false); assert.equal(reader.current().failure, null); reader.stop();
});

test("a wrong but internally coherent receipt remains unknown and preserves the frozen reviewed expectation", async () => {
  for (const change of [{ generation: "42" }, { lineage_id: restoreID }, { publication_id: source().expected.head.publication_id }, { content_digest: "policy-content-v1-" + "f".repeat(64) }]) {
    let writes = 0;
    const reader = capture(async (url, init) => {
      if (init?.method === "GET") return json(source());
      if (String(url).endsWith("policy-preview")) return json(preview());
      const value = receipt();
      if (++writes === 1) { const wrong = { ...value.receipt.head, ...change }; value.receipt.head = wrong; value.local_application.overlay_authority.head = wrong; }
      else { value.receipt.replayed = true; value.local_application.state = "newer_applied"; value.local_application.overlay_authority.head = { ...value.receipt.head, generation: "3", publication_id: restoreID }; }
      return json(value);
    });
    await prepare(reader); reader.publish(); await flush();
    const original = reader.current().pending!, body = original.body;
    assert.equal(reader.current().unknown, true); assert.equal(reader.current().receipt, null); assert.equal(original.nextGeneration, "2");
    // A later displayed source object must never become the retry's authority.
    reader.current().source!.expected.head!.generation = "41";
    assert.equal(original.expectedHead?.generation, "1");
    reader.retry(); await flush();
    assert.equal(reader.calls[3].init?.body, body); assert.equal(reader.uuidCount(), 1);
    assert.equal(reader.current().receipt?.receipt.head.generation, "2"); assert.equal(reader.current().receipt?.local_application.state, "newer_applied");
    assert.equal(reader.current().pending, null); reader.stop();
  }
});


test("a changed or invalid route selection never changes the identity of an unresolved restore retry", async () => {
  for (const targets of [[], [operationID], ["invalid"]]) {
    let writes = 0;
    const reader = capture(async (url, init) => init?.method === "GET" ? json(source(restoreID)) : String(url).endsWith("policy-preview") ? json(preview()) : ++writes === 1 ? json({}, 503) : json(receipt(restoreID)));
    await prepare(reader, restoreID); reader.publish(); await flush();
    const frozen = reader.current().pending!;
    assert.equal(policyPublicationSelection(reader.current().source, targets).matchesLoaded, false);
    reader.retry(); await flush();
    assert.equal(reader.calls[3].init?.body, frozen.body); assert.equal(reader.current().receipt?.receipt.restore_from_publication_id, restoreID); assert.equal(reader.uuidCount(), 1);
    reader.stop();
  }
});
