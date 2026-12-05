import assert from "node:assert/strict";
import test from "node:test";
import { buildPolicyPublicationRequest, normalizePolicyPublicationCandidate, parsePolicyPublicationResult, parsePolicyPublicationSource, publicationReceiptExpectation, policyPublicationSelection } from "./policyPublication.ts";
import { operationID, restoreID, source, receipt } from "../../tests/policyPublicationFixtures.ts";

const parsed = () => parsePolicyPublicationSource(source(), null)!;
const wanted = (restore: string | null = null) => publicationReceiptExpectation(parsePolicyPublicationSource(source(restore), restore)!, operationID, source().preview_source.overlay_digest);

test("publication source requires complete correlated SQL and process observations", () => {
  assert.ok(parsed());
  for (const field of Object.keys(source())) { const changed: Record<string, unknown> = source(); delete changed[field]; assert.equal(parsePolicyPublicationSource(changed, null), null, field); }
  for (const change of [{ authorizes_execution: true }, { instance_id: "other-process" }, { expected: { head: null, rows_fingerprint: "g:0|m:0" } }, { candidate: { grants: null, mandatory_hitl: [] } }, { restore_from_publication_id: restoreID }, { future_execution_token: "synthetic" }]) assert.equal(parsePolicyPublicationSource({ ...source(), ...change }, null), null);
  const changed = source(); changed.expected.head.generation = "2";
  assert.equal(parsePolicyPublicationSource(changed, null), null);
  const headless: unknown = { ...source(), expected: { head: null, rows_fingerprint: "g:0|m:0" }, preview_source: { ...source().preview_source, overlay_authority: { mode: "content_only", head: null } } };
  assert.ok(parsePolicyPublicationSource(headless, null));
  assert.ok(parsePolicyPublicationSource(source(restoreID), restoreID));
});

test("a receipt binds the exact operation and restore selection without claiming current fleet authority", () => {
  assert.ok(parsePolicyPublicationResult(receipt(), wanted()));
  assert.equal(parsePolicyPublicationResult(receipt(), { ...wanted(), operationID: restoreID }), null);
  assert.equal(parsePolicyPublicationResult(receipt(restoreID), wanted()), null);
  assert.ok(parsePolicyPublicationResult(receipt(restoreID), wanted(restoreID)));
  const changed = receipt(); changed.local_application.overlay_authority.head = { ...changed.receipt.head, generation: "3" };
  assert.equal(parsePolicyPublicationResult(changed, wanted()), null);
  changed.local_application.state = "newer_applied";
  assert.ok(parsePolicyPublicationResult(changed, wanted()));
  changed.local_application.overlay_authority.head.lineage_id = restoreID;
  assert.equal(parsePolicyPublicationResult(changed, wanted()), null);
  const unavailable = { ...receipt(), local_application: { state: "unavailable", policy_revision: null, overlay_authority: null } };
  assert.ok(parsePolicyPublicationResult(unavailable, wanted()));
  assert.equal(parsePolicyPublicationResult({ ...unavailable, authorizes_execution: true }, wanted()), null);
  assert.equal(parsePolicyPublicationResult({ ...unavailable, local_application: { ...unavailable.local_application, policy_revision: "policy-v1-" + "c".repeat(64) } }, wanted()), null);
});

test("publication transport nests the original evaluated JSON without rounding large business numbers", () => {
  const raw = '{"schema_version":1,"candidate":{"grants":[],"mandatory_hitl":[]},"cases":[{"input":{"args":{"amount":9007199254740993,"x":1,"x":2}}}]}';
  const body = buildPolicyPublicationRequest(parsed(), raw, operationID, "Review a deliberate change");
  assert.equal(body.includes(raw), true);
  assert.equal(body.includes("9007199254740993"), true);
  assert.throws(() => buildPolicyPublicationRequest(parsed(), raw, operationID, "  "));
  assert.throws(() => buildPolicyPublicationRequest(parsed(), raw, operationID, "é".repeat(513)));
  assert.throws(() => buildPolicyPublicationRequest(parsed(), raw, operationID, "invalid\ud800reason"));
  assert.throws(() => buildPolicyPublicationRequest(parsed(), raw, operationID, "invalid\u0085reason"));
  assert.doesNotThrow(() => buildPolicyPublicationRequest(parsed(), raw, operationID, "line one\nline two\twith tab\rand CR"));
  assert.throws(() => buildPolicyPublicationRequest(parsed(), " ".repeat(1 << 20), operationID, "reason"));
});

test("explicit normalization uses UTF-8 byte order, preserves identity/tool bytes and removes only empty grant filters", () => {
  const row = (id: string, tenant = "tenant") => ({ id, tenant_id: tenant, agent_id: " agent ", connector: "files", tools: { allow: [], deny: [] } });
  const input = { grants: [row("supplementary", "𐀀"), row("BMP", "\ue000"), { ...row("z"), tools: { allow: [" write ", "read"] } }, row("a")], mandatory_hitl: [{ id: "z", tenant_id: "tenant", connector: "files", tools: ["write", "read"] }, { id: "a", tenant_id: "tenant", connector: "files" }] };
  const result = JSON.parse(normalizePolicyPublicationCandidate(JSON.stringify(input)));
  assert.deepEqual(result.grants.map((item: { id: string }) => item.id), ["a", "z", "BMP", "supplementary"]);
  assert.equal(result.grants[0].agent_id, " agent "); assert.equal(Object.hasOwn(result.grants[0], "tools"), false);
  assert.deepEqual(result.grants[1].tools.allow, [" write ", "read"]);
  assert.deepEqual(result.mandatory_hitl.map((item: { id: string }) => item.id), ["a", "z"]);
  assert.deepEqual(result.mandatory_hitl[1].tools, ["write", "read"]);
});

test("normalization refuses duplicate escaped keys, unknown fields, unsupported values and unpaired surrogates", () => {
  for (const raw of ['{"grants":[],"grants":[],"mandatory_hitl":[]}', '{"grants":[],"\\u0067rants":[],"mandatory_hitl":[]}', '{"grants":[],"mandatory_hitl":[],"actor":"claimed"}', '{"grants":[{"id":"x","tenant_id":"t","agent_id":"a","connector":"f","tools":null}],"mandatory_hitl":[]}', '{"grants":[{"id":"\\ud800","tenant_id":"t","agent_id":"a","connector":"f"}],"mandatory_hitl":[]}']) assert.throws(() => normalizePolicyPublicationCandidate(raw));
});

test("receipt correlation rejects an unreviewed generation, lineage, repeated publication ID or content even when local metadata agrees", () => {
  const expectation = wanted();
  for (const change of [{ generation: "42" }, { generation: "1" }, { lineage_id: restoreID }, { publication_id: source().expected.head.publication_id }, { content_digest: "policy-content-v1-" + "f".repeat(64) }]) {
    const value = receipt(), changedHead = { ...value.receipt.head, ...change };
    value.receipt.head = changedHead; value.local_application.overlay_authority.head = changedHead;
    assert.equal(parsePolicyPublicationResult(value, expectation), null, JSON.stringify(change));
  }
  const localIsNewer = receipt(); localIsNewer.local_application.state = "newer_applied"; localIsNewer.local_application.overlay_authority.head = { ...localIsNewer.receipt.head, generation: "42", publication_id: restoreID };
  assert.ok(parsePolicyPublicationResult(localIsNewer, expectation), "a later local observation must not replace the pinned old receipt");
});

test("publication expectation owns its exact head, candidate digest and next int64 generation", () => {
  const base = parsed(), expectation = publicationReceiptExpectation(base, operationID, "preview-overlays-v1-" + "e".repeat(64));
  base.expected.head!.generation = "41"; base.expected.head!.lineage_id = restoreID;
  assert.equal(expectation.expectedHead?.generation, "1"); assert.equal(expectation.expectedHead?.lineage_id, source().expected.head.lineage_id);
  assert.equal(expectation.nextGeneration, "2"); assert.equal(expectation.contentDigest, "policy-content-v1-" + "e".repeat(64));
  assert.equal(Object.isFrozen(expectation), true); assert.equal(Object.isFrozen(expectation.expectedHead), true);
  const high = parsed(); high.expected.head!.generation = "9007199254740993";
  const highExpected = publicationReceiptExpectation(high, operationID, source().preview_source.overlay_digest), highReceipt = receipt();
  highReceipt.receipt.head.generation = "9007199254740994";
  assert.equal(highExpected.nextGeneration, "9007199254740994"); assert.ok(parsePolicyPublicationResult(highReceipt, highExpected));
  high.expected.head!.generation = "9223372036854775807";
  assert.throws(() => publicationReceiptExpectation(high, operationID, source().preview_source.overlay_digest), /cannot advance/);
  const initial = { ...parsed(), expected: { head: null, rows_fingerprint: "g:0|m:0" } };
  const initialExpected = publicationReceiptExpectation(initial, operationID, source().preview_source.overlay_digest), initialReceipt = receipt();
  initialReceipt.receipt.head.generation = "1";
  assert.equal(initialExpected.nextGeneration, "1"); assert.ok(parsePolicyPublicationResult(initialReceipt, initialExpected));
  assert.equal(parsePolicyPublicationResult(receipt(), initialExpected), null);
});


test("a retained source is usable only for its exact current URL selection", () => {
  const publish = parsed(), restore = parsePolicyPublicationSource(source(restoreID), restoreID)!;
  assert.deepEqual(policyPublicationSelection(publish, []), { restoreID: null, valid: true, matchesLoaded: true });
  assert.equal(policyPublicationSelection(restore, [restoreID]).matchesLoaded, true);
  for (const selection of [[restoreID], ["invalid"], [restoreID, restoreID]]) assert.equal(policyPublicationSelection(publish, selection).matchesLoaded, false);
  for (const selection of [[], [operationID], ["invalid"], [restoreID, restoreID]]) assert.equal(policyPublicationSelection(restore, selection).matchesLoaded, false);
  assert.equal(policyPublicationSelection(restore, [operationID]).valid, true, "a new valid target must still allow explicit source loading");
  assert.equal(policyPublicationSelection(null, [restoreID]).matchesLoaded, true);
  assert.equal(policyPublicationSelection(null, ["invalid"]).valid, false);
});
