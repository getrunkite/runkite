import assert from "node:assert/strict";
import { test } from "node:test";
import { examples, inspectExample, runExample } from "./approvalEvidence.ts";
import { approvalExample } from "../test-fixtures/approvalEvidence.ts";

const { evidence, first, latest } = approvalExample;
const flip = (s: string) => (s.startsWith("A") ? "B" : "A") + s.slice(1);

test("a virtual WebAuthn vote and a second signer match independently", async () => {
  const result = await runExample("original");
  assert.equal(result.bound, true);
  assert.equal(result.current, "Fresh in example");
  assert.equal(result.checkpoint, "Matches");
  assert.equal(result.digest, result.recorded);
  assert.equal(result.sequence, 2);
  assert.equal(result.vote.required_approvals, 2);
  assert.notEqual(result.vote.requester, result.vote.reviewer);
  assert.notEqual(approvalExample.trust.reviewer, approvalExample.trust.witness);
  assert.equal(result.vote.generation, "9007199254740993");
  assert.equal(result.complete, false);
});

test("changing any signed coordinate breaks both the vote binding and checkpoint", async () => {
  for (const [key, value] of Object.entries(evidence.vote)) {
    const changed = structuredClone(evidence);
    Object.assign(changed.vote, { [key]: typeof value === "boolean" ? !value
      : typeof value === "number" ? value + 1 : value + "x" });
    const result = await inspectExample(changed, latest);
    assert.equal(result.bound, false, key);
    assert.equal(result.current, "Not evaluated", key);
    assert.equal(result.checkpoint, "Evidence differs", key);
  }
});

test("signature and authenticator bytes are protected alongside the decision", async () => {
  for (const key of ["signature", "auth"] as const) {
    const changed = structuredClone(evidence);
    changed.assertion[key] = flip(changed.assertion[key]);
    const result = await inspectExample(changed, latest);
    assert.equal(result.bound, false);
    assert.equal(result.checkpoint, "Evidence differs");
  }
  const changed = structuredClone(evidence);
  const data = JSON.parse(Buffer.from(changed.assertion.client, "base64url").toString());
  data.origin = "https://other.invalid";
  changed.assertion.client = Buffer.from(JSON.stringify(data)).toString("base64url");
  assert.equal((await inspectExample(changed, latest)).bound, false);
});

test("editing the later completeness statement leaves the original vote intact", async () => {
  for (const field of ["collection_complete", "history_complete"] as const) {
    const changed = structuredClone(evidence);
    changed[field] = true;
    const result = await inspectExample(changed, latest);
    assert.equal(result.bound, true);
    assert.equal(result.checkpoint, "Evidence differs");
    assert.notEqual(result.digest, latest.checkpoint.evidence_sha256);
  }
});

test("a historical signature outlives the simulated challenge and key", async () => {
  const clock = { now: "2026-12-18T00:01:00Z", used: false, revoked: false };
  for (const [state, reason] of [
    [{ ...clock, used: true }, "Already used"],
    [{ ...clock, revoked: true }, "Key revoked"],
    [{ ...clock, now: evidence.vote.expires_at }, "Expired"],
    [{ ...clock, now: "invalid" }, "Expired"],
  ] as const) {
    const result = await inspectExample(evidence, latest, state);
    assert.equal(result.bound, true);
    assert.equal(result.checkpoint, "Matches");
    assert.equal(result.current, reason);
  }
});

test("missing, older and altered receipts cannot stand in for the pinned checkpoint", async () => {
  assert.equal((await inspectExample(evidence, null)).checkpoint, "Missing");
  assert.equal(first.checkpoint.evidence_sha256, latest.checkpoint.evidence_sha256);
  assert.equal((await inspectExample(evidence, first)).checkpoint, "Not latest");
  for (const field of ["previous", "tenant", "pending_id", "evidence_sha256", "purpose"] as const) {
    const changed = structuredClone(latest);
    changed.checkpoint[field] += "x";
    assert.equal((await inspectExample(evidence, changed)).checkpoint, "Invalid signature");
  }
  const changed = structuredClone(latest);
  changed.signature = flip(changed.signature);
  assert.equal((await inspectExample(evidence, changed)).checkpoint, "Invalid signature");
});

test("scenario selection never mutates the original vote or receipts", async () => {
  const before = structuredClone(approvalExample);
  const results = await Promise.all(examples.map(s => runExample(s.id)));
  assert.deepEqual(results.map(r => [r.bound, r.current, r.checkpoint]), [
    [true, "Fresh in example", "Matches"],
    [false, "Not evaluated", "Evidence differs"],
    [true, "Fresh in example", "Evidence differs"],
    [true, "Key revoked", "Matches"],
    [true, "Already used", "Matches"],
    [true, "Expired", "Matches"],
    [true, "Fresh in example", "Not latest"],
    [true, "Fresh in example", "Missing"],
  ]);
  assert.deepEqual(approvalExample, before);
});
