import type { OperationInvestigation } from "../api/operation-investigation-types.ts";
import type { InvestigationReference } from "../lib/operationInvestigationPaths.ts";

export const investigationReference: InvestigationReference = { kind: "pending-actions", id: "pending-v2-test", tenant: "tenant-a" };
export function investigationFixture(): OperationInvestigation {
  const run = { state: "matched", status: "running", current_generation: "9007199254740993", attempt_state: "current", recovery: "absent" };
  const attempt = { action_id: "action-unknown", version: "9223372036854775807", generation: "9007199254740993", recorded_state: "outcome_unknown", evidence_state: "outcome_unknown", created_at: "2026-12-05T12:00:00Z", updated_at: "2026-12-05T12:01:00Z", dispatch_id: "dispatch-a", response_kind: null, http_status: null, rpc_error_code: null, original_run: { ...run }, next_step: { owner: "operator", code: "reconcile_external_outcome" } };
  return {
    schema_version: 1, evaluated_at: "2026-12-05T12:02:00Z", tenant_id: "tenant-a", subject: { kind: "pending-actions", id: "pending-v2-test" }, ownership: "managed",
    operation: { agent_id: "agent-a", connector: "mcp-a", tool: "safe-tool", run_id: "run-a", run_incarnation_id: "incarnation-a", generation: "9007199254740993", args_digest: "a".repeat(64), policy_revision: `policy-v1-${"b".repeat(64)}`, target_revision: `target-v5-${"c".repeat(64)}`, tool_revision: null },
    approval: { id: "pending-v2-test", recorded_status: "approved", effective_status: "approved", required_approvals: 2, approval_count: 2, exclude_requester: true, created_at: "2026-12-05T12:00:00Z", updated_at: "2026-12-05T12:01:00Z", expires_at: null, expiry: "not_applicable", applicability: { state: "recorded_bindings_match", reason_codes: [] } },
    attempts: [attempt, { ...attempt, action_id: "action-response", version: "1", recorded_state: "response_observed", evidence_state: "response_observed", dispatch_id: "dispatch-b", response_kind: "jsonrpc_result", http_status: 200, rpc_error_code: "-9223372036854775808", original_run: { ...run }, next_step: { owner: "none", code: "response_observed_effect_unverified" } }],
    original_run: { ...run }, next_step: { owner: "operator", code: "reconcile_external_outcome" },
    coverage: { approval: "complete", attempts: "complete", original_run: "complete", current_policy: "complete", current_target: "complete", current_tool: "not_checked", candidate_limit: 100, candidates_observed: 2, attempt_limit: 20, attempts_returned: 2 },
    limitations: ["read_only_no_execution_authority", "nontransactional_snapshot", "bounded_recorded_evidence", "response_not_business_effect", "tool_schema_not_checked", "external_effects_not_verified"],
  };
}
