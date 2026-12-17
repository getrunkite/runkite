import assert from "node:assert/strict";
import { test } from "node:test";
import {
  activities, activityLimit, activityReport, activityTotal, codingActivity,
  outcomes, outcomeTotal, previewMinutes, type Preview,
} from "./codingActivity.ts";

const start = { type: "manual", now: 100 } as const;
const sample = { type: "example", now: 100 } as const;
const add = { type: "add", activity: "check", outcome: "failed", now: 101 } as const;

test("only an explicit start accepts counts and clearing withdraws consent", () => {
  assert.equal(codingActivity(null, add), null);
  const empty = codingActivity(null, start)!;
  assert.equal(activityTotal(empty.counts), 0);
  const one = codingActivity(empty, add)!;
  assert.equal(activityTotal(empty.counts), 0);
  assert.equal(one.counts.check.failed, 1);
  const off = codingActivity(one, { type: "clear" });
  assert.equal(off, null);
  assert.equal(codingActivity(off, add), null);
  assert.equal(activityTotal(codingActivity(off, start)!.counts), 0);
});

test("examples cannot be edited or silently mixed with manual counts", () => {
  const example = codingActivity(null, sample)!;
  assert.equal(activityTotal(example.counts), 6);
  assert.deepEqual(example.counts.check, { completed: 1, failed: 1, unknown: 1 });
  assert.equal(codingActivity(example, add), example);
  assert.equal(codingActivity(example, start), example);
  const manual = codingActivity(null, start)!;
  assert.equal(codingActivity(manual, sample), manual);
});

test("the report contains only the mode and fixed counters, even with extra input", () => {
  const extra = { prompt: "private", path: "private", command: "private", session: "private" };
  const action = { ...add, ...extra };
  const state = codingActivity(codingActivity(null, start), action)!;
  assert.ok(!JSON.stringify(state).includes("private"));
  Object.assign(state, extra);
  Object.assign(state.counts.check, extra);
  assert.deepEqual(activityReport(state), {
    preview: "manual",
    counts: [
      { activity: "read", completed: 0, failed: 0, unknown: 0 },
      { activity: "edit", completed: 0, failed: 0, unknown: 0 },
      { activity: "check", completed: 0, failed: 1, unknown: 0 },
    ],
  });
});

test("opposite check histories yield the same report and cannot identify the last result", () => {
  const first = codingActivity(null, start);
  const completed = { ...add, outcome: "completed" } as const;
  const recovered = codingActivity(codingActivity(first, add), completed)!;
  const regressed = codingActivity(codingActivity(first, completed), add)!;
  assert.deepEqual(activityReport(recovered), activityReport(regressed));
});

test("ignore unknown categories and outcomes without allocating a counter", () => {
  const state = codingActivity(null, start)!;
  for (const value of ["__proto__", "constructor", "read ", "CHECK", "x".repeat(50_000), null, ["read"], 1]) {
    assert.equal(codingActivity(state, { ...add, activity: value } as typeof add), state);
    assert.equal(codingActivity(state, { ...add, outcome: value } as typeof add), state);
  }
  assert.equal(activityTotal(state.counts), 0);
});

test("all nine combinations count independently and share one hard limit", () => {
  let state: Preview = codingActivity(null, start)!;
  for (let i = 0; i < activityLimit; i++) {
    state = codingActivity(state, { ...add, activity: activities[i % 3], outcome: outcomes[Math.floor(i / 3) % 3] })!;
  }
  assert.equal(activityTotal(state.counts), 100);
  assert.equal(outcomeTotal(state.counts, "unknown"), 33);
  assert.equal(state.counts.read.completed, 12);
  assert.equal(state.counts.edit.unknown, 11);
  assert.equal(codingActivity(state, add), state);
});

test("elapsed time closes the preview even if the browser delayed the timer", () => {
  for (const action of [start, sample]) {
    const state = codingActivity(null, action)!;
    const expires = 100 + previewMinutes * 60_000;
    assert.equal(codingActivity(state, { ...add, now: expires - 1 })!.expires, expires);
    assert.equal(codingActivity(state, { ...add, now: expires }), null);
    assert.equal(codingActivity(state, { ...add, now: Number.NaN }), null);
  }
});
