import { evidenceByteLimit } from "../api/evidence-export.ts";
import type { OperationInvestigation } from "../api/operation-investigation-types.ts";
import { parseOperationInvestigation } from "./operationInvestigation.ts";
import { investigationIdentifier, type InvestigationReference } from "./operationInvestigationPaths.ts";
import { postureTime } from "./securityPosture.ts";
import { parseUniqueEvidenceJSON } from "./evidenceExportJSON.ts";

type Row = Record<string, unknown>;
export interface EvidenceManifest {
  type: "manifest"; schema_version: 1; export_id: string; tenant_id: string; subject: InvestigationReferenceSubject;
  started_at: string; window_start: null; window_end: string;
  limits: { max_bytes: 1048576; max_events: 1000; per_action_events: 200; max_sources: 20; max_candidates: 100; deadline_seconds: 5 };
  ordering: "investigation_attempt_order_then_sequence_asc"; cursor_supported: false; omitted_sources: string[];
}
interface InvestigationReferenceSubject { kind: InvestigationReference["kind"]; id: string }
export interface EvidenceSource {
  type: "source"; export_id: string; action_id: string; captured_version: string; state: string;
  rows_read: number; events_returned: number; first_sequence: string | null; last_sequence: string | null; reason_codes: string[];
}
export interface EvidenceTerminal {
  type: "completeness"; schema_version: 1; export_id: string; tenant_id: string; subject: InvestigationReferenceSubject;
  completed_at: string; collection_complete: boolean; history_complete: false;
  sources_declared: number; sources_complete: number; events_returned: number; records_before_terminal: number;
  prefix_bytes: number; prefix_sha256: string; reason_codes: string[];
}
export interface PreparedEvidenceExport {
  readonly bytes: Uint8Array;
  readonly manifest: EvidenceManifest;
  readonly summary: OperationInvestigation;
  readonly sources: EvidenceSource[];
  readonly terminal: EvidenceTerminal;
}

export const evidenceReasonLabels: Record<string, string> = {
  investigation_partial: "The investigation contains partial, missing or unsupported source observations.",
  source_not_found: "An action source was not found.", source_unavailable: "An action source was unavailable.",
  source_changed: "An action source changed while its events were read.", source_unsupported: "An action source is unsupported.",
  source_not_collected: "An action source was not collected.", source_invalid: "An action source was invalid.",
  source_version_mismatch: "An action source version did not match the captured investigation.",
  source_limit: "The source collection limit was reached.", unexpected_source: "An unexpected source was excluded.",
  duplicate_source: "A repeated source was excluded.", event_limit: "An event collection limit was reached.",
  byte_limit: "The evidence byte limit was reached.", event_gap: "Retained event sequences have a gap.",
  event_invalid: "An invalid event was excluded.", event_outside_window: "An event was outside the recorded time window.",
  collection_deadline: "The collection deadline was reached.",
};
const omittedSources = ["general_audit", "credential_leases", "conversations", "provider_receipts", "push_delivery_state"];
const sourceStates = ["complete", "partial", "not_found", "unavailable", "changed", "unsupported", "not_collected"];
const eventStates = ["received", "blocked", "approval_required", "ready", "not_dispatched", "dispatch_intent", "response_observed", "outcome_unknown"];
const eventKinds = ["received", "decision", "dispatch_intent", "observation", "observation_missing"];
const responseKinds = ["jsonrpc_error", "tool_error_reported", "jsonrpc_result", "sdk_jsonrpc_error", "sdk_tool_error_reported", "sdk_jsonrpc_result", "unverified_response"];
const checkedExports = new WeakMap<object, Uint8Array>();
function record(value: unknown, keys: string[]): value is Row {
  return value !== null && typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key));
}
function integer(value: unknown, max: number): value is number { return typeof value === "number" && Number.isSafeInteger(value) && value >= 0 && value <= max; }
function decimal(value: unknown, signed = false): value is string {
  if (typeof value !== "string" || value.length > 20 || !(signed ? /^(?:0|-?[1-9]\d*)$/ : /^[1-9]\d*$/).test(value)) return false;
  const n = BigInt(value); return n >= (signed ? -9223372036854775808n : 1n) && n <= 9223372036854775807n;
}
function time(value: unknown): value is string { return typeof value === "string" && value.endsWith("Z") && postureTime(value) !== null; }
function instant(value: string): bigint {
  const fraction = /\.(\d{1,9})Z$/.exec(value)?.[1] ?? "";
  return BigInt(Date.parse(value)) * 1_000_000n + BigInt(fraction.padEnd(9, "0").slice(3));
}
function codes(value: unknown): value is string[] { return Array.isArray(value) && value.length <= Object.keys(evidenceReasonLabels).length && new Set(value).size === value.length && value.every((v) => typeof v === "string" && Object.hasOwn(evidenceReasonLabels, v)); }
function subject(value: unknown, reference: InvestigationReference): boolean { return record(value, ["kind", "id"]) && value.kind === reference.kind && value.id === reference.id; }
function nullable(value: unknown, valid: (v: unknown) => boolean): boolean { return value === null || valid(value); }
function member(value: unknown, values: string[]): boolean { return typeof value === "string" && values.includes(value); }
function validEvent(value: unknown, action: string, exportID: string, windowEnd: bigint, version: bigint, pendingID: string | null, dispatchID: string | null): value is Row {
  if (!record(value, ["type", "export_id", "event"]) || value.type !== "event" || value.export_id !== exportID) return false;
  const event = value.event;
  return record(event, ["action_id", "sequence", "kind", "observed_at", "state", "decision", "authorization_source", "pending_action_id", "dispatch_id", "response_kind", "http_status", "rpc_error_code"])
    && event.action_id === action && decimal(event.sequence) && BigInt(event.sequence) <= version && member(event.kind, eventKinds)
    && time(event.observed_at) && instant(event.observed_at) < windowEnd && member(event.state, eventStates)
    && nullable(event.decision, (v) => member(v, ["allow", "deny", "pending"])) && nullable(event.authorization_source, (v) => member(v, ["policy", "approved_capability", "break_glass"]))
    && nullable(event.pending_action_id, (v) => investigationIdentifier(v) && v === pendingID) && nullable(event.dispatch_id, (v) => investigationIdentifier(v) && v === dispatchID)
    && nullable(event.response_kind, (v) => member(v, responseKinds)) && nullable(event.http_status, (v) => integer(v, 599) && v >= 100) && nullable(event.rpc_error_code, (v) => decimal(v, true));
}

/** Validates the entire exact-byte collection before it can become saveable. */
export async function parseEvidenceExport(bytes: Uint8Array, reference: InvestigationReference): Promise<PreparedEvidenceExport | null> {
  try {
    if (!bytes.length || bytes.length > evidenceByteLimit || bytes.at(-1) !== 10 || bytes.includes(13) || bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf) return null;
    const text = new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    const lines = text.slice(0, -1).split("\n");
    if (lines.length < 3 || lines.length > 1023 || lines.some((line) => !line)) return null;
    const records = lines.map(parseUniqueEvidenceJSON);
    const manifest = records[0];
    if (!record(manifest, ["type", "schema_version", "export_id", "tenant_id", "subject", "started_at", "window_start", "window_end", "limits", "ordering", "cursor_supported", "omitted_sources"]) || manifest.type !== "manifest" || manifest.schema_version !== 1 || typeof manifest.export_id !== "string" || !/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(manifest.export_id) || manifest.export_id === "00000000-0000-0000-0000-000000000000" || manifest.tenant_id !== reference.tenant || !subject(manifest.subject, reference) || !time(manifest.started_at) || manifest.window_start !== null || manifest.window_end !== manifest.started_at || manifest.ordering !== "investigation_attempt_order_then_sequence_asc" || manifest.cursor_supported !== false || !Array.isArray(manifest.omitted_sources) || JSON.stringify(manifest.omitted_sources) !== JSON.stringify(omittedSources)) return null;
    const limits = manifest.limits;
    if (!record(limits, ["max_bytes", "max_events", "per_action_events", "max_sources", "max_candidates", "deadline_seconds"]) || limits.max_bytes !== evidenceByteLimit || limits.max_events !== 1000 || limits.per_action_events !== 200 || limits.max_sources !== 20 || limits.max_candidates !== 100 || limits.deadline_seconds !== 5) return null;
    const investigation = records[1];
    if (!record(investigation, ["type", "export_id", "summary"]) || investigation.type !== "investigation" || investigation.export_id !== manifest.export_id) return null;
    const summary = parseOperationInvestigation(investigation.summary, reference);
    if (!summary || !time(summary.evaluated_at) || instant(summary.evaluated_at) < instant(manifest.started_at)) return null;
    const terminal = records.at(-1);
    if (!record(terminal, ["type", "schema_version", "export_id", "tenant_id", "subject", "completed_at", "collection_complete", "history_complete", "sources_declared", "sources_complete", "events_returned", "records_before_terminal", "prefix_bytes", "prefix_sha256", "reason_codes"]) || terminal.type !== "completeness" || terminal.schema_version !== 1 || terminal.export_id !== manifest.export_id || terminal.tenant_id !== reference.tenant || !subject(terminal.subject, reference) || !time(terminal.completed_at) || instant(terminal.completed_at) < instant(summary.evaluated_at) || typeof terminal.collection_complete !== "boolean" || terminal.history_complete !== false || !integer(terminal.sources_declared, 20) || !integer(terminal.sources_complete, terminal.sources_declared) || !integer(terminal.events_returned, 1000) || terminal.records_before_terminal !== records.length - 1 || !integer(terminal.prefix_bytes, evidenceByteLimit) || typeof terminal.prefix_sha256 !== "string" || !/^[0-9a-f]{64}$/.test(terminal.prefix_sha256) || !codes(terminal.reason_codes)) return null;
    if (instant(terminal.completed_at) - instant(manifest.started_at) > 5_000_000_000n && !terminal.reason_codes.includes("collection_deadline")) return null;
    const prefix = new TextEncoder().encode(lines.slice(0, -1).join("\n") + "\n");
    if (terminal.prefix_bytes !== prefix.byteLength) return null;
    const digest = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", prefix)), (v) => v.toString(16).padStart(2, "0")).join("");
    if (digest !== terminal.prefix_sha256) return null;
    const terminalReasons = terminal.reason_codes;
    const sources: EvidenceSource[] = [];
    let position = 2, events = 0;
    for (const attempt of summary.attempts) {
      const source = records[position++];
      if (!record(source, ["type", "export_id", "action_id", "captured_version", "state", "rows_read", "events_returned", "first_sequence", "last_sequence", "reason_codes"]) || source.type !== "source" || source.export_id !== manifest.export_id || source.action_id !== attempt.action_id || source.captured_version !== attempt.version || !member(source.state, sourceStates) || !integer(source.rows_read, 201) || !integer(source.events_returned, 200) || source.events_returned > source.rows_read || !nullable(source.first_sequence, decimal) || !nullable(source.last_sequence, decimal) || !codes(source.reason_codes) || !source.reason_codes.every((code) => terminalReasons.includes(code))) return null;
      let prior = 0n, first: string | null = null, last: string | null = null;
      for (let i = 0; i < source.events_returned; i++) {
        const event = records[position++];
        if (!validEvent(event, attempt.action_id, manifest.export_id, instant(manifest.window_end as string), BigInt(attempt.version), summary.approval?.id ?? null, attempt.dispatch_id)) return null;
        const sequence = (event.event as Row).sequence as string;
        if (BigInt(sequence) <= prior || source.state === "complete" && BigInt(sequence) !== prior + 1n) return null;
        prior = BigInt(sequence); first ??= sequence; last = sequence; events++;
      }
      if (source.first_sequence !== first || source.last_sequence !== last) return null;
      if (source.state === "complete" ? source.reason_codes.length !== 0 || prior !== BigInt(attempt.version) || source.events_returned !== source.rows_read : source.reason_codes.length === 0 || source.state !== "partial" && source.events_returned !== 0) return null;
      sources.push(source as unknown as EvidenceSource);
    }
    if (position !== records.length - 1 || sources.length !== terminal.sources_declared || events !== terminal.events_returned || sources.filter((s) => s.state === "complete").length !== terminal.sources_complete) return null;
    const sourceIncomplete = instant(terminal.completed_at) - instant(manifest.started_at) > 5_000_000_000n || summary.ownership === "unsupported" || sources.some((s) => s.state !== "complete") || [summary.coverage.approval, summary.coverage.attempts, summary.coverage.original_run, summary.coverage.current_policy, summary.coverage.current_target].some((state) => state !== "complete" && state !== "not_applicable");
    if (terminal.collection_complete !== (terminal.reason_codes.length === 0) || terminal.collection_complete && sourceIncomplete) return null;
    const result: PreparedEvidenceExport = { bytes: new Uint8Array(bytes), manifest: manifest as unknown as EvidenceManifest, summary, sources, terminal: terminal as unknown as EvidenceTerminal };
    checkedExports.set(result, new Uint8Array(bytes));
    return result;
  } catch { return null; }
}

export interface EvidenceDownload { createURL: (blob: Blob) => string; revokeURL: (url: string) => void; saveURL: (url: string, filename: string) => void; later: (action: () => void) => void }
/** Only a fully checked collection can reach browser file APIs. */
export function saveEvidenceExport(evidence: PreparedEvidenceExport, download: EvidenceDownload): boolean {
  const checkedBytes = checkedExports.get(evidence);
  if (!checkedBytes) return false;
  const url = download.createURL(new Blob([new Uint8Array(checkedBytes).buffer], { type: "application/x-ndjson" }));
  try { download.saveURL(url, "runkite-evidence.ndjson"); }
  finally { download.later(() => download.revokeURL(url)); }
  return true;
}
