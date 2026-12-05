import assert from "node:assert/strict";
import test from "node:test";
import { parsePolicyHistoryDetail, parsePolicyHistoryPage, policyHistoryActor, policyHistoryGeneration } from "./policyHistory.ts";
import type { PolicyHistoryHead, PolicyHistoryMeta } from "../api/types.ts";
const uuid = (last: string) => `00000000-0000-4000-8000-${last.padStart(12, "0")}`;
const head = (generation = "9007199254740993", id = "2"): PolicyHistoryHead => ({ lineage_id: uuid("1"), generation, publication_id: uuid(id), content_digest: `policy-content-v1-${"a".repeat(64)}`, rows_fingerprint: "g:0|m:0", committed_at: "2026-12-05T01:00:00Z" });
const meta = (): PolicyHistoryMeta => ({ head: head(), parent_publication_id: uuid("3"), kind: "grant_upsert", actor: { identity: "reviewer", provenance: "authenticated", auth_mode: "verified_principal" }, reason: null, operation_id: null, snapshot_state: "available", snapshot_reason: null });
const envelope = { schema_version: 1, source: "durable_sql_overlay_history", sampled_at: "2026-12-05T01:01:00Z", runtime_authority_bound: false, authorizes_execution: false };
const page = () => ({ ...envelope, state: "recorded", head: head(), page: { upper_generation: "9007199254740993", entries: [meta()], next_cursor: null } });
const emptyPair = () => ({ grants: [], mandatory_hitl: [] });
const detail = () => ({ ...envelope, entry: meta(), before: emptyPair(), after: emptyPair() });

test("history generations remain exact decimal strings through MaxInt64", () => {
  for (const value of ["0", "9007199254740993", "9223372036854775807"]) assert.equal(policyHistoryGeneration(value), true);
  for (const value of ["00", "01", "+1", "-1", "1.0", "1e3", " 1", "1\n", "9223372036854775808", 9007199254740992, null]) assert.equal(policyHistoryGeneration(value), false);
  assert.equal(parsePolicyHistoryPage(page())?.head?.generation, "9007199254740993");
});

test("known history flags never promote storage history to runtime authority", () => {
  for (const patch of [{ schema_version: 2 }, { source: "active_http_process_policy" }, { runtime_authority_bound: true }, { authorizes_execution: true }, { state: "active" }, { sampled_at: "2026-02-30T00:00:00Z" }, { private_credentials: {} }]) assert.equal(parsePolicyHistoryPage({ ...page(), ...patch }), null);
  const initial = { ...envelope, state: "uninitialized", head: null, page: { upper_generation: null, entries: [], next_cursor: null } };
  assert.equal(parsePolicyHistoryPage(initial)?.state, "uninitialized");
  assert.equal(parsePolicyHistoryPage({ ...initial, head: head() }), null);
  assert.equal(parsePolicyHistoryPage({ ...initial, page: { ...initial.page, entries: [meta()] } }), null);
  assert.equal(parsePolicyHistoryPage({ ...page(), state: "drift" })?.state, "drift");
});

test("a history page is anchored, descending and lineage bound even when its latest head advances", () => {
  const value = page(); value.head = head("9007199254740999", "8");
  assert.ok(parsePolicyHistoryPage(value));
  for (const entries of [[{ ...meta(), head: head("9007199254740994") }], [meta(), meta()], [{ ...meta(), head: { ...head(), lineage_id: uuid("4") } }]]) assert.equal(parsePolicyHistoryPage({ ...value, page: { ...value.page, entries } }), null);
  assert.equal(parsePolicyHistoryPage({ ...value, page: { ...value.page, upper_generation: "9223372036854775807" } }), null);
  assert.equal(parsePolicyHistoryPage({ ...value, page: { ...value.page, next_cursor: "a".repeat(2049) } }), null);
  assert.equal(parsePolicyHistoryPage({ ...value, page: { ...value.page, entries: null } }), null);
});

test("selected detail binds the immutable record and treats missing snapshots separately from empty policy", () => {
  const value = detail();
  assert.ok(parsePolicyHistoryDetail(value, uuid("2"), head()));
  assert.equal(parsePolicyHistoryDetail(value, uuid("5")), null);
  assert.equal(parsePolicyHistoryDetail(value, uuid("2"), head("1")), null);
  const bootstrap = { ...value, entry: { ...value.entry, kind: "bootstrap", parent_publication_id: null, actor: { identity: null, provenance: "unknown", auth_mode: null } }, before: null };
  assert.ok(parsePolicyHistoryDetail(bootstrap, uuid("2")));
  assert.equal(parsePolicyHistoryDetail({ ...bootstrap, after: null }, uuid("2")), null);
  assert.equal(parsePolicyHistoryDetail({ ...value, before: null }, uuid("2")), null);
  assert.ok(parsePolicyHistoryDetail({ ...bootstrap, entry: { ...bootstrap.entry, kind: "reconcile" } }, uuid("2")));
  const metadataOnly = { ...value, entry: { ...value.entry, snapshot_state: "metadata_only", snapshot_reason: "size_limit" }, before: null, after: null };
  assert.ok(parsePolicyHistoryDetail(metadataOnly, uuid("2")));
  assert.equal(parsePolicyHistoryDetail({ ...metadataOnly, after: emptyPair() }, uuid("2")), null);
  assert.equal(parsePolicyHistoryDetail({ ...metadataOnly, entry: { ...metadataOnly.entry, snapshot_reason: null } }, uuid("2")), null);
});

test("legacy snapshot bytes are retained without preview scope caps or invented actor identity", () => {
  const value = detail();
  Object.assign(value.after, { grants: [{ id: "", tenant_id: " tenant\n", agent_id: " agent ", connector: "x".repeat(300), tools: { allow: Array(200).fill(" padded\ttool ") }, created_at: "0001-01-01T00:00:00Z" }] });
  const parsed = parsePolicyHistoryDetail(value, uuid("2"));
  assert.ok(parsed);
  assert.equal(parsed.after?.grants[0].tenant_id, " tenant\n");
  assert.equal(parsed.after?.grants[0].tools?.allow?.length, 200);
  assert.match(JSON.stringify(parsed.after), /tenant\\n/);
  assert.match(policyHistoryActor({ ...meta(), kind: "bootstrap", actor: { identity: "untrusted guessed creator", provenance: "unknown", auth_mode: null } }), /^Unknown/);
  assert.doesNotMatch(policyHistoryActor({ ...meta(), actor: { identity: "guessed", provenance: "unknown", auth_mode: null } }), /guessed/);
  assert.match(policyHistoryActor({ ...meta(), actor: { identity: "exact\nidentity", provenance: "authenticated", auth_mode: "verified_principal" } }), /exact\\nidentity/);
  const manySmallRows = { ...value, after: { grants: Array(10001).fill({ id: "", tenant_id: "", agent_id: "", connector: "" }), mandatory_hitl: [] } };
  assert.ok(parsePolicyHistoryDetail(manySmallRows, uuid("2")));
  assert.equal(parsePolicyHistoryDetail({ ...value, after: { grants: null, mandatory_hitl: [] } }, uuid("2")), null);
});

test("restore provenance is optional on replacement records and cannot turn history into execution authority", () => {
  const value = { ...detail(), entry: { ...meta(), kind: "replace", restore_from_publication_id: uuid("9") } };
  assert.equal(parsePolicyHistoryDetail(value, uuid("2"))?.entry.restore_from_publication_id, uuid("9"));
  for (const patch of [{ restore_from_publication_id: null }, { restore_from_publication_id: "bad" }, { kind: "bootstrap" }, { kind: "grant_delete" }]) assert.equal(parsePolicyHistoryDetail({ ...value, entry: { ...value.entry, ...patch } }, uuid("2")), null);
  assert.equal(parsePolicyHistoryDetail({ ...value, authorizes_execution: true }, uuid("2")), null);
});
