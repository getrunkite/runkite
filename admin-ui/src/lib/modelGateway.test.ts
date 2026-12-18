import assert from "node:assert/strict";
import { test } from "node:test";
import { scenarios } from "./modelGateway.ts";

const [priced, defaults, unpriced, budget, unknown] = scenarios;

test("the recorded pilot separates text delivery, token reporting and a price match", () => {
  assert.deepEqual(scenarios.map(s => s.id), ["priced", "defaults", "unpriced", "budget", "unknown"]);
  for (const item of scenarios) assert.ok(item.label && item.action && item.explanation);
  assert.equal(priced.gateway, defaults.gateway);
  assert.equal(priced.stream, defaults.stream);
  assert.equal(priced.usage, "10 in · 4 out");
  assert.equal(priced.usage, unpriced.usage);
  assert.equal(priced.estimate, "$0.018");
  assert.equal(defaults.usage, "Unmetered");
  assert.equal(defaults.estimate, "Unknown");
  assert.equal(unpriced.estimate, "Unpriced");
});

test("a denied create and a failed gateway call leave different evidence", () => {
  assert.equal(budget.tenant, priced.tenant);
  assert.equal(budget.admission, "403 · Budget exceeded");
  assert.equal(budget.gateway, "No request");
  assert.equal(budget.usage, "No usage row");
  assert.equal(unknown.admission, "Run created");
  assert.equal(unknown.gateway, "400 · pilot-missing");
  assert.equal(unknown.usage, "Unmetered");
  assert.equal(unknown.estimate, "Unknown");
});
