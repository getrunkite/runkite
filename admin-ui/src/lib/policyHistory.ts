import type { AdminPolicyHistoryDetail, AdminPolicyHistoryPage, PolicyHistoryHead, PolicyHistoryMeta, PolicyHistoryPair } from "../api/types.ts";
import { postureTime } from "./securityPosture.ts";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;
const kinds = ["bootstrap", "grant_upsert", "grant_delete", "hitl_upsert", "hitl_delete", "replace", "reconcile"];
function object(value: unknown): Record<string, unknown> | null { return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null; }
function exactKeys(value: Record<string, unknown>, keys: string[]): boolean { return Object.keys(value).every((key) => keys.includes(key)); }
function nullableText(value: unknown): value is string | null { return value === null || typeof value === "string"; }
function uuid(value: unknown): value is string { return typeof value === "string" && value !== "00000000-0000-0000-0000-000000000000" && UUID.test(value); }
export function policyHistoryGeneration(value: unknown): value is string { return typeof value === "string" && /^(0|[1-9][0-9]{0,18})$/.test(value) && BigInt(value) <= 9223372036854775807n; }
export function validPolicyHistoryHead(value: unknown): value is PolicyHistoryHead {
  const h = object(value);
  return h !== null && exactKeys(h, ["lineage_id", "generation", "publication_id", "content_digest", "rows_fingerprint", "committed_at"]) && uuid(h.lineage_id) && policyHistoryGeneration(h.generation) && uuid(h.publication_id) && typeof h.content_digest === "string" && /^policy-content-v1-[0-9a-f]{64}$/.test(h.content_digest) && typeof h.rows_fingerprint === "string" && /^g:(0|[0-9a-f]{64})\|m:(0|[0-9a-f]{64})$/.test(h.rows_fingerprint) && postureTime(h.committed_at) !== null;
}
function meta(value: unknown): value is PolicyHistoryMeta {
  const m = object(value), actor = object(m?.actor);
  return m !== null && exactKeys(m, ["head", "parent_publication_id", "kind", "actor", "reason", "operation_id", "snapshot_state", "snapshot_reason", "restore_from_publication_id"]) && (m.restore_from_publication_id === undefined || m.kind === "replace" && uuid(m.restore_from_publication_id)) && validPolicyHistoryHead(m.head) && (m.parent_publication_id === null || uuid(m.parent_publication_id)) && typeof m.kind === "string" && kinds.includes(m.kind) && actor !== null && exactKeys(actor, ["identity", "provenance", "auth_mode"]) && nullableText(actor.identity) && typeof actor.provenance === "string" && ["unknown", "authenticated", "internal"].includes(actor.provenance) && nullableText(actor.auth_mode) && nullableText(m.reason) && (m.operation_id === null || uuid(m.operation_id)) && (m.snapshot_state === "available" || m.snapshot_state === "metadata_only") && nullableText(m.snapshot_reason) && (m.snapshot_state !== "metadata_only" || m.snapshot_reason === "size_limit" || m.snapshot_reason === "recording_limit");
}
function envelope(value: Record<string, unknown>): boolean {
  return value.schema_version === 1 && value.source === "durable_sql_overlay_history" && postureTime(value.sampled_at) !== null && value.runtime_authority_bound === false && value.authorizes_execution === false;
}
function strings(value: unknown): value is string[] { return Array.isArray(value) && value.every((item) => typeof item === "string"); }
function pair(value: unknown): value is PolicyHistoryPair {
  const p = object(value);
  if (!p || !exactKeys(p, ["grants", "mandatory_hitl"]) || !Array.isArray(p.grants) || !Array.isArray(p.mandatory_hitl)) return false;
  const common = (r: Record<string, unknown>) => ["id", "tenant_id", "connector"].every((key) => typeof r[key] === "string") && (r.created_at === undefined || typeof r.created_at === "string") && (r.updated_at === undefined || typeof r.updated_at === "string");
  return p.grants.every((value) => {
    const row = object(value);
    if (!row || !exactKeys(row, ["id", "tenant_id", "agent_id", "connector", "tools", "created_at", "updated_at"]) || !common(row) || typeof row.agent_id !== "string") return false;
    if (row.tools === undefined || row.tools === null) return true;
    const tools = object(row.tools);
    return tools !== null && exactKeys(tools, ["allow", "deny"]) && (tools.allow === undefined || strings(tools.allow)) && (tools.deny === undefined || strings(tools.deny));
  }) && p.mandatory_hitl.every((value) => {
    const row = object(value);
    return row !== null && exactKeys(row, ["id", "tenant_id", "agent_id", "connector", "tools", "created_at", "updated_at"]) && common(row) && (row.agent_id === undefined || typeof row.agent_id === "string") && (row.tools === undefined || row.tools === null || strings(row.tools));
  });
}

/** History generations identify storage records, never live runtime authorization. */
export function parsePolicyHistoryPage(value: unknown): AdminPolicyHistoryPage | null {
  const response = object(value), page = object(response?.page);
  if (!response || !envelope(response) || !exactKeys(response, ["schema_version", "source", "sampled_at", "runtime_authority_bound", "authorizes_execution", "state", "head", "page"]) || !page || !exactKeys(page, ["upper_generation", "entries", "next_cursor"]) || !Array.isArray(page.entries) || page.entries.length > 100 || !page.entries.every(meta) || !(page.next_cursor === null || typeof page.next_cursor === "string" && page.next_cursor.length > 0 && page.next_cursor.length <= 2048)) return null;
  if (response.state === "uninitialized") {
    return response.head === null && page.upper_generation === null && page.entries.length === 0 && page.next_cursor === null ? response as unknown as AdminPolicyHistoryPage : null;
  }
  if ((response.state !== "recorded" && response.state !== "drift") || !validPolicyHistoryHead(response.head) || !policyHistoryGeneration(page.upper_generation) || BigInt(page.upper_generation) > BigInt(response.head.generation)) return null;
  let previous: bigint | null = null;
  const seen = new Set<string>();
  for (const entry of page.entries) {
    const h = entry.head, generation = BigInt(h.generation);
    if (h.lineage_id !== response.head.lineage_id || generation > BigInt(page.upper_generation) || previous !== null && generation >= previous || seen.has(h.publication_id)) return null;
    previous = generation; seen.add(h.publication_id);
  }
  return response as unknown as AdminPolicyHistoryPage;
}

export function parsePolicyHistoryDetail(value: unknown, id: string, expected?: PolicyHistoryHead): AdminPolicyHistoryDetail | null {
  const response = object(value);
  if (!response || !envelope(response) || !exactKeys(response, ["schema_version", "source", "sampled_at", "runtime_authority_bound", "authorizes_execution", "entry", "before", "after"]) || !meta(response.entry) || response.entry.head.publication_id !== id) return null;
  const entry = response.entry;
  if (expected && Object.keys(expected).some((key) => entry.head[key as keyof PolicyHistoryHead] !== expected[key as keyof PolicyHistoryHead])) return null;
  if (response.entry.snapshot_state === "metadata_only") return response.before === null && response.after === null ? response as unknown as AdminPolicyHistoryDetail : null;
  if (!(response.before === null || pair(response.before)) || !(response.after === null || pair(response.after))) return null;
  if (response.before === null && response.after === null) return null;
  if (response.entry.kind === "bootstrap" && (response.before !== null || response.after === null)) return null;
  if (!["bootstrap", "reconcile"].includes(response.entry.kind) && (response.before === null || response.after === null)) return null;
  return response as unknown as AdminPolicyHistoryDetail;
}

export function policyHistoryActor(entry: PolicyHistoryMeta): string {
  if (entry.actor.provenance === "unknown") return "Unknown. No authenticated creator recorded.";
  const identity = entry.actor.identity === null ? "Identity not recorded" : JSON.stringify(entry.actor.identity);
  return `${entry.actor.provenance === "authenticated" ? "Authenticated" : "Internal"}: ${identity}`;
}
