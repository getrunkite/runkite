import assert from "node:assert/strict";
import { test } from "node:test";
import { createEvidencePreparation, evidenceByteLimit, evidenceExportFailure, evidenceExportPath, EvidenceExportError, readEvidenceExport, type EvidencePreparation } from "./evidence-export.ts";
import { investigationReference } from "../test-fixtures/operationInvestigation.ts";

const settle = () => new Promise<void>((resolve) => setImmediate(resolve));
const encoded = (text: string) => new TextEncoder().encode(text);
const response = (body: ConstructorParameters<typeof Response>[0], status = 200, headers: Record<string, string> = {}) => new Response(body, { status, headers: { "Content-Type": "application/x-ndjson; charset=utf-8", ...headers } });
const fetchResult = (value: Response): typeof fetch => async () => value;

test("evidence export uses one authenticated same-origin exact tenant/anchor request and retains bytes", async () => {
  const reference = { ...investigationReference, id: "pending-v2-space ? &" };
  assert.equal(evidenceExportPath(reference), "/operation-investigations/pending-actions/pending-v2-space%20%3F%20%26/export?tenant_id=tenant-a");
  for (const bad of [{ ...reference, id: "bad/path" }, { ...reference, tenant: "" }, { ...reference, kind: "credential-leases" as never }]) assert.throws(() => evidenceExportPath(bad));
  let calls = 0;
  const raw = encoded('{"metadata":"é"}\n');
  const result = await readEvidenceExport(investigationReference, new AbortController().signal, async (path, init) => {
    calls++;
    assert.equal(path, "/admin-api/operation-investigations/pending-actions/pending-v2-test/export?tenant_id=tenant-a");
    assert.equal(init?.credentials, "include"); assert.equal(init?.redirect, "error"); assert.equal(init?.cache, "no-store"); assert.equal(init?.method, "GET");
    assert.equal(new Headers(init?.headers).get("Accept"), "application/x-ndjson");
    return response(raw, 200, { "Content-Length": String(raw.length) });
  });
  assert.equal(calls, 1); assert.deepEqual(result, raw);
  const split = new ReadableStream<Uint8Array>({ start(controller) { for (const byte of raw) controller.enqueue(new Uint8Array([byte])); controller.close(); } });
  assert.deepEqual(await readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(response(split))), raw);
});

test("invalid media type, false size, HTTP failure and oversized chunked bytes never become an export", async () => {
  for (const resp of [response("{}", 200, { "Content-Type": "application/json" }), response("{}", 200, { "Content-Length": "3" }), response("{}", 200, { "Content-Length": "2.0" }), response("{}", 200, { "Content-Length": String(evidenceByteLimit + 1) }), response("sensitive error", 403), response("")]) {
    await assert.rejects(readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(resp)));
  }
  let cancelled = false, pulls = 0;
  const stream = new ReadableStream<Uint8Array>({ pull(controller) { pulls++; controller.enqueue(new Uint8Array(evidenceByteLimit / 2 + 1)); }, cancel() { cancelled = true; } });
  await assert.rejects(readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(response(stream))));
  assert.equal(cancelled, true); assert.ok(pulls <= 3, "reader kept consuming after the byte cap");
});

test("aborting an incomplete response cancels its body and cannot return partial bytes", async () => {
  const controller = new AbortController();
  let cancelled = false;
  const stream = new ReadableStream<Uint8Array>({ start(c) { c.enqueue(encoded("partial\n")); }, cancel() { cancelled = true; } });
  const pending = readEvidenceExport(investigationReference, controller.signal, fetchResult(response(stream)));
  await settle(); controller.abort();
  await assert.rejects(pending, { name: "AbortError" }); assert.equal(cancelled, true);
});

test("manual preparation prevents concurrent reads and drops obsolete responses after clearing or disposal", async () => {
  const seen: EvidencePreparation<string>[] = [];
  const releases: ((value: Uint8Array) => void)[] = [];
  let calls = 0;
  const controller = createEvidencePreparation(async () => { calls++; return new Promise<Uint8Array>((resolve) => releases.push(resolve)); }, async (bytes) => new TextDecoder().decode(bytes), (state) => seen.push(state));
  controller.prepare(); controller.prepare(); assert.equal(calls, 1);
  controller.clear(); controller.prepare(); assert.equal(calls, 2);
  releases[0](encoded("obsolete")); releases[1](encoded("fresh")); await settle();
  assert.equal(seen.at(-1)?.evidence, "fresh"); assert.equal(seen.some((s) => s.evidence === "obsolete"), false);
  controller.prepare(); controller.dispose(); releases[2](encoded("after navigation")); await settle();
  assert.equal(seen.some((s) => s.evidence === "after navigation"), false);
});

test("access loss and malformed collection clear prepared evidence without raw diagnostics or retry", async () => {
  for (const status of [401, 403, 404, 501, 503]) {
    const states: EvidencePreparation<string>[] = [];
    let calls = 0;
    const controller = createEvidencePreparation(async () => { calls++; if (calls === 1) return encoded("first"); throw new EvidenceExportError(status); }, async () => "verified", (state) => states.push(state));
    controller.prepare(); await settle(); assert.equal(states.at(-1)?.evidence, "verified");
    controller.prepare(); await settle(); assert.equal(states.at(-1)?.evidence, null); assert.ok(states.at(-1)?.error); assert.equal(calls, 2); controller.dispose();
  }
  assert.doesNotMatch(evidenceExportFailure(new Error("sensitive downstream diagnostic")), /sensitive downstream/);
  const states: EvidencePreparation<string>[] = [];
  const invalid = createEvidencePreparation<string>(async () => encoded("truncated"), async () => null, (state) => states.push(state));
  invalid.prepare(); await settle(); assert.equal(states.at(-1)?.evidence, null); assert.ok(states.at(-1)?.error); invalid.dispose();
});

test("export access loss clears its parent investigation, while obsolete authorization failures do not", async () => {
  for (const status of [401, 403, 503]) {
    let parentData: string | null = "previous investigation";
    const controller = createEvidencePreparation<string>(async () => { throw new EvidenceExportError(status); }, async () => "unused", () => {}, () => { parentData = null; });
    controller.prepare(); await settle();
    assert.equal(parentData, status === 503 ? "previous investigation" : null);
    controller.dispose();
  }
  let rejectOld!: (error: unknown) => void, lost = 0;
  const obsolete = createEvidencePreparation<string>(() => new Promise((_, reject) => { rejectOld = reject; }), async () => "unused", () => {}, () => { lost++; });
  obsolete.prepare(); obsolete.dispose(); rejectOld(new EvidenceExportError(403)); await settle();
  assert.equal(lost, 0, "an obsolete export cleared a newer investigation scope");
});

test("compressed response metadata does not compare encoded length with Fetch's decoded body", async () => {
  const decoded = encoded('{"synthetic":"already decoded browser body"}\n');
  for (const coding of ["gzip", "br", "deflate"]) {
    const raw = await readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(response(decoded, 200, { "Content-Encoding": coding, "Content-Length": "7" })));
    assert.deepEqual(raw, decoded);
  }
  await assert.rejects(readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(response(decoded, 200, { "Content-Encoding": "identity", "Content-Length": "7" }))));
  let cancelled = false;
  const bomb = new ReadableStream<Uint8Array>({ start(controller) { controller.enqueue(new Uint8Array(evidenceByteLimit + 1)); }, cancel() { cancelled = true; } });
  await assert.rejects(readEvidenceExport(investigationReference, new AbortController().signal, fetchResult(response(bomb, 200, { "Content-Encoding": "gzip", "Content-Length": "7" }))));
  assert.equal(cancelled, true, "decoded byte overflow was not cancelled");
});
