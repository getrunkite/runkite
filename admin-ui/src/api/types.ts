// Mirrors internal/api/admin.go's response shapes and internal/models.
// Kept hand-written rather than codegen'd from Go structs -- the JSON
// surface here is small and stable enough that a codegen step would add
// more build complexity than it saves.

// Optional nested fields preserve unknowns on partial/older responses. Runtime
// parsing validates the versioned process envelope and each displayed value.
export interface AdminSecurityPosture {
  schema_version: 1;
  scope: "http_process";
  instance_id: string;
  instance_started_at: string;
  sampled_at: string;
  caller?: { authenticated?: boolean; strict_permissions?: boolean; management_access?: string; can_manage_governance?: boolean };
  backend?: { overlay_snapshots?: boolean; decision_audit?: boolean; protected_actions?: boolean; action_deliveries?: boolean };
  policy?: { configured?: boolean; state?: string; reason_code?: string; source?: string; revision?: string; overlay_authority?: OverlayAuthoritySnapshot };
  overlays?: {
    supported?: boolean; state?: string; reason_code?: string; source?: string; freshness_window_seconds?: number;
    applied_fingerprint?: string; applied_policy_revision?: string; last_attempt_started_at?: string; last_attempt_completed_at?: string;
    last_attempt_outcome?: string; last_successful_check_started_at?: string; last_successful_check_at?: string; last_applied_at?: string;
  };
  audit?: { required?: boolean; auditor_attached?: boolean; enforcement?: string; last_write?: { result?: string; started_at?: string; observed_at?: string; policy_revision?: string; clock_anomaly?: boolean; last_success_at?: string; last_failure_at?: string } };
  action_evidence?: { configured?: boolean; store_supported?: boolean; state?: string; reason_code?: string };
  workers?: { state?: string; reason_code?: string; required_assignment_identity_version?: number };
  qualification?: { state?: string; reason_code?: string };
}

export interface PreviewGrant {
  id?: string; tenant_id: string; agent_id: string; connector: string;
  tools?: { allow?: string[]; deny?: string[] };
}
export interface PreviewHITL {
  id?: string; tenant_id: string; agent_id?: string; connector: string; tools?: string[];
}
export interface PreviewOverlays { grants: PreviewGrant[]; mandatory_hitl: PreviewHITL[] }
export interface AdminPolicyPreviewSource {
  schema_version: 1; source: "active_http_process_policy"; instance_id: string; sampled_at: string;
  preview_only: true; authorizes_execution: false;
  source_digest: string; policy_revision: string; overlay_digest: string;
  overlays: PreviewOverlays; remote_policy: boolean; remote_policy_revision: string;
  overlay_authority?: OverlayAuthoritySnapshot;
}
export interface PreviewOutcome {
  status: "determinate" | "indeterminate"; effect?: "allow" | "deny" | "pending";
  reason_code?: string; rule_id?: string; remote_fixture: boolean;
}
export interface PreviewRowDiff { added: string[]; removed: string[]; changed: string[] }
export interface AdminPolicyPreviewResult {
  schema_version: 1; source: "active_http_process_policy"; instance_id: string; sampled_at: string;
  preview: {
    schema_version: 1; preview_only: true; applied: false; authorizes_execution: false;
    evaluation_scope: "active_policy_evaluator"; omitted_live_gates: string[];
    source_digest: string; baseline_policy_revision: string; candidate_policy_revision: string;
    candidate_revision_scope?: "hypothetical_from_baseline";
    baseline_overlay_digest: string; candidate_overlay_digest: string;
    baseline_overlay_authority?: OverlayAuthoritySnapshot;
    diff: { grants: PreviewRowDiff; mandatory_hitl: PreviewRowDiff };
    cases: { id: string; baseline: PreviewOutcome; candidate: PreviewOutcome }[];
  };
}

export interface AdminOverview {
  total_agents: number;
  total_threads: number;
  threads_by_status: Record<string, number>;
  total_runs: number;
  runs_by_status: Record<string, number>;
  connector_count: number;
  cron_schedule_count: number;
}

// Mirrors internal/models.RunManifest -- a frozen snapshot of what a run
// was authorized to do at dispatch time, stored at run.metadata.run_manifest.
export interface RunManifest {
  schema_version: number;
  captured_at: string;
  tenant_id: string;
  agent_id: string;
  requested_alias?: string;
  agent_version?: number;
  runner_kind: string;
  /** Frozen admission choice. Older manifests omit this field. */
  crash_recovery?: string;
  connector_needs?: string[];
  /** Absent = no in-graph tool allowlist (unrestricted). Present, even
   *  empty, = runner must refuse every tool not listed. */
  allowed_tools?: string[];
  policy_fail_closed: boolean;
  principal?: { identity?: string; permissions?: string[]; verified_identity?: boolean; identity_provenance?: IdentityProvenance };
  parent_run_id?: string;
  depth?: number;
}

export interface AdminAgent {
  tenant_id: string;
  agent_id: string;
  name: string;
  description?: string;
  metadata?: Record<string, unknown>;
  capabilities?: Record<string, unknown>;
  version: number;
}

export interface AdminAgentSchema {
  agent_id: string;
  input_schema: Record<string, unknown>;
  output_schema: Record<string, unknown>;
  state_schema?: Record<string, unknown>;
  config_schema?: Record<string, unknown>;
}

export interface AdminAgentVersion {
  tenant_id: string;
  agent_id: string;
  version: number;
  name: string;
  description?: string;
  metadata?: Record<string, unknown>;
  capabilities?: Record<string, unknown>;
  created_at: string;
}

export interface AdminRegistryEntry {
  tenant_id: string;
  name: string;
  display_name?: string;
  description?: string;
  author?: string;
  tags?: string[];
  source_type: string;
  source_ref: string;
  metadata?: Record<string, unknown>;
  /** Stored metadata JSON for lossless saves; parsed metadata can round numbers. */
  metadata_json?: string;
  version: number;
  created_at: string;
  updated_at: string;
}

export interface AdminRegistryEntryVersion {
  tenant_id: string;
  name: string;
  version: number;
  display_name?: string;
  description?: string;
  author?: string;
  tags?: string[];
  source_type: string;
  source_ref: string;
  created_at: string;
}

export interface AdminThread {
  tenant_id: string;
  thread_id: string;
  status: string;
  metadata: Record<string, unknown>;
  values?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface AdminRun {
  /** SQL-generated proof of this stored run instance; absent on unsupported stores. */
  incarnation_id?: string;
  tenant_id: string;
  run_id: string;
  thread_id?: string;
  agent_id?: string;
  assistant_id?: string;
  status: string;
  created_at: string;
  updated_at: string;
  metadata: Record<string, unknown>;
  input?: unknown;
  config?: unknown;
  output?: unknown;
  error?: string;
  /** Set when this run was created via A2A delegation from another run. */
  parent_run_id?: string;
  /** Top of the A2A delegation tree (equals run_id for a root run). */
  root_run_id?: string;
  /** 0 for a top-level run; parent.depth + 1 for a delegated child. */
  depth?: number;
}

/** Configured routing only. This does not report a successful network probe. */
export interface ConnectorDestinationPolicy {
  name: string;
  revision: string;
  proxy_mode: "direct";
  scope: "mcp_oauth_http";
}

export interface AdminConnector {
  name: string;
  type: string;
  mcp?: string;
  mcp_tools_only?: boolean;
  circuit_breaker_state?: string;
  destination_policy?: ConnectorDestinationPolicy;
}

export interface AdminCronPreview {
  computed_at: string;
  status: "scheduled" | "disabled" | "invalid_expression" | "no_future_fire" | "relative_interval_unavailable";
  next_fire_at?: string;
  effective_timezone?: string;
  timezone_fallback?: boolean;
}

export interface AdminCronSchedule {
  tenant_id?: string;
  name: string;
  agent_id: string;
  expression: string;
  timezone: string;
  enabled: boolean;
  created_at: string;
  updated_at: string;
  thread_id: string;
  thread_available: boolean;
  history_status: "available" | "empty" | "unavailable";
  next_fire_preview?: AdminCronPreview;
  latest_run?: Pick<AdminRun, "run_id" | "incarnation_id" | "agent_id" | "status" | "created_at" | "updated_at">;
}

export interface AdminWebhookDeadLetter {
  id: string;
  tenant_id: string;
  url: string;
  event_type: string;
  run_id: string;
  error: string;
  attempts: number;
  failed_at: string;
}

/** Policy decision row from GET /admin-api/audit-events (SQL backends). */
export interface AdminAuditEvent {
  id: string;
  ts: string;
  tenant_id: string;
  actor?: string;
  action: string;
  resource_type?: string;
  resource_id?: string;
  decision: string;
  reason_code?: string;
  rule_id?: string;
  latency_ms?: number;
  run_id?: string;
  generation?: number;
  agent_id?: string;
  connector?: string;
  tool?: string;
  attrs?: Record<string, unknown>;
  trace_id?: string;
}

/** Durable connector grant overlay from GET /admin-api/policy-grants. */
export interface AdminPolicyGrant {
  id: string;
  tenant_id: string;
  agent_id: string;
  connector: string;
  tools?: { allow?: string[]; deny?: string[] };
  created_at?: string;
  updated_at?: string;
}

/** Connector HITL row from GET /admin-api/pending-actions. */
export interface PendingActionApproval {
  pending_action_id: string;
  reviewer_identity: string;
  reviewed_at: string;
}

export interface AdminPendingAction {
  id: string;
  run_id: string;
  run_incarnation_id?: string;
  target_revision?: string;
  policy_revision?: string;
  tool_revision?: string;
  requester_identity?: string;
  required_approvals?: number;
  approval_count?: number;
  exclude_requester?: boolean;
  approvals?: PendingActionApproval[];
  generation: number;
  tenant_id: string;
  agent_id: string;
  connector: string;
  tool: string;
  rule_id?: string;
  reason?: string;
  reason_code?: string;
  status: string;
  args_digest?: string;
  args?: Record<string, unknown>;
  decided_by?: string;
  expires_at?: string;
  created_at: string;
  updated_at: string;
}

/** Active kill/pause flag from GET /admin-api/kill-switches. */
export interface AdminKillSwitch {
  id: string;
  tenant_id: string;
  agent_id?: string;
  pause_only: boolean;
  reason?: string;
  created_by?: string;
  created_at?: string;
  updated_at?: string;
}

/** POST /admin-api/kill-switches response. */
export interface AdminKillSwitchCreateResponse {
  kill_switch: AdminKillSwitch;
  cancelled: number;
}

/** Durable mandatory HITL overlay from GET /admin-api/mandatory-hitl. */
export interface AdminMandatoryHITLRule {
  id: string;
  tenant_id: string;
  agent_id?: string;
  connector: string;
  tools?: string[];
  created_at?: string;
  updated_at?: string;
}

/** Active break-glass window from GET /admin-api/break-glass. */
export interface AdminBreakGlassWindow {
  id: string;
  tenant_id: string;
  agent_id?: string;
  reason: string;
  created_by?: string;
  starts_at: string;
  expires_at: string;
  created_at?: string;
  updated_at?: string;
}

/** Usage rollup row from GET /admin-api/usage/summary. */
export interface AdminUsageSummaryRow {
  day: string;
  tenant_id: string;
  agent_id: string;
  tokens_in: number;
  tokens_out: number;
  usd_estimate: number;
  run_count: number;
}


/** Open reservation totals from GET /admin-api/usage/holds. */
export interface AdminUsageHoldsSummary {
  count: number;
  usd_hold: number;
  tokens_hold: number;
}

export interface FinOpsModelPrice {
  input_per_1k: number;
  output_per_1k: number;
}

export interface FinOpsBudgetCap {
  max_usd_per_day?: number;
  max_tokens_per_day?: number;
  max_runs_per_day?: number;
  soft?: boolean;
}

export interface FinOpsConfigPayload {
  pricebook?: Record<string, FinOpsModelPrice>;
  budgets?: {
    tenants?: Record<string, FinOpsBudgetCap>;
    agents?: Record<string, FinOpsBudgetCap>;
  };
  alerts?: { soft_pct?: number };
  on_hard_breach?: string;
  routing?: {
    enabled?: boolean;
    soft_pct?: number;
    aliases?: Record<string, string[]>;
  };
  reservation?: {
    usd_per_run?: number;
    tokens_per_run?: number;
    hold_ttl?: string;
  };
}

export interface AdminFinOpsView {
  file: FinOpsConfigPayload;
  overlay: FinOpsConfigPayload;
  effective: FinOpsConfigPayload;
  has_overlay: boolean;
  meta?: {
    id: string;
    updated_at: string;
    updated_by?: string;
  };
}

/** Metadata-only evidence for a managed MCP tools/call request. */
export interface AdminConnectorAction {
  vault_issue_request_id?: string;
  identity_provenance?: IdentityProvenance;
  workload_identity?: WorkloadProvenance;
  delegation_contract?: DelegationContract;
  export_sink_id?: string;
  action_id: string;
  tenant_id: string;
  run_id: string;
  run_created_at: string;
  run_incarnation_id: string;
  thread_id: string;
  generation: number;
  agent_id: string;
  agent_version: number;
  principal?: string;
  connector: string;
  tool: string;
  transport: string;
  args_digest: string;
  state: string;
  version: number;
  created_at: string;
  updated_at: string;
  decision?: string;
  reason_code?: string;
  rule_id?: string;
  authorization_source?: string;
  pending_action_id?: string;
  break_glass_id?: string;
  policy_revision?: string | null;
  target_revision?: string | null;
  tool_revision?: string | null;
  credential_ref?: string | null;
  trace_id?: string;
  dispatch_id?: string;
  dispatch_deadline_at?: string | null;
  response_kind?: string;
  http_status?: number | null;
  rpc_error_code?: number | null;
  response_digest?: string;
  response_bytes?: number | null;
}

export interface AdminConnectorActionEvent {
  vault_issue_request_id?: string;
  action_id: string;
  tenant_id: string;
  sequence: number;
  mutation_id: string;
  kind: string;
  observed_at: string;
  observer: string;
  state: string;
  decision?: string;
  reason_code?: string;
  rule_id?: string;
  authorization_source?: string;
  pending_action_id?: string;
  break_glass_id?: string;
  dispatch_id?: string;
  response_kind?: string;
  http_status?: number | null;
  rpc_error_code?: number | null;
  response_digest?: string;
  response_bytes?: number | null;
}

export interface AdminConnectorActionDetail {
  action: AdminConnectorAction;
  events: AdminConnectorActionEvent[];
  run_available: boolean;
  events_truncated?: boolean;
}

/** Metadata only. Provider handles and credential values are never returned. */
/** A serving-replica metadata projection, never proof of scoped provider access. */
export interface CredentialLeaseHealth {
  schema_version: 1;
  evaluated_at: string;
  scope: "serving_replica";
  binding_registration: {
    state: "current" | "superseded" | "retired_only" | "unregistered" | "inconsistent";
    recorded_revision_registered: boolean;
    active_revision: string | null;
  };
  provider_reference: { kind: "vault_database" | "unreported"; revision: string | null };
  recorded_ttl: { state: "not_established" | "within_recorded_ttl" | "elapsed" };
  revocation: { state: "not_requested" | "cleanup_requested" | "intent_recorded" | "unconfirmed" | "provider_confirmed_revoked" | "provider_confirmed_absent" | "not_issued" | "unknown" };
  access_verification: {
    state: "unverified";
    reason_code: "no_scoped_check_recorded";
    checked_at: null;
    valid_until: null;
  };
}

export interface CredentialProviderCheckAvailability {
  schema_version: 1;
  state: "available" | "disabled" | "unregistered" | "inconsistent";
  profile_revision: string | null;
  can_check: boolean;
}
export type CredentialProviderCapability = "not_observed" | "reported_present" | "reported_missing";
export interface CredentialProviderCheckReceipt {
  schema_version: 1;
  check_id: string;
  snapshot_id: string;
  scope: "historical_serving_replica";
  tenant_id: string;
  lease_ref: string;
  binding_revision: string;
  profile_revision: string;
  started_at: string;
  completed_at: string;
  evidence_expires_at: string | null;
  self_lookup: "not_checked" | "accepted" | "denied" | "unavailable" | "malformed" | "limited_use" | "unsupported_token";
  capabilities: { issue: CredentialProviderCapability; lease_lookup: CredentialProviderCapability; renew: CredentialProviderCapability; revoke: CredentialProviderCapability };
  database_access: "unverified";
  applicability: "snapshot" | "superseded" | "expired";
  reason_code: string;
}
export interface CredentialProviderCheckResult {
  schema_version: 1;
  serving_context: "unchanged" | "superseded";
  receipt: CredentialProviderCheckReceipt | null;
  audit_state: "not_started" | "recorded" | "unconfirmed";
  reason_code: string | null;
}

export interface CredentialLease {
  /** Availability metadata exists only on Admin reads. It never initiates a check. */
  provider_check?: CredentialProviderCheckAvailability;
  health?: CredentialLeaseHealth;
  vault_issue_request_id?: string;
  vault_last_renew_request_id?: string;
  lease_ref: string;
  owner: { tenant_id: string; run_id: string; run_incarnation_id: string; generation: number; action_id: string; consumer_id: string };
  binding_id: string;
  binding_revision: string;
  state: string;
  version: number;
  created_at: string;
  updated_at: string;
  operation_deadline: string;
  expires_at: string;
  granted_ttl_seconds: number;
  renewable: boolean;
  use_started_at?: string;
  cleanup_requested: boolean;
  reason_code?: string;
}

export interface ActionDelivery {
  id: string;
  sink_id: string;
  tenant_id: string;
  action_id: string;
  sequence: number;
  attempts: number;
  status: string;
  available_at: string;
  claim_until?: string | null;
  last_reason_code?: string;
  created_at: string;
  updated_at: string;
}

/** Authentication at admission, not a currently valid downstream credential. */
export interface IdentityProvenance {
  issuer: string;
  subject: string;
  audience: string;
  expires_at: string;
  issuer_asserted_actors?: { subject: string; issuer?: string }[];
}

export interface WorkloadProvenance {
  uri: string;
  key_sha256: string;
  not_after: string;
}

/** Operator intent, not proof that the exchange or downstream action ran. */
export interface DelegationContract {
  audiences?: string[];
  resources?: string[];
  scopes: string[];
  configured_actor?: string;
  max_ttl_seconds: number;
}

export interface PolicyHistoryHead {
  lineage_id: string; generation: string; publication_id: string;
  content_digest: string; rows_fingerprint: string; committed_at: string;
}
export interface PolicyHistoryMeta {
  head: PolicyHistoryHead; parent_publication_id: string | null;
  kind: "bootstrap" | "grant_upsert" | "grant_delete" | "hitl_upsert" | "hitl_delete" | "replace" | "reconcile";
  actor: { identity: string | null; provenance: "unknown" | "authenticated" | "internal"; auth_mode: string | null };
  reason: string | null; operation_id: string | null;
  snapshot_state: "available" | "metadata_only"; snapshot_reason: string | null;
  restore_from_publication_id?: string;
}
export interface PolicyHistoryPair {
  grants: { id: string; tenant_id: string; agent_id: string; connector: string; tools?: { allow?: string[]; deny?: string[] } | null; created_at?: string; updated_at?: string }[];
  mandatory_hitl: { id: string; tenant_id: string; agent_id?: string; connector: string; tools?: string[] | null; created_at?: string; updated_at?: string }[];
}
export interface AdminPolicyHistoryPage {
  schema_version: 1; source: "durable_sql_overlay_history"; sampled_at: string;
  runtime_authority_bound: false; authorizes_execution: false;
  state: "uninitialized" | "recorded" | "drift"; head: PolicyHistoryHead | null;
  page: { upper_generation: string | null; entries: PolicyHistoryMeta[]; next_cursor: string | null };
}
export interface AdminPolicyHistoryDetail {
  schema_version: 1; source: "durable_sql_overlay_history"; sampled_at: string;
  runtime_authority_bound: false; authorizes_execution: false;
  entry: PolicyHistoryMeta; before: PolicyHistoryPair | null; after: PolicyHistoryPair | null;
}


export type OverlayAuthoritySnapshot =
  | { mode: "content_only"; head: null }
  | { mode: "sql_publication"; head: PolicyHistoryHead };


export interface PolicyPublicationExpected {
  head: PolicyHistoryHead | null;
  rows_fingerprint: string;
}
export interface AdminPolicyPublicationSource {
  schema_version: 1; source: "conditional_sql_policy_publication";
  instance_id: string; sampled_at: string; authorizes_execution: false;
  expected: PolicyPublicationExpected;
  preview_source: AdminPolicyPreviewSource;
  candidate: AdminPolicyPreviewSource["overlays"];
  restore_from_publication_id: string | null;
}
export interface AdminPolicyPublicationResult {
  schema_version: 1; source: "conditional_sql_policy_publication";
  instance_id: string; sampled_at: string; authorizes_execution: false;
  receipt: { head: PolicyHistoryHead; operation_id: string; replayed: boolean; restore_from_publication_id: string | null };
  local_application: {
    state: "receipt_applied" | "newer_applied" | "pending" | "unavailable";
    policy_revision: string | null;
    overlay_authority: OverlayAuthoritySnapshot | null;
  };
}
