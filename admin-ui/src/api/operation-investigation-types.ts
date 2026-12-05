import type { InvestigationSubjectKind } from "../lib/operationInvestigationPaths.ts";

export interface InvestigationNextStep { owner: string; code: string }
export interface InvestigationOriginalRun {
  state: string;
  status: string | null;
  current_generation: string | null;
  attempt_state: string;
  recovery: string;
}
export interface InvestigationApproval {
  id: string;
  recorded_status: string;
  effective_status: string;
  required_approvals: number;
  approval_count: number;
  exclude_requester: boolean;
  created_at: string;
  updated_at: string;
  expires_at: string | null;
  expiry: string;
  applicability: { state: string; reason_codes: string[] };
}
export interface InvestigationAttempt {
  action_id: string;
  version: string;
  generation: string;
  recorded_state: string;
  evidence_state: string;
  created_at: string;
  updated_at: string;
  dispatch_id: string | null;
  response_kind: string | null;
  http_status: number | null;
  rpc_error_code: string | null;
  original_run: InvestigationOriginalRun;
  next_step: InvestigationNextStep;
}
export interface OperationInvestigation {
  schema_version: 1;
  evaluated_at: string;
  tenant_id: string;
  subject: { kind: InvestigationSubjectKind; id: string };
  ownership: string;
  operation: {
    agent_id: string;
    connector: string;
    tool: string;
    run_id: string;
    run_incarnation_id: string | null;
    generation: string;
    args_digest: string;
    policy_revision: string | null;
    target_revision: string | null;
    tool_revision: string | null;
  };
  approval: InvestigationApproval | null;
  attempts: InvestigationAttempt[];
  original_run: InvestigationOriginalRun;
  next_step: InvestigationNextStep;
  coverage: {
    approval: string;
    attempts: string;
    original_run: string;
    current_policy: string;
    current_target: string;
    current_tool: string;
    candidate_limit: number;
    candidates_observed: number;
    attempt_limit: number;
    attempts_returned: number;
  };
  limitations: string[];
}
