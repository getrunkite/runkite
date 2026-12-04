import assert from "node:assert/strict";
import test from "node:test";
import { createPolicyHistoryController } from "./policy-history-controller.ts";
import type { PolicyHistoryReaderState } from "./policy-history-controller.ts";

type Page = { head: string; next_cursor?: string };
type Detail = { id: string };
const turn = () => new Promise<void>((resolve) => setTimeout(resolve, 0));
const response = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { "Content-Type": "application/json" } });
function reader(fetcher: typeof fetch, extra: { timeoutMs?: number; maxBytes?: number } = {}) {
  let state: PolicyHistoryReaderState<Page, Detail> | null = null;
  const controller = createPolicyHistoryController<Page, Detail>((next) => { state = next; }, {
    fetcher, ...extra,
    parsePage: (value) => value && typeof value === "object" && "head" in value && typeof value.head === "string" ? value as Page : null,
    parseDetail: (value, id) => value && typeof value === "object" && "id" in value && value.id === id ? value as Detail : null,
    nextCursor: (page) => page.next_cursor,
  });
  return { controller, state: () => state };
}

test("history performs no automatic request, then only explicit authenticated no-store GETs", async () => {
  const requests: { path: string; init?: RequestInit }[] = [];
  const r = reader((async (path, init) => { requests.push({ path: String(path), init }); return response(requests.length === 1 ? { head: "old", next_cursor: "opaque/+?=#" } : { id: "record/with?query" }); }) as typeof fetch);
  await turn(); assert.equal(requests.length, 0);
  r.controller.loadHistory(); await turn();
  assert.equal(requests[0].path, "/admin-api/policy-history?limit=25");
  const init = requests[0].init!;
  assert.equal(init.method, "GET"); assert.equal(init.body, undefined); assert.equal(init.credentials, "include"); assert.equal(init.cache, "no-store"); assert.equal(init.redirect, "error");
  r.controller.selectPublication("record/with?query"); await turn();
  assert.equal(requests[1].path, "/admin-api/policy-history/record%2Fwith%3Fquery");
  assert.deepEqual(r.state()?.detail, { id: "record/with?query" });
  await turn(); assert.equal(requests.length, 2); r.controller.stop();
});

test("next and previous pages preserve opaque cursor text and reset selected detail", async () => {
  const paths: string[] = [];
  const r = reader((async (path) => { paths.push(String(path)); return response({ head: String(paths.length), next_cursor: "anchored+/cursor" }); }) as typeof fetch);
  r.controller.loadHistory(); await turn();
  r.controller.nextPage(); await turn();
  assert.equal(paths[1], "/admin-api/policy-history?limit=25&cursor=anchored%2B%2Fcursor");
  assert.equal(r.state()?.previousAvailable, true); assert.equal(r.state()?.detail, null);
  r.controller.previousPage(); await turn();
  assert.equal(paths[2], "/admin-api/policy-history?limit=25"); assert.equal(r.state()?.previousAvailable, false);
  r.controller.stop();
});

test("authorization denial and unsupported list or detail contract clear every global record", async () => {
  for (const mode of [401, 403, 501, "shape"] as const) {
    let calls = 0;
    const r = reader((async () => { calls++; return calls === 1 ? response({ head: "private" }) : mode === "shape" ? response({ future: true }) : response({}, mode); }) as typeof fetch);
    r.controller.loadHistory(); await turn();
    r.controller.selectPublication("private-record"); await turn();
    assert.equal(r.state()?.page, null); assert.equal(r.state()?.detail, null); assert.equal(r.state()?.selectedID, null);
    assert.equal(r.state()?.failure, typeof mode === "number" && mode < 500 ? "access" : "unsupported"); r.controller.stop();
  }
});

test("cursor conflict requires explicit first-page reload and a missing detail does not imply missing history", async () => {
  let calls = 0;
  const r = reader((async () => { calls++; return calls === 1 ? response({ head: "known", next_cursor: "next" }) : response({}, calls === 2 ? 404 : 409); }) as typeof fetch);
  r.controller.loadHistory(); await turn(); r.controller.selectPublication("gone"); await turn();
  assert.equal(r.state()?.failure, "not_found"); assert.equal(r.state()?.page?.head, "known");
  r.controller.nextPage(); await turn();
  assert.equal(r.state()?.failure, "cursor"); assert.equal(r.state()?.page, null);
  await turn(); assert.equal(calls, 3); r.controller.stop();
});

test("transient failures retain only a clearly stale list and never retry automatically", async () => {
  let calls = 0;
  const r = reader((async () => { calls++; return calls === 1 ? response({ head: "sampled" }) : response({}, 503); }) as typeof fetch);
  r.controller.loadHistory(); await turn(); r.controller.loadHistory(); await turn();
  assert.equal(r.state()?.page?.head, "sampled"); assert.equal(r.state()?.stale, true); assert.equal(r.state()?.detail, null); assert.equal(r.state()?.failure, "unavailable");
  await turn(); assert.equal(calls, 2); r.controller.stop();
});

test("a new selection aborts obsolete detail reads, and late denial cannot erase a newer selection", async () => {
  let release: ((value: Response) => void) | undefined, signal: AbortSignal | undefined;
  let calls = 0;
  const r = reader((async (_path, init) => { calls++; if (calls === 1) return response({ head: "known" }); if (calls === 2) { signal = init?.signal as AbortSignal; return new Promise<Response>((resolve) => { release = resolve; }); } return response({ id: "current" }); }) as typeof fetch);
  r.controller.loadHistory(); await turn(); r.controller.selectPublication("old"); await turn();
  r.controller.selectPublication("current"); await turn(); assert.equal(signal?.aborted, true);
  release!(response({}, 403)); await turn();
  assert.equal(r.state()?.detail?.id, "current"); assert.equal(r.state()?.failure, null); r.controller.stop();
});

test("deadline, response byte bound and unmount suppress unavailable or obsolete data", async () => {
  const slow = reader((async () => new Promise<Response>(() => {})) as typeof fetch, { timeoutMs: 5 });
  slow.controller.loadHistory(); await new Promise((resolve) => setTimeout(resolve, 15));
  assert.equal(slow.state()?.failure, "unavailable"); assert.equal(slow.state()?.busy, null); slow.controller.stop();
  const large = reader((async () => response({ head: "too big" })) as typeof fetch, { maxBytes: 4 });
  large.controller.loadHistory(); await turn(); assert.equal(large.state()?.page, null); assert.equal(large.state()?.failure, "unavailable"); large.controller.stop();
  let finish: ((value: Response) => void) | undefined;
  const gone = reader((async () => new Promise<Response>((resolve) => { finish = resolve; })) as typeof fetch);
  gone.controller.loadHistory(); const before = gone.state(); gone.controller.stop(); finish!(response({ head: "late" })); await turn();
  assert.equal(gone.state(), before);
});
