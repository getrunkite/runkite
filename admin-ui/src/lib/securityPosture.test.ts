import assert from "node:assert/strict";
import { test } from "node:test";
import { parseSecurityPosture, postureAuditResult, postureBoolean, postureOverlayState, posturePolicyState, postureReportAge, postureState, postureTime } from "./securityPosture.ts";

const envelope = { schema_version: 1, scope: "http_process", instance_id: "process-fixture", instance_started_at: "2026-12-04T07:00:00Z", sampled_at: "2026-12-04T07:05:00Z" };

test("unknown, old, malformed and future envelopes cannot establish posture", () => {
  for (const value of [null, [], {}, { ...envelope, schema_version: 2 }, { ...envelope, scope: "fleet" }, { ...envelope, instance_id: "" }, { ...envelope, sampled_at: "invalid" }, { ...envelope, instance_started_at: "0001-01-01T00:00:00Z" }]) assert.equal(parseSecurityPosture(value), null);
  const partial = parseSecurityPosture({ ...envelope, policy: [], backend: "supported" })!;
  assert.equal(postureBoolean(partial.policy?.configured), "Unknown");
  assert.equal(partial.policy, undefined);
  assert.equal(postureBoolean("false"), "Unknown");
  assert.equal(postureBoolean(false, "Configured", "Not configured"), "Not configured");
  assert.equal(postureState("future_active", { active: "Active" }), "Unknown");
});

test("report age uses elapsed receipt time and the server window, not an old apply date", () => {
  const report = parseSecurityPosture({ ...envelope, overlays: { freshness_window_seconds: 60, last_applied_at: "2020-01-01T00:00:00Z", last_successful_check_at: envelope.sampled_at, state: "recent" } })!;
  assert.equal(postureReportAge(report, 59, false), "recent");
  assert.equal(postureReportAge(report, 60, false), "stale");
  assert.equal(postureReportAge(report, 0, true), "stale");
  assert.equal(postureReportAge({ ...report, overlays: {} }, 0, false), "unknown");
  assert.equal(postureReportAge(report, Number.NaN, false), "unknown");
});

test("audit clock anomalies or absent clock provenance do not display a successful write", () => {
  const valid = { result: "succeeded", clock_anomaly: false, started_at: "2026-12-04T07:00:00Z", observed_at: "2026-12-04T07:00:01Z", policy_revision: `policy-v1-${"a".repeat(64)}` };
  assert.equal(postureAuditResult(valid, envelope.sampled_at), "succeeded");
  assert.equal(postureAuditResult({ ...valid, result: "failed" }, envelope.sampled_at), "failed");
  assert.equal(postureAuditResult({ result: "succeeded", clock_anomaly: false }, envelope.sampled_at), "unknown");
  assert.equal(postureAuditResult({ ...valid, policy_revision: undefined }, envelope.sampled_at), "unknown");
  assert.equal(postureAuditResult({ ...valid, observed_at: "2026-12-04T06:00:00Z" }, envelope.sampled_at), "unknown");
  assert.equal(postureAuditResult({ result: "succeeded", clock_anomaly: true }, envelope.sampled_at), "unknown");
  assert.equal(postureAuditResult({ result: "succeeded" }, envelope.sampled_at), "unknown");
  assert.equal(postureAuditResult(null, envelope.sampled_at), "unknown");
  assert.equal(postureTime("2026-12-04T12:30:00+05:30"), "2026-12-04T07:00:00.000Z");
  assert.equal(postureTime(""), null);
});

test("audit write and retained histories cannot be later than the server sample", () => {
  const valid = { result: "succeeded", clock_anomaly: false, started_at: "2026-12-04T07:00:00Z", observed_at: "2026-12-04T07:00:01Z", policy_revision: `policy-v1-${"a".repeat(64)}` };
  for (const field of ["started_at", "observed_at", "last_success_at", "last_failure_at"]) {
    assert.equal(postureAuditResult({ ...valid, [field]: "2027-01-01T00:00:00Z" }, envelope.sampled_at), "unknown");
    assert.equal(postureAuditResult({ ...valid, [field]: "malformed" }, envelope.sampled_at), "unknown");
  }
  assert.equal(postureAuditResult(valid, undefined), "unknown");
  assert.equal(postureAuditResult({ ...valid, observed_at: "2026-12-04T07:00:01.000000002Z" }, "2026-12-04T07:00:01.000000001Z"), "unknown");
  assert.equal(postureAuditResult({ result: "not_observed", clock_anomaly: false }, envelope.sampled_at), "not_observed");
  assert.equal(postureAuditResult({ ...valid, last_success_at: valid.observed_at, last_failure_at: valid.started_at }, envelope.sampled_at), "succeeded");
});

test("a Recent overlay badge requires complete matching observation provenance", () => {
  const policy = { configured: true, state: "active", source: "local_policy_engine", revision: `policy-v1-${"a".repeat(64)}` };
  const valid = { state: "recent", supported: true, source: "http_process_policy_loader", freshness_window_seconds: 60, last_successful_check_started_at: "2026-12-04T07:04:30Z", last_successful_check_at: "2026-12-04T07:04:31Z", applied_policy_revision: policy.revision, applied_fingerprint: "g:0|m:0" };
  assert.equal(postureOverlayState(valid, policy, envelope.sampled_at), "recent");
  assert.equal(postureOverlayState({ state: "recent" }, policy, envelope.sampled_at), "unknown");
  for (const field of Object.keys(valid).filter((field) => field !== "state")) assert.equal(postureOverlayState({ ...valid, [field]: undefined }, policy, envelope.sampled_at), "unknown", field);
  for (const change of [
    { supported: false }, { source: "unfamiliar" }, { freshness_window_seconds: 0 }, { freshness_window_seconds: 1.5 }, { freshness_window_seconds: 86401 },
    { last_successful_check_started_at: "2027-01-01T00:00:00Z" }, { last_successful_check_at: "2027-01-01T00:00:00Z" },
    { last_successful_check_started_at: "2026-12-04T07:04:00Z" }, { last_successful_check_at: "2026-12-04T07:04:29Z" },
    { last_successful_check_at: "2026-02-30T00:00:00Z" }, { applied_policy_revision: `policy-v1-${"b".repeat(64)}` }, { applied_fingerprint: "not-a-fingerprint" },
  ]) assert.equal(postureOverlayState({ ...valid, ...change }, policy, envelope.sampled_at), "unknown");
  assert.equal(postureOverlayState(valid, { ...policy, configured: false }, envelope.sampled_at), "unknown");
  assert.equal(postureOverlayState(valid, undefined, envelope.sampled_at), "unknown");
  assert.equal(postureOverlayState(valid, policy, undefined), "unknown");
  assert.equal(postureOverlayState({ ...valid, last_successful_check_at: "2026-12-04T07:05:00.000000002Z" }, policy, "2026-12-04T07:05:00.000000001Z"), "unknown");
  assert.equal(postureOverlayState({ state: "stale" }, policy, envelope.sampled_at), "stale");
  assert.equal(postureOverlayState({ state: "future_state" }, policy, envelope.sampled_at), "unknown");
});

test("impossible calendar fields are rejected while RFC3339 fractions and offsets remain supported", () => {
  for (const value of ["2026-02-30T00:00:00Z", "2025-02-29T00:00:00Z", "2100-02-29T00:00:00Z", "2026-04-31T00:00:00Z", "2026-12-04T24:00:00Z", "2026-12-04T00:00:00+24:00"]) assert.equal(postureTime(value), null);
  assert.equal(postureTime("2024-02-29T00:00:00.123456789Z"), "2024-02-29T00:00:00.123Z");
  assert.equal(postureTime("2024-02-29T00:30:00-02:30"), "2024-02-29T03:00:00.000Z");
});

test("partial active policy metadata cannot promote an unknown configuration", () => {
  const valid = { state: "active", configured: true, source: "local_policy_engine", revision: `policy-v1-${"a".repeat(64)}` };
  assert.equal(posturePolicyState(valid), "active");
  for (const change of [{ configured: undefined }, { configured: false }, { source: undefined }, { revision: undefined }, { revision: "future-revision" }]) assert.equal(posturePolicyState({ ...valid, ...change }), "unknown");
  assert.equal(posturePolicyState({ state: "disabled" }), "unknown");
  assert.equal(posturePolicyState({ state: "disabled", configured: false }), "disabled");
});
