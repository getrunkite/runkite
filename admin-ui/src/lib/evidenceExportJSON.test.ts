import assert from "node:assert/strict";
import { test } from "node:test";
import { parseUniqueEvidenceJSON } from "./evidenceExportJSON.ts";

test("raw download validation rejects duplicate keys including escaped and nested aliases", () => {
  for (const raw of ['{"event":{"args":"hidden"},"event":{"safe":true}}', '{"schema_version":999,"schema_version":1}', '{"a":1,"\\u0061":2}', '{"array":[{"response":"hidden","response":null}]}']) assert.throws(() => parseUniqueEvidenceJSON(raw));
  assert.deepEqual(parseUniqueEvidenceJSON('{"a":[true,false,null,1e3,-1.2],"b":{"a":"escaped\\\" value"}}'), { a: [true, false, null, 1000, -1.2], b: { a: 'escaped" value' } });
});

test("malformed, trailing, nonfinite and deeply nested JSON cannot be saved as evidence", () => {
  for (const raw of ['{"a":01}', '{"a":true,}', '{"a":"bad\\x"}', '{"a":1e999}', 'null {}', '['.repeat(18) + '0' + ']'.repeat(18)]) assert.throws(() => parseUniqueEvidenceJSON(raw));
});
