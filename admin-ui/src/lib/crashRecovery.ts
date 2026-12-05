import type { AdminAgent, AdminRun } from "../api/types.ts";
import { connectorActionRunReferenceMatches } from "./connectorActions.ts";
import { postureTime } from "./securityPosture.ts";
import { parseRunManifest } from "./runManifest.ts";

export const CRASH_RECOVERY_KEY = "_runkite_crash_recovery";
export type CrashRecoveryMode = "reclaim" | "reconcile";
export type ConfiguredCrashRecovery = { state: "default" | "configured"; mode: CrashRecoveryMode } | { state: "unknown"; mode: null };
export type FrozenCrashRecovery = { state: "recorded"; mode: CrashRecoveryMode } | { state: "legacy"; mode: "reclaim"; reason: "manifest_absent" | "mode_absent" } | { state: "unknown"; mode: null };
export interface CrashRecoveryRecord {
  schema_version: 1;
  mode: "reconcile";
  disposition: "reconciliation_required";
  outcome: "unknown";
  attempt_generation: string;
  observed_at: string;
  reason: "prior_dispatch_may_have_executed";
}
export type RecoveryDisposition = { state: "absent"; record: null } | { state: "recorded"; record: CrashRecoveryRecord } | { state: "unknown"; record: null };
export interface RunCrashRecoveryView { frozen: FrozenCrashRecovery; disposition: RecoveryDisposition }
function object(value: unknown): Record<string, unknown> | null { return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null; }
function mode(value: unknown): value is CrashRecoveryMode { return value === "reclaim" || value === "reconcile"; }
function scope(value: unknown): value is string { return typeof value === "string" && value.length > 0 && value.length <= 256 && new TextEncoder().encode(value).byteLength <= 256 && value.trim().length > 0 && !Array.from(value).some((character) => { const code = character.codePointAt(0)!; return code < 32 || code >= 127 && code <= 159; }); }
function generation(value: unknown): value is string { return typeof value === "string" && value.length <= 19 && /^(0|[1-9][0-9]*)$/.test(value) && BigInt(value) <= 9223372036854775807n; }

/** This reads reported current agent metadata, never a previous run's admission choice. */
export function configuredCrashRecovery(metadata: unknown): ConfiguredCrashRecovery {
  if (metadata === undefined || metadata === null) return { state: "default", mode: "reclaim" };
  const fields = object(metadata);
  if (!fields) return { state: "unknown", mode: null };
  if (!Object.hasOwn(fields, "crash_recovery")) return { state: "default", mode: "reclaim" };
  return mode(fields.crash_recovery) ? { state: "configured", mode: fields.crash_recovery } : { state: "unknown", mode: null };
}

function frozenCrashRecovery(run: Pick<AdminRun, "metadata" | "tenant_id" | "agent_id" | "assistant_id">): FrozenCrashRecovery {
  const metadata = object(run.metadata);
  if (!metadata) return run.metadata === undefined || run.metadata === null ? { state: "legacy", mode: "reclaim", reason: "manifest_absent" } : { state: "unknown", mode: null };
  if (!Object.hasOwn(metadata, "run_manifest")) return { state: "legacy", mode: "reclaim", reason: "manifest_absent" };
  const manifest = parseRunManifest(metadata.run_manifest), agent = run.agent_id || run.assistant_id;
  if (!manifest || manifest.schema_version !== 1 || !scope(manifest.tenant_id) || manifest.tenant_id !== run.tenant_id || !scope(manifest.agent_id) || manifest.agent_id !== agent || !scope(manifest.runner_kind) || typeof manifest.captured_at !== "string" || manifest.captured_at.length > 64 || postureTime(manifest.captured_at) === null) return { state: "unknown", mode: null };
  if (!Object.hasOwn(manifest, "crash_recovery")) return { state: "legacy", mode: "reclaim", reason: "mode_absent" };
  return mode(manifest.crash_recovery) ? { state: "recorded", mode: manifest.crash_recovery } : { state: "unknown", mode: null };
}

/** Only this supported, bounded record shape is projected. Arbitrary metadata never becomes evidence. */
export function parseCrashRecoveryRecord(value: unknown): CrashRecoveryRecord | null {
  const fields = object(value), keys = ["schema_version", "mode", "disposition", "outcome", "attempt_generation", "observed_at", "reason"];
  if (!fields || Object.keys(fields).length !== keys.length || !keys.every((key) => Object.hasOwn(fields, key)) || fields.schema_version !== 1 || fields.mode !== "reconcile" || fields.disposition !== "reconciliation_required" || fields.outcome !== "unknown" || !generation(fields.attempt_generation) || typeof fields.observed_at !== "string" || fields.observed_at.length > 64 || postureTime(fields.observed_at) === null || fields.reason !== "prior_dispatch_may_have_executed") return null;
  return { schema_version: 1, mode: "reconcile", disposition: "reconciliation_required", outcome: "unknown", attempt_generation: fields.attempt_generation, observed_at: fields.observed_at, reason: "prior_dispatch_may_have_executed" };
}

/** Scope the entire view before reading metadata, so a previous route's result cannot flash here. */
export function runCrashRecoveryForRoute(run: AdminRun | null, runID: string, expectedTenant: string | null = null, expectedIncarnation: string | null = null): RunCrashRecoveryView | null {
  if (!run || !scope(runID) || run.run_id !== runID || !connectorActionRunReferenceMatches(run, runID, expectedTenant, expectedIncarnation)) return null;
  const frozen = frozenCrashRecovery(run), metadata = object(run.metadata);
  if (!metadata) return { frozen, disposition: run.metadata === null || run.metadata === undefined ? { state: "absent", record: null } : { state: "unknown", record: null } };
  if (!Object.hasOwn(metadata, CRASH_RECOVERY_KEY)) return { frozen, disposition: { state: "absent", record: null } };
  const record = parseCrashRecoveryRecord(metadata[CRASH_RECOVERY_KEY]);
  if (!record || frozen.state !== "recorded" || frozen.mode !== "reconcile" || run.status !== "error") return { frozen, disposition: { state: "unknown", record: null } };
  return { frozen, disposition: { state: "recorded", record } };
}

/** Current catalog data is hidden during a route/tenant transition until it matches that selection. */
export function agentCrashRecoveryForRoute(agent: AdminAgent | null, agentID: string, tenantID?: string): ConfiguredCrashRecovery | null {
  if (!agent || !scope(agentID) || agent.agent_id !== agentID || tenantID !== undefined && agent.tenant_id !== tenantID) return null;
  return configuredCrashRecovery(agent.metadata);
}
