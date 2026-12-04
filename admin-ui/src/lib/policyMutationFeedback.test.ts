import assert from "node:assert/strict";
import { test } from "node:test";
import { api } from "../api/client.ts";
import { policyMutationFeedback } from "./policyMutationFeedback.ts";

test("successful writes with pending refresh produce a warning instead of enforcement success", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => Response.json({ id: "grant-one" }, {
    status: 201, headers: { "X-Runkite-Policy-Reload": "pending" },
  });
  try {
    const result = await api.postWithMeta<{ id: string }>("/policy-grants", {});
    const feedback = policyMutationFeedback("Grant created", result.policyReload, result.data.id);
    assert.equal(feedback.kind, "warning");
    assert.match(feedback.title, /Grant created.*local refresh pending/);
    assert.match(feedback.description, /grant-one.*committed to SQL/);
    assert.match(feedback.description, /last applied snapshot remains in use/);
    assert.match(feedback.description, /Background synchronization will retry/);
    assert.match(feedback.description, /Other replicas are not acknowledged/);
    assert.doesNotMatch(feedback.description, /within|15 seconds|fleet-wide|effective everywhere/);
  } finally {
    globalThis.fetch = original;
  }
});

test("bodyless deletes retain disabled warning and do not claim that a policy engine refreshed", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => new Response(null, {
    status: 204, headers: { "X-Runkite-Policy-Reload": "disabled" },
  });
  try {
    const result = await api.delWithMeta<void>("/mandatory-hitl/rule-one");
    const feedback = policyMutationFeedback("Rule deleted", result.policyReload, "rule-one");
    assert.equal(feedback.kind, "warning");
    assert.match(feedback.title, /Rule deleted.*disabled/);
    assert.match(feedback.description, /Change committed to SQL/);
    assert.match(feedback.description, /no enabled policy engine/);
    assert.doesNotMatch(feedback.description, /Snapshot applied|will retry/);
  } finally {
    globalThis.fetch = original;
  }
});

test("applied feedback acknowledges only the responding replica", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => Response.json({ id: "rule-one" }, {
    headers: { "X-Runkite-Policy-Reload": "applied" },
  });
  try {
    const result = await api.putWithMeta("/mandatory-hitl/rule-one", {});
    const feedback = policyMutationFeedback("Rule updated", result.policyReload);
    assert.equal(feedback.kind, "success");
    assert.equal(feedback.title, "Rule updated");
    assert.match(feedback.description, /applied on this replica/);
    assert.match(feedback.description, /Other replicas synchronize separately/);
    assert.doesNotMatch(feedback.description, /immediate|all replicas|fleet-wide|15 seconds/);
  } finally {
    globalThis.fetch = original;
  }
});

test("older servers and unknown headers leave local enforcement unconfirmed", async () => {
  const original = globalThis.fetch;
  try {
    for (const headers of [{}, { "X-Runkite-Policy-Reload": "newer-server-status" }]) {
      globalThis.fetch = async () => Response.json({ id: "grant-one" }, { headers });
      const result = await api.putWithMeta("/policy-grants/grant-one", {});
      const feedback = policyMutationFeedback("Grant updated", result.policyReload);
      assert.equal(feedback.kind, "info");
      assert.match(feedback.description, /did not report a local policy reload status/);
      assert.match(feedback.description, /Verify enforcement on the target replica/);
      assert.doesNotMatch(feedback.description, /Snapshot applied|will retry|disabled/);
    }
  } finally {
    globalThis.fetch = original;
  }
});
