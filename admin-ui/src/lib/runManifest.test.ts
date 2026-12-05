import assert from "node:assert/strict";
import test from "node:test";
import type { AdminRun } from "../api/types.ts";
import { CRASH_RECOVERY_KEY, runCrashRecoveryForRoute } from "./crashRecovery.ts";
import { parseRunManifest, readRunManifest } from "./runManifest.ts";

const base = () => ({ schema_version: 1, captured_at: "2026-12-05T06:00:00.123456789Z", tenant_id: "tenant-a", agent_id: "agent-a", runner_kind: "python-langgraph", policy_fail_closed: true });
const provenance = () => ({ issuer: "https://identity.invalid", subject: "alice", audience: "runkite", expires_at: "2026-12-05T07:00:00Z", issuer_asserted_actors: [{ subject: "service", issuer: "https://identity.invalid" }] });
const complete = () => ({ ...base(), requested_alias: "stable", agent_version: 2, parent_run_id: "parent", depth: 1, crash_recovery: "reconcile", allowed_tools: ["search"], connector_needs: ["storage"], principal: { identity: "alice", permissions: ["runs:create"], verified_identity: true, identity_provenance: provenance() } });

test("display parser preserves valid legacy manifests and copies complete presentation data", () => {
  assert.equal(parseRunManifest(base())?.crash_recovery, undefined);
  const value = complete(), parsed = readRunManifest({ run_manifest: value })!;
  assert.deepEqual(JSON.parse(JSON.stringify(parsed)), value);
  value.allowed_tools.push("changed"); value.principal.identity_provenance.issuer_asserted_actors[0].subject = "changed";
  assert.deepEqual(parsed.allowed_tools, ["search"]);
  assert.equal(parsed.principal?.identity_provenance?.issuer_asserted_actors?.[0].subject, "service");
  assert.equal(parseRunManifest({ ...base(), allowed_tools: null, connector_needs: null, principal: null })?.schema_version, 1);
});

test("malformed tool and connector arrays cannot reach map rendering or imply unrestricted access", () => {
  for (const field of ["allowed_tools", "connector_needs"]) {
    for (const value of ["all", {}, [null], [1], [{}], ["tool", ["nested"]], Array(257).fill("tool")]) assert.equal(parseRunManifest({ ...base(), [field]: value }), undefined, `${field}: ${JSON.stringify(value)}`);
  }
  const sparse = Array(2); sparse[1] = "tool";
  assert.equal(parseRunManifest({ ...base(), allowed_tools: sparse }), undefined);
});

test("malformed principal and provenance fields cannot be rendered as React children", () => {
  for (const value of ["alice", [], 1, { identity: {} }, { identity: ["alice"] }, { permissions: "admin" }, { verified_identity: "true" }, { identity_provenance: {} }, { identity_provenance: { ...provenance(), issuer: {} } }, { identity_provenance: { ...provenance(), expires_at: "2026-02-30T00:00:00Z" } }, { identity_provenance: { ...provenance(), issuer_asserted_actors: "service" } }, { identity_provenance: { ...provenance(), issuer_asserted_actors: [{ subject: {} }] } }, { identity_provenance: { ...provenance(), issuer_asserted_actors: [{ subject: "service", issuer: {} }] } }]) assert.equal(parseRunManifest({ ...base(), principal: value }), undefined);
});

test("invalid or future envelope, numeric fields and timestamps omit only the manifest display", () => {
  for (const patch of [{ schema_version: 2 }, { schema_version: "1" }, { policy_fail_closed: "true" }, { tenant_id: {} }, { agent_id: [] }, { runner_kind: "" }, { requested_alias: {} }, { agent_version: {} }, { agent_version: -1 }, { agent_version: 0.5 }, { agent_version: Number.MAX_SAFE_INTEGER + 1 }, { parent_run_id: {} }, { depth: "1" }, { depth: -1 }, { depth: 0.1 }, { captured_at: "2026-02-30T06:00:00Z" }, { captured_at: "0001-01-01T00:00:00Z" }, { captured_at: "2026-12-05" }, { crash_recovery: "future" }]) assert.equal(parseRunManifest({ ...base(), ...patch }), undefined, JSON.stringify(patch));
  for (const value of [undefined, null, [], "manifest", 1]) assert.equal(readRunManifest(value), undefined);
  assert.equal(readRunManifest({ run_manifest: { schema_version: 1 } }), undefined);
});

test("cyclic, deeply nested, oversized and non-JSON manifest values safely fall back", () => {
  const cycle: Record<string, unknown> = base(); cycle.extra = cycle;
  let deep: unknown = "leaf"; for (let index = 0; index < 10; index++) deep = { nested: deep };
  const nodes = Array.from({ length: 256 }, () => Array(9).fill(1));
  for (const value of [cycle, { ...base(), extra: deep }, { ...base(), extra: "x".repeat(4_097) }, { ...base(), extra: Array(20).fill("x".repeat(2_000)) }, { ...base(), extra: nodes }, { ...base(), extra: 1n }, { ...base(), extra: new Date() }, { ...base(), extra: Number.POSITIVE_INFINITY }]) assert.doesNotThrow(() => assert.equal(parseRunManifest(value), undefined));
});

test("manifest fallback never invokes accessors or toJSON", () => {
  let calls = 0;
  const value = { ...base(), get principal() { calls++; throw new Error("must not execute"); } };
  assert.equal(parseRunManifest(value), undefined);
  assert.equal(readRunManifest({ get run_manifest() { calls++; throw new Error("must not execute"); } }), undefined);
  assert.equal(parseRunManifest({ ...base(), toJSON() { calls++; throw new Error("must not execute"); } }), undefined);
  assert.equal(calls, 0);
});

test("a malformed manifest keeps the separate recovery warning unknown instead of promoting its valid mode", () => {
  const run: AdminRun = { run_id: "run-a", tenant_id: "tenant-a", agent_id: "agent-a", status: "error", created_at: "2026-12-05T06:00:00Z", updated_at: "2026-12-05T06:01:00Z", metadata: { run_manifest: { ...complete(), allowed_tools: { unsafe: true } }, [CRASH_RECOVERY_KEY]: { schema_version: 1, mode: "reconcile", disposition: "reconciliation_required", outcome: "unknown", attempt_generation: "1", observed_at: "2026-12-05T06:01:00Z", reason: "prior_dispatch_may_have_executed" } } };
  assert.equal(readRunManifest(run.metadata), undefined);
  assert.deepEqual(runCrashRecoveryForRoute(run, "run-a"), { frozen: { state: "unknown", mode: null }, disposition: { state: "unknown", record: null } });
});
