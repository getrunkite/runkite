import assert from "node:assert/strict";
import { test } from "node:test";
import { parseEvidenceExport, saveEvidenceExport, type EvidenceDownload, type PreparedEvidenceExport } from "./evidenceExport.ts";
import { investigationReference } from "../test-fixtures/operationInvestigation.ts";
import { evidenceBytes, evidenceRecords } from "../test-fixtures/evidenceExport.ts";

type Row = Record<string, unknown>;
const eventAt = (records: Row[], index: number) => records[index].event as Row;
const end = (records: Row[]) => records.at(-1)!;
async function rejected(change: (records: Row[]) => void) { const records = evidenceRecords(); change(records); assert.equal(await parseEvidenceExport(await evidenceBytes(records), investigationReference) === null, true); }

test("bounded export validates ordered equal-timestamp event sources and exact-byte terminal digest", async () => {
  const bytes = await evidenceBytes();
  const result = await parseEvidenceExport(bytes, investigationReference);
  assert.ok(result); assert.equal(result.sources.length, 2); assert.equal(result.terminal.events_returned, 3); assert.equal(result.terminal.collection_complete, true); assert.equal(result.terminal.history_complete, false);
  assert.deepEqual(result.bytes, bytes);
  const unicode = evidenceRecords(); ((unicode[1].summary as Row).operation as Row).tool = "雪";
  assert.ok(await parseEvidenceExport(await evidenceBytes(unicode), investigationReference));
  for (const ref of [{ ...investigationReference, tenant: "foreign" }, { ...investigationReference, id: "different" }, { ...investigationReference, kind: "connector-actions" as const }]) assert.equal(await parseEvidenceExport(bytes, ref), null);
});

test("scope, identity, ordering and captured-version drift are rejected even with a valid recomputed digest", async () => {
  for (const change of [
    (r: Row[]) => { r[0].tenant_id = "foreign"; }, (r: Row[]) => { r[2].action_id = "action-response"; },
    (r: Row[]) => { eventAt(r, 3).action_id = "foreign-action"; }, (r: Row[]) => { r[2].captured_version = "3"; },
    (r: Row[]) => { eventAt(r, 4).sequence = "1"; }, (r: Row[]) => { eventAt(r, 4).sequence = "3"; },
    (r: Row[]) => { r[3].export_id = "33333333-3333-4333-8333-333333333333"; },
    (r: Row[]) => { eventAt(r, 3).pending_action_id = "foreign-pending"; }, (r: Row[]) => { eventAt(r, 3).dispatch_id = "foreign-dispatch"; },
    (r: Row[]) => { (r[1].summary as Row).ownership = "unsupported"; },
    (r: Row[]) => { r[0].cursor_supported = true; }, (r: Row[]) => { r[0].ordering = "timestamp"; },
    (r: Row[]) => { r[0].window_start = "2026-12-01T00:00:00Z"; }, (r: Row[]) => { end(r).history_complete = true; },
    (r: Row[]) => { end(r).completed_at = "2026-12-05T12:01:35.000000001Z"; },
  ]) await rejected(change);
});

test("redaction is a raw-file allowlist rather than a final JSON object projection", async () => {
  for (const change of [
    (r: Row[]) => { r[0].credential = "private"; }, (r: Row[]) => { eventAt(r, 3).args = { value: "private" }; },
    (r: Row[]) => { eventAt(r, 3).observer = "private"; }, (r: Row[]) => { eventAt(r, 3).reason = "private"; },
    (r: Row[]) => { (r[1].summary as Row).conversation = "private"; }, (r: Row[]) => { r[2].identity = "private"; },
    (r: Row[]) => { end(r).arbitrary_metadata = {}; },
  ]) await rejected(change);
  const valid = new TextDecoder().decode(await evidenceBytes());
  const lines = valid.trimEnd().split("\n");
  lines[3] = lines[3].replace('"event":', '"event":{"args":"hidden"},"event":');
  const prefix = new TextEncoder().encode(lines.slice(0, -1).join("\n") + "\n");
  const terminal = JSON.parse(lines.at(-1)!);
  terminal.prefix_bytes = prefix.length;
  terminal.prefix_sha256 = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", prefix)), (n) => n.toString(16).padStart(2, "0")).join("");
  const ambiguous = new TextEncoder().encode(new TextDecoder().decode(prefix) + JSON.stringify(terminal) + "\n");
  assert.equal(await parseEvidenceExport(ambiguous, investigationReference), null);
});

test("incomplete, truncated, extra-terminal and byte-corrupt responses cannot become prepared files", async () => {
  const bytes = await evidenceBytes();
  for (const bad of [bytes.slice(0, -1), bytes.slice(0, -40), new TextEncoder().encode(new TextDecoder().decode(bytes).replace(/\n/g, "\r\n")), new Uint8Array([0xff, 10]), new Uint8Array([...bytes, 10]), new Uint8Array([0xef, 0xbb, 0xbf, ...bytes])]) assert.equal(await parseEvidenceExport(bad, investigationReference), null);
  const corrupt = new Uint8Array(bytes); corrupt[corrupt.indexOf(0x74)] = 0x73;
  assert.equal(await parseEvidenceExport(corrupt, investigationReference), null);
  await rejected((r) => { r.splice(3, 0, { ...end(r) }); end(r).records_before_terminal = 8; });
  for (const field of ["records_before_terminal", "sources_declared", "sources_complete", "events_returned"]) await rejected((r) => { end(r)[field] = -1; });
  const prefixLines = new TextDecoder().decode(bytes).trimEnd().split("\n"), terminal = JSON.parse(prefixLines.at(-1)!);
  terminal.prefix_bytes = -1; prefixLines[prefixLines.length - 1] = JSON.stringify(terminal);
  assert.equal(await parseEvidenceExport(new TextEncoder().encode(prefixLines.join("\n") + "\n"), investigationReference), null);
});

test("time window and decimal boundaries preserve nanoseconds and int64 response values", async () => {
  await rejected((r) => { eventAt(r, 4).observed_at = "2026-12-05T12:01:30Z"; });
  await rejected((r) => { r[0].started_at = "2026-02-30T00:00:00Z"; r[0].window_end = r[0].started_at; });
  await rejected((r) => { eventAt(r, 3).sequence = "9007199254740993"; });
  await rejected((r) => { eventAt(r, 3).rpc_error_code = "-9223372036854775809"; });
  const rows = evidenceRecords(); rows[0].started_at = "2026-12-05T12:01:30.000000001Z"; rows[0].window_end = rows[0].started_at; eventAt(rows, 4).observed_at = "2026-12-05T12:01:30Z"; eventAt(rows, 4).rpc_error_code = "-9223372036854775808";
  assert.ok(await parseEvidenceExport(await evidenceBytes(rows), investigationReference));
});

test("a valid partial terminal remains clearly partial and cannot claim complete history", async () => {
  const rows = evidenceRecords();
  rows.splice(3, 1);
  Object.assign(rows[2], { state: "partial", rows_read: 1, events_returned: 1, first_sequence: "2", reason_codes: ["event_gap"] });
  Object.assign(end(rows), { collection_complete: false, sources_complete: 1, events_returned: 2, records_before_terminal: 6, reason_codes: ["event_gap"] });
  const partial = await parseEvidenceExport(await evidenceBytes(rows), investigationReference);
  assert.ok(partial); assert.equal(partial.terminal.collection_complete, false);
  end(rows).collection_complete = true;
  assert.equal(await parseEvidenceExport(await evidenceBytes(rows), investigationReference), null);
  await rejected((r) => { (r[0].limits as Row).max_events = 1001; });
  await rejected((r) => { r[2].rows_read = 202; });
  await rejected((r) => { r[2].events_returned = 201; });
});

test("browser file APIs only receive parser-checked immutable bytes and object URLs are revoked", async () => {
  let creates = 0, saves = 0, revokes = 0, blob: Blob | null = null;
  const download: EvidenceDownload = { createURL(value) { creates++; blob = value; return "blob:fixture"; }, saveURL(url, filename) { saves++; assert.equal(url, "blob:fixture"); assert.equal(filename, "runkite-evidence.ndjson"); }, revokeURL(url) { revokes++; assert.equal(url, "blob:fixture"); }, later(action) { action(); } };
  assert.equal(saveEvidenceExport({ bytes: new Uint8Array() } as PreparedEvidenceExport, download), false);
  assert.equal(creates, 0); assert.equal(saves, 0);
  const bytes = await evidenceBytes(), valid = await parseEvidenceExport(bytes, investigationReference);
  assert.ok(valid); valid.bytes.fill(0);
  assert.equal(saveEvidenceExport(valid, download), true);
  assert.equal(creates, 1); assert.equal(saves, 1); assert.equal(revokes, 1);
  assert.deepEqual(new Uint8Array(await blob!.arrayBuffer()), bytes);
  const throws: EvidenceDownload = { ...download, saveURL() { throw new Error("local save cancelled"); } };
  assert.throws(() => saveEvidenceExport(valid, throws)); assert.equal(revokes, 2);
});

test("application-owned zero-source evidence and unavailable managed sources keep distinct completeness", async () => {
  const rows = evidenceRecords();
  const summary = rows[1].summary as Row;
  summary.ownership = "app_owned";
  const operation = summary.operation as Row;
  Object.assign(operation, { generation: "0", run_incarnation_id: null, target_revision: null, tool_revision: null });
  summary.attempts = [];
  summary.original_run = { state: "not_applicable", status: null, current_generation: null, attempt_state: "unknown", recovery: "unknown" };
  Object.assign(summary.coverage as Row, { attempts: "not_applicable", original_run: "not_applicable", current_target: "not_applicable", candidates_observed: 0, attempts_returned: 0 });
  const terminal = end(rows);
  Object.assign(terminal, { sources_declared: 0, sources_complete: 0, events_returned: 0, records_before_terminal: 2 });
  const appRows = [rows[0], rows[1], terminal];
  const app = await parseEvidenceExport(await evidenceBytes(appRows), investigationReference);
  assert.ok(app); assert.equal(app.terminal.collection_complete, true); assert.equal(app.terminal.events_returned, 0);
  const missing = evidenceRecords();
  missing.splice(3, 2);
  Object.assign(missing[2], { state: "not_found", rows_read: 0, events_returned: 0, first_sequence: null, last_sequence: null, reason_codes: ["source_not_found"] });
  Object.assign(end(missing), { collection_complete: false, sources_complete: 1, events_returned: 1, records_before_terminal: 5, reason_codes: ["source_not_found"] });
  const partial = await parseEvidenceExport(await evidenceBytes(missing), investigationReference);
  assert.ok(partial); assert.equal(partial.terminal.collection_complete, false); assert.equal(partial.sources[0].state, "not_found");
});
