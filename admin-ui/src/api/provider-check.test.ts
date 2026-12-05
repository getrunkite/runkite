import assert from "node:assert/strict";
import test from "node:test";
import { providerCheckPath, sendProviderCheck } from "./provider-check.ts";

const scope = { tenant: "tenant&two=2", leaseRef: `cred-${"a".repeat(56)}`, bindingRevision: "binding-1", profileRevision: "profile-1" };
test("provider-check transport fixes the Admin endpoint, scopes the tenant and retains a 503 receipt", async () => {
  let calls = 0;
  const body = { schema_version: 1, receipt: { fixture: true }, serving_context: "unchanged", audit_state: "unconfirmed", reason_code: "fixture" };
  const fetcher = (async (url, options) => {
    calls++;
    assert.equal(url, `/admin-api/credential-leases/${scope.leaseRef}/check-provider?tenant_id=tenant%26two%3D2`);
    assert.equal(options?.method, "POST"); assert.equal(options?.credentials, "include"); assert.equal(options?.redirect, "error");
    assert.equal(new Headers(options?.headers).get("X-CSRF-Token"), "synthetic-csrf");
    assert.deepEqual(JSON.parse(options?.body as string), { schema_version: 1, expected_binding_revision: "binding-1", expected_profile_revision: "profile-1" });
    return new Response(JSON.stringify(body), { status: 503, headers: { "Retry-After": "60" } });
  }) as typeof fetch;
  const result = await sendProviderCheck(scope, new AbortController().signal, { fetch: fetcher, csrf: () => "synthetic-csrf" });
  assert.equal(result.status, 503); assert.equal(result.retryAfter, "60"); assert.deepEqual(result.body, body); assert.equal(calls, 1);
  assert.equal(new URL(providerCheckPath(scope), "https://fixture.invalid").searchParams.get("two"), null);
});
test("oversized, malformed and aborted responses never become usable provider evidence", async () => {
  for (const text of ["x".repeat(32_769), "{broken"]) {
    const result = await sendProviderCheck(scope, new AbortController().signal, { fetch: (async () => new Response(text)) as typeof fetch, csrf: () => null });
    assert.equal(result.body, null);
  }
  const abort = new AbortController(); abort.abort();
  await assert.rejects(sendProviderCheck(scope, abort.signal, { fetch: (async () => new Response("{}")) as typeof fetch, csrf: () => null }));
});
