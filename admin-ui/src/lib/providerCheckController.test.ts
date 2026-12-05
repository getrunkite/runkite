import assert from "node:assert/strict";
import test from "node:test";
import type { ProviderCheckHTTPResult } from "../api/provider-check.ts";
import { ProviderCheckController } from "./providerCheckController.ts";

const scope = { tenant: "tenant-a", leaseRef: `cred-${"a".repeat(56)}`, bindingRevision: "binding-1", profileRevision: "profile-1" };
function good(): ProviderCheckHTTPResult { return { status: 200, retryAfter: null, body: { schema_version: 1, serving_context: "unchanged", audit_state: "recorded", reason_code: null, receipt: { schema_version: 1, check_id: "11111111-1111-4111-8111-111111111111", snapshot_id: "22222222-2222-4222-8222-222222222222", scope: "historical_serving_replica", tenant_id: scope.tenant, lease_ref: scope.leaseRef, binding_revision: scope.bindingRevision, profile_revision: scope.profileRevision, started_at: "2026-12-05T06:00:00Z", completed_at: "2026-12-05T06:00:01Z", evidence_expires_at: "2026-12-05T06:01:00Z", self_lookup: "accepted", capabilities: { issue: "reported_present", lease_lookup: "reported_present", renew: "reported_present", revoke: "reported_present" }, database_access: "unverified", applicability: "snapshot", reason_code: "provider_capabilities_reported" } } }; }
function deferred<T>() { let resolve!: (value: T) => void; const promise = new Promise<T>((accept) => { resolve = accept; }); return { promise, resolve }; }

test("provider check requires confirmation, freezes scope and permits only one in-flight request", async () => {
  const response = deferred<ProviderCheckHTTPResult>(); let calls = 0; let sent: unknown;
  const mutable = { ...scope };
  const controller = new ProviderCheckController(mutable, async (value) => { calls++; sent = value; return response.promise; }, () => {});
  mutable.profileRevision = "changed";
  await controller.run(false); assert.equal(calls, 0);
  const pending = controller.run(true); await controller.run(true);
  assert.equal(calls, 1); assert.deepEqual(sent, scope); assert.equal(controller.snapshot().phase, "running");
  response.resolve(good()); await pending;
  assert.equal(controller.snapshot().phase, "receipt");
  await Promise.resolve(); assert.equal(calls, 1, "no automatic follow-up probe");
});

test("refresh or mutation invalidation aborts pending work and ignores a late old response", async () => {
  const old = deferred<ProviderCheckHTTPResult>(), fresh = deferred<ProviderCheckHTTPResult>(); let calls = 0; let oldSignal: AbortSignal | undefined;
  const controller = new ProviderCheckController(scope, async (_value, signal) => { calls++; if (calls === 1) { oldSignal = signal; return old.promise; } return fresh.promise; }, () => {});
  const first = controller.run(true); controller.clear(); assert.ok(oldSignal?.aborted);
  const second = controller.run(true); fresh.resolve(good()); await second;
  old.resolve({ status: 403, body: null, retryAfter: null }); await first;
  assert.equal(controller.snapshot().phase, "receipt"); assert.equal(calls, 2);
});

test("route or auth teardown discards all retained state and never accepts late results", async () => {
  const response = deferred<ProviderCheckHTTPResult>(); let changes = 0;
  const controller = new ProviderCheckController(scope, async () => response.promise, () => changes++);
  const pending = controller.run(true); controller.dispose(); const afterDispose = changes;
  response.resolve(good()); await pending; await controller.run(true);
  assert.equal(changes, afterDispose);
});

test("401 and 403 clear previous receipts and block subsequent checks until metadata reload", async () => {
  for (const status of [401, 403]) {
    let calls = 0;
    const controller = new ProviderCheckController(scope, async () => ++calls === 1 ? good() : { status, body: good().body, retryAfter: null }, () => {});
    await controller.run(true); assert.ok(controller.snapshot().result);
    await controller.run(true); assert.equal(controller.snapshot().phase, "blocked"); assert.equal(controller.snapshot().result, null);
    await controller.run(true); assert.equal(calls, 2);
  }
});

test("a valid receipt survives audit-unconfirmed 503 without implying the provider check did not run", async () => {
  const response = good(); response.status = 503; (response.body as Record<string, unknown>).audit_state = "unconfirmed";
  const controller = new ProviderCheckController(scope, async () => response, () => {});
  await controller.run(true);
  assert.equal(controller.snapshot().phase, "receipt"); assert.ok(controller.snapshot().result?.receipt); assert.match(controller.snapshot().message!, /audit recording was not confirmed/);
});

test("transport errors, malformed success and mismatched receipts remain unknown without retry", async () => {
  for (const response of [undefined, { status: 200, body: {}, retryAfter: null }, { status: 503, body: null, retryAfter: null }, (() => { const value = good(); const body = value.body as { receipt: { profile_revision: string } }; body.receipt.profile_revision = "changed"; return value; })()]) {
    let calls = 0;
    const controller = new ProviderCheckController(scope, async () => { calls++; if (!response) throw new Error("synthetic transport loss"); return response; }, () => {});
    await controller.run(true); assert.equal(controller.snapshot().phase, "unknown"); assert.equal(controller.snapshot().result, null); assert.equal(calls, 1);
  }
});

test("rate limits honor Retry-After across local invalidation and require a new explicit action", async () => {
  let now = 1_000, calls = 0; const cooldown = { notBefore: 0 };
  const controller = new ProviderCheckController(scope, async () => { calls++; return calls === 1 ? { status: 429, body: null, retryAfter: "60" } : good(); }, () => {}, cooldown, () => now);
  await controller.run(true); assert.equal(controller.snapshot().phase, "rate_limited"); assert.equal(controller.snapshot().retryAt, 61_000);
  controller.clear(); await controller.run(true); assert.equal(calls, 1);
  now = 61_001; assert.equal(calls, 1); await controller.run(false); assert.equal(calls, 1);
  await controller.run(true); assert.equal(calls, 2); assert.equal(controller.snapshot().phase, "receipt");
});


test("HTTP status and audit receipt state must agree, and disposal removes retained receipts", async () => {
  for (const [status, audit] of [[200, "unconfirmed"], [503, "recorded"]] as const) {
    const response = good(); response.status = status; (response.body as { audit_state: string }).audit_state = audit;
    const controller = new ProviderCheckController(scope, async () => response, () => {});
    await controller.run(true); assert.equal(controller.snapshot().phase, "unknown"); assert.equal(controller.snapshot().result, null);
  }
  const controller = new ProviderCheckController(scope, async () => good(), () => {});
  await controller.run(true); assert.ok(controller.snapshot().result); controller.dispose(); assert.equal(controller.snapshot().result, null);
});


test("a separately superseded serving context retains the audited receipt without promoting current applicability", async () => {
  const response = good(); (response.body as Record<string, unknown>).serving_context = "superseded";
  const controller = new ProviderCheckController(scope, async () => response, () => {});
  await controller.run(true);
  assert.equal(controller.snapshot().phase, "receipt");
  assert.equal(controller.snapshot().result?.serving_context, "superseded");
  assert.equal(controller.snapshot().result?.receipt?.applicability, "snapshot");
  assert.equal(controller.snapshot().result?.receipt?.reason_code, "provider_capabilities_reported");
});


test("a typed not_started response reports pre-admission failure separately from an unknown provider result", async () => {
  const controller = new ProviderCheckController(scope, async () => ({ status: 503, retryAfter: null, body: { schema_version: 1, serving_context: "superseded", audit_state: "not_started", receipt: null, reason_code: "provider_check_unavailable" } }), () => {});
  await controller.run(true);
  assert.equal(controller.snapshot().phase, "rejected"); assert.equal(controller.snapshot().result, null);
  assert.match(controller.snapshot().message!, /server reports that no provider check started/);
  assert.match(controller.snapshot().message!, /serving configuration changed/);
});
