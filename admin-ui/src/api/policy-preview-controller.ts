import type { AdminPolicyPreviewResult, AdminPolicyPreviewSource } from "./types.ts";
import { buildPolicyPreviewRequest, parsePolicyPreviewResult, parsePolicyPreviewSource, previewExampleCases } from "../lib/policyPreview.ts";

export type PreviewFailure = "access" | "unsupported" | "conflict" | "source_unavailable" | "invalid" | "unavailable" | null;
export interface PolicyPreviewState {
  source: AdminPolicyPreviewSource | null;
  candidate: string;
  cases: string;
  result: AdminPolicyPreviewResult | null;
  busy: "source" | "preview" | null;
  failure: PreviewFailure;
  inputError: string | null;
}
export const emptyPolicyPreviewState: PolicyPreviewState = { source: null, candidate: "", cases: "", result: null, busy: null, failure: null, inputError: null };

async function boundedJSON(response: Response): Promise<unknown> {
  const max = 2 << 20;
  if (Number(response.headers.get("Content-Length")) > max || !response.body) throw new Error("Invalid preview response");
  const reader = response.body.getReader(), decoder = new TextDecoder();
  let size = 0, raw = "";
  try {
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      size += chunk.value.byteLength;
      if (size > max) throw new Error("Invalid preview response");
      raw += decoder.decode(chunk.value, { stream: true });
    }
    return JSON.parse(raw + decoder.decode()) as unknown;
  } finally { void reader.cancel().catch(() => {}); reader.releaseLock(); }
}

/** Explicit GET/POST only. The POST computes a preview, never a policy write. */
export function createPolicyPreviewController(
  changed: (state: PolicyPreviewState) => void,
  options: { fetcher?: typeof fetch; csrf?: () => string | null; timeoutMs?: number } = {},
) {
  const fetcher = options.fetcher ?? fetch;
  let state = { ...emptyPolicyPreviewState };
  let generation = 0;
  let stopped = false;
  let active: AbortController | null = null;
  const publish = (update: Partial<PolicyPreviewState>) => { state = { ...state, ...update }; if (!stopped) changed(state); };
  const invalidate = () => { generation++; active?.abort(); active = null; };
  const clear = (failure: PreviewFailure) => publish({ ...emptyPolicyPreviewState, failure });

  async function request(kind: "source" | "preview", body?: string, caseIDs: string[] = [], source?: AdminPolicyPreviewSource) {
    if (stopped || state.busy) return;
    invalidate();
    const own = generation;
    const controller = new AbortController(); active = controller;
    const current = () => !stopped && generation === own && !controller.signal.aborted;
    publish(kind === "source" ? { ...emptyPolicyPreviewState, busy: "source" } : { busy: "preview", result: null, failure: null, inputError: null });
    let deadline: ReturnType<typeof setTimeout> | undefined;
    try {
      const load = async () => {
        const headers = new Headers({ Accept: "application/json" });
        if (kind === "preview") {
          headers.set("Content-Type", "application/json");
          const csrf = options.csrf?.();
          if (csrf) headers.set("X-CSRF-Token", csrf);
        }
        const response = await fetcher("/admin-api/policy-preview", { method: kind === "source" ? "GET" : "POST", body, headers, credentials: "include", redirect: "error", cache: "no-store", signal: controller.signal });
        if (!current()) return;
        if (response.status === 401 || response.status === 403) { clear("access"); return; }
        if (response.status === 404 || response.status === 501) { clear("unsupported"); return; }
        if (response.status === 409) {
          let code: unknown;
          try { const error: unknown = await boundedJSON(response); if (error && typeof error === "object" && "code" in error) code = error.code; } catch { /* Only fixed recognized codes inform the UI. */ }
          if (current()) publish({ source: null, result: null, failure: code === "preview_source_unavailable" ? "source_unavailable" : "conflict" });
          return;
        }
        if ([400, 413, 415, 422].includes(response.status)) { publish({ result: null, failure: "invalid" }); return; }
        if (!response.ok) throw new Error("Preview unavailable");
        const raw = await boundedJSON(response);
        if (!current()) return;
        if (kind === "source") {
          const loaded = parsePolicyPreviewSource(raw);
          if (!loaded) { clear("unsupported"); return; }
          publish({ source: loaded, candidate: JSON.stringify(loaded.overlays, null, 2), cases: previewExampleCases, result: null, failure: null });
        } else {
          const result = source ? parsePolicyPreviewResult(raw, source, caseIDs) : null;
          if (!result) { clear("unsupported"); return; }
          publish({ result, failure: null });
        }
      };
      await Promise.race([load(), new Promise<never>((_, reject) => { deadline = setTimeout(() => { controller.abort(); reject(new Error("Preview timed out")); }, options.timeoutMs ?? 10000); })]);
    } catch {
      if (!stopped && generation === own) publish({ result: null, failure: "unavailable" });
    } finally {
      if (deadline !== undefined) clearTimeout(deadline);
      controller.abort();
      if (!stopped && generation === own) { active = null; publish({ busy: null }); }
    }
  }

  return {
    loadSource: () => { void request("source"); },
    editCandidate: (candidate: string) => { if (!stopped) { invalidate(); publish({ candidate, result: null, busy: null, failure: null, inputError: null }); } },
    editCases: (cases: string) => { if (!stopped) { invalidate(); publish({ cases, result: null, busy: null, failure: null, inputError: null }); } },
    evaluate: () => {
      if (stopped || state.busy || !state.source) return;
      let input: ReturnType<typeof buildPolicyPreviewRequest>;
      try { input = buildPolicyPreviewRequest(state.source, state.candidate, state.cases); }
      catch (error) { publish({ result: null, failure: "invalid", inputError: error instanceof Error ? error.message : "Invalid preview input." }); return; }
      void request("preview", input.body, input.caseIDs, state.source);
    },
    stop: () => { stopped = true; invalidate(); state = { ...emptyPolicyPreviewState }; },
  };
}
