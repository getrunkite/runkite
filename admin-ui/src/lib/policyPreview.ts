import type { AdminPolicyPreviewResult, AdminPolicyPreviewSource, PreviewOutcome } from "../api/types.ts";
import { postureTime } from "./securityPosture.ts";
import { parseOverlayAuthority, sameOverlayAuthority } from "./overlayAuthority.ts";

export const MAX_POLICY_PREVIEW_BYTES = 1 << 20;
export const OMITTED_PREVIEW_GATES = ["admission", "audit_persistence", "credentials", "tool_execution", "fleet_rollout"] as const;
export const previewExampleCases = JSON.stringify([{ id: "declared-read", input: { stage: "tool.call", tenant_id: "example-tenant", principal: "declared-fixture-principal", agent_id: "example-agent", connector: "example-connector", tool: "read", args: {} } }], null, 2);

function object(value: unknown): Record<string, unknown> | null { return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null; }
function text(value: unknown, empty = false): value is string { return typeof value === "string" && value.length <= 256 && (empty || value.length > 0) && !/[\u0000-\u001f\u007f]/.test(value); }
function clean(value: unknown, empty = false): value is string { return text(value, empty) && value.trim() === value; }
function digest(value: unknown, prefix: string): value is string { return typeof value === "string" && value.length === prefix.length + 64 && value.startsWith(prefix) && /^[0-9a-f]{64}$/.test(value.slice(prefix.length)); }
function keys(value: Record<string, unknown>, allowed: string[]): boolean { return Object.keys(value).every((key) => allowed.includes(key)); }
function stringList(value: unknown, max = 128): value is string[] { return Array.isArray(value) && value.length <= max && value.every((item) => text(item)); }
function optionalString(value: unknown): boolean { return value === undefined || text(value, true); }
export function validPolicyPreviewOverlays(value: unknown): boolean {
  const pair = object(value);
  if (!pair || !keys(pair, ["grants", "mandatory_hitl"]) || !Array.isArray(pair.grants) || pair.grants.length > 256 || !Array.isArray(pair.mandatory_hitl) || pair.mandatory_hitl.length > 256) return false;
  const grants = pair.grants.every((item) => {
    const row = object(item);
    if (!row || !keys(row, ["id", "tenant_id", "agent_id", "connector", "tools"]) || !clean(row.id) || !text(row.tenant_id) || !text(row.agent_id) || !text(row.connector)) return false;
    if (row.tools === undefined) return true;
    const tools = object(row.tools);
    return tools !== null && keys(tools, ["allow", "deny"]) && (tools.allow === undefined || stringList(tools.allow)) && (tools.deny === undefined || stringList(tools.deny));
  });
  return grants && pair.mandatory_hitl.every((item) => {
    const row = object(item);
    return row !== null && keys(row, ["id", "tenant_id", "agent_id", "connector", "tools"]) && clean(row.id) && text(row.tenant_id) && optionalString(row.agent_id) && text(row.connector) && (row.tools === undefined || stringList(row.tools));
  });
}
function envelope(value: Record<string, unknown>): boolean {
  return value.schema_version === 1 && value.source === "active_http_process_policy" && clean(value.instance_id) && postureTime(value.sampled_at) !== null;
}

/** GET contains string-only overlay rows, so formatting that pair loses no numbers. */
export function parsePolicyPreviewSource(value: unknown): AdminPolicyPreviewSource | null {
  const source = object(value);
  if (!source || !envelope(source) || source.preview_only !== true || source.authorizes_execution !== false || !digest(source.source_digest, "preview-source-v1-") || !digest(source.policy_revision, "policy-v1-") || !digest(source.overlay_digest, "preview-overlays-v1-") || !validPolicyPreviewOverlays(source.overlays) || typeof source.remote_policy !== "boolean" || !clean(source.remote_policy_revision, true)) return null;
  if (source.overlay_authority !== undefined && !parseOverlayAuthority(source.overlay_authority)) return null;
  return {
    schema_version: 1, source: "active_http_process_policy", instance_id: source.instance_id as string, sampled_at: source.sampled_at as string,
    preview_only: true, authorizes_execution: false,
    source_digest: source.source_digest, policy_revision: source.policy_revision, overlay_digest: source.overlay_digest,
    overlays: source.overlays as AdminPolicyPreviewSource["overlays"], remote_policy: source.remote_policy, remote_policy_revision: source.remote_policy_revision,
    ...(source.overlay_authority === undefined ? {} : { overlay_authority: parseOverlayAuthority(source.overlay_authority)! }),
  };
}

export function buildPolicyPreviewRequest(source: AdminPolicyPreviewSource, candidate: string, cases: string): { body: string; caseIDs: string[] } {
  if (candidate.length > MAX_POLICY_PREVIEW_BYTES || cases.length > MAX_POLICY_PREVIEW_BYTES) throw new Error("Preview input exceeds the one-MiB request limit.");
  let candidateValue: unknown, caseValue: unknown;
  try { candidateValue = JSON.parse(candidate); caseValue = JSON.parse(cases); }
  catch { throw new Error("Candidate and cases must each contain valid JSON. Their original text is sent without re-encoding."); }
  if (!object(candidateValue) || !Array.isArray(caseValue) || caseValue.length === 0 || caseValue.length > 256) throw new Error("Use a candidate overlay object and 1 through 256 fixture cases.");
  const caseIDs = caseValue.map((entry) => object(entry)?.id);
  if (!caseIDs.every((id): id is string => clean(id)) || new Set(caseIDs).size !== caseIDs.length) throw new Error("Fixture case IDs must be unique, nonempty clean strings.");
  // Only trusted scalar identities are encoded. User JSON stays byte-for-byte
  // intact, including exact business numbers, scope whitespace and schema keys.
  const body = `{"schema_version":1,"expected_source_digest":${JSON.stringify(source.source_digest)},"expected_policy_revision":${JSON.stringify(source.policy_revision)},"candidate":${candidate},"cases":${cases}}`;
  if (new TextEncoder().encode(body).byteLength > MAX_POLICY_PREVIEW_BYTES) throw new Error("Preview input exceeds the one-MiB request limit.");
  return { body, caseIDs };
}

function outcome(value: unknown): value is PreviewOutcome {
  const row = object(value);
  if (!row || typeof row.remote_fixture !== "boolean" || !optionalString(row.reason_code) || !optionalString(row.rule_id)) return false;
  return row.status === "determinate" ? typeof row.effect === "string" && ["allow", "deny", "pending"].includes(row.effect) : row.status === "indeterminate" && row.effect === undefined;
}
function rowDiff(value: unknown): boolean {
  const diff = object(value);
  if (!diff || !["added", "removed", "changed"].every((key) => stringList(diff[key], 256))) return false;
  const ids = [...diff.added as string[], ...diff.removed as string[], ...diff.changed as string[]];
  return ids.length <= 768 && ids.every((id) => clean(id)) && new Set(ids).size === ids.length;
}

export function parsePolicyPreviewResult(value: unknown, source: AdminPolicyPreviewSource, caseIDs: readonly string[]): AdminPolicyPreviewResult | null {
  const response = object(value), report = object(response?.preview);
  if (!response || !envelope(response) || !report || report.schema_version !== 1 || report.preview_only !== true || report.applied !== false || report.authorizes_execution !== false || report.evaluation_scope !== "active_policy_evaluator" || report.source_digest !== source.source_digest || report.baseline_policy_revision !== source.policy_revision || report.baseline_overlay_digest !== source.overlay_digest || !digest(report.candidate_policy_revision, "policy-v1-") || !digest(report.candidate_overlay_digest, "preview-overlays-v1-")) return null;
  if (!sameOverlayAuthority(source.overlay_authority, report.baseline_overlay_authority)) return null;
  if ((report.candidate_revision_scope !== undefined || source.overlay_authority !== undefined) && report.candidate_revision_scope !== "hypothetical_from_baseline") return null;
  if (!Array.isArray(report.omitted_live_gates) || report.omitted_live_gates.length !== OMITTED_PREVIEW_GATES.length || !OMITTED_PREVIEW_GATES.every((gate) => report.omitted_live_gates instanceof Array && report.omitted_live_gates.includes(gate))) return null;
  const diff = object(report.diff);
  if (!diff || !rowDiff(diff.grants) || !rowDiff(diff.mandatory_hitl) || !Array.isArray(report.cases) || report.cases.length !== caseIDs.length || !report.cases.every((item, i) => { const row = object(item); return row?.id === caseIDs[i] && outcome(row.baseline) && outcome(row.candidate); })) return null;
  return response as unknown as AdminPolicyPreviewResult;
}
