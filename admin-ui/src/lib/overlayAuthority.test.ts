import assert from "node:assert/strict";
import test from "node:test";
import { overlayAuthorityPresentation, parseOverlayAuthority, sameOverlayAuthority } from "./overlayAuthority.ts";

const head = () => ({ lineage_id: "00000000-0000-4000-8000-000000000001", generation: "9007199254740993", publication_id: "00000000-0000-4000-8000-000000000002", content_digest: `policy-content-v1-${"a".repeat(64)}`, rows_fingerprint: "g:0|m:0", committed_at: "2026-12-04T09:00:00Z" });
const sql = () => ({ mode: "sql_publication", head: head() });

test("missing authority is not reported, not a fabricated content-only or SQL binding", () => {
  assert.equal(overlayAuthorityPresentation(undefined), "not_reported");
  for (const value of [null, {}, [], { mode: "future", head: null }, { mode: "sql_publication", head: null }, { mode: "content_only" }, { mode: "content_only", head: head() }, { mode: "content_only", head: null, future_private: "secret" }]) assert.equal(overlayAuthorityPresentation(value), "unknown");
  assert.equal(overlayAuthorityPresentation({ mode: "content_only", head: null }), "content_only");
});

test("SQL applied identity requires the complete supported tuple and exact decimal generation", () => {
  const valid = sql();
  assert.equal(parseOverlayAuthority(valid)?.head?.generation, "9007199254740993");
  for (const field of Object.keys(valid.head)) assert.equal(parseOverlayAuthority({ ...valid, head: { ...valid.head, [field]: undefined } }), null, field);
  for (const change of [{ lineage_id: "00000000-0000-0000-0000-000000000000" }, { publication_id: "wrong" }, { generation: "0" }, { generation: 9007199254740992 }, { generation: "01" }, { generation: "9223372036854775808" }, { content_digest: "unknown" }, { rows_fingerprint: "g:0Xm:0" }, { committed_at: "2026-02-30T00:00:00Z" }, { future_private: "secret" }]) assert.equal(parseOverlayAuthority({ ...valid, head: { ...valid.head, ...change } }), null);
  assert.equal(overlayAuthorityPresentation(valid), "sql_publication");
});

test("authority projection is independently copied and equality binds every baseline field", () => {
  const original = sql(), parsed = parseOverlayAuthority(original)!;
  original.head.generation = "1";
  assert.equal(parsed.head?.generation, "9007199254740993");
  assert.equal(sameOverlayAuthority(sql(), sql()), true);
  assert.equal(sameOverlayAuthority(undefined, undefined), true);
  assert.equal(sameOverlayAuthority({ mode: "content_only", head: null }, { mode: "content_only", head: null }), true);
  assert.equal(sameOverlayAuthority(undefined, sql()), false);
  assert.equal(sameOverlayAuthority(sql(), undefined), false);
  assert.equal(sameOverlayAuthority(sql(), { mode: "content_only", head: null }), false);
  for (const change of [{ generation: "1" }, { publication_id: "00000000-0000-4000-8000-000000000003" }, { content_digest: `policy-content-v1-${"b".repeat(64)}` }, { committed_at: "2026-12-04T09:00:01Z" }]) assert.equal(sameOverlayAuthority(sql(), { ...sql(), head: { ...head(), ...change } }), false);
});
