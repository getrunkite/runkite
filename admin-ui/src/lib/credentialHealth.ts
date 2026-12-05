import type { CredentialLeaseHealth } from "../api/types.ts";
import { postureTime } from "./securityPosture.ts";

function fields(value: unknown, keys: readonly string[]): Record<string, unknown> | null {
  if (value === null || typeof value !== "object" || Array.isArray(value)) return null;
  const prototype = Object.getPrototypeOf(value);
  if (prototype !== Object.prototype && prototype !== null || Object.getOwnPropertySymbols(value).length) return null;
  const names = Object.keys(value);
  if (names.length !== keys.length || !names.every((key) => keys.includes(key))) return null;
  const copy: Record<string, unknown> = Object.create(null);
  for (const key of keys) {
    const descriptor = Object.getOwnPropertyDescriptor(value, key);
    if (!descriptor || !("value" in descriptor)) return null;
    copy[key] = descriptor.value;
  }
  return copy;
}

function oneOf<T extends string>(value: unknown, values: readonly T[]): value is T {
  return typeof value === "string" && values.includes(value as T);
}

function revision(value: unknown): value is string | null {
  if (value === null) return true;
  if (typeof value !== "string" || !value || value.length > 256 || value.trim() !== value || new TextEncoder().encode(value).byteLength > 256) return false;
  return !Array.from(value).some((character) => {
    const code = character.codePointAt(0)!;
    return code < 32 || code >= 127 && code <= 159 || code >= 0xd800 && code <= 0xdfff;
  });
}

/** Supported, bounded metadata only. No lifecycle field or timestamp proves scoped provider access. */
export function parseCredentialLeaseHealth(value: unknown): CredentialLeaseHealth | null {
  try {
    const top = fields(value, ["schema_version", "evaluated_at", "scope", "binding_registration", "provider_reference", "recorded_ttl", "revocation", "access_verification"]);
    if (!top || top.schema_version !== 1 || top.scope !== "serving_replica" || typeof top.evaluated_at !== "string" || top.evaluated_at.length > 64 || postureTime(top.evaluated_at) === null) return null;
    const binding = fields(top.binding_registration, ["state", "recorded_revision_registered", "active_revision"]);
    const provider = fields(top.provider_reference, ["kind", "revision"]);
    const ttl = fields(top.recorded_ttl, ["state"]);
    const revoke = fields(top.revocation, ["state"]);
    const access = fields(top.access_verification, ["state", "reason_code", "checked_at", "valid_until"]);
    if (!binding || !oneOf(binding.state, ["current", "superseded", "retired_only", "unregistered", "inconsistent"] as const) || typeof binding.recorded_revision_registered !== "boolean" || !revision(binding.active_revision)
      || !provider || !oneOf(provider.kind, ["vault_database", "unreported"] as const) || !revision(provider.revision)
      || !ttl || !oneOf(ttl.state, ["not_established", "within_recorded_ttl", "elapsed"] as const)
      || !revoke || !oneOf(revoke.state, ["not_requested", "cleanup_requested", "intent_recorded", "unconfirmed", "provider_confirmed_revoked", "provider_confirmed_absent", "not_issued", "unknown"] as const)
      || !access || access.state !== "unverified" || access.reason_code !== "no_scoped_check_recorded" || access.checked_at !== null || access.valid_until !== null) return null;
    return {
      schema_version: 1, evaluated_at: top.evaluated_at, scope: "serving_replica",
      binding_registration: { state: binding.state, recorded_revision_registered: binding.recorded_revision_registered, active_revision: binding.active_revision },
      provider_reference: { kind: provider.kind, revision: provider.revision },
      recorded_ttl: { state: ttl.state }, revocation: { state: revoke.state },
      access_verification: { state: "unverified", reason_code: "no_scoped_check_recorded", checked_at: null, valid_until: null },
    };
  } catch {
    return null;
  }
}

export const BINDING_REGISTRATION_LABELS: Readonly<Record<CredentialLeaseHealth["binding_registration"]["state"], string>> = {
  current: "Current on this replica",
  superseded: "Superseded on this replica",
  retired_only: "Retired revision only",
  unregistered: "Recorded revision unregistered",
  inconsistent: "Registration inconsistent",
};
export const RECORDED_TTL_LABELS: Readonly<Record<CredentialLeaseHealth["recorded_ttl"]["state"], string>> = {
  not_established: "Not established",
  within_recorded_ttl: "Within recorded TTL",
  elapsed: "Recorded TTL elapsed",
};
export const REVOCATION_EVIDENCE_LABELS: Readonly<Record<CredentialLeaseHealth["revocation"]["state"], string>> = {
  not_requested: "No request recorded",
  cleanup_requested: "Cleanup requested",
  intent_recorded: "Revocation intent recorded",
  unconfirmed: "Revocation unconfirmed",
  provider_confirmed_revoked: "Provider confirmed revocation recorded",
  provider_confirmed_absent: "Provider confirmed absence recorded",
  not_issued: "Non-issuance recorded",
  unknown: "Unknown",
};
