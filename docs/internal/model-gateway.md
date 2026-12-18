# Can an existing model gateway carry a managed run?

**Decision, December 18, 2026.** Keep model routing in the application's
SDK client. This pilot found no reason to put a second proxy in the control
plane. A real LiteLLM gateway carried streaming replies and enough information
for Runkite to estimate usage on one explicitly configured route. The SDK
defaults on that route delivered text without usable counts.

## What we ran

A freshly installed Python runner wheel used OpenAI Agents 0.24.0,
`OpenAIChatCompletionsModel` and a local LiteLLM 1.109.5 proxy. The proxy
resolved two aliases against a deterministic Chat Completions HTTP server.
The upstream simulated model output, including a final usage chunk. We ran
the Go control plane with SQLite, the in-process queue, two test tenants
and fictional rates. No provider account, hosted inference or production
run history was involved.

The [agent](../../scripts/model-gateway/agent.py) configures the client.
The [test](../../scripts/model-gateway/qualify.py) owns the disposable
gateway, stream and assertions. It compares the results with the
[public examples](../../admin-ui/src/lib/gatewayPilot.json) used by
[Admin](../admin.md#model-gateway). The browser only reads these examples.
A green UI test alone cannot qualify a gateway.

| Case | Point of decision | Observed result |
| --- | --- | --- |
| Usage requested | SDK sent `stream_options.include_usage` | Two text fragments, 10 input and 4 output tokens. One usage row for tenant A under `pilot-priced`. |
| SDK defaults | Same route, no explicit stream usage request | Same text for tenant B. Unknown counts, zero stored estimate and `usage_unmetered`. |
| Missing price | Tenant B used `pilot-unpriced` | Counts arrived. No matching rate, zero stored estimate and `usage_unpriced`. |
| Budget reached | Runkite checked tenant A and the original agent on a subsequent create | HTTP 403 and `budget_exceeded`. No run, outgoing SDK request or additional usage row. |
| Unknown alias | Runkite admitted the run, LiteLLM rejected `pilot-missing` | Gateway HTTP 400, no upstream request, run error and an unmetered row. |

## Why those distinctions matter

- **Streaming.** The upstream holds its finish and usage frames until
  Runkite delivers both text fragments. A buffered final answer cannot
  satisfy this check. With `ModelSettings(include_usage=True)` on the
  agent, the SDK requested streaming usage. The default client omitted that
  option. A successful stream alone says nothing about its final counts.
- **Attribution.** A per-request random ID in `x-litellm-call-id` matched
  the returned header. The fixture links it to the run locally. A caller
  can choose this ID, so it confers no authority. The harness checks the
  other tenant gets HTTP 404 and verifies the original tenant, agent and
  run in SQLite. These checks cover Runkite access only. The disposable
  proxy has one shared test credential and does not test gateway tenancy.
- **Pricing.** The upstream received `fixture-a`. The finished run and SQL row
  identified `pilot-priced`. At $1 per thousand input and $2 per thousand
  output, (10 × 1 + 4 × 2) / 1,000 gives $0.018. A shared alias could hide
  different backend rates. A positive cost normalized by the runner takes
  precedence in the [pricebook](../../internal/finops/pricebook.go).
  The pilot tested the estimate path only. An unmetered row can also
  describe a failed call. Check the run result before inferring a reply.
- **Policy.** With no reservation, the first estimate exceeded the $0.010
  daily limit. The next admission stopped before dispatch. Keep provider
  limits, model permissions and retries at the gateway. Runkite admission
  cannot constrain every HTTP request a running agent makes.

Across five cases, four SDK requests led to three model calls and four
usage rows. Re-reading the finished runs left one row per admitted run.
The test uses an authenticated disposable proxy and a local-only upstream.
Never use a gateway administrator credential for a deployed worker.

## Repeat the pilot

Use an isolated development machine or container with Go, Python 3.12
and uv. Block inbound access from other hosts. The shared test harness
starts the Go dev server with known test credentials and HTTP and gRPC
listeners on all interfaces. Only the proxy and model bind to loopback.
Run from the repository root. Leave
`RUNKITE_TEST_POSTGRES_DSN` and `RUNKITE_TEST_REDIS_URL` unset. Package
installation may need network access. The test creates a short-lived
random proxy key in memory.
Keep the gateway dependencies separate from the runner.

```sh
(
  set -eu
  pilot="$(mktemp -d)"
  trap 'rm -rf "$pilot"' EXIT
  go build -o "$pilot/runkite" ./cmd
  go build -o "$pilot/seed" ./python/adapters/openai_agents_adapter/e2e_seed
  uv build --python python3.12 --wheel --out-dir "$pilot/wheel" python
  uv venv --python python3.12 "$pilot/gateway"
  uv pip install --python "$pilot/gateway/bin/python" 'litellm[proxy]==1.109.5'
  uv venv --python python3.12 "$pilot/test"
  uv pip install --python "$pilot/test/bin/python" httpx
  RUNKITE_TEST_BINARY="$pilot/runkite" \
  RUNKITE_TEST_SEED_BINARY="$pilot/seed" \
  RUNKITE_TEST_RUNNER_WHEEL="$pilot/wheel" \
  PILOT_LITELLM="$pilot/gateway/bin/litellm" \
    "$pilot/test/bin/python" -B scripts/model-gateway/qualify.py
)
```

Expect five named passes and a final `OK`. The runner extra installs in
another clean environment. No proxy package is added to the product or
the default CI pipeline. On drift, inspect the request options, gateway
status, streamed messages and SQL row before changing any example.

## Before recommending another route

Repeat with the intended gateway version, least-privilege project keys,
redaction settings, SDK and model. Verify provider-side tenant separation,
permitted routes, interrupted streams, retries and failover, then reconcile
the resulting counts and charges against that provider. Responses API,
other adapters, live provider invoices and production availability remain
untested here. Revisit a built-in proxy only if a real deployment needs
an enforcement point an existing gateway cannot supply.

[LiteLLM configuration reference](https://docs.litellm.ai/docs/proxy/configs)
and [operator checks](../../site/support/finops.html#model-gateway).
