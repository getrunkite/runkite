import type { AdminPolicyPublicationResult, AdminPolicyPublicationSource, PolicyHistoryHead } from "../api/types.ts";
import { parsePolicyPreviewSource, validPolicyPreviewOverlays } from "./policyPreview.ts";
import { validPolicyHistoryHead } from "./policyHistory.ts";
import { parseOverlayAuthority } from "./overlayAuthority.ts";
import { postureTime } from "./securityPosture.ts";

export const MAX_POLICY_PUBLICATION_BYTES = 1 << 20;
function object(value: unknown): Record<string, unknown> | null { return value !== null && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : null; }
function exact(value: Record<string, unknown>, keys: string[]): boolean { return Object.keys(value).length === keys.length && keys.every((key) => Object.hasOwn(value, key)); }
export function policyPublicationID(value: unknown): value is string { return typeof value === "string" && value.length === 36 && value !== "00000000-0000-0000-0000-000000000000" && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/.test(value); }
function fingerprint(value: unknown): value is string { return typeof value === "string" && /^g:(0|[0-9a-f]{64})\|m:(0|[0-9a-f]{64})$/.test(value); }
function revision(value: unknown): value is string { return typeof value === "string" && value.length === 74 && /^policy-v1-[0-9a-f]{64}$/.test(value); }
function positiveHead(value: unknown): value is PolicyHistoryHead { return validPolicyHistoryHead(value) && value.generation !== "0"; }
export function samePublicationHead(a: PolicyHistoryHead, b: PolicyHistoryHead): boolean { return (Object.keys(a) as (keyof PolicyHistoryHead)[]).every((key) => a[key] === b[key]); }
function envelope(value: Record<string, unknown>): boolean { return value.schema_version === 1 && value.source === "conditional_sql_policy_publication" && typeof value.instance_id === "string" && value.instance_id.trim() === value.instance_id && value.instance_id.length > 0 && value.instance_id.length <= 256 && !Array.from(value.instance_id).some((character) => { const code = character.codePointAt(0)!; return code < 32 || code >= 127 && code <= 159; }) && postureTime(value.sampled_at) !== null && value.authorizes_execution === false; }

/** A retained provider source never becomes authority for a different restore URL selection. */
export function policyPublicationSelection(source: AdminPolicyPublicationSource | null, targets: readonly string[]): { restoreID: string | null; valid: boolean; matchesLoaded: boolean } {
  const restoreID = targets[0] ?? null;
  const valid = targets.length <= 1 && (restoreID === null || policyPublicationID(restoreID));
  return { restoreID, valid, matchesLoaded: valid && (source === null || source.restore_from_publication_id === restoreID) };
}

/** Reads observe current preconditions; they do not reserve a publication or initialize a ledger. */
export function parsePolicyPublicationSource(value: unknown, restoreID: string | null): AdminPolicyPublicationSource | null {
  const response = object(value), expected = object(response?.expected);
  if (!response || !exact(response, ["schema_version", "source", "instance_id", "sampled_at", "authorizes_execution", "expected", "preview_source", "candidate", "restore_from_publication_id"]) || !envelope(response) || !expected || !exact(expected, ["head", "rows_fingerprint"]) || !fingerprint(expected.rows_fingerprint) || response.restore_from_publication_id !== restoreID || (restoreID !== null && !policyPublicationID(restoreID))) return null;
  const source = parsePolicyPreviewSource(response.preview_source);
  if (!source || source.instance_id !== response.instance_id || !validPolicyPreviewOverlays(response.candidate)) return null;
  const authority = parseOverlayAuthority(source.overlay_authority);
  if (!authority) return null;
  if (expected.head === null) {
    if (authority.mode !== "content_only" || restoreID !== null) return null;
  } else if (!positiveHead(expected.head) || expected.head.rows_fingerprint !== expected.rows_fingerprint || authority.mode !== "sql_publication" || !samePublicationHead(authority.head, expected.head)) return null;
  return { ...response, preview_source: source } as unknown as AdminPolicyPublicationSource;
}

export interface PublicationReceiptExpectation {
  readonly operationID: string;
  readonly restoreID: string | null;
  readonly expectedHead: Readonly<PolicyHistoryHead> | null;
  readonly nextGeneration: string;
  readonly contentDigest: string;
}

/** Copy the reviewed intent before the first POST. A retry never recomputes it from a later source. */
export function publicationReceiptExpectation(source: AdminPolicyPublicationSource, operationID: string, candidateOverlayDigest: string): PublicationReceiptExpectation {
  const prefix = "preview-overlays-v1-";
  if (!policyPublicationID(operationID) || source.restore_from_publication_id !== null && !policyPublicationID(source.restore_from_publication_id) || candidateOverlayDigest.length !== prefix.length + 64 || !candidateOverlayDigest.startsWith(prefix) || !/^[0-9a-f]{64}$/.test(candidateOverlayDigest.slice(prefix.length))) throw new Error("A supported reviewed candidate digest is required.");
  const head = source.expected.head;
  if (head !== null && !positiveHead(head)) throw new Error("The expected SQL head is unsupported.");
  const next = head === null ? 1n : BigInt(head.generation) + 1n;
  if (next > 9223372036854775807n) throw new Error("The SQL policy generation cannot advance. Reconcile this database before publishing.");
  return Object.freeze({ operationID, restoreID: source.restore_from_publication_id, expectedHead: head === null ? null : Object.freeze({ ...head }), nextGeneration: String(next), contentDigest: "policy-content-v1-" + candidateOverlayDigest.slice(prefix.length) });
}

/** A matching receipt proves only this frozen operation's commit; local application is a separate observation. */
export function parsePolicyPublicationResult(value: unknown, wanted: PublicationReceiptExpectation): AdminPolicyPublicationResult | null {
  const { operationID, restoreID, expectedHead } = wanted;
  const next = expectedHead === null ? 1n : positiveHead(expectedHead) ? BigInt(expectedHead.generation) + 1n : 0n;
  if (restoreID !== null && !policyPublicationID(restoreID) || next < 1n || next > 9223372036854775807n || wanted.nextGeneration !== String(next) || !/^policy-content-v1-[0-9a-f]{64}$/.test(wanted.contentDigest)) return null;
  const response = object(value), receipt = object(response?.receipt), local = object(response?.local_application);
  if (!response || !exact(response, ["schema_version", "source", "instance_id", "sampled_at", "authorizes_execution", "receipt", "local_application"]) || !envelope(response) || !receipt || !exact(receipt, ["head", "operation_id", "replayed", "restore_from_publication_id"]) || receipt.operation_id !== operationID || !policyPublicationID(operationID) || typeof receipt.replayed !== "boolean" || receipt.restore_from_publication_id !== restoreID || !positiveHead(receipt.head) || !local || !exact(local, ["state", "policy_revision", "overlay_authority"])) return null;
  if (receipt.head.generation !== wanted.nextGeneration || receipt.head.content_digest !== wanted.contentDigest || expectedHead !== null && (receipt.head.lineage_id !== expectedHead.lineage_id || receipt.head.publication_id === expectedHead.publication_id)) return null;
  if (local.state === "unavailable") return local.policy_revision === null && local.overlay_authority === null ? response as unknown as AdminPolicyPublicationResult : null;
  if (!["receipt_applied", "newer_applied", "pending"].includes(String(local.state)) || !revision(local.policy_revision)) return null;
  const authority = parseOverlayAuthority(local.overlay_authority);
  if (!authority) return null;
  if (local.state === "receipt_applied" && (authority.mode !== "sql_publication" || !samePublicationHead(authority.head, receipt.head))) return null;
  if (local.state === "newer_applied" && (authority.mode !== "sql_publication" || authority.head.lineage_id !== receipt.head.lineage_id || BigInt(authority.head.generation) <= BigInt(receipt.head.generation))) return null;
  return response as unknown as AdminPolicyPublicationResult;
}

export function validPublicationReason(reason: string): boolean {
  return unicodeScalar(reason) && reason.trim().length > 0 && new TextEncoder().encode(reason).byteLength <= 1024 && !Array.from(reason).some((character) => { const code = character.codePointAt(0)!; return code < 32 && ![9, 10, 13].includes(code) || code >= 127 && code <= 159; });
}

/** Preserve the exact evaluated JSON, including business numbers and scope bytes. */
export function buildPolicyPublicationRequest(source: AdminPolicyPublicationSource, previewBody: string, operationID: string, reason: string): string {
  if (!policyPublicationID(operationID) || !validPublicationReason(reason)) throw new Error("Use a nonempty reason of at most 1,024 UTF-8 bytes.");
  const body = `{"schema_version":1,"operation_id":${JSON.stringify(operationID)},"reason":${JSON.stringify(reason)},"expected":${JSON.stringify(source.expected)},"preview":${previewBody},"restore_from_publication_id":${JSON.stringify(source.restore_from_publication_id)}}`;
  if (new TextEncoder().encode(body).byteLength > MAX_POLICY_PUBLICATION_BYTES) throw new Error("The complete publication request exceeds one MiB. Reduce the candidate or fixture cases and evaluate again.");
  return body;
}

function unicodeScalar(value: string): boolean {
  for (let index = 0; index < value.length; index++) {
    const code = value.charCodeAt(index);
    if (code >= 0xd800 && code <= 0xdbff) { const next = value.charCodeAt(++index); if (!(next >= 0xdc00 && next <= 0xdfff)) return false; }
    else if (code >= 0xdc00 && code <= 0xdfff) return false;
  }
  return true;
}
function uniqueCandidateJSON(raw: string): unknown {
  if (new TextEncoder().encode(raw).byteLength > MAX_POLICY_PUBLICATION_BYTES) throw new Error("Candidate exceeds one MiB.");
  const parsed: unknown = JSON.parse(raw); let index = 0;
  const space = () => { while (/\s/.test(raw[index] ?? "") && index < raw.length) index++; };
  const string = (): string => {
    const start = index++;
    while (index < raw.length) { if (raw[index] === "\\") { index += 2; continue; } if (raw[index++] === '"') { const value: string = JSON.parse(raw.slice(start, index)); if (!unicodeScalar(value)) throw new Error("Candidate strings must contain valid Unicode scalar values."); return value; } }
    throw new Error("Invalid candidate JSON.");
  };
  const value = (depth: number): void => {
    if (depth > 32) throw new Error("Candidate nesting exceeds the supported limit."); space();
    if (raw[index] === '"') { string(); return; }
    if (raw[index] === "{") { index++; space(); const seen = new Set<string>(); if (raw[index] === "}") { index++; return; } for (;;) { space(); const key = string(); if (seen.has(key)) throw new Error("Duplicate candidate JSON keys must be resolved before normalization."); seen.add(key); space(); index++; value(depth + 1); space(); if (raw[index++] === "}") return; } }
    if (raw[index] === "[") { index++; space(); if (raw[index] === "]") { index++; return; } for (;;) { value(depth + 1); space(); if (raw[index++] === "]") return; } }
    while (index < raw.length && !/[\s,}\]]/.test(raw[index])) index++;
  };
  value(0); return parsed;
}
function utf8Compare(left: string, right: string): number {
  const a = new TextEncoder().encode(left), b = new TextEncoder().encode(right);
  for (let index = 0; index < Math.min(a.length, b.length); index++) if (a[index] !== b[index]) return a[index] - b[index];
  return a.length - b.length;
}

/** An explicit, review-invalidating transformation, never part of publication. */
export function normalizePolicyPublicationCandidate(raw: string): string {
  let value: unknown;
  try { value = uniqueCandidateJSON(raw); } catch (error) { throw new Error(error instanceof Error ? error.message : "Invalid candidate JSON."); }
  if (!validPolicyPreviewOverlays(value)) throw new Error("Use the exact supported overlay schema. Unknown fields and unsupported values cannot be normalized.");
  const candidate = value as AdminPolicyPublicationSource["candidate"];
  const order = (a: { tenant_id: string; id?: string }, b: { tenant_id: string; id?: string }) => utf8Compare(a.tenant_id, b.tenant_id) || utf8Compare(a.id!, b.id!);
  candidate.grants.sort(order); candidate.mandatory_hitl.sort(order);
  for (const grant of candidate.grants) if (grant.tools && !grant.tools.allow?.length && !grant.tools.deny?.length) delete grant.tools;
  return JSON.stringify(candidate, null, 2);
}
