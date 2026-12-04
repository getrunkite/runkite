import assert from "node:assert/strict";
import { test } from "node:test";
import { api, ApiError, createSession, destroySession, getCSRFToken, setCSRFToken } from "./client.ts";

test("failed logout preserves the CSRF token until the server confirms session deletion", async () => {
  const original = globalThis.fetch;
  const seen: RequestInit[] = [];
  let status = 403;
  globalThis.fetch = async (_input, init) => {
    seen.push(init!);
    return new Response(null, { status });
  };
  try {
    setCSRFToken("active-session-csrf");
    await assert.rejects(destroySession(), (error: unknown) => error instanceof ApiError && error.status === 403);
    assert.equal(getCSRFToken(), "active-session-csrf");
    assert.equal(new Headers(seen[0].headers).get("X-CSRF-Token"), "active-session-csrf");
    status = 204;
    await destroySession();
    assert.equal(getCSRFToken(), null);
    assert.equal(seen[0].credentials, "include");
    assert.equal(seen[0].method, "DELETE");
    assert.equal(seen[0].redirect, "error");
  } finally {
    globalThis.fetch = original;
    setCSRFToken(null);
  }
});

test("network failure cannot claim that the server session ended", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => { throw new Error("network unavailable"); };
  try {
    setCSRFToken("active-session-csrf");
    await assert.rejects(destroySession(), /network unavailable/);
    assert.equal(getCSRFToken(), "active-session-csrf");
  } finally {
    globalThis.fetch = original;
    setCSRFToken(null);
  }
});

test("Admin GET forwards navigation cancellation while retaining cookie authentication", async () => {
  const original = globalThis.fetch;
  const controller = new AbortController();
  let seen: RequestInit | undefined;
  globalThis.fetch = async (_input, init) => {
    seen = init;
    return Response.json({ status: "success" }, { headers: { "X-Next-Cursor": "next" } });
  };
  try {
    const result = await api.getWithMeta("/runs", controller.signal);
    assert.equal(seen?.signal, controller.signal);
    assert.equal(seen?.credentials, "include");
    assert.equal(seen?.redirect, "error");
    assert.equal(result.nextCursor, "next");
  } finally {
    globalThis.fetch = original;
  }
});

test("login refuses redirects while sending its one-time credential", async () => {
  const original = globalThis.fetch;
  let seen: RequestInit | undefined;
  globalThis.fetch = async (_input, init) => {
    seen = init;
    return Response.json({ authenticated: true, auth_required: true });
  };
  try {
    await createSession("synthetic-test-credential");
    assert.equal(seen?.redirect, "error");
    assert.deepEqual(JSON.parse(seen!.body as string), { credential: "synthetic-test-credential" });
  } finally {
    globalThis.fetch = original;
  }
});

test("malformed structured API errors retain a string status message", async () => {
  const original = globalThis.fetch;
  globalThis.fetch = async () => Response.json({ message: { unexpected: true } }, { status: 503 });
  try {
    await assert.rejects(api.get("/runs"), (error: unknown) =>
      error instanceof ApiError && error.status === 503 && typeof error.message === "string" && error.message.includes("503"));
  } finally {
    globalThis.fetch = original;
  }
});

test("policy mutations retain local reload status, including bodyless deletes", async () => {
  const original = globalThis.fetch;
  const seen: { url: string; init: RequestInit }[] = [];
  const replies = [
    Response.json({ id: "grant-one" }, { status: 201, headers: { "X-Runkite-Policy-Reload": "pending" } }),
    Response.json({ id: "rule-one" }, { headers: { "X-Runkite-Policy-Reload": "applied" } }),
    new Response(null, { status: 204, headers: { "X-Runkite-Policy-Reload": "disabled" } }),
  ];
  globalThis.fetch = async (input, init) => {
    seen.push({ url: String(input), init: init! });
    return replies.shift()!;
  };
  try {
    setCSRFToken("synthetic-session-csrf");
    const created = await api.postWithMeta<{ id: string }>("/policy-grants", { id: "grant-one" });
    const updated = await api.putWithMeta<{ id: string }>("/mandatory-hitl/rule-one", { id: "rule-one" });
    const deleted = await api.delWithMeta<void>("/policy-grants/grant-one");
    assert.deepEqual(created.data, { id: "grant-one" });
    assert.equal(created.policyReload, "pending");
    assert.equal(updated.policyReload, "applied");
    assert.equal(deleted.policyReload, "disabled");
    assert.equal(deleted.data, undefined);
    assert.equal(deleted.nextCursor, null);
    assert.deepEqual(seen.map(({ init }) => init.method), ["POST", "PUT", "DELETE"]);
    assert.equal(seen[0].url, "/admin-api/policy-grants");
    assert.deepEqual(JSON.parse(seen[0].init.body as string), { id: "grant-one" });
    assert.deepEqual(JSON.parse(seen[1].init.body as string), { id: "rule-one" });
    for (const { init } of seen) {
      assert.equal(new Headers(init.headers).get("X-CSRF-Token"), "synthetic-session-csrf");
      assert.equal(init.credentials, "include");
      assert.equal(init.redirect, "error");
    }
  } finally {
    globalThis.fetch = original;
    setCSRFToken(null);
  }
});

test("missing or unknown reload metadata cannot imply applied policy", async () => {
  const original = globalThis.fetch;
  try {
    for (const value of [null, "", "APPLIED", "pending, applied", "future-status"]) {
      globalThis.fetch = async () => Response.json({ id: "grant-one" }, {
        headers: value === null ? {} : { "X-Runkite-Policy-Reload": value },
      });
      assert.equal((await api.postWithMeta("/policy-grants", {})).policyReload, null);
    }
    globalThis.fetch = async () => Response.json({ id: "grant-one" }, {
      headers: { "X-Runkite-Policy-Reload": "pending" },
    });
    assert.deepEqual(await api.post("/policy-grants", {}), { id: "grant-one" });
    assert.deepEqual(await api.put("/policy-grants/grant-one", {}), { id: "grant-one" });
    globalThis.fetch = async () => new Response(null, { status: 204 });
    assert.equal(await api.del("/policy-grants/grant-one"), undefined);
  } finally {
    globalThis.fetch = original;
  }
});

test("reload metadata never converts a rejected write into success or retries it", async () => {
  const original = globalThis.fetch;
  let requests = 0;
  globalThis.fetch = async () => {
    requests++;
    return Response.json({ message: "write refused" }, {
      status: 403, headers: { "X-Runkite-Policy-Reload": "pending" },
    });
  };
  try {
    await assert.rejects(api.putWithMeta("/policy-grants/grant-one", {}), (error: unknown) =>
      error instanceof ApiError && error.status === 403 && error.message === "write refused");
    assert.equal(requests, 1);
  } finally {
    globalThis.fetch = original;
  }
});
