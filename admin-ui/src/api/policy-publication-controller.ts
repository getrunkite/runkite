import type { AdminPolicyPreviewResult, AdminPolicyPublicationResult, AdminPolicyPublicationSource } from "./types.ts";
import { buildPolicyPreviewRequest, parsePolicyPreviewResult, previewExampleCases } from "../lib/policyPreview.ts";
import { buildPolicyPublicationRequest, normalizePolicyPublicationCandidate, parsePolicyPublicationResult, parsePolicyPublicationSource, policyPublicationID, publicationReceiptExpectation, type PublicationReceiptExpectation } from "../lib/policyPublication.ts";

export type PublicationFailure = "access" | "unsupported" | "source_changed" | "source_unavailable" | "drift" | "restore_unavailable" | "operation_conflict" | "invalid" | "unavailable" | "unknown" | null;
export interface PendingPublication extends PublicationReceiptExpectation { readonly body: string }
export interface PolicyPublicationState {
  source: AdminPolicyPublicationSource | null;
  candidate: string; cases: string; reason: string; confirmed: boolean;
  preview: AdminPolicyPreviewResult | null;
  receipt: AdminPolicyPublicationResult | null;
  pending: PendingPublication | null;
  unresolvedOperationID: string | null;
  unknown: boolean;
  busy: "source" | "preview" | "publish" | null;
  failure: PublicationFailure;
  inputError: string | null;
}
export const emptyPolicyPublicationState: PolicyPublicationState = { source: null, candidate: "", cases: "", reason: "", confirmed: false, preview: null, receipt: null, pending: null, unresolvedOperationID: null, unknown: false, busy: null, failure: null, inputError: null };

async function boundedJSON(response: Response): Promise<unknown> {
  const max = 2 << 20;
  if (Number(response.headers.get("Content-Length")) > max || !response.body) throw new Error("Unsupported publication response");
  const reader = response.body.getReader(), decoder = new TextDecoder(); let size = 0, raw = "";
  try {
    for (;;) { const chunk = await reader.read(); if (chunk.done) break; size += chunk.value.byteLength; if (size > max) throw new Error("Publication response too large"); raw += decoder.decode(chunk.value, { stream: true }); }
    return JSON.parse(raw + decoder.decode()) as unknown;
  } finally { void reader.cancel().catch(() => {}); reader.releaseLock(); }
}
function errorFailure(code: unknown): PublicationFailure {
  if (code === "publication_drift") return "drift";
  if (code === "publication_source_unavailable" || code === "preview_source_unavailable") return "source_unavailable";
  if (code === "publication_restore_unavailable") return "restore_unavailable";
  if (code === "publication_operation_conflict") return "operation_conflict";
  if (["publication_source_changed", "publication_conflict", "publication_restore_changed", "preview_source_changed"].includes(String(code))) return "source_changed";
  if (["publication_invalid", "publication_content_type", "publication_too_large", "preview_invalid", "preview_too_large"].includes(String(code))) return "invalid";
  if (code === "publication_unsupported") return "unsupported";
  return null;
}

/** In-memory recovery is scoped to one authenticated Admin Gate. It contains no credential. */
export function createPolicyPublicationController(changed: (state: PolicyPublicationState) => void, options: { fetcher?: typeof fetch; csrf?: () => string | null; uuid?: () => string; timeoutMs?: number } = {}) {
  const fetcher = options.fetcher ?? fetch;
  let state = { ...emptyPolicyPublicationState }, stopped = false, generation = 0;
  let active: AbortController | null = null, evaluatedBody: string | null = null;
  const update = (patch: Partial<PolicyPublicationState>) => { state = { ...state, ...patch }; if (!stopped) changed(state); };
  const invalidate = () => { generation++; active?.abort(); active = null; };
  const locked = () => state.pending !== null || state.unresolvedOperationID !== null;
  const clearAccess = (operationID: string | null = null) => { evaluatedBody = null; update({ ...emptyPolicyPublicationState, unresolvedOperationID: operationID, unknown: operationID !== null, failure: "access" }); };
  const headers = (post: boolean) => { const result = new Headers({ Accept: "application/json" }); if (post) { result.set("Content-Type", "application/json"); const csrf = options.csrf?.(); if (csrf) result.set("X-CSRF-Token", csrf); } return result; };

  async function request(kind: "source" | "preview" | "publish", restoreID: string | null, body?: string, caseIDs: string[] = [], pending?: PendingPublication) {
    if (stopped || state.busy !== null) return;
    const wasUnknown = state.unknown;
    invalidate(); const own = generation, controller = new AbortController(); active = controller;
    const current = () => !stopped && own === generation && !controller.signal.aborted;
    if (kind === "source") { evaluatedBody = null; update({ ...emptyPolicyPublicationState, busy: "source" }); }
    else update({ busy: kind, failure: null, inputError: null, ...(kind === "preview" ? { preview: null, confirmed: false } : { pending: pending!, confirmed: false }) });
    let deadline: ReturnType<typeof setTimeout> | undefined;
    try {
      const load = async () => {
        const path = kind === "preview" ? "/admin-api/policy-preview" : "/admin-api/policy-publication" + (kind === "source" && restoreID !== null ? `?restore_from_publication_id=${encodeURIComponent(restoreID)}` : "");
        const response = await fetcher(path, { method: kind === "source" ? "GET" : "POST", body, headers: headers(kind !== "source"), credentials: "include", redirect: "error", cache: "no-store", signal: controller.signal });
        if (!current()) return;
        if (response.status === 401 || response.status === 403) { clearAccess(kind === "publish" && wasUnknown ? pending!.operationID : null); return; }
        let raw: unknown;
        try { raw = await boundedJSON(response); } catch { if (!current()) return; if (kind === "publish") { update({ unknown: true, failure: "unknown" }); return; } throw new Error("Invalid read response"); }
        if (!current()) return;
        if (!response.ok) {
          const code = raw !== null && typeof raw === "object" && "code" in raw ? raw.code : undefined;
          const failure = errorFailure(code);
          if (kind === "publish") {
            const conclusive = [400, 409, 413, 415, 422, 501].includes(response.status) && failure !== null;
            if (wasUnknown || !conclusive) { update({ unknown: true, failure: failure ?? "unknown" }); return; }
            evaluatedBody = null; update({ pending: null, unknown: false, source: null, preview: null, failure }); return;
          }
          evaluatedBody = null;
          if (response.status === 404 || response.status === 501) { update({ ...emptyPolicyPublicationState, failure: "unsupported" }); return; }
          if (response.status === 409 || response.status === 422) { update({ source: null, preview: null, confirmed: false, failure: failure ?? "source_changed" }); return; }
          if ([400, 413, 415].includes(response.status)) { update({ preview: null, confirmed: false, failure: "invalid" }); return; }
          throw new Error("Publication read unavailable");
        }
        if (kind === "source") {
          const source = parsePolicyPublicationSource(raw, restoreID);
          if (!source) { update({ ...emptyPolicyPublicationState, failure: "unsupported" }); return; }
          update({ source, candidate: JSON.stringify(source.candidate, null, 2), cases: previewExampleCases, failure: null });
        } else if (kind === "preview") {
          const result = state.source ? parsePolicyPreviewResult(raw, state.source.preview_source, caseIDs) : null;
          if (!result) { evaluatedBody = null; update({ ...emptyPolicyPublicationState, failure: "unsupported" }); return; }
          evaluatedBody = body!; update({ preview: result, failure: null });
        } else {
          const receipt = parsePolicyPublicationResult(raw, pending!);
          if (!receipt) { update({ unknown: true, failure: "unknown" }); return; }
          evaluatedBody = null;
          update({ ...emptyPolicyPublicationState, receipt });
        }
      };
      await Promise.race([load(), new Promise<never>((_, reject) => { deadline = setTimeout(() => { controller.abort(); reject(new Error("Publication request timed out")); }, options.timeoutMs ?? 10000); })]);
    } catch {
      if (!stopped && generation === own) {
        if (kind === "publish") update({ unknown: true, failure: "unknown" });
        else { evaluatedBody = null; update({ preview: null, confirmed: false, failure: "unavailable" }); }
      }
    } finally {
      if (deadline !== undefined) clearTimeout(deadline);
      controller.abort();
      if (!stopped && generation === own) { active = null; update({ busy: null }); }
    }
  }
  const edit = (patch: Partial<PolicyPublicationState>, invalidatePreview = true) => { if (stopped || locked() || state.busy === "source") return; invalidate(); if (invalidatePreview) evaluatedBody = null; update({ ...patch, busy: null, confirmed: false, ...(invalidatePreview ? { preview: null } : {}), failure: null, inputError: null }); };
  return {
    loadSource(restoreID: string | null = null) { if (stopped || locked() || state.busy !== null) return; if (restoreID !== null && !policyPublicationID(restoreID)) { update({ ...emptyPolicyPublicationState, failure: "invalid", inputError: "The restore publication ID is not a supported canonical UUID." }); return; } void request("source", restoreID); },
    editCandidate: (candidate: string) => edit({ candidate }),
    normalizeCandidate() { if (stopped || locked() || state.busy !== null) return; try { edit({ candidate: normalizePolicyPublicationCandidate(state.candidate) }); } catch (error) { evaluatedBody = null; update({ preview: null, confirmed: false, failure: "invalid", inputError: error instanceof Error ? error.message : "Invalid candidate JSON." }); } },
    editCases: (cases: string) => edit({ cases }),
    editReason: (reason: string) => edit({ reason }, false),
    confirm: (confirmed: boolean) => { if (!stopped && !locked() && state.busy === null) update({ confirmed }); },
    evaluate() {
      if (stopped || locked() || state.busy !== null || !state.source) return;
      try { const input = buildPolicyPreviewRequest(state.source.preview_source, state.candidate, state.cases); evaluatedBody = null; void request("preview", null, input.body, input.caseIDs); }
      catch (error) { update({ preview: null, confirmed: false, failure: "invalid", inputError: error instanceof Error ? error.message : "Invalid preview input." }); }
    },
    publish() {
      if (stopped || locked() || state.busy !== null || !state.source || !state.preview || !evaluatedBody || !state.confirmed) return;
      try {
        const operationID = (options.uuid ?? (() => crypto.randomUUID()))();
        const body = buildPolicyPublicationRequest(state.source, evaluatedBody, operationID, state.reason);
        const pending = Object.freeze({ ...publicationReceiptExpectation(state.source, operationID, state.preview.preview.candidate_overlay_digest), body });
        void request("publish", null, body, [], pending);
      } catch (error) { update({ failure: "invalid", inputError: error instanceof Error ? error.message : "Invalid publication input." }); }
    },
    retry() { if (!stopped && state.pending && state.unknown && state.busy === null) void request("publish", null, state.pending.body, [], state.pending); },
    finishManualReconciliation() { if (stopped || state.busy !== null || !locked()) return; invalidate(); evaluatedBody = null; update({ ...emptyPolicyPublicationState }); },
    stop() { stopped = true; invalidate(); evaluatedBody = null; state = { ...emptyPolicyPublicationState }; },
  };
}
