import type { AdminSecurityPosture } from "./types.ts";
import { parseSecurityPosture } from "../lib/securityPosture.ts";

export interface SecurityPostureRead {
  report: AdminSecurityPosture | null;
  receivedAt: string | null;
  receivedMonotonic: number;
  loading: boolean;
  failure: "access_denied" | "unsupported" | "unavailable" | null;
}

export const emptySecurityPostureRead: SecurityPostureRead = { report: null, receivedAt: null, receivedMonotonic: 0, loading: true, failure: null };
const MAX_REPORT_BYTES = 65536;

async function readReport(response: Response): Promise<unknown> {
  const size = Number(response.headers.get("Content-Length"));
  if (Number.isFinite(size) && size > MAX_REPORT_BYTES) throw new Error("report too large");
  if (!response.body) throw new Error("report missing");
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let bytes = 0;
  let text = "";
  try {
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      bytes += chunk.value.byteLength;
      if (bytes > MAX_REPORT_BYTES) throw new Error("report too large");
      text += decoder.decode(chunk.value, { stream: true });
    }
    text += decoder.decode();
    return JSON.parse(text) as unknown;
  } finally {
    void reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

/** This fixed Admin reader never runs from Review or persists data in storage. */
export function startSecurityPostureReader(
  changed: (state: SecurityPostureRead) => void,
  options: { fetcher?: typeof fetch; timeoutMs?: number; pollMs?: number } = {},
): { refresh: () => void; stop: () => void } {
  const fetcher = options.fetcher ?? fetch;
  const timeoutMs = options.timeoutMs ?? 5000;
  const pollMs = options.pollMs ?? 15000;
  let state = { ...emptySecurityPostureRead };
  let stopped = false;
  let running = false;
  let polling = true;
  let next: ReturnType<typeof setTimeout> | undefined;
  let active: AbortController | undefined;
  const publish = (update: Partial<SecurityPostureRead>) => { state = { ...state, ...update }; if (!stopped) changed(state); };

  async function tick() {
    if (stopped || running) return;
    if (next !== undefined) clearTimeout(next);
    running = true;
    const controller = new AbortController();
    active = controller;
    publish({ loading: true });
    let deadline: ReturnType<typeof setTimeout> | undefined;
    try {
      const request = async () => {
        const response = await fetcher("/admin-api/security-posture", { method: "GET", credentials: "include", redirect: "error", cache: "no-store", headers: { Accept: "application/json" }, signal: controller.signal });
        if (stopped || controller.signal.aborted) return;
        if ([401, 403, 404, 501].includes(response.status)) {
          polling = false;
          publish({ report: null, receivedAt: null, receivedMonotonic: 0, failure: response.status === 401 || response.status === 403 ? "access_denied" : "unsupported" });
          return;
        }
        if (!response.ok) throw new Error("report unavailable");
        const report = parseSecurityPosture(await readReport(response));
        if (stopped || controller.signal.aborted) return;
        if (!report) {
          polling = false;
          publish({ report: null, receivedAt: null, receivedMonotonic: 0, failure: "unsupported" });
          return;
        }
        publish({ report, receivedAt: new Date().toISOString(), receivedMonotonic: performance.now(), failure: null });
      };
      await Promise.race([request(), new Promise<never>((_, reject) => { deadline = setTimeout(() => { controller.abort(); reject(new Error("report timed out")); }, timeoutMs); })]);
    } catch {
      if (!stopped) publish({ failure: "unavailable" });
    } finally {
      if (deadline !== undefined) clearTimeout(deadline);
      controller.abort();
      active = undefined;
      running = false;
      if (!stopped) {
        publish({ loading: false });
        if (polling) next = setTimeout(() => void tick(), pollMs);
      }
    }
  }
  void tick();
  return {
    refresh: () => { if (!stopped && !running) { polling = true; void tick(); } },
    stop: () => { stopped = true; if (next !== undefined) clearTimeout(next); active?.abort(); state = { ...emptySecurityPostureRead }; },
  };
}
