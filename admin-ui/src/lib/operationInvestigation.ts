import type { OperationInvestigation } from "../api/operation-investigation-types.ts";
import { investigationIdentifier, investigationKind, investigationTenant, type InvestigationReference } from "./operationInvestigationPaths.ts";
import { postureTime } from "./securityPosture.ts";

export const investigationNextSteps: Record<string, string> = {
  reconcile_external_outcome: "Investigate downstream receipts and the original caller before considering another execution. A dispatch may have caused an external effect, even if a later attempt received a response.",
  response_observed_effect_unverified: "Inspect the observed response and downstream records. Receiving a response does not establish the intended business effect.",
  unsupported_continuation: "Inspect the source records and supported versions. These observations cannot establish how execution should continue.",
  investigate_original_run: "Investigate the original run instance, generation and recovery record. Do not direct a retained operation to a replacement run with the same ID.",
  caller_must_reinvoke_exact_operation: "The managed caller owns reinvocation through its existing exact-operation path. Current authority must be checked again at that boundary; this view grants none.",
  fresh_review_required: "Inspect the recorded binding, expiry and source-read reasons. Resolve them through the existing submission and review flow before considering execution.",
  await_review: "The existing approval flow owns the remaining review. Recording approval alone does not execute the operation.",
  review_recorded_denial: "Inspect the recorded denial and caller history. This view does not change the decision or start another attempt.",
  inspect_caller_records: "Inspect the caller and recorded attempt details. This observation does not establish that a request reached the downstream service.",
  inspect_recorded_attempts: "Inspect every returned attempt independently, including unknown outcomes. Approval consumption does not establish successful execution.",
  decision_denied: "A denial was recorded. Inspect independent attempts for any earlier dispatch or external effect.",
  application_owns_execution: "The application owns execution and its outcome records. Its approval decision is separate from managed connector dispatch and does not prove an application action occurred.",
};

export const investigationReasons: Record<string, string> = {
  unsupported_recorded_binding: "Recorded operation binding is unsupported",
  invalid_approval_quorum: "Recorded approval quorum is invalid",
  inconsistent_approval_status: "Recorded status and approval count disagree",
  unsupported_approval_status: "Recorded approval status is unsupported",
  policy_unavailable: "Local policy snapshot is unavailable",
  policy_revision_changed: "Local policy revision differs",
  approval_requirements_changed: "Local approval requirements differ",
  target_unavailable: "Local connector target snapshot is unavailable",
  target_revision_changed: "Local connector target revision differs",
  original_run_unavailable: "Original run instance is unavailable",
  attempt_state_unavailable: "Current recorded attempt could not be established",
  original_run_not_continuable: "Original run is terminal or requires reconciliation",
  attempt_superseded: "Recorded attempt was superseded",
  approval_expired: "Recorded approval window elapsed",
};

const sourceStates = ["complete", "partial", "not_found", "unavailable", "unsupported", "not_applicable", "not_checked"];
const pendingStates = ["pending", "approved", "consumed", "denied", "unsupported"];
const actionStates = ["received", "blocked", "approval_required", "ready", "not_dispatched", "dispatch_intent", "response_observed", "outcome_unknown", "unsupported"];
const attemptStates = ["received", "awaiting_review", "approved_awaiting_caller", "dispatch_recorded", "response_observed", "outcome_unknown", "blocked", "not_dispatched", "ready", "unsupported"];
const limitations = ["read_only_no_execution_authority", "nontransactional_snapshot", "bounded_recorded_evidence", "response_not_business_effect", "tool_schema_not_checked", "external_effects_not_verified"];
const owners = ["application", "managed_caller", "operator", "none", "unknown"];
type Row = Record<string, unknown>;
function copyJSON(value: unknown): unknown {
  const seen = new Set<object>();
  let nodes = 0, bytes = 0;
  const copy = (input: unknown, depth: number): unknown => {
    if (++nodes > 4096 || depth > 8) throw new Error("Investigation display bound");
    if (input === null || typeof input === "boolean" || typeof input === "number" && Number.isFinite(input)) return input;
    if (typeof input === "string") {
      if (input.length > 1024 || (bytes += new TextEncoder().encode(input).length) > 131072) throw new Error("Investigation display bound");
      return input;
    }
    if (!input || typeof input !== "object" || seen.has(input) || Object.getOwnPropertySymbols(input).length) throw new Error("Invalid investigation JSON");
    seen.add(input);
    try {
      if (Array.isArray(input)) {
        if (input.length > 32) throw new Error("Investigation display bound");
        return Array.from({ length: input.length }, (_, index) => {
          const descriptor = Object.getOwnPropertyDescriptor(input, String(index));
          if (!descriptor || !("value" in descriptor)) throw new Error("Invalid investigation array");
          return copy(descriptor.value, depth + 1);
        });
      }
      if (![Object.prototype, null].includes(Object.getPrototypeOf(input))) throw new Error("Invalid investigation object");
      const keys = Object.keys(input);
      if (keys.length > 32) throw new Error("Investigation display bound");
      const output: Row = Object.create(null);
      for (const key of keys) {
        const descriptor = Object.getOwnPropertyDescriptor(input, key);
        if (key.length > 64 || !descriptor || !("value" in descriptor)) throw new Error("Invalid investigation field");
        output[key] = copy(descriptor.value, depth + 1);
      }
      return output;
    } finally { seen.delete(input); }
  };
  return copy(value, 0);
}
function record(value: unknown, keys: string[]): value is Row {
  return Boolean(value && typeof value === "object" && !Array.isArray(value) && [Object.prototype, null].includes(Object.getPrototypeOf(value)) && Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key)));
}
function text(value: unknown, max = 256): value is string {
  if (typeof value !== "string" || !value.trim() || /\p{Cc}/u.test(value) || new TextEncoder().encode(value).length > max) return false;
  for (const scalar of value) if (scalar.length === 1 && scalar.charCodeAt(0) >= 0xd800 && scalar.charCodeAt(0) <= 0xdfff) return false;
  return true;
}
function one(value: unknown, choices: string[]): value is string { return typeof value === "string" && choices.includes(value); }
function nullable(value: unknown, valid: (value: unknown) => boolean): boolean { return value === null || valid(value); }
function date(value: unknown): value is string { return typeof value === "string" && (value === "0001-01-01T00:00:00Z" || postureTime(value) !== null); }
function integer(value: unknown): value is number { return typeof value === "number" && Number.isSafeInteger(value); }
function decimal(value: unknown, signed = false): value is string {
  if (typeof value !== "string" || !(signed ? /^(?:0|-?[1-9]\d*)$/ : /^(?:0|[1-9]\d*)$/).test(value) || value.length > 20) return false;
  const n = BigInt(value);
  return n >= (signed ? -9223372036854775808n : 0n) && n <= 9223372036854775807n;
}
function next(value: unknown): boolean { return record(value, ["owner", "code"]) && one(value.owner, owners) && typeof value.code === "string" && Object.hasOwn(investigationNextSteps, value.code); }
function run(value: unknown): boolean {
  return record(value, ["state", "status", "current_generation", "attempt_state", "recovery"]) && one(value.state, ["matched", "missing", "replaced", "unavailable", "unsupported", "not_applicable", "not_checked"]) && nullable(value.status, (v) => one(v, ["pending", "running", "error", "success", "timeout", "interrupted"])) && nullable(value.current_generation, (v) => decimal(v)) && one(value.attempt_state, ["current", "superseded", "unknown"]) && one(value.recovery, ["absent", "required", "unknown"]);
}
function approval(value: unknown): boolean {
  if (!record(value, ["id", "recorded_status", "effective_status", "required_approvals", "approval_count", "exclude_requester", "created_at", "updated_at", "expires_at", "expiry", "applicability"])) return false;
  const a = value.applicability;
  return investigationIdentifier(value.id) && one(value.recorded_status, pendingStates) && one(value.effective_status, [...pendingStates, "expired"]) && integer(value.required_approvals) && integer(value.approval_count) && typeof value.exclude_requester === "boolean" && date(value.created_at) && date(value.updated_at) && nullable(value.expires_at, date) && one(value.expiry, ["not_applicable", "within_window", "elapsed"]) && record(a, ["state", "reason_codes"]) && one(a.state, ["recorded_bindings_match", "stale", "unavailable", "unsupported"]) && Array.isArray(a.reason_codes) && a.reason_codes.length <= 16 && a.reason_codes.every((code) => typeof code === "string" && Object.hasOwn(investigationReasons, code));
}
function attempt(value: unknown): boolean {
  return record(value, ["action_id", "version", "generation", "recorded_state", "evidence_state", "created_at", "updated_at", "dispatch_id", "response_kind", "http_status", "rpc_error_code", "original_run", "next_step"]) && investigationIdentifier(value.action_id) && text(value.action_id, 64) && decimal(value.version) && value.version !== "0" && decimal(value.generation) && one(value.recorded_state, actionStates) && one(value.evidence_state, attemptStates) && date(value.created_at) && date(value.updated_at) && nullable(value.dispatch_id, (v) => text(v)) && nullable(value.response_kind, (v) => one(v, ["jsonrpc_error", "tool_error_reported", "jsonrpc_result", "sdk_jsonrpc_error", "sdk_tool_error_reported", "sdk_jsonrpc_result", "unverified_response"])) && nullable(value.http_status, (v) => integer(v) && v >= 100 && v <= 599) && nullable(value.rpc_error_code, (v) => decimal(v, true)) && run(value.original_run) && next(value.next_step);
}

/** Strict bounded metadata allowlist. Unknown schemas and fields are never rendered. */
export function parseOperationInvestigation(value: unknown, expected: InvestigationReference): OperationInvestigation | null {
  try {
    value = copyJSON(value);
    if (!record(value, ["schema_version", "evaluated_at", "tenant_id", "subject", "ownership", "operation", "approval", "attempts", "original_run", "next_step", "coverage", "limitations"]) || value.schema_version !== 1 || !date(value.evaluated_at) || !investigationTenant(value.tenant_id) || value.tenant_id !== expected.tenant || !record(value.subject, ["kind", "id"]) || !investigationKind(value.subject.kind) || value.subject.kind !== expected.kind || value.subject.id !== expected.id || !investigationIdentifier(value.subject.id) || !one(value.ownership, ["managed", "app_owned", "unsupported"])) return null;
    const op = value.operation;
    if (!record(op, ["agent_id", "connector", "tool", "run_id", "run_incarnation_id", "generation", "args_digest", "policy_revision", "target_revision", "tool_revision"]) || ![op.agent_id, op.connector, op.tool, op.run_id].every((v) => text(v, 255)) || !nullable(op.run_incarnation_id, (v) => text(v)) || !decimal(op.generation) || typeof op.args_digest !== "string" || (op.args_digest !== "" && !/^[0-9a-f]{64}$/.test(op.args_digest)) || !nullable(op.policy_revision, (v) => typeof v === "string" && /^policy-v1-[0-9a-f]{64}$/.test(v)) || !nullable(op.target_revision, (v) => typeof v === "string" && /^target-v[1-5]-[0-9a-f]{64}$/.test(v)) || !nullable(op.tool_revision, (v) => typeof v === "string" && /^tool-v1-[0-9a-f]{64}$/.test(v))) return null;
    if (!nullable(value.approval, approval) || !Array.isArray(value.attempts) || value.attempts.length > 20 || !value.attempts.every(attempt) || !run(value.original_run) || !next(value.next_step)) return null;
    const c = value.coverage;
    if (!record(c, ["approval", "attempts", "original_run", "current_policy", "current_target", "current_tool", "candidate_limit", "candidates_observed", "attempt_limit", "attempts_returned"]) || ![c.approval, c.attempts, c.original_run, c.current_policy, c.current_target].every((v) => one(v, sourceStates)) || c.current_tool !== "not_checked" || c.candidate_limit !== 100 || !integer(c.candidates_observed) || c.candidates_observed < 0 || c.candidates_observed > 100 || c.attempt_limit !== 20 || c.attempts_returned !== value.attempts.length) return null;
    if (!Array.isArray(value.limitations) || value.limitations.length !== limitations.length || new Set(value.limitations).size !== limitations.length || !value.limitations.every((v) => one(v, limitations))) return null;
    const attempts = value.attempts as OperationInvestigation["attempts"];
    if (new Set(attempts.map((a) => a.action_id)).size !== attempts.length) return null;
    if (expected.kind === "pending-actions" && (!value.approval || (value.approval as Row).id !== expected.id)) return null;
    if (expected.kind === "connector-actions" && attempts[0]?.action_id !== expected.id) return null;
    return structuredClone(value) as unknown as OperationInvestigation;
  } catch { return null; }
}

export function unresolvedAttempt(a: OperationInvestigation["attempts"][number]): boolean {
  return a.evidence_state === "outcome_unknown" || a.evidence_state === "dispatch_recorded"
    || a.recorded_state === "outcome_unknown" || a.recorded_state === "dispatch_intent";
}
export function investigationHasUnknownOutcome(value: OperationInvestigation): boolean {
  return value.attempts.some(unresolvedAttempt);
}
export function investigationHasPartialReads(value: OperationInvestigation): boolean {
  return [value.coverage.approval, value.coverage.attempts, value.coverage.original_run, value.coverage.current_policy, value.coverage.current_target].some((v) => v !== "complete" && v !== "not_applicable");
}
export function investigationTime(value: string | null): string {
  return value === null || value.startsWith("0001-") ? "Not established" : value.endsWith("Z") ? value : new Date(value).toISOString();
}
