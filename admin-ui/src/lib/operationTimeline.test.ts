import assert from "node:assert/strict";
import { test } from "node:test";
import { investigationFixture } from "../test-fixtures/operationInvestigation.ts";
import { adminApprovalMatches, adminConnectorRecordMatches, adminRecordScope } from "./operationInvestigationPaths.ts";
import { operationTimeline, originalRunLink } from "./operationTimeline.ts";

test("separate record boundaries retain nanoseconds, offsets, ties and the original anchor order", () => {
  const report = investigationFixture();
  const [first, second] = report.attempts;
  first.created_at = "2026-12-05T17:30:00.000000002+05:30";
  second.created_at = "2026-12-05T12:00:00.000000001Z";
  report.approval!.created_at = "2026-12-05T11:00:00.000000001-01:00";
  report.subject = { kind: "connector-actions", id: first.action_id };
  const before = structuredClone(report);
  const { groups } = operationTimeline(report, "admin");
  assert.deepEqual(groups.map(g => g.utc), ["2026-12-05T12:00:00.000000001Z", "2026-12-05T12:00:00.000000002Z", "2026-12-05T12:01:00Z"]);
  assert.deepEqual(groups.map(g => g.entries.length), [2, 1, 3]);
  assert.equal(groups[1].entries[0].anchor, true);
  assert.equal(groups[1].entries[0].generation, "9007199254740993");
  assert.equal(groups[0].entries[1].id, second.action_id);
  assert.deepEqual(report, before);
});

test("a later HTTP response leaves the earlier uncertain attempt visible and separately linked", () => {
  const report = investigationFixture();
  report.attempts[1].updated_at = report.evaluated_at;
  report.coverage.attempts = "partial";
  for (const state of ["outcome_unknown", "dispatch_intent"]) {
    report.attempts[0].recorded_state = state;
    report.attempts[0].evidence_state = state === "dispatch_intent" ? "dispatch_recorded" : state;
    const { groups, unresolved } = operationTimeline(report, "admin");
    assert.equal(unresolved, 1);
    const updates = groups.flatMap(g => g.entries).filter(e => e.phase === "updated");
    assert.equal(updates.at(-1)?.recorded, "response_observed");
    assert.deepEqual(updates.filter(e => e.unresolved).map(e => e.href), ["/admin/connector-actions/action-unknown?tenant_id=tenant-a"]);
  }
});

test("missing or contradictory times stay unplaced and equal creation and update produce one observation", () => {
  const report = investigationFixture();
  report.approval!.created_at = report.approval!.updated_at;
  report.attempts[0].created_at = "0001-01-01T00:00:00Z";
  report.attempts[0].updated_at = "2026-12-05T12:02:00.000000001Z";
  report.attempts[1].updated_at = "2026-12-05T11:59:59Z";
  const { groups } = operationTimeline(report, "review");
  assert.equal(groups.length, 2);
  assert.equal(groups[0].entries.length, 1);
  assert.equal(groups[0].entries[0].phase, "snapshot");
  assert.equal(groups[1].utc, null);
  assert.equal(groups[1].entries.length, 3);
  assert.equal(groups[1].entries.filter(e => e.id === "action-response").length, 1);
});

test("an expired approval retains the recorded pending state without inventing an expiry event", () => {
  const report = investigationFixture();
  report.attempts = [];
  Object.assign(report.approval!, { recorded_status: "pending", effective_status: "expired", expires_at: report.evaluated_at });
  const { groups } = operationTimeline(report, "review");
  assert.equal(groups.length, 2);
  assert.equal(groups[1].entries[0].recorded, "pending");
  assert.ok(groups.every(g => g.utc !== report.evaluated_at));
  report.approval = null;
  assert.deepEqual(operationTimeline(report, "review").groups, []);
});

test("Review stays inside its namespace and Admin links only to a matched managed run", () => {
  const report = investigationFixture();
  const { groups } = operationTimeline(report, "review");
  for (const entry of groups.flatMap(g => g.entries)) {
    assert.match(entry.href, /^\/admin\/review\/(pending|connector-actions)\/[^?]+$/);
  }
  assert.equal(originalRunLink(report, "review"), null);
  assert.equal(originalRunLink(report, "admin"), "/admin/runs/run-a?expected_tenant_id=tenant-a&expected_incarnation_id=incarnation-a");
  for (const state of ["unavailable", "replaced", "missing"]) {
    assert.equal(originalRunLink(report, "admin", { ...report.original_run, state }), null);
  }
  report.ownership = "app_owned";
  assert.equal(originalRunLink(report, "admin"), null);
  report.ownership = "managed";
  report.operation.run_id = "..";
  assert.equal(originalRunLink(report, "admin"), null);
  report.operation.run_id = "run-a";
  report.operation.run_incarnation_id = null;
  assert.equal(originalRunLink(report, "admin"), null);
});

test("the full bounded report keeps every action separate and preserves the recorded decision", () => {
  const report = investigationFixture();
  report.attempts = Array.from({ length: 20 }, (_, n) => ({ ...report.attempts[0], action_id: "row-" + n }));
  report.coverage.attempts_returned = 20;
  report.approval!.recorded_status = "denied";
  const { groups, unresolved } = operationTimeline(report, "admin");
  assert.equal(unresolved, 20);
  const entries = groups.flatMap(g => g.entries);
  assert.equal(entries.length, 42);
  assert.equal(new Set(entries.map(e => e.href)).size, 21);
  assert.equal(entries.filter(e => e.phase === "updated" && e.recorded === "denied").length, 1);
});

test("detail handoffs reject a different tenant, record or mixed event history", () => {
  const scope = { id: "op?雪", tenant: "tenant & a" };
  assert.deepEqual(adminRecordScope(scope.id, new URLSearchParams({ tenant_id: scope.tenant })), scope);
  assert.deepEqual(adminRecordScope(scope.id, new URLSearchParams()), { id: scope.id });
  for (const params of ["tenant_id=", "tenant_id=+", "tenant_id=a&tenant_id=b", "tenant_id=a&tenant_id=a"]) {
    assert.equal(adminRecordScope(scope.id, new URLSearchParams(params)), null);
  }
  assert.equal(adminRecordScope("..", new URLSearchParams()), null);
  const approval = { id: scope.id, tenant_id: scope.tenant };
  assert.ok(adminApprovalMatches(scope, approval));
  assert.ok(!adminApprovalMatches(scope, { ...approval, tenant_id: "other" }));
  assert.ok(!adminApprovalMatches(scope, { ...approval, id: "other" }));
  assert.ok(!adminApprovalMatches(scope, { ...approval, approvals: [{ pending_action_id: "other" }] }));
  const action = { action_id: scope.id, tenant_id: scope.tenant };
  assert.ok(adminConnectorRecordMatches(scope, { action, events: [action] }));
  for (const other of [{ ...action, action_id: "other" }, { ...action, tenant_id: "other" }]) {
    assert.ok(!adminConnectorRecordMatches(scope, { action: other, events: [] }));
    assert.ok(!adminConnectorRecordMatches({ id: scope.id }, { action, events: [action, other] }));
  }
});

test("show the server's advisory handoff without clearing uncertainty on another attempt", () => {
  const report = investigationFixture();
  report.next_step.code = "response_observed_effect_unverified";
  assert.equal(operationTimeline(report, "admin").headline, "Reconcile the external outcome");
  report.attempts = [];
  for (const [code, text] of [
    ["await_review", "Awaiting review"], ["decision_denied", "Approval denied"],
    ["application_owns_execution", "Application owns execution"],
    ["caller_must_reinvoke_exact_operation", "Waiting for the managed caller"],
    ["investigate_original_run", "Investigate the original run"],
  ]) {
    report.next_step.code = code;
    assert.equal(operationTimeline(report, "review").headline, text);
  }
});
