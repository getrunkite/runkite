import type { OverlayAuthoritySnapshot, PolicyHistoryHead } from "../api/types.ts";
import { validPolicyHistoryHead } from "./policyHistory.ts";

/** Validate reported shape only. It does not determine runtime authorization or freshness. */
export function parseOverlayAuthority(value: unknown): OverlayAuthoritySnapshot | null {
  if (!value || typeof value !== "object" || Array.isArray(value)) return null;
  const object = value as Record<string, unknown>;
  if (Object.keys(object).length !== 2 || !Object.hasOwn(object, "mode") || !Object.hasOwn(object, "head")) return null;
  if (object.mode === "content_only" && object.head === null) return { mode: "content_only", head: null };
  if (object.mode === "sql_publication" && validPolicyHistoryHead(object.head) && object.head.generation !== "0") return { mode: "sql_publication", head: { ...object.head } };
  return null;
}

export function overlayAuthorityPresentation(value: unknown): "not_reported" | "unknown" | "content_only" | "sql_publication" {
  if (value === undefined) return "not_reported";
  return parseOverlayAuthority(value)?.mode ?? "unknown";
}

/** Match an optional report identity against the exact captured baseline. */
export function sameOverlayAuthority(left: unknown, right: unknown): boolean {
  if (left === undefined || right === undefined) return left === right;
  const a = parseOverlayAuthority(left), b = parseOverlayAuthority(right);
  if (!a || !b || a.mode !== b.mode) return false;
  if (a.mode === "content_only" || b.mode === "content_only") return a.mode === b.mode;
  return (Object.keys(a.head) as (keyof PolicyHistoryHead)[]).every((key) => a.head[key] === b.head[key]);
}
