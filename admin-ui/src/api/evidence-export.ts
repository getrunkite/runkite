import { investigationIdentifier, investigationKind, investigationTenant, type InvestigationReference } from "../lib/operationInvestigationPaths.ts";

export const evidenceByteLimit = 1_048_576;
export const evidenceMediaType = "application/x-ndjson";

export class EvidenceExportError extends Error {
  status: number;
  constructor(status: number) { super("Evidence export unavailable"); this.status = status; }
}

export function evidenceExportPath(reference: InvestigationReference): string {
  if (!investigationKind(reference.kind) || !investigationIdentifier(reference.id) || !investigationTenant(reference.tenant)) throw new EvidenceExportError(400);
  return `/operation-investigations/${reference.kind}/${encodeURIComponent(reference.id)}/export?${new URLSearchParams({ tenant_id: reference.tenant })}`;
}

/** Reads one authenticated, bounded batch. It never saves or retries a response. */
export async function readEvidenceExport(reference: InvestigationReference, signal: AbortSignal, fetcher: typeof fetch = fetch): Promise<Uint8Array> {
  const path = evidenceExportPath(reference);
  signal.throwIfAborted();
  const response = await fetcher(`/admin-api${path}`, { method: "GET", credentials: "include", redirect: "error", cache: "no-store", signal, headers: { Accept: evidenceMediaType } });
  signal.throwIfAborted();
  if (!response.ok) { await response.body?.cancel(); throw new EvidenceExportError(response.status); }
  if (response.headers.get("Content-Type")?.split(";")[0].trim().toLowerCase() !== evidenceMediaType) { await response.body?.cancel(); throw new EvidenceExportError(503); }
  // Fetch exposes decoded body bytes while Content-Length can still describe
  // the compressed representation. Bound decoded bytes independently.
  const coding = response.headers.get("Content-Encoding")?.trim().toLowerCase();
  const length = !coding || coding === "identity" ? response.headers.get("Content-Length") : null;
  if (length !== null && (!/^(?:0|[1-9]\d*)$/.test(length) || Number(length) > evidenceByteLimit)) { await response.body?.cancel(); throw new EvidenceExportError(503); }
  if (!response.body) throw new EvidenceExportError(503);
  const reader = response.body.getReader();
  const chunks: Uint8Array[] = [];
  let bytes = 0;
  const abort = () => { void reader.cancel().catch(() => {}); };
  signal.addEventListener("abort", abort, { once: true });
  try {
    signal.throwIfAborted();
    for (;;) {
      const { value, done } = await reader.read();
      signal.throwIfAborted();
      if (done) break;
      bytes += value.byteLength;
      if (bytes > evidenceByteLimit) throw new EvidenceExportError(503);
      chunks.push(value);
    }
    if (bytes === 0 || length !== null && bytes !== Number(length)) throw new EvidenceExportError(503);
    const result = new Uint8Array(bytes);
    let offset = 0;
    for (const chunk of chunks) { result.set(chunk, offset); offset += chunk.byteLength; }
    return result;
  } catch (error) {
    await reader.cancel().catch(() => {});
    throw error;
  } finally {
    signal.removeEventListener("abort", abort);
    reader.releaseLock();
  }
}

export interface EvidencePreparation<T> { loading: boolean; evidence: T | null; error: string | null }
export function evidenceExportFailure(error: unknown): string {
  const status = error instanceof EvidenceExportError ? error.status : null;
  if (status === 401 || status === 403) return "Export access is unavailable. Prepared evidence has been cleared. Sign in with verified Admin permission and the required tenant scope.";
  if (status === 400) return "The export scope is invalid. Reopen this investigation from its original record.";
  if (status === 404) return "The export anchor is unavailable in this tenant. This does not establish that the operation never occurred.";
  if (status === 501) return "Evidence export is unsupported by this server or state backend. Use the documented supported version and backend.";
  if (error instanceof Error && error.name === "TimeoutError") return "Evidence preparation timed out. No file is available. Prepare explicitly to request a new collection.";
  return "A bounded, supported evidence file with a verified terminal record could not be prepared. No file is available. Prepare explicitly to request a new collection.";
}

/** Scope-owned manual collection. Cancellation prevents obsolete data or saves. */
export function createEvidencePreparation<T>(load: (signal: AbortSignal) => Promise<Uint8Array>, validate: (bytes: Uint8Array) => Promise<T | null>, emit: (state: EvidencePreparation<T>) => void, onAccessLost?: () => void) {
  let generation = 0, disposed = false;
  let controller: AbortController | null = null;
  const empty = (): EvidencePreparation<T> => ({ loading: false, evidence: null, error: null });
  return {
    prepare() {
      if (disposed || controller) return;
      const current = ++generation;
      controller = new AbortController();
      const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10_000)]);
      emit({ loading: true, evidence: null, error: null });
      void (async () => {
        try {
          const bytes = await load(signal);
          signal.throwIfAborted();
          const evidence = await validate(bytes);
          signal.throwIfAborted();
          if (disposed || current !== generation) return;
          if (!evidence) throw new EvidenceExportError(503);
          emit({ loading: false, evidence, error: null });
        } catch (error) {
          if (!disposed && current === generation) {
            emit({ loading: false, evidence: null, error: evidenceExportFailure(error) });
            if (error instanceof EvidenceExportError && (error.status === 401 || error.status === 403)) onAccessLost?.();
          }
        } finally { if (current === generation) controller = null; }
      })();
    },
    clear() { generation++; controller?.abort(); controller = null; if (!disposed) emit(empty()); },
    dispose() { disposed = true; generation++; controller?.abort(); controller = null; },
  };
}
