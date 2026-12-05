import assert from "node:assert/strict";
import test from "node:test";
import type { AdminAgent, AdminRun } from "../api/types.ts";
import { agentCrashRecoveryForRoute, configuredCrashRecovery, CRASH_RECOVERY_KEY, parseCrashRecoveryRecord, runCrashRecoveryForRoute } from "./crashRecovery.ts";

const manifest = () => ({ schema_version: 1, captured_at: "2026-12-05T06:00:00Z", tenant_id: "tenant-a", agent_id: "agent-a", runner_kind: "python-langgraph", crash_recovery: "reconcile", policy_fail_closed: true });
const record = () => ({ schema_version: 1, mode: "reconcile", disposition: "reconciliation_required", outcome: "unknown", attempt_generation: "9007199254740993", observed_at: "2026-12-05T06:01:00.123456789Z", reason: "prior_dispatch_may_have_executed" });
const run = (): AdminRun => ({ run_id: "run-a", incarnation_id: "stored-a", tenant_id: "tenant-a", agent_id: "agent-a", status: "error", created_at: "2026-12-05T06:00:00Z", updated_at: "2026-12-05T06:01:00Z", metadata: { run_manifest: manifest(), [CRASH_RECOVERY_KEY]: record() } });
const agent = (): AdminAgent => ({ agent_id: "agent-a", tenant_id: "tenant-a", name: "Agent", version: 2, metadata: { crash_recovery: "reclaim" } });

test("current agent configuration is separate from the run's frozen choice and absent configuration is explicit", () => {
  assert.deepEqual(configuredCrashRecovery(undefined), { state: "default", mode: "reclaim" });
  assert.deepEqual(configuredCrashRecovery(null), { state: "default", mode: "reclaim" });
  assert.deepEqual(configuredCrashRecovery({ arbitrary: "value" }), { state: "default", mode: "reclaim" });
  for (const mode of ["reclaim", "reconcile"] as const) assert.deepEqual(configuredCrashRecovery({ crash_recovery: mode }), { state: "configured", mode });
  assert.equal(agentCrashRecoveryForRoute(agent(), "agent-a", "tenant-a")?.mode, "reclaim");
  assert.equal(runCrashRecoveryForRoute(run(), "run-a")?.frozen.mode, "reconcile");
  for (const value of ["", null, true, {}, [], "RECONCILE", " reconcile", "reconcile ", "future", "reconcile\n"]) assert.deepEqual(configuredCrashRecovery({ crash_recovery: value }), { state: "unknown", mode: null });
  for (const value of [[], "reconcile", 1]) assert.deepEqual(configuredCrashRecovery(value), { state: "unknown", mode: null });
});

test("missing legacy frozen mode is identified without silently defaulting malformed or future manifests", () => {
  const value = run(); value.metadata = {};
  assert.deepEqual(runCrashRecoveryForRoute(value, "run-a")?.frozen, { state: "legacy", mode: "reclaim", reason: "manifest_absent" });
  const old: Record<string, unknown> = manifest(); delete old.crash_recovery; value.metadata = { run_manifest: old };
  assert.deepEqual(runCrashRecoveryForRoute(value, "run-a")?.frozen, { state: "legacy", mode: "reclaim", reason: "mode_absent" });
  for (const raw of [null, [], "reconcile", {}, { ...manifest(), schema_version: 2 }, { ...manifest(), schema_version: "1" }, { ...manifest(), crash_recovery: null }, { ...manifest(), crash_recovery: "future" }, { ...manifest(), tenant_id: "other-tenant" }, { ...manifest(), agent_id: "other-agent" }, { ...manifest(), captured_at: "2026-02-30T06:00:00Z" }, { ...manifest(), runner_kind: "x".repeat(257) }]) {
    value.metadata = { run_manifest: raw };
    assert.equal(runCrashRecoveryForRoute(value, "run-a")?.frozen.state, "unknown", JSON.stringify(raw));
  }
});

test("only a complete known recovery record shape becomes a reported reconciliation disposition", () => {
  assert.deepEqual(parseCrashRecoveryRecord(record()), record());
  for (const field of Object.keys(record())) { const missing: Record<string, unknown> = record(); delete missing[field]; assert.equal(parseCrashRecoveryRecord(missing), null, field); }
  for (const patch of [{ schema_version: 2 }, { schema_version: "1" }, { mode: "reclaim" }, { disposition: "retry_allowed" }, { outcome: "success" }, { reason: "other" }, { observed_at: "0001-01-01T00:00:00Z" }, { observed_at: "2026-02-30T00:00:00Z" }, { observed_at: "x".repeat(65) }, { private_credential: "must not be projected" }]) assert.equal(parseCrashRecoveryRecord({ ...record(), ...patch }), null);
  for (const value of [null, [], JSON.stringify(record()), 1]) assert.equal(parseCrashRecoveryRecord(value), null);
});

test("attempt generations preserve exact nonnegative decimal strings through MaxInt64", () => {
  for (const value of ["0", "1", "9007199254740993", "9223372036854775807"]) assert.equal(parseCrashRecoveryRecord({ ...record(), attempt_generation: value })?.attempt_generation, value);
  for (const value of [0, 1, 9007199254740992, null, "", "00", "01", "+1", "-1", "1.0", "1e3", "1\n", " 1", "9223372036854775808", "1".repeat(20)]) assert.equal(parseCrashRecoveryRecord({ ...record(), attempt_generation: value }), null, String(value));
});

test("a disposition is reported only with frozen reconcile and error status, independent of rounded numeric metadata", () => {
  const value = run(); value.metadata._runkite_attempt_generation = 9007199254740992;
  const current = runCrashRecoveryForRoute(value, "run-a");
  assert.equal(current?.disposition.state, "recorded"); assert.equal(current?.disposition.record?.attempt_generation, "9007199254740993");
  for (const status of ["pending", "running", "success", "interrupted", "timeout", "future"]) assert.equal(runCrashRecoveryForRoute({ ...value, status }, "run-a")?.disposition.state, "unknown");
  for (const frozen of [{ ...manifest(), crash_recovery: "reclaim" }, { ...manifest(), crash_recovery: "future" }, { ...manifest(), schema_version: 2 }]) assert.equal(runCrashRecoveryForRoute({ ...value, metadata: { run_manifest: frozen, [CRASH_RECOVERY_KEY]: record() } }, "run-a")?.disposition.state, "unknown");
  const legacy: Record<string, unknown> = manifest(); delete legacy.crash_recovery;
  assert.equal(runCrashRecoveryForRoute({ ...value, metadata: { run_manifest: legacy, [CRASH_RECOVERY_KEY]: record() } }, "run-a")?.disposition.state, "unknown");
});

test("missing disposition differs from a malformed reserved record and never infers external success", () => {
  const value = run(); delete value.metadata[CRASH_RECOVERY_KEY];
  assert.deepEqual(runCrashRecoveryForRoute(value, "run-a")?.disposition, { state: "absent", record: null });
  for (const invalid of [null, {}, [], "unknown", { ...record(), outcome: "rolled_back" }]) assert.deepEqual(runCrashRecoveryForRoute({ ...value, metadata: { ...value.metadata, [CRASH_RECOVERY_KEY]: invalid } }, "run-a")?.disposition, { state: "unknown", record: null });
});

test("parsed recovery evidence owns its strings and never projects unrelated metadata", () => {
  const raw = record(), parsed = parseCrashRecoveryRecord(raw)!;
  raw.attempt_generation = "42"; raw.observed_at = "2026-12-05T08:00:00Z";
  assert.equal(parsed.attempt_generation, "9007199254740993"); assert.equal(parsed.observed_at, "2026-12-05T06:01:00.123456789Z");
  const value = run(); value.metadata["private-data"] = "synthetic-private-fixture";
  assert.equal(JSON.stringify(runCrashRecoveryForRoute(value, "run-a")).includes("synthetic-private-fixture"), false);
});

test("a previous run or mismatched retained incarnation is hidden before its metadata is read", () => {
  const old = { ...run(), get metadata(): Record<string, unknown> { throw new Error("old metadata must not be read"); } };
  assert.equal(runCrashRecoveryForRoute(old, "new-run"), null);
  assert.equal(runCrashRecoveryForRoute(old, "run-a", "tenant-b", "stored-a"), null);
  assert.equal(runCrashRecoveryForRoute(old, "run-a", "tenant-a", "stored-b"), null);
  assert.equal(runCrashRecoveryForRoute(old, "run-a", "tenant-a", null), null);
  assert.equal(runCrashRecoveryForRoute(run(), "run-a", "tenant-a", "stored-a")?.disposition.state, "recorded");
  assert.equal(runCrashRecoveryForRoute(null, "run-a"), null);
});

test("current agent recovery settings stay tied to the selected agent and tenant route", () => {
  const old = { ...agent(), get metadata(): Record<string, unknown> { throw new Error("old configuration must not be read"); } };
  assert.equal(agentCrashRecoveryForRoute(old, "new-agent", "tenant-a"), null);
  assert.equal(agentCrashRecoveryForRoute(old, "agent-a", "tenant-b"), null);
  assert.equal(agentCrashRecoveryForRoute(null, "agent-a"), null);
  assert.equal(agentCrashRecoveryForRoute(agent(), "agent-a")?.state, "configured");
});
