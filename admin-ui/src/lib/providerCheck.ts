import type { CredentialProviderCheckAvailability, CredentialProviderCheckReceipt, CredentialProviderCheckResult } from "../api/types.ts";
import { postureTime } from "./securityPosture.ts";

export interface ProviderCheckScope { tenant: string; leaseRef: string; bindingRevision: string; profileRevision: string }
export const PROVIDER_CHECK_REASONS = ["provider_check_observed", "provider_destination_unavailable", "provider_material_unavailable", "provider_self_lookup_denied", "provider_self_lookup_unavailable", "provider_response_invalid", "limited_use_token_not_supported", "token_type_not_supported", "provider_capabilities_unavailable", "provider_capabilities_reported", "provider_check_superseded", "provider_check_revalidation_unavailable", "provider_check_expired"] as const;
const PROVIDER_CHECK_OUTCOMES: Readonly<Record<typeof PROVIDER_CHECK_REASONS[number], string>> = {
  provider_check_observed: "Captured token self-lookup observed",
  provider_destination_unavailable: "Registered provider destination unavailable for this check",
  provider_material_unavailable: "Registered token material unavailable for this check",
  provider_self_lookup_denied: "Captured token self-lookup denied",
  provider_self_lookup_unavailable: "Captured token self-lookup could not be confirmed",
  provider_response_invalid: "Provider response unsupported or malformed",
  limited_use_token_not_supported: "Limited-use token reported; capability lookup withheld",
  token_type_not_supported: "Token type unsupported; capability lookup withheld",
  provider_capabilities_unavailable: "Capability lookup unavailable; permissions not observed",
  provider_capabilities_reported: "Provider capability report recorded",
  provider_check_superseded: "Captured material or configuration superseded during check",
  provider_check_revalidation_unavailable: "Captured context could not be revalidated",
  provider_check_expired: "Provider-check evidence marked expired",
};

/** Fixed labels only. An unfamiliar reason never becomes raw provider text in the page. */
export function providerCheckOutcome(reason: unknown): string {
  return typeof reason === "string" && Object.hasOwn(PROVIDER_CHECK_OUTCOMES, reason)
    ? PROVIDER_CHECK_OUTCOMES[reason as typeof PROVIDER_CHECK_REASONS[number]]
    : "Provider check evidence unavailable";
}

function fields(value: unknown, keys: readonly string[], optional: readonly string[] = []): Record<string, unknown> | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const prototype = Object.getPrototypeOf(value);
  if (prototype !== Object.prototype && prototype !== null || Object.getOwnPropertySymbols(value).length) return null;
  const names = Object.keys(value);
  if (names.length > keys.length + optional.length || !names.every((key) => keys.includes(key) || optional.includes(key))) return null;
  const result: Record<string, unknown> = Object.create(null);
  for (const key of [...keys, ...optional]) {
    const entry = Object.getOwnPropertyDescriptor(value, key);
    if (!entry && optional.includes(key)) continue;
    if (!entry || !("value" in entry)) return null;
    result[key] = entry.value;
  }
  return result;
}
function oneOf<T extends string>(value: unknown, values: readonly T[]): value is T { return typeof value === "string" && values.includes(value as T); }
function ascii(value: unknown, limit = 128): value is string { return typeof value === "string" && value.length > 0 && value.length <= limit && value.trim() === value && Array.from(value).every((character) => { const n = character.charCodeAt(0); return n >= 32 && n <= 126; }); }
function scopeText(value: unknown): value is string { return typeof value === "string" && value.length > 0 && value.length <= 256 && value.trim() === value && new TextEncoder().encode(value).byteLength <= 256 && !Array.from(value).some((character) => { const n = character.codePointAt(0)!; return n < 32 || n >= 127 && n <= 159 || n >= 0xd800 && n <= 0xdfff; }); }
function uuid(value: unknown): value is string { return typeof value === "string" && value !== "00000000-0000-0000-0000-000000000000" && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value); }
function instant(value: unknown): bigint | null {
  if (typeof value !== "string" || value.length > 64 || postureTime(value) === null) return null;
  const fraction = /\.(\d{1,9})(?:Z|[+-]\d\d:\d\d)$/.exec(value)?.[1] ?? "";
  return BigInt(Date.parse(value)) * 1_000_000n + BigInt(fraction.padEnd(9, "0").slice(3));
}
export function validProviderCheckScope(value: ProviderCheckScope): boolean { return scopeText(value.tenant) && /^cred-[0-9a-f]{56}$/.test(value.leaseRef) && ascii(value.bindingRevision) && ascii(value.profileRevision); }

/** GET reports availability only. No availability state proves a provider operation ran. */
export function parseProviderCheckAvailability(value: unknown): CredentialProviderCheckAvailability | null {
  try {
    const data = fields(value, ["schema_version", "state", "profile_revision", "can_check"]);
    if (!data || data.schema_version !== 1 || !oneOf(data.state, ["available", "disabled", "unregistered", "inconsistent"] as const) || typeof data.can_check !== "boolean" || data.profile_revision !== null && !ascii(data.profile_revision) || data.state === "available" && data.profile_revision === null || data.can_check && data.state !== "available") return null;
    return Object.freeze({ schema_version: 1, state: data.state, profile_revision: data.profile_revision as string | null, can_check: data.can_check });
  } catch { return null; }
}

/** Freeze the selected metadata. The request never contains a token, provider address or custom path. */
export function providerCheckRequest(scope: ProviderCheckScope): string {
  if (!validProviderCheckScope(scope)) throw new Error("Supported lease and provider-check metadata are required.");
  return JSON.stringify({ schema_version: 1, expected_binding_revision: scope.bindingRevision, expected_profile_revision: scope.profileRevision });
}

export function parseProviderCheckReceipt(value: unknown, wanted: ProviderCheckScope): CredentialProviderCheckReceipt | null {
  try {
    if (!validProviderCheckScope(wanted)) return null;
    const data = fields(value, ["schema_version", "check_id", "snapshot_id", "scope", "tenant_id", "lease_ref", "binding_revision", "profile_revision", "started_at", "completed_at", "evidence_expires_at", "self_lookup", "capabilities", "database_access", "applicability", "reason_code"]);
    if (!data || data.schema_version !== 1 || !uuid(data.check_id) || !uuid(data.snapshot_id) || data.scope !== "historical_serving_replica" || data.tenant_id !== wanted.tenant || data.lease_ref !== wanted.leaseRef || data.binding_revision !== wanted.bindingRevision || data.profile_revision !== wanted.profileRevision || data.database_access !== "unverified" || !oneOf(data.self_lookup, ["not_checked", "accepted", "denied", "unavailable", "malformed", "limited_use", "unsupported_token"] as const) || !oneOf(data.applicability, ["snapshot", "superseded", "expired"] as const) || !oneOf(data.reason_code, PROVIDER_CHECK_REASONS)) return null;
    const started = instant(data.started_at), completed = instant(data.completed_at), expires = data.evidence_expires_at === null ? null : instant(data.evidence_expires_at);
    if (started === null || completed === null || completed < started || data.evidence_expires_at !== null && expires === null || expires !== null && expires > started + 60_000_000_000n || data.applicability === "snapshot" && expires !== null && expires <= completed || data.applicability === "expired" && expires === null) return null;
    const capabilities = fields(data.capabilities, ["issue", "lease_lookup", "renew", "revoke"]);
    const states = ["not_observed", "reported_present", "reported_missing"] as const;
    if (!capabilities || !oneOf(capabilities.issue, states) || !oneOf(capabilities.lease_lookup, states) || !oneOf(capabilities.renew, states) || !oneOf(capabilities.revoke, states) || data.self_lookup !== "accepted" && Object.values(capabilities).some((entry) => entry !== "not_observed")) return null;
    return Object.freeze({ schema_version: 1, check_id: data.check_id, snapshot_id: data.snapshot_id, scope: "historical_serving_replica", tenant_id: wanted.tenant, lease_ref: wanted.leaseRef, binding_revision: wanted.bindingRevision, profile_revision: wanted.profileRevision, started_at: data.started_at as string, completed_at: data.completed_at as string, evidence_expires_at: data.evidence_expires_at as string | null, self_lookup: data.self_lookup, capabilities: Object.freeze({ issue: capabilities.issue, lease_lookup: capabilities.lease_lookup, renew: capabilities.renew, revoke: capabilities.revoke }), database_access: "unverified", applicability: data.applicability, reason_code: data.reason_code });
  } catch { return null; }
}

export function parseProviderCheckResult(value: unknown, wanted: ProviderCheckScope): CredentialProviderCheckResult | null {
  try {
    const data = fields(value, ["schema_version", "receipt", "audit_state", "reason_code", "serving_context"], ["message"]);
    if (!data || data.schema_version !== 1 || !oneOf(data.serving_context, ["unchanged", "superseded"] as const) || !oneOf(data.audit_state, ["not_started", "recorded", "unconfirmed"] as const) || data.reason_code !== null && !ascii(data.reason_code) || Object.hasOwn(data, "message") && (typeof data.message !== "string" || data.message.length > 1_024)) return null;
    const receipt = data.receipt === null ? null : parseProviderCheckReceipt(data.receipt, wanted);
    if (data.receipt !== null && !receipt || data.audit_state === "not_started" && receipt !== null || data.audit_state === "recorded" && receipt === null) return null;
    return Object.freeze({ schema_version: 1, serving_context: data.serving_context, receipt, audit_state: data.audit_state, reason_code: data.reason_code as string | null });
  } catch { return null; }
}

/** UI age only. External token rotation after completion remains undetectable. */
export function providerReceiptApplicability(receipt: CredentialProviderCheckReceipt, now = Date.now()): "snapshot" | "superseded" | "expired" | "unknown" {
  if (!Number.isFinite(now)) return "unknown";
  if (receipt.applicability === "superseded") return "superseded";
  if (receipt.applicability === "expired" || receipt.evidence_expires_at !== null && Date.parse(receipt.evidence_expires_at) <= now) return "expired";
  return "snapshot";
}
