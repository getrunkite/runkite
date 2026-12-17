import type { InvestigationOriginalRun, OperationInvestigation } from "../api/operation-investigation-types.ts";
import { connectorActionRunHref } from "./connectorActions.ts";
import { investigationIdentifier, investigationSourceHref, type InvestigationWorkspace } from "./operationInvestigationPaths.ts";
import { unresolvedAttempt } from "./operationInvestigation.ts";
import { postureInstant } from "./securityPosture.ts";

const guidance: Record<string, string> = {
  await_review: "Awaiting review",
  fresh_review_required: "Review the binding and expiry",
  caller_must_reinvoke_exact_operation: "Waiting for the managed caller",
  application_owns_execution: "Application owns execution",
  decision_denied: "Approval denied",
  review_recorded_denial: "Inspect the denial",
  reconcile_external_outcome: "Reconcile the external outcome",
  response_observed_effect_unverified: "Verify the downstream effect",
  investigate_original_run: "Investigate the original run",
  inspect_caller_records: "Check caller records",
  inspect_recorded_attempts: "Inspect each attempt",
  unsupported_continuation: "Continuation unconfirmed",
};

export function originalRunLink(report: OperationInvestigation, workspace: InvestigationWorkspace, run: InvestigationOriginalRun = report.original_run) {
  const op = report.operation;
  if (workspace !== "admin" || report.ownership !== "managed" || run.state !== "matched"
    || !investigationIdentifier(op.run_id) || !op.run_incarnation_id) return null;
  return connectorActionRunHref({
    tenant_id: report.tenant_id, run_id: op.run_id, run_incarnation_id: op.run_incarnation_id,
  }, true);
}

interface Source {
  kind: "pending-actions" | "connector-actions";
  id: string;
  generation: string;
  recorded: string;
  unresolved: boolean;
}

export interface TimelineEntry extends Source {
  phase: "created" | "updated" | "snapshot";
  href: string;
  anchor: boolean;
}

interface Group {
  utc: string | null;
  entries: TimelineEntry[];
}

// Keep full Go precision after normalizing an offset. The millisecond ISO
// formatting alone can make separate entries appear to have identical times.
function utc(value: string) {
  const fraction = /\.(\d+)(?:Z|[+-]\d\d:\d\d)$/.exec(value)?.[1].replace(/0+$/, "");
  return new Date(value).toISOString().split(".")[0] + (fraction ? "." + fraction : "") + "Z";
}

// Build a separate display index. The response keeps its selected action first.
// Rows describe record boundaries only. Never infer a vote or dispatch time.
export function operationTimeline(report: OperationInvestigation, workspace: InvestigationWorkspace) {
  const groups = new Map<bigint, Group>();
  const unplaced: Group = { utc: null, entries: [] };
  const sampled = postureInstant(report.evaluated_at);
  let unresolved = 0;
  function record(source: Source, observation: { created_at: string; updated_at: string }) {
    const created = postureInstant(observation.created_at);
    const updated = postureInstant(observation.updated_at);
    const reversed = created !== null && updated !== null && updated < created;
    const href = investigationSourceHref({ kind: source.kind, tenant: report.tenant_id, id: source.id }, workspace);
    const anchor = report.subject.kind === source.kind && report.subject.id === source.id;
    function add(time: bigint | null, value: string, phase: TimelineEntry["phase"]) {
      const entry = { ...source, phase, href, anchor };
      if (reversed || time === null || (sampled !== null && time > sampled)) {
        unplaced.entries.push(entry);
        return;
      }
      const group = groups.get(time) ?? { utc: utc(value), entries: [] };
      group.entries.push(entry);
      groups.set(time, group);
    }
    if (created === updated || reversed) {
      add(updated, observation.updated_at, "snapshot");
    } else {
      add(created, observation.created_at, "created");
      add(updated, observation.updated_at, "updated");
    }
  }
  const approval = report.approval;
  if (approval) record({
    kind: "pending-actions", id: approval.id, generation: report.operation.generation,
    recorded: approval.recorded_status, unresolved: false,
  }, approval);
  for (const attempt of report.attempts) {
    const uncertain = unresolvedAttempt(attempt);
    if (uncertain) unresolved++;
    record({
      kind: "connector-actions", id: attempt.action_id, generation: attempt.generation,
      recorded: attempt.recorded_state, unresolved: uncertain,
    }, attempt);
  }
  const ordered = [...groups.entries()].sort(([a], [b]) => a < b ? -1 : a > b ? 1 : 0).map(([, group]) => group);
  if (unplaced.entries.length) ordered.push(unplaced);
  const headline = unresolved ? guidance.reconcile_external_outcome : guidance[report.next_step.code] ?? "Inspect source records";
  return { groups: ordered, unresolved, headline };
}

const labels: Record<string, string> = {
  managed: "Managed connector operation", app_owned: "Application-owned operation", unsupported: "Unsupported evidence",
  pending: "Pending", approved: "Approval recorded", consumed: "Approval consumed", denied: "Denied", expired: "Expired",
  recorded_bindings_match: "Recorded bindings match local snapshots", stale: "Recorded bindings are stale", unavailable: "Unavailable",
  not_applicable: "Not applicable", within_window: "Within recorded window at evaluation", elapsed: "Recorded window elapsed",
  complete: "Source read complete", partial: "Partial read", not_found: "Record not found", not_checked: "Not checked",
  matched: "Original run instance matched", missing: "Original run missing", replaced: "Original run replaced",
  current: "Recorded generation matches", superseded: "Recorded generation superseded", unknown: "Unknown",
  absent: "No recovery marker recorded", required: "Manual reconciliation recorded",
  received: "Request received", blocked: "Blocked", approval_required: "Approval required", ready: "Ready recorded",
  not_dispatched: "Recorded as not dispatched", dispatch_intent: "Dispatch intent recorded", response_observed: "Response observed",
  outcome_unknown: "External outcome unknown", awaiting_review: "Awaiting review", approved_awaiting_caller: "Approval recorded, caller action required", dispatch_recorded: "Dispatch intent recorded",
};
export function investigationLabel(value: string) { return labels[value] ?? "Unsupported observation"; }
