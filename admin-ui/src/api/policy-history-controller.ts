export type PolicyHistoryFailure = "access" | "unsupported" | "unavailable" | "cursor" | "not_found" | null;
export interface PolicyHistoryReaderState<Page, Detail> {
  page: Page | null;
  detail: Detail | null;
  selectedID: string | null;
  busy: "history" | "detail" | null;
  failure: PolicyHistoryFailure;
  stale: boolean;
  previousAvailable: boolean;
}

async function boundedHistoryJSON(response: Response, max: number): Promise<unknown> {
  if (Number(response.headers.get("Content-Length")) > max || !response.body) throw new Error("History response unavailable");
  const reader = response.body.getReader(), decoder = new TextDecoder();
  let size = 0, raw = "";
  try {
    for (;;) {
      const chunk = await reader.read();
      if (chunk.done) break;
      size += chunk.value.byteLength;
      if (size > max) throw new Error("History response exceeded its bound");
      raw += decoder.decode(chunk.value, { stream: true });
    }
    return JSON.parse(raw + decoder.decode()) as unknown;
  } finally { void reader.cancel().catch(() => {}); reader.releaseLock(); }
}

/** Explicit bounded GETs only. Creating this reader does not load or initialize history. */
export function createPolicyHistoryController<Page, Detail>(
  changed: (state: PolicyHistoryReaderState<Page, Detail>) => void,
  options: {
    parsePage: (value: unknown) => Page | null;
    parseDetail: (value: unknown, id: string, page: Page) => Detail | null;
    nextCursor: (page: Page) => string | undefined;
    fetcher?: typeof fetch;
    timeoutMs?: number;
    maxBytes?: number;
  },
) {
  const fetcher = options.fetcher ?? fetch;
  let state: PolicyHistoryReaderState<Page, Detail> = { page: null, detail: null, selectedID: null, busy: null, failure: null, stale: false, previousAvailable: false };
  let generation = 0, stopped = false;
  let active: AbortController | null = null;
  let cursor = "", previous: string[] = [];
  const publish = (update: Partial<typeof state>) => { state = { ...state, ...update }; if (!stopped) changed(state); };
  const invalidate = () => { generation++; active?.abort(); active = null; };
  const clear = (failure: PolicyHistoryFailure) => { cursor = ""; previous = []; publish({ page: null, detail: null, selectedID: null, busy: null, failure, stale: false, previousAvailable: false }); };

  async function request(kind: "history" | "detail", target: string, nextPrevious: string[] = []) {
    if (stopped) return;
    invalidate();
    const own = generation, controller = new AbortController(); active = controller;
    const current = () => !stopped && own === generation && !controller.signal.aborted;
    publish(kind === "history" ? { busy: kind, detail: null, selectedID: null, failure: null } : { busy: kind, detail: null, selectedID: target, failure: null });
    let deadline: ReturnType<typeof setTimeout> | undefined;
    try {
      const load = async () => {
        const path = kind === "history" ? `/admin-api/policy-history?limit=25${target ? `&cursor=${encodeURIComponent(target)}` : ""}` : `/admin-api/policy-history/${encodeURIComponent(target)}`;
        const response = await fetcher(path, { method: "GET", headers: { Accept: "application/json" }, credentials: "include", redirect: "error", cache: "no-store", signal: controller.signal });
        if (!current()) return;
        if (response.status === 401 || response.status === 403) { clear("access"); return; }
        if (response.status === 501 || (response.status === 404 && kind === "history")) { clear("unsupported"); return; }
        if (response.status === 404) { publish({ detail: null, failure: "not_found" }); return; }
        if (kind === "history" && [400, 409, 410, 422].includes(response.status)) { clear("cursor"); return; }
        if (!response.ok) throw new Error("History unavailable");
        const raw = await boundedHistoryJSON(response, options.maxBytes ?? (2 << 20));
        if (!current()) return;
        if (kind === "history") {
          const page = options.parsePage(raw);
          if (!page) { clear("unsupported"); return; }
          cursor = target; previous = nextPrevious;
          publish({ page, detail: null, selectedID: null, stale: false, failure: null, previousAvailable: previous.length > 0 });
        } else {
          const detail = state.page ? options.parseDetail(raw, target, state.page) : null;
          if (!detail) { clear("unsupported"); return; }
          publish({ detail, failure: null });
        }
      };
      await Promise.race([load(), new Promise<never>((_, reject) => { deadline = setTimeout(() => { controller.abort(); reject(new Error("History read timed out")); }, options.timeoutMs ?? 10000); })]);
    } catch {
      if (!stopped && own === generation) publish({ failure: "unavailable", stale: state.page !== null, detail: null });
    } finally {
      if (deadline !== undefined) clearTimeout(deadline);
      controller.abort();
      if (!stopped && own === generation) { active = null; publish({ busy: null }); }
    }
  }

  return {
    loadHistory: () => { if (!state.busy) void request("history", ""); },
    nextPage: () => { const next = state.page && options.nextCursor(state.page); if (!stopped && !state.busy && next) void request("history", next, [...previous, cursor]); },
    previousPage: () => { if (!stopped && !state.busy && previous.length) void request("history", previous[previous.length - 1], previous.slice(0, -1)); },
    selectPublication: (id: string) => { if (!stopped && state.page && id.length > 0 && id !== "." && id !== "..") void request("detail", id); },
    stop: () => { stopped = true; invalidate(); state = { page: null, detail: null, selectedID: null, busy: null, failure: null, stale: false, previousAvailable: false }; },
  };
}
