import pilot from "./gatewayPilot.json" with { type: "json" };

// The opt-in Python pilot checks these public observations against a real gateway and SQLite.
const guidance: Record<string, { label: string; explanation: string; action: string }> = {
  priced: {
    label: "Usage requested",
    explanation: "LiteLLM routed pilot-priced to fixture-a. Runkite recorded the alias and used its fictional rates of $1 per 1,000 input tokens and $2 per 1,000 output tokens.",
    action: "Match the model ID in terminal usage to your pricebook. Compare estimates with the provider bill separately.",
  },
  defaults: {
    label: "SDK defaults",
    explanation: "The same route returned the same text. Without an explicit usage request, the runner flagged missing counts and the control plane recorded usage_unmetered.",
    action: "For this Chat Completions client, try ModelSettings(include_usage=True). Verify counts on the finished run and in Spend.",
  },
  unpriced: {
    label: "Missing price",
    explanation: "The counts reached Runkite, but pilot-unpriced had no matching rate in the populated pricebook. The usage_unpriced alert explains the zero estimate.",
    action: "Add a rate for the reported alias and check a new run. A missing price tells you nothing about the actual bill.",
  },
  budget: {
    label: "Budget reached",
    explanation: "The earlier $0.018 estimate exceeded the $0.010 daily cap for this tenant and agent. Runkite refused the next run before the worker sent a request.",
    action: "Check the effective budget and settled spend first. The first call could exceed the cap before its usage arrived.",
  },
  unknown: {
    label: "Unknown alias",
    explanation: "Runkite admitted the run. LiteLLM rejected pilot-missing before it reached the model. The failed run has an unmetered record.",
    action: "Compare the requested alias with the gateway routes and correlate the request ID before retrying.",
  },
};

export const scenarios = pilot.map(sample => {
  const admitted = sample.gatewayStatus !== null;
  return {
    id: sample.id,
    ...guidance[sample.id],
    tenant: `Tenant ${sample.tenant}`,
    admission: admitted ? "Run created" : "403 · Budget exceeded",
    gateway: admitted ? `${sample.gatewayStatus} · ${sample.alias}` : "No request",
    stream: sample.upstream ? "2 text chunks" : "No model reply",
    usage: sample.tokens
      ? `${sample.tokens[0]} in · ${sample.tokens[1]} out`
      : admitted ? "Unmetered" : "No usage row",
    estimate: sample.usd !== null
      ? `$${sample.usd.toFixed(3)}`
      : sample.tokens ? "Unpriced" : admitted ? "Unknown" : "No estimate",
  };
});
