import assert from "node:assert/strict";
import { test } from "node:test";
import { connectorDestinationPresentation } from "./connectorDestinationPresentation.ts";

test("supported metadata describes configured direct routing without asserting reachability", () => {
  const result = connectorDestinationPresentation({
    name: "private-services", revision: "review-2", proxy_mode: "direct", scope: "mcp_oauth_http",
  });
  assert.equal(result.reported, true);
  assert.equal(result.label, "Configured");
  assert.equal(result.name, "private-services");
  assert.equal(result.revision, "review-2");
  assert.match(result.description, /MCP\/OAuth HTTP/);
  assert.match(result.description, /no connection health check/);
  assert.doesNotMatch(result.description, /reachable|healthy|all replicas|all traffic|Vault|sandbox/);
});

test("absent metadata from an older server leaves the policy unreported", () => {
  for (const value of [undefined, null, [], "configured", false]) {
    const result = connectorDestinationPresentation(value);
    assert.equal(result.reported, false);
    assert.equal(result.label, "Not reported");
    assert.doesNotMatch(result.description, /disabled|unprotected|not configured|Configured/);
  }
});

test("unknown scope or proxy metadata cannot inherit a configured label", () => {
  const known = { name: "private-services", revision: "review-2", proxy_mode: "direct", scope: "mcp_oauth_http" };
  for (const value of [
    { ...known, proxy_mode: "environment" },
    { ...known, scope: "all_networking" },
    { ...known, name: "" },
    { ...known, name: " padded" },
    { ...known, revision: null },
    { ...known, revision: " " },
    { ...known, name: "a".repeat(129) },
    { ...known, revision: "line\nbreak" },
  ]) {
    assert.equal(connectorDestinationPresentation(value).label, "Not reported");
  }
});
