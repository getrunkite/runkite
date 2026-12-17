import type { AdminSecurityPosture } from "../api/types.ts";

export function postureObject(value: unknown): Record<string, unknown> | null {
  return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null;
}

export function postureText(value: unknown): string | null {
  return typeof value === "string" && value.length > 0 && value.length <= 256 && value.trim() === value && !/[\u0000-\u001f\u007f]/.test(value) ? value : null;
}

export function postureTime(value: unknown): string | null {
  if (typeof value !== "string" || value.startsWith("0001-")) return null;
  const parts = /^(\d{4})-(\d\d)-(\d\d)T(\d\d):(\d\d):(\d\d)(?:\.\d{1,9})?(Z|[+-](\d\d):(\d\d))$/.exec(value);
  if (!parts) return null;
  const [year, month, day, hour, minute, second] = parts.slice(1, 7).map(Number);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  if (year < 1 || month < 1 || month > 12 || day < 1 || day > days[month - 1] || hour > 23 || minute > 59 || second > 59 || (parts[7] !== "Z" && (Number(parts[8]) > 23 || Number(parts[9]) > 59))) return null;
  const time = Date.parse(value);
  return Number.isFinite(time) ? new Date(time).toISOString() : null;
}

/** Validate the supported envelope. Missing nested fields remain unknown. */
export function parseSecurityPosture(value: unknown): AdminSecurityPosture | null {
  const data = postureObject(value);
  if (data?.schema_version !== 1 || data.scope !== "http_process" || !postureText(data.instance_id) || !postureTime(data.instance_started_at) || !postureTime(data.sampled_at)) return null;
  const report = { schema_version: 1, scope: "http_process", instance_id: data.instance_id, instance_started_at: data.instance_started_at, sampled_at: data.sampled_at } as AdminSecurityPosture;
  for (const field of ["caller", "backend", "policy", "overlays", "audit", "action_evidence", "workers", "qualification"] as const) {
    const section = postureObject(data[field]);
    if (section) Object.assign(report, { [field]: section });
  }
  return report;
}

export function postureBoolean(value: unknown, yes = "Yes", no = "No"): string {
  return value === true ? yes : value === false ? no : "Unknown";
}

export function postureState(value: unknown, labels: Readonly<Record<string, string>>): string {
  return typeof value === "string" && Object.hasOwn(labels, value) ? labels[value] : "Unknown";
}

export function postureReportAge(report: AdminSecurityPosture, elapsedSeconds: number, refreshFailed: boolean): "stale" | "recent" | "unknown" {
  if (refreshFailed) return "stale";
  const window = report.overlays?.freshness_window_seconds;
  if (typeof window !== "number" || !Number.isInteger(window) || window <= 0 || window > 86400 || !Number.isFinite(elapsedSeconds) || elapsedSeconds < 0) return "unknown";
  return elapsedSeconds >= window ? "stale" : "recent";
}

export function postureAuditResult(write: unknown, sampledAt: unknown): string {
  const value = postureObject(write);
  const sampled = postureInstant(sampledAt);
  if (value?.clock_anomaly !== false || sampled === null) return "unknown";
  for (const raw of [value.started_at, value.observed_at, value.last_success_at, value.last_failure_at]) {
    if (raw === undefined || raw === null) continue;
    const stamp = postureInstant(raw);
    if (stamp === null || stamp > sampled) return "unknown";
  }
  if (value.result === "not_observed") return "not_observed";
  if (value.result !== "succeeded" && value.result !== "failed") return "unknown";
  const started = postureInstant(value.started_at);
  const completed = postureInstant(value.observed_at);
  return started !== null && completed !== null && completed >= started && validPostureRevision(value.policy_revision) ? value.result : "unknown";
}

/** Validate positive observation provenance, not policy authorization. */
export function postureOverlayState(section: unknown, policy: unknown, sampledAt: unknown): string {
  const value = postureObject(section);
  if (value?.state !== "recent") return postureState(value?.state, { stale: "stale", unavailable: "unavailable", disabled: "disabled", unsupported: "unsupported" }).toLowerCase();
  const sampled = postureInstant(sampledAt);
  const started = postureInstant(value.last_successful_check_started_at);
  const completed = postureInstant(value.last_successful_check_at);
  const window = value.freshness_window_seconds;
  const active = postureObject(policy);
  const fingerprint = postureText(value.applied_fingerprint);
  if (value.supported !== true || value.source !== "http_process_policy_loader"
    || typeof window !== "number" || !Number.isInteger(window) || window <= 0 || window > 86400
    || sampled === null || started === null || completed === null
    || !fingerprint || !/^g:(?:0|[0-9a-f]{64})\|m:(?:0|[0-9a-f]{64})$/.test(fingerprint)
    || !validPostureRevision(value.applied_policy_revision) || posturePolicyState(policy) !== "active"
    || active?.revision !== value.applied_policy_revision) return "unknown";
  return started <= completed && completed <= sampled && sampled - started < BigInt(window) * 1_000_000_000n ? "recent" : "unknown";
}

// Preserve Go's nanosecond ordering when checking provenance. Display dates
// use milliseconds, but a sub-millisecond future observation is still future.
export function postureInstant(value: unknown): bigint | null {
  if (typeof value !== "string" || !postureTime(value)) return null;
  const fraction = /\.(\d{1,9})(?:Z|[+-]\d\d:\d\d)$/.exec(value)?.[1] ?? "";
  return BigInt(Date.parse(value)) * 1_000_000n + BigInt(fraction.padEnd(9, "0").slice(3));
}

function validPostureRevision(value: unknown): boolean {
  return typeof value === "string" && /^policy-v1-[0-9a-f]{64}$/.test(value) && value.length === 74;
}

export function posturePolicyState(section: unknown): string {
  const value = postureObject(section);
  if (value?.state === "active" && value.configured === true && validPostureRevision(value.revision) && postureText(value.source)) return "active";
  return value?.state === "disabled" && value.configured === false ? "disabled" : "unknown";
}
