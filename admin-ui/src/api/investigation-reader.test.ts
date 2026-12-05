import assert from "node:assert/strict";
import { test } from "node:test";
import { readInvestigation, type InvestigationReadState } from "./investigation-reader.ts";

const settle = () => new Promise<void>((resolve) => setImmediate(resolve));

test("navigation cancellation ignores an obsolete response and a fresh read begins with cleared evidence", async () => {
  const seen: InvestigationReadState<string>[] = [];
  let release!: (value: string) => void;
  let signal!: AbortSignal;
  const stop = readInvestigation((s) => { signal = s; return new Promise<string>((resolve) => { release = resolve; }); }, (value) => typeof value === "string" ? value : null, (s) => seen.push(s));
  assert.equal(JSON.stringify(seen), JSON.stringify([{ data: null, loading: true, error: null }]));
  stop();
  assert.equal(signal.aborted, true);
  const stopNew = readInvestigation(async () => "new scope", (v) => v as string, (s) => seen.push(s));
  release("old scope");
  await settle();
  assert.equal(seen.at(-1)?.data, "new scope");
  assert.equal(seen.some((s) => s.data === "old scope"), false);
  stopNew();
});

test("401/403 or unsupported evidence clears data and never retries or exposes raw errors", async () => {
  for (const status of [401, 403, 404, 501, 503]) {
    let calls = 0;
    const states: InvestigationReadState<string>[] = [];
    const stop = readInvestigation(async () => { calls++; throw { status, message: "sensitive diagnostic" }; }, () => "unused", (s) => states.push(s));
    await settle();
    assert.equal(calls, 1);
    assert.equal(states.at(-1)?.data, null);
    assert.equal(states.at(-1)?.loading, false);
    assert.ok(states.at(-1)?.error);
    assert.doesNotMatch(states.at(-1)!.error!, /sensitive/);
    stop();
  }
  const states: InvestigationReadState<string>[] = [];
  const stop = readInvestigation<string>(async () => ({ schema_version: 999 }), () => null, (s) => states.push(s));
  await settle();
  assert.equal(states.at(-1)?.data, null);
  assert.match(states.at(-1)!.error!, /unsupported/);
  stop();
});
