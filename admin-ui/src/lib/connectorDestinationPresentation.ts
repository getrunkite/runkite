/** Describe server-reported configuration without inventing health or rollout. */
export function connectorDestinationPresentation(value: unknown) {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    return unreportedPolicy();
  }
  const policy = value as Record<string, unknown>;
  if (
    !policyText(policy.name) || !policyText(policy.revision) ||
    policy.proxy_mode !== "direct" || policy.scope !== "mcp_oauth_http"
  ) {
    return unreportedPolicy();
  }
  return {
    reported: true,
    label: "Configured",
    name: policy.name as string,
    revision: policy.revision as string,
    description: "Direct MCP/OAuth HTTP routing. Configuration only; no connection health check.",
  };
}

function policyText(value: unknown): value is string {
  return typeof value === "string" && /^[\x20-\x7e]{1,128}$/.test(value) && value.trim() === value;
}

function unreportedPolicy() {
  return {
    reported: false,
    label: "Not reported",
    name: "",
    revision: "",
    description: "The server did not report a supported destination policy.",
  };
}
