import assert from "node:assert/strict";
import { test } from "node:test";
import { buildPolicyPreviewRequest, MAX_POLICY_PREVIEW_BYTES, OMITTED_PREVIEW_GATES, parsePolicyPreviewResult, parsePolicyPreviewSource } from "./policyPreview.ts";

const digest = (prefix: string, char = "a") => prefix + char.repeat(64);
const sourceFixture = () => ({ schema_version: 1, source: "active_http_process_policy", instance_id: "fixture-process", sampled_at: "2026-12-04T10:00:00Z", preview_only: true, authorizes_execution: false, source_digest: digest("preview-source-v1-"), policy_revision: digest("policy-v1-"), overlay_digest: digest("preview-overlays-v1-"), overlays: { grants: [{ id: "grant-one", tenant_id: " tenant ", agent_id: " agent ", connector: " connector ", tools: { allow: [" read ", "comma,name"] } }], mandatory_hitl: [] }, remote_policy: true, remote_policy_revision: "contract-one" });
const diff = () => ({ added: [], removed: [], changed: [] });
function reportFixture() {
  const source = sourceFixture();
  return { schema_version: 1, source: source.source, instance_id: "evaluation-process", sampled_at: source.sampled_at, preview: { schema_version: 1, preview_only: true, applied: false, authorizes_execution: false, evaluation_scope: "active_policy_evaluator", omitted_live_gates: [...OMITTED_PREVIEW_GATES], source_digest: source.source_digest, baseline_policy_revision: source.policy_revision, candidate_policy_revision: digest("policy-v1-", "b"), baseline_overlay_digest: source.overlay_digest, candidate_overlay_digest: digest("preview-overlays-v1-", "b"), diff: { grants: diff(), mandatory_hitl: diff() }, cases: [{ id: "case-one", baseline: { status: "determinate", effect: "deny", remote_fixture: false }, candidate: { status: "indeterminate", reason_code: "remote_policy_not_fixtured", remote_fixture: false } }] } };
}

test("source validation keeps exact overlay strings and discards unprojected top-level fields", () => {
  const source = parsePolicyPreviewSource({ ...sourceFixture(), private_future_config: "must not be displayed" })!;
  assert.equal(source.overlays.grants[0].tenant_id, " tenant ");
  assert.deepEqual(source.overlays.grants[0].tools?.allow, [" read ", "comma,name"]);
  assert.equal(JSON.stringify(source).includes("must not be displayed"), false);
  for (const change of [{ schema_version: 2 }, { preview_only: false }, { authorizes_execution: true }, { source_digest: "unknown" }, { sampled_at: "2026-02-30T00:00:00Z" }, { overlays: { grants: null, mandatory_hitl: [] } }, { remote_policy_revision: undefined }]) assert.equal(parsePolicyPreviewSource({ ...sourceFixture(), ...change }), null);
  assert.equal(parsePolicyPreviewSource({ ...sourceFixture(), overlays: { grants: [{ ...sourceFixture().overlays.grants[0], future_numeric_rule: 9007199254740993 }], mandatory_hitl: [] } }), null);
});

test("raw request transport preserves exact large numbers, duplicate keys and padded business names", () => {
  const source = parsePolicyPreviewSource(sourceFixture())!;
  const candidate = '{ "grants": [], "mandatory_hitl": [] }';
  const cases = '[{"id":"case-one","input":{"stage":"tool.call","tenant_id":" tenant ","principal":"declared","agent_id":" agent ","connector":" connector ","tool":" comma,name ","args":{"amount":9007199254740993,"same":1,"same":2}}}]';
  const request = buildPolicyPreviewRequest(source, candidate, cases);
  assert.equal(request.body.includes(`"candidate":${candidate}`), true);
  assert.equal(request.body.includes(`"cases":${cases}`), true);
  assert.equal(request.body.includes("9007199254740993"), true);
  assert.equal(request.body.includes('"same":1,"same":2'), true);
  assert.deepEqual(request.caseIDs, ["case-one"]);
});

test("input bounds count UTF-8 bytes and refuse invalid case identity before sending", () => {
  const source = parsePolicyPreviewSource(sourceFixture())!;
  const cases = '[{"id":"case-one"}]';
  assert.throws(() => buildPolicyPreviewRequest(source, "{}", "[]"));
  assert.throws(() => buildPolicyPreviewRequest(source, "{}", '[{"id":"same"},{"id":"same"}]'));
  assert.throws(() => buildPolicyPreviewRequest(source, "[]", cases));
  assert.throws(() => buildPolicyPreviewRequest(source, '{"text":"' + "😀".repeat(300000) + '"}', cases), /one-MiB/);
  assert.throws(() => buildPolicyPreviewRequest(source, " ".repeat(MAX_POLICY_PREVIEW_BYTES + 1), cases));
});

test("reports remain preview-only, source-bound and explicit about indeterminate remote policy", () => {
  const source = parsePolicyPreviewSource(sourceFixture())!;
  const result = parsePolicyPreviewResult(reportFixture(), source, ["case-one"]);
  assert.equal(result?.preview.applied, false);
  assert.equal(result?.preview.authorizes_execution, false);
  assert.equal(result?.preview.cases[0].candidate.status, "indeterminate");
  assert.equal(result?.preview.cases[0].candidate.effect, undefined);
  assert.equal(result?.instance_id, "evaluation-process");
  for (const change of [{ preview_only: false }, { applied: true }, { authorizes_execution: true }, { schema_version: 2 }, { source_digest: digest("preview-source-v1-", "b") }, { baseline_policy_revision: digest("policy-v1-", "b") }, { baseline_overlay_digest: digest("preview-overlays-v1-", "b") }, { candidate_policy_revision: "future" }, { evaluation_scope: "all_authorization" }, { omitted_live_gates: [] }, { diff: { grants: { added: null, removed: [], changed: [] }, mandatory_hitl: diff() } }]) {
    const value = reportFixture(); assert.equal(parsePolicyPreviewResult({ ...value, preview: { ...value.preview, ...change } }, source, ["case-one"]), null);
  }
  const impossible = reportFixture();
  Object.assign(impossible.preview.cases[0].candidate, { effect: "allow" });
  assert.equal(parsePolicyPreviewResult(impossible, source, ["case-one"]), null);
  Object.assign(impossible.preview.cases[0].baseline, { effect: { toString: "allow" } });
  assert.equal(parsePolicyPreviewResult(impossible, source, ["case-one"]), null);
  assert.equal(parsePolicyPreviewResult(reportFixture(), source, ["another-case"]), null);
});

test("preview baseline authority matches the captured optional source without minting candidate publication authority", () => {
  const authority = { mode: "sql_publication", head: { lineage_id: "00000000-0000-4000-8000-000000000001", generation: "9007199254740993", publication_id: "00000000-0000-4000-8000-000000000002", content_digest: digest("policy-content-v1-"), rows_fingerprint: "g:0|m:0", committed_at: "2026-12-04T09:00:00Z" } };
  const source = parsePolicyPreviewSource({ ...sourceFixture(), overlay_authority: authority })!;
  assert.equal(source.overlay_authority?.head?.generation, "9007199254740993");
  const value = reportFixture();
  const report = { ...value, preview: { ...value.preview, baseline_overlay_authority: authority, candidate_revision_scope: "hypothetical_from_baseline" } };
  assert.ok(parsePolicyPreviewResult(report, source, ["case-one"]));
  assert.equal(parsePolicyPreviewResult({ ...report, preview: { ...report.preview, candidate_revision_scope: undefined } }, source, ["case-one"]), null);
  assert.equal(parsePolicyPreviewResult({ ...report, preview: { ...report.preview, candidate_revision_scope: "durable_publication" } }, source, ["case-one"]), null);
  assert.equal(parsePolicyPreviewResult({ ...value, preview: { ...value.preview, candidate_revision_scope: "unknown" } }, parsePolicyPreviewSource(sourceFixture())!, ["case-one"]), null);
  assert.equal(parsePolicyPreviewResult(value, source, ["case-one"]), null);
  assert.equal(parsePolicyPreviewResult(report, parsePolicyPreviewSource(sourceFixture())!, ["case-one"]), null);
  const changed = { ...authority, head: { ...authority.head, generation: "9007199254740994" } };
  assert.equal(parsePolicyPreviewResult({ ...value, preview: { ...value.preview, baseline_overlay_authority: changed } }, source, ["case-one"]), null);
  for (const bad of [null, { mode: "sql_publication", head: null }, { mode: "future", head: null }]) assert.equal(parsePolicyPreviewSource({ ...sourceFixture(), overlay_authority: bad }), null);
  const contentOnly = { mode: "content_only", head: null };
  const unboundSource = parsePolicyPreviewSource({ ...sourceFixture(), overlay_authority: contentOnly })!;
  assert.ok(parsePolicyPreviewResult({ ...value, preview: { ...value.preview, baseline_overlay_authority: contentOnly, candidate_revision_scope: "hypothetical_from_baseline" } }, unboundSource, ["case-one"]));
  assert.ok(parsePolicyPreviewResult(value, parsePolicyPreviewSource(sourceFixture())!, ["case-one"]));
});
