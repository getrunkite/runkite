import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { CredentialProviderCheckReceipt } from "../api/types.ts";
import { ProviderCheckReceipt } from "../components/provider-check-receipt.ts";
import { parseProviderCheckAvailability, parseProviderCheckReceipt, parseProviderCheckResult, providerCheckRequest, providerReceiptApplicability, providerCheckOutcome } from "./providerCheck.ts";

const wanted = { tenant: "tenant-a", leaseRef: `cred-${"a".repeat(56)}`, bindingRevision: "binding-revision-1", profileRevision: "profile-revision-1" };
function receipt(): CredentialProviderCheckReceipt { return { schema_version: 1, check_id: "11111111-1111-4111-8111-111111111111", snapshot_id: "22222222-2222-4222-8222-222222222222", scope: "historical_serving_replica", tenant_id: wanted.tenant, lease_ref: wanted.leaseRef, binding_revision: wanted.bindingRevision, profile_revision: wanted.profileRevision, started_at: "2026-12-05T06:00:00.123456789Z", completed_at: "2026-12-05T06:00:01.123456789Z", evidence_expires_at: "2026-12-05T06:01:00.123456789Z", self_lookup: "accepted", capabilities: { issue: "reported_present", lease_lookup: "reported_missing", renew: "not_observed", revoke: "reported_present" }, database_access: "unverified", applicability: "snapshot", reason_code: "provider_capabilities_reported" }; }
const envelope = () => ({ schema_version: 1, receipt: receipt(), serving_context: "unchanged", audit_state: "recorded", reason_code: null });

test("availability is bounded, versioned and authorized by explicit server metadata only", () => {
  const value = { schema_version: 1, state: "available", profile_revision: wanted.profileRevision, can_check: true };
  assert.deepEqual(parseProviderCheckAvailability(value), value);
  for (const state of ["disabled", "unregistered", "inconsistent"]) assert.equal(parseProviderCheckAvailability({ ...value, state, can_check: false, profile_revision: null })?.state, state);
  for (const invalid of [undefined, null, {}, [], { ...value, schema_version: 2 }, { ...value, can_check: "true" }, { ...value, state: "healthy" }, { ...value, state: "disabled" }, { ...value, profile_revision: null }, { ...value, profile_revision: "x".repeat(129) }, { ...value, profile_revision: "雪" }, { ...value, private_token: "synthetic-private" }]) assert.equal(parseProviderCheckAvailability(invalid), null);
});

test("POST body contains only schema and selected binding/profile revisions", () => {
  assert.deepEqual(JSON.parse(providerCheckRequest(wanted)), { schema_version: 1, expected_binding_revision: wanted.bindingRevision, expected_profile_revision: wanted.profileRevision });
  assert.throws(() => providerCheckRequest({ ...wanted, profileRevision: "" }));
  assert.throws(() => providerCheckRequest({ ...wanted, leaseRef: "database/creds/raw-handle" }));
});

test("receipts bind exact tenant, lease and selected historical revisions before displaying any evidence", () => {
  assert.deepEqual(parseProviderCheckReceipt(receipt(), wanted), receipt());
  for (const patch of [{ tenant_id: "other" }, { lease_ref: `cred-${"b".repeat(56)}` }, { binding_revision: "next" }, { profile_revision: "next" }, { scope: "fleet" }, { database_access: "verified" }, { schema_version: 2 }, { check_id: "00000000-0000-0000-0000-000000000000" }, { snapshot_id: "bad" }, { reason_code: "future_reason" }]) assert.equal(parseProviderCheckReceipt({ ...receipt(), ...patch }, wanted), null, JSON.stringify(patch));
  for (const key of Object.keys(receipt())) { const missing = receipt() as unknown as Record<string, unknown>; delete missing[key]; assert.equal(parseProviderCheckReceipt(missing, wanted), null, key); }
  assert.equal(parseProviderCheckReceipt({ ...receipt(), token_accessor: "synthetic-private" }, wanted), null);
});

test("complete observation times preserve nanosecond ordering and enforce the evidence age bound", () => {
  for (const patch of [{ started_at: "2026-02-30T00:00:00Z" }, { completed_at: null }, { completed_at: "2026-12-05T06:00:00.123456788Z" }, { evidence_expires_at: "2026-12-05T06:01:00.123456790Z" }, { evidence_expires_at: "2026-12-05T06:00:01.123456789Z" }, { applicability: "expired", evidence_expires_at: null }]) assert.equal(parseProviderCheckReceipt({ ...receipt(), ...patch }, wanted), null);
  const expired = { ...receipt(), applicability: "expired", evidence_expires_at: "2026-12-05T06:00:01.123456789Z" };
  assert.equal(parseProviderCheckReceipt(expired, wanted)?.applicability, "expired");
  assert.equal(parseProviderCheckReceipt({ ...receipt(), applicability: "expired", completed_at: receipt().started_at, reason_code: "provider_check_expired" }, wanted)?.applicability, "expired");
  assert.equal(parseProviderCheckReceipt({ ...receipt(), reason_code: "serving_manager_changed" }, wanted), null);
  assert.equal(parseProviderCheckReceipt({ ...receipt(), evidence_expires_at: null }, wanted)?.evidence_expires_at, null);
  assert.equal(providerReceiptApplicability(receipt(), Date.parse("2026-12-05T06:00:03Z")), "snapshot");
  assert.equal(providerReceiptApplicability(receipt(), Date.parse("2026-12-05T06:01:01Z")), "expired");
  assert.equal(providerReceiptApplicability({ ...receipt(), applicability: "superseded" }, Date.parse("2030-01-01")), "superseded");
});

test("unsupported or denied self-lookup cannot manufacture reported capabilities", () => {
  for (const self_lookup of ["not_checked", "denied", "unavailable", "malformed", "limited_use", "unsupported_token"] as const) {
    assert.equal(parseProviderCheckReceipt({ ...receipt(), self_lookup }, wanted), null);
    assert.equal(parseProviderCheckReceipt({ ...receipt(), self_lookup, capabilities: { issue: "not_observed", lease_lookup: "not_observed", renew: "not_observed", revoke: "not_observed" } }, wanted)?.self_lookup, self_lookup);
  }
  for (const capabilities of [{ ...receipt().capabilities, issue: "allowed" }, { ...receipt().capabilities, paths: ["private/path"] }, [], null]) assert.equal(parseProviderCheckReceipt({ ...receipt(), capabilities }, wanted), null);
});

test("typed envelopes and receipts own immutable copies and never invoke object accessors", () => {
  const raw = envelope(), parsed = parseProviderCheckResult(raw, wanted)!;
  raw.receipt.capabilities.issue = "reported_missing";
  assert.equal(parsed.receipt?.capabilities.issue, "reported_present");
  assert.ok(Object.isFrozen(parsed)); assert.ok(Object.isFrozen(parsed.receipt)); assert.ok(Object.isFrozen(parsed.receipt?.capabilities));
  let calls = 0;
  assert.equal(parseProviderCheckReceipt({ ...receipt(), get capabilities() { calls++; throw new Error("do not execute"); } }, wanted), null);
  assert.equal(calls, 0);
  for (const raw of [null, [], { ...envelope(), schema_version: 2 }, { ...envelope(), audit_state: "ok" }, { ...envelope(), serving_context: "fleet" }, { ...envelope(), message: {} }, { ...envelope(), provider_error: "synthetic-private" }]) assert.equal(parseProviderCheckResult(raw, wanted), null);
  assert.equal(parseProviderCheckResult({ ...envelope(), message: "safe normalized message" }, wanted)?.audit_state, "recorded");
});

test("receipt rendering keeps partial, expired and unconfirmed evidence separate from database access", () => {
  const result = parseProviderCheckResult(envelope(), wanted)!;
  const current = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(current, /Captured token accepted for self-lookup/); assert.match(current, /Reported present/); assert.match(current, /Reported missing/); assert.match(current, /Not observed/); assert.match(current, /Database access: Unverified/);
  assert.match(current, /not execution of those operations/); assert.match(current, /External token rotation or policy changes after completion are undetectable/);
  assert.doesNotMatch(current, /bg-success|Database access: Verified|Token is valid|All checks passed/);
  const expired = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result, now: Date.parse("2026-12-05T06:02:00Z") }));
  assert.match(expired, /Evidence age bound elapsed/);
  const audit = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result: { ...result, audit_state: "unconfirmed" }, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(audit, /not proof the provider check failed or was never run/);
});


test("serving context is mandatory and a superseded wrapper never rewrites the immutable audited receipt", () => {
  const missing = envelope() as Record<string, unknown>; delete missing.serving_context;
  assert.equal(parseProviderCheckResult(missing, wanted), null);
  const original = receipt(), result = parseProviderCheckResult({ ...envelope(), serving_context: "superseded", receipt: original }, wanted)!;
  assert.deepEqual(result.receipt, original);
  assert.equal(result.receipt?.applicability, "snapshot");
  assert.equal(result.receipt?.reason_code, "provider_capabilities_reported");
  const markup = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(markup, /Serving configuration changed before this response/);
  assert.match(markup, /earlier captured configuration/);
  assert.match(markup, /Historical snapshot only/);
  assert.match(markup, /Database access: Unverified/);
});


test("audit not_started is a separate pre-admission result and cannot accompany a completed receipt", () => {
  const stopped = { ...envelope(), receipt: null, audit_state: "not_started", reason_code: "cooldown" };
  assert.equal(parseProviderCheckResult(stopped, wanted)?.audit_state, "not_started");
  assert.equal(parseProviderCheckResult({ ...envelope(), audit_state: "not_started" }, wanted), null);
  assert.equal(parseProviderCheckResult({ ...envelope(), receipt: null }, wanted), null);
});


test("provider outcomes distinguish unobserved capabilities from a completed report with missing permission", () => {
  const unobserved = receipt();
  unobserved.reason_code = "provider_capabilities_unavailable";
  unobserved.capabilities = { issue: "not_observed", lease_lookup: "not_observed", renew: "not_observed", revoke: "not_observed" };
  const unobservedResult = parseProviderCheckResult({ ...envelope(), receipt: unobserved }, wanted)!;
  const unobservedMarkup = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result: unobservedResult, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(unobservedMarkup, /Provider check outcome/);
  assert.match(unobservedMarkup, /Capability lookup unavailable; permissions not observed/);
  assert.match(unobservedMarkup, /Captured token accepted for self-lookup/);
  assert.doesNotMatch(unobservedMarkup, /Reported missing/);
  const reportedResult = parseProviderCheckResult(envelope(), wanted)!;
  const reportedMarkup = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result: reportedResult, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(reportedMarkup, /Provider capability report recorded/);
  assert.match(reportedMarkup, /Reported missing/);
  assert.doesNotMatch(reportedMarkup, /permissions not observed/);
  assert.match(unobservedMarkup, /Database access: Unverified/); assert.match(reportedMarkup, /Database access: Unverified/);
});

test("destination and material failures use distinct fixed outcomes without claiming invalid credentials", () => {
  for (const [reason, label] of [["provider_destination_unavailable", "Registered provider destination unavailable for this check"], ["provider_material_unavailable", "Registered token material unavailable for this check"]]) {
    const value = receipt(); value.reason_code = reason; value.self_lookup = "not_checked";
    value.capabilities = { issue: "not_observed", lease_lookup: "not_observed", renew: "not_observed", revoke: "not_observed" };
    const parsed = parseProviderCheckResult({ ...envelope(), receipt: value }, wanted)!;
    const markup = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result: parsed, now: Date.parse("2026-12-05T06:00:03Z") }));
    assert.ok(markup.includes(label)); assert.match(markup, /Not checked/); assert.match(markup, /Database access: Unverified/);
    assert.doesNotMatch(markup, /Invalid token|Invalid credential|Token is valid|All checks passed/);
  }
});

test("known normalized outcomes are whitelisted and future or arbitrary reasons stay unavailable", () => {
  for (const reason of ["provider_check_observed", "provider_self_lookup_denied", "provider_self_lookup_unavailable", "provider_response_invalid", "limited_use_token_not_supported", "token_type_not_supported", "provider_check_superseded", "provider_check_revalidation_unavailable", "provider_check_expired"]) {
    assert.notEqual(providerCheckOutcome(reason), "Provider check evidence unavailable");
    assert.notEqual(providerCheckOutcome(reason), reason);
  }
  for (const reason of [null, undefined, {}, "future_reason", "https://synthetic-private.invalid/v1/private/path", "synthetic-private-provider-error", "constructor", "__proto__"]) {
    assert.equal(providerCheckOutcome(reason), "Provider check evidence unavailable");
    assert.equal(parseProviderCheckReceipt({ ...receipt(), reason_code: reason }, wanted), null);
  }
  assert.equal(parseProviderCheckResult({ ...envelope(), receipt: { ...receipt(), schema_version: 2 } }, wanted), null);
});

test("explicit verifier expiry is not mislabeled as an elapsed timestamp after a clock anomaly", () => {
  const value = { ...receipt(), applicability: "expired", reason_code: "provider_check_expired", completed_at: receipt().started_at };
  const parsed = parseProviderCheckResult({ ...envelope(), receipt: value }, wanted)!;
  const markup = renderToStaticMarkup(createElement(ProviderCheckReceipt, { result: parsed, now: Date.parse("2026-12-05T06:00:03Z") }));
  assert.match(markup, /Verifier marked evidence expired/); assert.match(markup, /Provider-check evidence marked expired/);
  assert.doesNotMatch(markup, /Evidence age bound elapsed/); assert.match(markup, /Database access: Unverified/);
});
