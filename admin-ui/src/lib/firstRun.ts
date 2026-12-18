import type { AdminAgent, AdminConnectorAction, AdminPendingAction, AdminRun, AdminSecurityPosture, CredentialLease } from "../api/types.ts";
import { adminRetainedRunHref, adminRunViewPaths } from "./adminPaths.ts";
import { connectorActionMatchesRun, connectorActionsPath, connectorActionsHref, connectorActionState } from "./connectorActions.ts";
import { investigationIdentifier, investigationSourceHref, investigationTenant, operationInvestigationHref } from "./operationInvestigationPaths.ts";
import { postureObject, postureOverlayState, posturePolicyState, postureReportAge } from "./securityPosture.ts";
import { BINDING_REGISTRATION_LABELS, parseCredentialLeaseHealth, RECORDED_TTL_LABELS } from "./credentialHealth.ts";
import { credentialLeaseHref, credentialLeasePath } from "./securityRecords.ts";

export function initialAgent(rows: Pick<AdminAgent, "tenant_id" | "agent_id">[], params: URLSearchParams, hasMore = false) {
  const tenant = params.get("tenant_id");
  const agent = params.get("agent_id");
  if (agent !== null && tenant === null && hasMore) return null;
  if (params.getAll("agent_id").length > 1 || params.getAll("tenant_id").length > 1) return null;
  const options = rows.filter((row) => tenant === null || row.tenant_id === tenant);
  if (agent !== null) {
    const matches = options.filter((row) => row.agent_id === agent);
    return matches.length === 1 ? matches[0] : null;
  }
  return options.find((row) => row.agent_id === "pending_agent") ?? options[0] ?? null;
}

// Only the plane's opening metadata frame identifies a new stream.
// Graph output (including a nested run_id) must never select Admin records.
export function openingRunId(index: number, event: string, value: unknown): string | null {
  const id = postureObject(value)?.run_id;
  return index === 0 && event === "metadata" && investigationIdentifier(id) ? id : null;
}

export function readiness(status: number, body: unknown) {
  const value = postureObject(body);
  const checks = postureObject(value?.checks);
  if (status === 503 && value?.status === "not ready") return "Not ready";
  if (status === 200 && value?.status === "ready" && checks?.store === "ok" && checks.queue === "ok"
    && Object.values(checks).every((check) => check === "ok")) return "Ready";
  return "Unknown";
}

export function policyObservation(report: AdminSecurityPosture | null, age: number, failed: boolean) {
  if (!report) return "Unknown";
  if (postureReportAge(report, age, failed) === "stale") return "Stale report";
  const policy = posturePolicyState(report.policy);
  if (policy === "disabled") return "Disabled";
  if (policy !== "active") return "Unknown";
  const state = postureOverlayState(report.overlays, report.policy, report.sampled_at);
  if (report.overlays?.last_attempt_outcome === "failed") return "Active · sync failed";
  if (state === "recent") {
    const elapsed = Date.parse(report.sampled_at) - Date.parse(report.overlays!.last_successful_check_started_at!);
    return elapsed / 1000 + age < report.overlays!.freshness_window_seconds! ? "Active · recent sync" : "Active · stale sync";
  }
  if (state === "stale") return "Active · stale sync";
  if (state === "unsupported") return "Active · sync unsupported";
  if (state === "disabled") return "Active · sync disabled";
  return "Active · sync unconfirmed";
}

export type Turn = { tenant: string; agent: string; thread: string; runId: string };
export type Observation = {
  status: string;
  incarnation?: string;
  runHref?: string | null;
  message: string;
  link?: { to: string; label: string };
  credential?: { text: string; href: string };
  partial?: boolean;
};
type Read = <T>(path: string, signal: AbortSignal) => Promise<{ data: T; nextCursor: string | null }>;
const limit = 5;
const unconfirmed: Observation = { status: "Run unconfirmed", message: "Check the original thread and Runs before sending another message." };

function revision(value: unknown) {
  return typeof value === "string" && value.length === 74 && /^policy-v1-[0-9a-f]{64}$/.test(value);
}

async function credential(action: AdminConnectorAction, read: Read, signal: AbortSignal) {
  const ref = action.credential_ref;
  const tenant = action.tenant_id;
  const href = credentialLeaseHref(ref, tenant);
  if (!ref || !href || tenant !== tenant.trim()) return;
  const unknown = { text: "Lease unconfirmed", href };
  const result = await read<CredentialLease>(credentialLeasePath(tenant, ref), signal).catch(() => null);
  const lease = result?.data;
  const owner = lease?.owner;
  if (!owner || lease?.lease_ref !== ref || owner.tenant_id !== tenant || owner.run_id !== action.run_id
    || owner.run_incarnation_id !== action.run_incarnation_id || owner.action_id !== action.action_id
    || !Number.isSafeInteger(owner.generation) || owner.generation !== action.generation
    || !action.connector || owner.consumer_id !== action.connector) return unknown;
  const health = parseCredentialLeaseHealth(lease.health);
  if (!health) return unknown;
  return { text: BINDING_REGISTRATION_LABELS[health.binding_registration.state] + " · " + RECORDED_TTL_LABELS[health.recorded_ttl.state], href };
}

// Return only presentation fields. Never retain prompts, arguments or lease bodies.
export async function readTurn(turn: Turn, read: Read, signal: AbortSignal, pinned?: string): Promise<Observation> {
  const { tenant, agent, thread, runId } = turn;
  if (!investigationTenant(tenant) || !investigationIdentifier(runId) || !agent || !thread) return unconfirmed;
  const path = adminRunViewPaths(runId, pinned ? tenant : null, pinned ?? null).detail;
  const run = (await read<AdminRun>(path, signal)).data;
  if (!run || run.tenant_id !== tenant || run.agent_id !== agent || run.thread_id !== thread || run.run_id !== runId
    || (pinned && run.incarnation_id !== pinned)) return unconfirmed;
  if (run.metadata?.simulation || run.metadata?.cache_hit) {
    return { status: "Replay or cache", message: "This result cannot confirm fresh execution." };
  }
  const status = run.status;
  if (!["success", "pending", "running", "error", "timeout", "interrupted"].includes(status)) return unconfirmed;
  const result: Observation = { status: status === "success" ? "Run succeeded" : "Run " + status,
    message: "The stored run lacks an instance ID. Check Runs before inferring a policy decision." };
  if (!investigationIdentifier(run.incarnation_id)) return result;
  result.incarnation = run.incarnation_id;
  result.runHref = adminRetainedRunHref(run);
  const scope = { tenant_id: tenant, run_id: runId };
  const [actions, approvals] = await Promise.all([
    read<AdminConnectorAction[]>(connectorActionsPath(scope, undefined, limit), signal).catch(() => null),
    read<AdminPendingAction[]>("/pending-actions?" + new URLSearchParams({ ...scope, limit: String(limit) }), signal).catch(() => null),
  ]);
  const rows = Array.isArray(actions?.data) ? actions.data : [];
  const pending = Array.isArray(approvals?.data) ? approvals.data : [];
  const matches = rows.filter((a) => a && investigationIdentifier(a.action_id) && a.agent_id === agent
    && a.thread_id === thread && connectorActionMatchesRun(a, run));
  const holds = pending.filter((a) => a && investigationIdentifier(a.id) && a.tenant_id === tenant
    && a.run_id === runId && a.agent_id === agent && a.run_incarnation_id === run.incarnation_id && revision(a.policy_revision));
  result.partial = !Array.isArray(actions?.data) || !Array.isArray(approvals?.data) || !!actions?.nextCursor
    || !!approvals?.nextCursor || rows.length !== matches.length || pending.length !== holds.length;
  const approvalHref = (id: string) => investigationSourceHref({ kind: "pending-actions", id, tenant }, "admin");
  const uncertain = matches.find((a) => a.state === "outcome_unknown" || a.state === "dispatch_intent");
  const held = holds.find((a) => a.status === "pending");
  const action = uncertain ?? matches.find((a) => a.state === "blocked") ?? matches[0];
  if (!uncertain && held) {
    result.message = "Approval requested. Review the held tool in Pending. Approval alone does not execute it.";
    result.link = { to: approvalHref(held.id), label: "Review hold" };
  } else if (action?.state === "approval_required") {
    const decision = holds.find((a) => a.id === action.pending_action_id);
    result.message = decision?.status === "denied" ? "The requested approval was denied. Inspect the decision."
      : decision?.status === "approved" ? "Approval recorded. Check the caller for execution evidence."
      : "An approval was requested. Inspect the latest decision before taking action.";
    result.link = decision ? { to: approvalHref(decision.id), label: "View decision" }
      : { to: operationInvestigationHref({ kind: "connector-actions", id: action.action_id, tenant }), label: "Investigate action" };
  } else if (action) {
    result.link = { to: operationInvestigationHref({ kind: "connector-actions", id: action.action_id, tenant }), label: "Investigate action" };
    const decision = revision(action.policy_revision) && ["allow", "deny", "pending"].includes(action.decision ?? "")
      ? "Policy decision recorded. " : "";
    result.message = uncertain ? "Dispatch unresolved. Check downstream records before any retry."
      : decision + connectorActionState(action.state).description;
    result.credential = await credential(action, read, signal);
  } else if (holds.length) {
    result.message = "An approval record exists. Check its decision and the caller’s execution separately.";
    result.link = { to: approvalHref(holds[0].id), label: "View decision" };
  } else {
    result.message = status === "success" ? "No matching policy decision confirmed. A plain echo only tests execution."
      : status === "interrupted" ? "Check the framework interrupt and resume support in Runs."
      : status === "running" || status === "pending" ? "Check runner connectivity and refresh the stored status."
      : "Inspect the run error and runner logs before retrying.";
    if (result.partial) result.link = { to: connectorActionsHref(scope), label: "Check action history" };
  }
  return result;
}
