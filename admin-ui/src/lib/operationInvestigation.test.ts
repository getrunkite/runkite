import assert from "node:assert/strict";
import { test } from "node:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { InvestigationNextStep, InvestigationNotices } from "../components/operation-investigation-status.ts";
import { investigationFixture, investigationReference } from "../test-fixtures/operationInvestigation.ts";
import { investigationHasPartialReads, investigationHasUnknownOutcome, investigationNextSteps, investigationTime, parseOperationInvestigation } from "./operationInvestigation.ts";
import { investigationIdentifier, investigationSourceHref, operationInvestigationHref, operationInvestigationPath } from "./operationInvestigationPaths.ts";

test("investigation navigation preserves exact tenant and opaque anchor while Review uses only its own namespace", () => {
  const ref = { ...investigationReference, id: "pending-v2-雪?exact", tenant: "tenant & a" };
  assert.equal(operationInvestigationPath(ref, "admin"), `/operation-investigations/pending-actions/${encodeURIComponent(ref.id)}?tenant_id=tenant+%26+a`);
  assert.equal(operationInvestigationHref(ref, "review"), `/admin/review/operation-investigations/pending-actions/${encodeURIComponent(ref.id)}`);
  assert.equal(investigationSourceHref(ref, "review"), `/admin/review/pending/${encodeURIComponent(ref.id)}`);
  for (const id of ["", ".", "..", "a/b", "a\\b", "a\u0080", "\ud800", "a".repeat(257)]) {
    assert.equal(investigationIdentifier(id), false);
    assert.throws(() => operationInvestigationPath({ ...ref, id }, "admin"));
  }
  assert.equal(investigationIdentifier("雪".repeat(85)), true);
  assert.equal(investigationIdentifier("雪".repeat(86)), false);
  assert.throws(() => operationInvestigationPath({ ...ref, tenant: "" }, "admin"));
});

test("strict bounded projection retains exact int64 strings and independent attempts without sharing mutable input", () => {
  const input = investigationFixture();
  const parsed = parseOperationInvestigation(input, investigationReference)!;
  assert.ok(parsed);
  assert.equal(parsed.operation.generation, "9007199254740993");
  assert.equal(parsed.attempts[0].version, "9223372036854775807");
  assert.equal(parsed.attempts[1].rpc_error_code, "-9223372036854775808");
  input.attempts[0].evidence_state = "response_observed";
  assert.equal(parsed.attempts[0].evidence_state, "outcome_unknown");
  const action = investigationFixture();
  action.subject = { kind: "connector-actions", id: action.attempts[0].action_id };
  action.approval = null;
  action.coverage.approval = "unavailable";
  assert.ok(parseOperationInvestigation(action, { ...investigationReference, ...action.subject }));
});

test("wrong subject, tenant, future schema and raw payload fields are never accepted", () => {
  for (const change of [
    (v: ReturnType<typeof investigationFixture>) => { v.tenant_id = "foreign"; },
    (v: ReturnType<typeof investigationFixture>) => { v.subject.id = "another"; },
    (v: ReturnType<typeof investigationFixture>) => { v.subject.kind = "connector-actions"; },
    (v: ReturnType<typeof investigationFixture>) => { v.approval!.id = "another"; },
  ]) { const input = investigationFixture(); change(input); assert.equal(parseOperationInvestigation(input, investigationReference), null); }
  const base = investigationFixture();
  for (const input of [null, [], { ...base, schema_version: 2 }, { ...base, args: { secret: "do not render" } }, { ...base, reason: "private detail" }, { ...base, approval: { ...base.approval, identities: ["private identity"] } }, { ...base, operation: { ...base.operation, conversation: "private text" } }]) assert.equal(parseOperationInvestigation(input, investigationReference), null);
});

test("application-owned approval stays separate from managed attempts and absent observations remain nullable", () => {
  const input = investigationFixture();
  input.ownership = "app_owned";
  input.operation.generation = "0";
  input.operation.run_incarnation_id = null;
  input.operation.target_revision = null;
  input.approval!.expires_at = "2026-12-05T12:10:00Z";
  input.approval!.expiry = "within_window";
  input.approval!.created_at = "0001-01-01T00:00:00Z";
  input.attempts = [];
  input.original_run = { state: "not_applicable", status: null, current_generation: null, attempt_state: "unknown", recovery: "unknown" };
  input.next_step = { owner: "application", code: "application_owns_execution" };
  Object.assign(input.coverage, { attempts: "not_applicable", original_run: "not_applicable", current_target: "not_applicable", candidates_observed: 0, attempts_returned: 0 });
  const parsed = parseOperationInvestigation(input, investigationReference)!;
  assert.ok(parsed);
  assert.equal(parsed.attempts.length, 0);
  assert.equal(parsed.original_run.status, null);
  const html = renderToStaticMarkup(createElement(InvestigationNextStep, { step: parsed.next_step }));
  assert.match(html, /application owns execution/);
  assert.match(html, /does not prove an application action occurred/);
});

test("unsupported nested shapes, unsafe numeric coercions and incomplete bounds fail closed", () => {
  const base = investigationFixture();
  const invalid = [
    { ...base, original_run: { ...base.original_run, current_generation: 9007199254740992 } },
    { ...base, operation: { ...base.operation, generation: "9223372036854775808" } },
    { ...base, operation: { ...base.operation, generation: "01" } },
    { ...base, operation: { ...base.operation, agent_id: "bad\u0080" } },
    { ...base, operation: { ...base.operation, target_revision: "target-v99-" + "a".repeat(64) } },
    { ...base, coverage: { ...base.coverage, current_tool: "complete" } },
    { ...base, coverage: { ...base.coverage, candidate_limit: 101 } },
    { ...base, coverage: { ...base.coverage, attempts_returned: 1 } },
    { ...base, evaluated_at: "not-time" },
    { ...base, evaluated_at: "2026-02-30T12:00:00Z" },
    { ...base, next_step: { owner: "operator", code: "resume_everything" } },
    { ...base, approval: { ...base.approval, applicability: { state: "current_authority", reason_codes: [] } } },
    { ...base, limitations: [...base.limitations, "future-claim"] },
    { ...base, attempts: [base.attempts[0], base.attempts[0]] },
    { ...base, attempts: Array.from({ length: 21 }, (_, i) => ({ ...base.attempts[0], action_id: `action-${i}` })), coverage: { ...base.coverage, attempts_returned: 21 } },
  ];
  for (const value of invalid) assert.equal(parseOperationInvestigation(value, investigationReference), null);
  const action = { ...base, subject: { kind: "connector-actions" as const, id: "not-the-first-anchor" } };
  assert.equal(parseOperationInvestigation(action, { ...investigationReference, ...action.subject }), null);
});

test("bounded projection rejects cycles, accessors and non-JSON values without evaluating them", () => {
  let invoked = 0;
  const accessor = investigationFixture();
  Object.defineProperty(accessor, "operation", { enumerable: true, get() { invoked++; return investigationFixture().operation; } });
  assert.equal(parseOperationInvestigation(accessor, investigationReference), null);
  const arrayAccessor = investigationFixture();
  Object.defineProperty(arrayAccessor.attempts, "0", { get() { invoked++; return investigationFixture().attempts[0]; } });
  assert.equal(parseOperationInvestigation(arrayAccessor, investigationReference), null);
  const cyclic = investigationFixture();
  Object.assign(cyclic.operation, { cycle: cyclic });
  assert.equal(parseOperationInvestigation(cyclic, investigationReference), null);
  assert.equal(parseOperationInvestigation({ ...investigationFixture(), [Symbol("extra")]: "hidden" }, investigationReference), null);
  assert.equal(invoked, 0);
});

test("later response and approval do not erase earlier uncertainty; incomplete source reads stay visible", () => {
  const report = investigationFixture();
  assert.equal(investigationHasUnknownOutcome(report), true);
  assert.equal(investigationHasPartialReads(report), false);
  report.coverage.attempts = "partial";
  report.coverage.current_target = "unavailable";
  const html = renderToStaticMarkup(createElement(InvestigationNotices, { report }));
  assert.match(html, /A response on another attempt does not resolve/);
  assert.match(html, /Missing evidence is not proof that nothing ran/);
  assert.match(html, /do not establish current execution authority/);
  assert.match(html, /Tool schema and external business effects are not checked/);
  assert.doesNotMatch(html, /<button|<form|<input|onClick|private identity/);
});

test("next steps render only fixed advisory copy with no executable controls or arbitrary fallback text", () => {
  for (const code of Object.keys(investigationNextSteps)) {
    const html = renderToStaticMarkup(createElement(InvestigationNextStep, { step: { owner: "operator", code } }));
    assert.match(html, /Advisory only/);
    assert.match(html, /executes nothing/);
    assert.doesNotMatch(html, /<button|<form|<input/);
  }
  const unknown = renderToStaticMarkup(createElement(InvestigationNextStep, { step: { owner: "secret owner", code: "secret raw text" } }));
  assert.match(unknown, /guidance is unavailable/);
  assert.doesNotMatch(unknown, /secret/);
  assert.equal(investigationTime("0001-01-01T00:00:00Z"), "Not established");
  assert.equal(investigationTime("2026-12-05T12:00:00.123456789Z"), "2026-12-05T12:00:00.123456789Z");
});
