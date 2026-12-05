import { getCSRFToken } from "./client.ts";
import { credentialLeasePath } from "../lib/securityRecords.ts";
import type { ProviderCheckScope } from "../lib/providerCheck.ts";
import { providerCheckRequest } from "../lib/providerCheck.ts";

export interface ProviderCheckHTTPResult { status: number; body: unknown; retryAfter: string | null }
export function providerCheckPath(scope: Pick<ProviderCheckScope, "tenant" | "leaseRef">): string {
  const path = credentialLeasePath(scope.tenant, scope.leaseRef), split = path.indexOf("?");
  return path.slice(0, split) + "/check-provider" + path.slice(split);
}

/** Narrow transport retains a typed 503 receipt. It never retries a provider operation. */
export async function sendProviderCheck(scope: ProviderCheckScope, signal: AbortSignal, dependencies: { fetch?: typeof fetch; csrf?: () => string | null } = {}): Promise<ProviderCheckHTTPResult> {
  const csrf = (dependencies.csrf ?? getCSRFToken)();
  const headers = new Headers({ "Content-Type": "application/json" });
  if (csrf) headers.set("X-CSRF-Token", csrf);
  const response = await (dependencies.fetch ?? fetch)(`/admin-api${providerCheckPath(scope)}`, { method: "POST", headers, body: providerCheckRequest(scope), credentials: "include", redirect: "error", signal: AbortSignal.any([signal, AbortSignal.timeout(20_000)]) });
  let body: unknown = null;
  const reader = response.body?.getReader();
  if (reader) {
    const chunks: Uint8Array[] = [];
    let length = 0;
    try {
      while (true) {
        const part = await reader.read();
        signal.throwIfAborted();
        if (part.done) break;
        length += part.value.byteLength;
        if (length > 32_768) { await reader.cancel(); return { status: response.status, body: null, retryAfter: response.headers.get("Retry-After") }; }
        chunks.push(part.value);
      }
      const joined = new Uint8Array(length);
      let position = 0;
      for (const chunk of chunks) { joined.set(chunk, position); position += chunk.byteLength; }
      try { body = JSON.parse(new TextDecoder("utf-8", { fatal: true }).decode(joined)); } catch { /* Unsupported responses stay unknown. */ }
    } finally { reader.releaseLock(); }
  }
  signal.throwIfAborted();
  return { status: response.status, body, retryAfter: response.headers.get("Retry-After") };
}
