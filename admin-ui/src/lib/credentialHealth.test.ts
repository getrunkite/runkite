import assert from "node:assert/strict";
import test from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import type { CredentialLeaseHealth } from "../api/types.ts";
import { CredentialHealthEvidence } from "../components/credential-health-evidence.ts";
import { BINDING_REGISTRATION_LABELS, parseCredentialLeaseHealth, RECORDED_TTL_LABELS, REVOCATION_EVIDENCE_LABELS } from "./credentialHealth.ts";

const health = (): CredentialLeaseHealth => ({
  schema_version: 1,
  evaluated_at: "2026-12-05T06:00:00.123456789Z",
  scope: "serving_replica",
  binding_registration: { state: "current", recorded_revision_registered: true, active_revision: "revision-2" },
  provider_reference: { kind: "vault_database", revision: "provider-revision-2" },
  recorded_ttl: { state: "within_recorded_ttl" },
  revocation: { state: "not_requested" },
  access_verification: { state: "unverified", reason_code: "no_scoped_check_recorded", checked_at: null, valid_until: null },
});
const render = (value: unknown, compact = false) => renderToStaticMarkup(createElement(CredentialHealthEvidence, { health: value, compact }));

test("complete supported health evidence is copied without promoting access from current registration or TTL", () => {
  const raw = health(), parsed = parseCredentialLeaseHealth(raw)!;
  assert.deepEqual(parsed, raw);
  raw.binding_registration.active_revision = "changed";
  raw.revocation.state = "unknown";
  assert.equal(parsed.binding_registration.active_revision, "revision-2");
  assert.equal(parsed.revocation.state, "not_requested");
  assert.deepEqual(parsed.access_verification, { state: "unverified", reason_code: "no_scoped_check_recorded", checked_at: null, valid_until: null });
});

test("every supported registration, historical TTL and revocation state remains separate from unverified access", () => {
  for (const state of Object.keys(BINDING_REGISTRATION_LABELS) as CredentialLeaseHealth["binding_registration"]["state"][]) {
    const value = health(); value.binding_registration.state = state;
    assert.equal(parseCredentialLeaseHealth(value)?.binding_registration.state, state);
    assert.match(render(value), /Scoped access: Unverified/);
  }
  for (const state of Object.keys(RECORDED_TTL_LABELS) as CredentialLeaseHealth["recorded_ttl"]["state"][]) {
    const value = health(); value.recorded_ttl.state = state;
    assert.equal(parseCredentialLeaseHealth(value)?.recorded_ttl.state, state);
    assert.match(render(value), /Scoped access: Unverified/);
  }
  for (const state of Object.keys(REVOCATION_EVIDENCE_LABELS) as CredentialLeaseHealth["revocation"]["state"][]) {
    const value = health(); value.revocation.state = state;
    const markup = render(value);
    assert.equal(parseCredentialLeaseHealth(value)?.revocation.state, state);
    assert.ok(markup.includes(REVOCATION_EVIDENCE_LABELS[state]));
    assert.match(markup, /Scoped access: Unverified/);
    assert.doesNotMatch(markup, /bg-success|Health verified|Access verified/);
  }
  const noProvider = health(); noProvider.provider_reference = { kind: "unreported", revision: null }; noProvider.binding_registration.active_revision = null;
  assert.equal(parseCredentialLeaseHealth(noProvider)?.provider_reference.kind, "unreported");
});

test("every required projection field is mandatory and unknown extensions fall back without displaying raw metadata", () => {
  for (const key of Object.keys(health())) {
    const missing = health() as unknown as Record<string, unknown>; delete missing[key];
    assert.equal(parseCredentialLeaseHealth(missing), null, key);
  }
  for (const section of ["binding_registration", "provider_reference", "recorded_ttl", "revocation", "access_verification"] as const) {
    for (const key of Object.keys(health()[section])) {
      const value = health(); delete (value[section] as unknown as Record<string, unknown>)[key];
      assert.equal(parseCredentialLeaseHealth(value), null, `${section}.${key}`);
    }
    const extra = health(); Object.assign(extra[section], { private_field: "synthetic-private-marker" });
    assert.equal(parseCredentialLeaseHealth(extra), null, `${section} unknown extension`);
    assert.doesNotMatch(render(extra), /synthetic-private-marker/);
  }
  assert.equal(parseCredentialLeaseHealth({ ...health(), private_field: "synthetic-private-marker" }), null);
});

test("missing, malformed and future health schemas use the same unavailable fallback", () => {
  for (const value of [undefined, null, [], {}, 1, "active", JSON.stringify(health()), { ...health(), schema_version: 2 }, { ...health(), schema_version: "1" }, { ...health(), scope: "fleet" }, { ...health(), binding_registration: { ...health().binding_registration, state: "future" } }, { ...health(), provider_reference: { kind: "future", revision: null } }, { ...health(), recorded_ttl: { state: "live_valid" } }, { ...health(), revocation: { state: "complete" } }]) {
    assert.equal(parseCredentialLeaseHealth(value), null);
    const markup = render(value);
    assert.match(markup, /Health evidence unavailable/);
    assert.match(markup, /Scoped access: Unverified/);
    assert.doesNotMatch(markup, /Current on this replica|Within recorded TTL|Provider confirmed/);
  }
});

test("schema 1 cannot imply verified access through new state, reason or provider timestamps", () => {
  for (const access of [null, {}, { ...health().access_verification, state: "verified" }, { ...health().access_verification, reason_code: "probe_succeeded" }, { ...health().access_verification, checked_at: "2026-12-05T06:00:00Z" }, { ...health().access_verification, valid_until: "2030-01-01T00:00:00Z" }]) {
    assert.equal(parseCredentialLeaseHealth({ ...health(), access_verification: access }), null);
    assert.match(render({ ...health(), access_verification: access }), /Health evidence unavailable/);
  }
});

test("projection time and revision text are bounded and malformed dates or non-string identities are rejected", () => {
  for (const value of ["", "0001-01-01T00:00:00Z", "2026-02-30T06:00:00Z", "2026-12-05", "2026-12-05T06:00:00Z\n", "x".repeat(65), 1, null]) assert.equal(parseCredentialLeaseHealth({ ...health(), evaluated_at: value }), null);
  for (const value of ["", " padded", "trailing ", "line\nfeed", "control\u0085", "\ud800", "x".repeat(257), "雪".repeat(86), {}, [], true]) {
    assert.equal(parseCredentialLeaseHealth({ ...health(), binding_registration: { ...health().binding_registration, active_revision: value } }), null);
    assert.equal(parseCredentialLeaseHealth({ ...health(), provider_reference: { kind: "vault_database", revision: value } }), null);
  }
  assert.equal(parseCredentialLeaseHealth({ ...health(), binding_registration: { ...health().binding_registration, recorded_revision_registered: "true" } }), null);
});

test("cyclic, accessor and non-JSON health records fail closed without executing arbitrary object behavior", () => {
  let calls = 0;
  const withGetter = { ...health(), get binding_registration() { calls++; throw new Error("must not execute"); } };
  const nestedGetter = { ...health(), provider_reference: { kind: "vault_database", get revision() { calls++; throw new Error("must not execute"); } } };
  const cycle: Record<string, unknown> = health() as unknown as Record<string, unknown>; cycle.binding_registration = cycle;
  for (const value of [withGetter, nestedGetter, cycle, new Date(), { ...health(), toJSON() { calls++; throw new Error("must not execute"); } }]) assert.doesNotThrow(() => assert.equal(parseCredentialLeaseHealth(value), null));
  assert.equal(calls, 0);
});

test("active lifecycle, recent metadata updates and use intent do not become health evidence", () => {
  const lifecycleOnly = { state: "active", updated_at: "2026-12-05T06:00:00Z", use_started_at: "2026-12-05T06:00:00Z", expires_at: "2030-01-01T00:00:00Z", renewable: true };
  for (const compact of [false, true]) {
    const markup = render(lifecycleOnly, compact);
    assert.match(markup, /Health evidence unavailable/);
    assert.match(markup, /Scoped access: Unverified/);
    assert.doesNotMatch(markup, /Current on this replica|Within recorded TTL/);
  }
});

test("shared list and detail rendering labels historical and replica-local evidence explicitly and escapes revisions", () => {
  const value = health(); value.provider_reference.revision = '<img src=x onerror="synthetic">';
  for (const compact of [false, true]) {
    const markup = render(value, compact);
    assert.match(markup, /Binding registration|Recorded TTL|Revocation evidence/);
    assert.match(markup, /Scoped access: Unverified/);
    assert.doesNotMatch(markup, /<img/);
  }
  const detail = render(value);
  assert.match(detail, /Serving replica only/);
  assert.match(detail, /Evaluation time is not a provider check/);
  assert.match(detail, /not a provider lookup/);
  assert.match(detail, /No scoped check recorded/);
  assert.match(detail, /&lt;img/);
});
