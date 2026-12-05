import { investigationFixture } from "./operationInvestigation.ts";

export const evidenceFixtureID = "22222222-2222-4222-8222-222222222222";
export function evidenceRecords(): Record<string, unknown>[] {
  const summary = investigationFixture();
  summary.evaluated_at = "2026-12-05T12:01:30.1Z";
  summary.attempts[0].version = "2"; summary.attempts[1].version = "1";
  const event = (action: string, sequence: string, kind: string, state: string, observed = "2026-12-05T12:00:00Z") => ({ type: "event", export_id: evidenceFixtureID, event: { action_id: action, sequence, kind, observed_at: observed, state, decision: null, authorization_source: null, pending_action_id: summary.approval!.id, dispatch_id: null, response_kind: null, http_status: null, rpc_error_code: null } });
  return [
    { type: "manifest", schema_version: 1, export_id: evidenceFixtureID, tenant_id: "tenant-a", subject: summary.subject, started_at: "2026-12-05T12:01:30Z", window_start: null, window_end: "2026-12-05T12:01:30Z", limits: { max_bytes: 1048576, max_events: 1000, per_action_events: 200, max_sources: 20, max_candidates: 100, deadline_seconds: 5 }, ordering: "investigation_attempt_order_then_sequence_asc", cursor_supported: false, omitted_sources: ["general_audit", "credential_leases", "conversations", "provider_receipts", "push_delivery_state"] },
    { type: "investigation", export_id: evidenceFixtureID, summary },
    { type: "source", export_id: evidenceFixtureID, action_id: "action-unknown", captured_version: "2", state: "complete", rows_read: 2, events_returned: 2, first_sequence: "1", last_sequence: "2", reason_codes: [] },
    event("action-unknown", "1", "received", "received"), event("action-unknown", "2", "observation", "outcome_unknown", "2026-12-05T12:01:00Z"),
    { type: "source", export_id: evidenceFixtureID, action_id: "action-response", captured_version: "1", state: "complete", rows_read: 1, events_returned: 1, first_sequence: "1", last_sequence: "1", reason_codes: [] },
    event("action-response", "1", "observation", "response_observed", "2026-12-05T12:01:00Z"),
    { type: "completeness", schema_version: 1, export_id: evidenceFixtureID, tenant_id: "tenant-a", subject: summary.subject, completed_at: "2026-12-05T12:01:30.2Z", collection_complete: true, history_complete: false, sources_declared: 2, sources_complete: 2, events_returned: 3, records_before_terminal: 7, prefix_bytes: 0, prefix_sha256: "", reason_codes: [] },
  ];
}
export async function evidenceBytes(records = evidenceRecords()): Promise<Uint8Array> {
  const prefix = new TextEncoder().encode(records.slice(0, -1).map((r) => JSON.stringify(r)).join("\n") + "\n");
  const terminal = records.at(-1)!;
  terminal.prefix_bytes = prefix.byteLength;
  terminal.prefix_sha256 = Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256", prefix)), (v) => v.toString(16).padStart(2, "0")).join("");
  return new TextEncoder().encode(new TextDecoder().decode(prefix) + JSON.stringify(terminal) + "\n");
}
