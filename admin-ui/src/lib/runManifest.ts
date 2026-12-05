import type { RunManifest } from "../api/types.ts";
import { postureTime } from "./securityPosture.ts";

const MAX_MANIFEST_BYTES = 32_768;
const MAX_MANIFEST_DEPTH = 8;
const MAX_MANIFEST_NODES = 2_048;
const encoder = new TextEncoder();

function object(value: unknown): Record<string, unknown> | null {
  if (value === null || typeof value !== "object" || Array.isArray(value)) return null;
  const prototype = Object.getPrototypeOf(value);
  return prototype === Object.prototype || prototype === null ? value as Record<string, unknown> : null;
}

function text(value: unknown, nonempty = false): value is string {
  return typeof value === "string" && value.length <= 4_096 && (!nonempty || value.trim().length > 0) && !Array.from(value).some((character) => { const code = character.codePointAt(0)!; return code < 32 || code >= 127 && code <= 159; });
}

function timestamp(value: unknown): value is string {
  return typeof value === "string" && value.length <= 64 && postureTime(value) !== null;
}

function strings(value: unknown): boolean {
  return Array.isArray(value) && value.length <= 256 && value.every((item) => text(item));
}

function optional(fields: Record<string, unknown>, key: string, valid: (value: unknown) => boolean): boolean {
  return !Object.hasOwn(fields, key) || valid(fields[key]);
}

/** Copy bounded JSON data without invoking accessors or toJSON. A cycle fails closed for display. */
function copyJSON(value: unknown): unknown {
  const seen = new Set<object>();
  let nodes = 0, remaining = MAX_MANIFEST_BYTES;
  const copy = (input: unknown, depth: number): unknown => {
    if (++nodes > MAX_MANIFEST_NODES || depth > MAX_MANIFEST_DEPTH) throw new Error("Manifest display limit");
    if (input === null || typeof input === "boolean") return input;
    if (typeof input === "number" && Number.isFinite(input)) return input;
    if (typeof input === "string") {
      if (input.length > 4_096 || (remaining -= encoder.encode(input).byteLength + 4) < 0) throw new Error("Manifest display limit");
      return input;
    }
    if (typeof input !== "object" || !input || seen.has(input) || Object.getOwnPropertySymbols(input).length) throw new Error("Invalid manifest JSON");
    seen.add(input);
    try {
      if (Array.isArray(input)) {
        if (input.length > 256) throw new Error("Manifest display limit");
        return Array.from({ length: input.length }, (_, index) => {
          const descriptor = Object.getOwnPropertyDescriptor(input, String(index));
          if (!descriptor || !("value" in descriptor)) throw new Error("Invalid manifest array");
          return copy(descriptor.value, depth + 1);
        });
      }
      const fields = object(input);
      if (!fields) throw new Error("Invalid manifest object");
      const keys = Object.keys(fields);
      if (keys.length > 256) throw new Error("Manifest display limit");
      const result = Object.create(null) as Record<string, unknown>;
      for (const key of keys) {
        if (key.length > 256 || (remaining -= encoder.encode(key).byteLength + 4) < 0) throw new Error("Manifest display limit");
        const descriptor = Object.getOwnPropertyDescriptor(fields, key);
        if (!descriptor || !("value" in descriptor)) throw new Error("Invalid manifest field");
        result[key] = copy(descriptor.value, depth + 1);
      }
      return result;
    } finally {
      seen.delete(input);
    }
  };
  const result = copy(value, 0);
  if (encoder.encode(JSON.stringify(result)).byteLength > MAX_MANIFEST_BYTES) throw new Error("Manifest display limit");
  return result;
}

function principal(value: unknown): boolean {
  if (value === null) return true;
  const fields = object(value);
  if (!fields || !optional(fields, "identity", text) || !optional(fields, "permissions", strings) || !optional(fields, "verified_identity", (entry) => typeof entry === "boolean")) return false;
  if (!Object.hasOwn(fields, "identity_provenance") || fields.identity_provenance === null) return true;
  const provenance = object(fields.identity_provenance);
  if (!provenance || !text(provenance.issuer, true) || !text(provenance.subject, true) || !text(provenance.audience, true) || !timestamp(provenance.expires_at)) return false;
  return optional(provenance, "issuer_asserted_actors", (actors) => Array.isArray(actors) && actors.length <= 4 && actors.every((value) => {
    const actor = object(value);
    return actor !== null && text(actor.subject, true) && optional(actor, "issuer", text);
  }));
}

/** Validate presentation fields only. This is neither authorization nor a downstream access check. */
export function parseRunManifest(value: unknown): RunManifest | undefined {
  try {
    const fields = object(copyJSON(value));
    if (!fields || fields.schema_version !== 1 || !timestamp(fields.captured_at) || !text(fields.tenant_id, true) || !text(fields.agent_id, true) || !text(fields.runner_kind, true) || typeof fields.policy_fail_closed !== "boolean") return undefined;
    if (!optional(fields, "requested_alias", text) || !optional(fields, "parent_run_id", text)
      || !optional(fields, "agent_version", (entry) => Number.isSafeInteger(entry) && (entry as number) >= 0)
      || !optional(fields, "depth", (entry) => Number.isSafeInteger(entry) && (entry as number) >= 0)
      || !optional(fields, "allowed_tools", (entry) => entry === null || strings(entry))
      || !optional(fields, "connector_needs", (entry) => entry === null || strings(entry))
      || !optional(fields, "principal", principal)
      || !optional(fields, "crash_recovery", (entry) => entry === "reclaim" || entry === "reconcile")) return undefined;
    return fields as unknown as RunManifest;
  } catch {
    return undefined;
  }
}

export function readRunManifest(metadata: unknown): RunManifest | undefined {
  try {
    const fields = object(metadata);
    const descriptor = fields && Object.getOwnPropertyDescriptor(fields, "run_manifest");
    return descriptor && "value" in descriptor ? parseRunManifest(descriptor.value) : undefined;
  } catch {
    return undefined;
  }
}
