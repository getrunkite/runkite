import assert from "node:assert/strict";
import test from "node:test";
import { initialAgent, openingRunId, policyObservation, readiness, readTurn } from "./firstRun.ts";

const scope = { tenant: "tenant 1", runId: "run1", agent: "echo", thread: "thread1" };
const run = { tenant_id: scope.tenant, agent_id: scope.agent, thread_id: scope.thread, run_id: scope.runId,
  status: "success", incarnation_id: "sql1" };
const revision = "policy-v1-" + "a".repeat(64);
const binding = { tenant_id: scope.tenant, agent_id: scope.agent, run_id: scope.runId,
  run_incarnation_id: run.incarnation_id, policy_revision: revision };
const hold = { ...binding, id: "pending-v2-hold", status: "pending", args: { private: "not for the guide" } };
const action = { ...binding, action_id: "action1", thread_id: scope.thread, generation: 1,
  connector: "demo", state: "response_observed", decision: "allow" };
const health = {
  schema_version: 1, scope: "serving_replica", evaluated_at: "2026-12-17T12:00:00Z",
  binding_registration: { state: "current", recorded_revision_registered: true, active_revision: "r1" },
  provider_reference: { kind: "vault_database", revision: "r1" }, recorded_ttl: { state: "within_recorded_ttl" },
  revocation: { state: "not_requested" },
  access_verification: { state: "unverified", reason_code: "no_scoped_check_recorded", checked_at: null, valid_until: null },
};
const lease = { lease_ref: "cred-" + "a".repeat(56), health, owner: { ...binding, action_id: "action1", consumer_id: "demo", generation: 1 } };

function check({ record = run, actions = [], approvals = [], page = false, credential = lease, pinned, paths = [] }: {
  record?: unknown; actions?: unknown; approvals?: unknown; page?: boolean; credential?: unknown; pinned?: string; paths?: string[];
} = {}) {
  return readTurn(scope, async <T>(path: string) => {
    paths.push(path);
    const data = path.startsWith("/runs/") ? record : path.startsWith("/pending-actions?") ? approvals
      : path.startsWith("/connector-actions?") ? actions : credential;
    if (data === null) throw new Error("unavailable");
    return { data: data as T, nextCursor: page ? "more" : null };
  }, new AbortController().signal, pinned);
}

test("the requested tenant and agent must agree, including ambiguous or paginated registries", () => {
  const other = { tenant_id: "other", agent_id: "echo" };
  const rows = [other, run];
  assert.equal(initialAgent(rows, new URLSearchParams("agent_id=echo")), null);
  assert.equal(initialAgent([other], new URLSearchParams("agent_id=echo"), true), null);
  assert.equal(initialAgent(rows, new URLSearchParams("tenant_id=missing&agent_id=echo")), null);
  assert.equal(initialAgent(rows, new URLSearchParams("tenant_id=other&tenant_id=missing")), null);
  assert.equal(initialAgent(rows, new URLSearchParams("tenant_id=tenant+1&agent_id=echo"), true), run);
  assert.equal(initialAgent(rows, new URLSearchParams("tenant_id=tenant+1")), run);
});

test("graph data cannot redirect the guide to a different run", () => {
  assert.equal(openingRunId(0, "metadata", run), scope.runId);
  for (const id of ["..", "/", "", 42, null]) assert.equal(openingRunId(0, "metadata", { run_id: id }), null);
  assert.equal(openingRunId(0, "values", run), null);
  assert.equal(openingRunId(1, "metadata", run), null);
  assert.equal(openingRunId(0, "metadata", { data: run }), null);
});

test("require positive dependency observations, preserve stale and failed policy checks", () => {
  const ready = { status: "ready", checks: { store: "ok", queue: "ok" } };
  assert.equal(readiness(200, ready), "Ready");
  assert.equal(readiness(503, ready), "Unknown");
  assert.equal(readiness(503, { status: "not ready" }), "Not ready");
  assert.equal(readiness(200, { ...ready, checks: { ...ready.checks, event_broker: "failure" } }), "Unknown");
  assert.equal(readiness(200, { status: "ready" }), "Unknown");
  const report = { schema_version: 1, scope: "http_process", sampled_at: "2026-12-17T10:00:50Z",
    instance_id: "one", instance_started_at: "2026-12-17T09:00:00Z",
    policy: { state: "active", source: "config", configured: true, revision },
    overlays: { state: "recent", source: "http_process_policy_loader", supported: true,
      last_successful_check_started_at: "2026-12-17T10:00:00Z", last_successful_check_at: "2026-12-17T10:00:01Z",
      applied_fingerprint: "g:0|m:0", applied_policy_revision: revision, freshness_window_seconds: 60 } } as const;
  assert.equal(policyObservation(report, 0, false), "Active · recent sync");
  assert.equal(policyObservation(report, 11, false), "Active · stale sync");
  assert.equal(policyObservation(report, 0, true), "Stale report");
  assert.equal(policyObservation({ ...report, overlays: { ...report.overlays, last_attempt_outcome: "failed" } }, 0, false), "Active · sync failed");
  assert.equal(policyObservation({ ...report, policy: { ...report.policy, revision: "unknown" } }, 0, false), "Unknown");
});

test("a successful echo alone makes no policy claim and links to the guarded run", async () => {
  const paths: string[] = [];
  const result = await check({ paths, pinned: "sql1" });
  assert.equal(result.status, "Run succeeded");
  assert.match(result.message, /No matching/);
  assert.equal(result.runHref, "/admin/runs/run1?expected_tenant_id=tenant+1&expected_incarnation_id=sql1");
  assert.equal("/admin" + paths[0], result.runHref);
  assert.equal(paths.length, 3);
  for (const path of paths.slice(1)) assert.match(path, /tenant_id=tenant\+1&run_id=run1&limit=5$/);
});

test("reused IDs, simulation, cached and unscoped runs cannot borrow protected evidence", async () => {
  for (const patch of [{ tenant_id: "b" }, { thread_id: "b" }, { agent_id: "b" }, { run_id: "b" },
    { incarnation_id: "" }, { incarnation_id: "other" }, { metadata: { simulation: true } }, { metadata: { cache_hit: true } }]) {
    const paths: string[] = [];
    const result = await check({ record: { ...run, ...patch }, paths, approvals: [hold], pinned: "sql1" });
    assert.equal(result.link, undefined);
    assert.equal(paths.length, 1);
    assert.notEqual(result.status, "Run succeeded");
  }
  for (const patch of [{ agent_id: "b" }, { tenant_id: "b" }, { run_incarnation_id: "old" }, { run_id: "b" }]) {
    const result = await check({ actions: [{ ...action, ...patch }], approvals: [{ ...hold, ...patch }] });
    assert.equal(result.partial, true);
    assert.match(result.message, /No matching/);
  }
});

test("approval and execution are independent, with unresolved dispatch taking priority", async () => {
  const result = await check({ approvals: [hold] });
  assert.equal(result.link?.to, "/admin/pending/pending-v2-hold?tenant_id=tenant+1");
  assert.equal(result.status, "Run succeeded");
  assert.ok(!JSON.stringify(result).includes("private"));
  assert.equal((await check({ approvals: [{ ...hold, policy_revision: "bad" }] })).partial, true);
  const denied = await check({ approvals: [{ ...hold, status: "denied" }],
    actions: [{ ...action, state: "approval_required", pending_action_id: hold.id }] });
  assert.match(denied.message, /denied/);
  assert.equal(denied.link?.to, result.link?.to);
  const approved = await check({ approvals: [{ ...hold, status: "approved" }] });
  assert.equal(approved.link?.to, result.link?.to);
  const unknown = await check({ actions: [action, { ...action, action_id: "other", state: "outcome_unknown" }], approvals: [hold] });
  assert.match(unknown.message, /before any retry/);
  assert.match(unknown.link!.to, /connector-actions\/other\?tenant_id=tenant\+1/);
  assert.match((await check({ actions: [action] })).message, /does not prove/);
});

test("missing, malformed and paginated evidence stays partial", async () => {
  for (const opts of [{ actions: null }, { approvals: null }, { actions: {} }, { page: true }]) {
    assert.equal((await check(opts)).partial, true);
  }
  assert.equal((await check({ record: { ...run, status: "error" } })).status, "Run error");
});

test("only the selected action’s exact lease can provide replica metadata", async () => {
  const actions = [{ ...action, credential_ref: lease.lease_ref }];
  const paths: string[] = [];
  const result = await check({ actions, paths });
  assert.match(result.credential!.text, /Current on this replica/);
  assert.equal(paths[3], "/credential-leases/" + lease.lease_ref + "?tenant_id=tenant+1");
  for (const patch of [{ action_id: "other" }, { generation: 2 }, { consumer_id: "other" }, { run_incarnation_id: "old" }]) {
    const result = await check({ actions, credential: { ...lease, owner: { ...lease.owner, ...patch } } });
    assert.equal(result.credential!.text, "Lease unconfirmed");
  }
  assert.equal((await check({ actions, credential: null })).credential!.text, "Lease unconfirmed");
});
