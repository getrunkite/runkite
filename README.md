# Runkite

**Keep your agent framework. Share the control plane.**

A self-hosted control plane for AI agents, with shared tool policy, human
approvals, crash recovery and operation history. One Go server includes the
Admin UI. Separate Python or Node.js runners execute your agent's SDK loop.

[![CI](https://github.com/getrunkite/runkite/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/getrunkite/runkite/actions/workflows/ci.yml?query=branch%3Amain) [![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE) [![PyPI](https://img.shields.io/pypi/v/runkite-runner)](https://pypi.org/project/runkite-runner/) [![npm](https://img.shields.io/npm/v/runkite-runner)](https://www.npmjs.com/package/runkite-runner) [![GHCR](https://img.shields.io/badge/GHCR-getrunkite%2Frunkite-blue)](https://github.com/getrunkite/runkite/pkgs/container/runkite)

[Quick start](#quick-start) · [Website](https://getrunkite.com/) · [Documentation](https://getrunkite.com/support/) · [Examples](examples/) · [Downloads](https://getrunkite.com/downloads/)

[Watch the 24-second tour](https://getrunkite.com/#product-video) or
[follow a run from client to runner](https://getrunkite.com/#execution).
[Try a $500 refund](https://getrunkite.com/#refund-demo),
[change the amount after approval](https://getrunkite.com/#refund-amount),
or [check a refund after a timeout](https://getrunkite.com/#refund-timeout).
These examples run in your browser without an account.

**Alternate website:** [getrunkite.github.io/runkite](https://getrunkite.github.io/runkite/)
serves the docs, recorded previews and verified downloads independently of the
custom domain. Both websites are static; run the control plane yourself.

**Security update in v0.12.2.** The control plane uses OpenTelemetry Go
1.48.0 for trace export. [Upgrade each replica](docs/ops-runbook.md#v0122-tracing-upgrade)
and run `npm ci` if you use the [Gemini LangGraph.js example](examples/gemini/langgraphjs_agent).

**What changed in v0.12.1?** When a LangGraph.js run pauses twice,
the runner rejects an answer carrying the first question’s ID. For parallel questions,
send the [current interrupt ID or a map of IDs](docs/runners.md#typescript-interrupt-compatibility).
The managed AI SDK runner now uses `ai@7.1.7`. See the [upgrade and rollback notes](CHANGELOG.md).

**Upgrading to [v0.12.1](https://github.com/getrunkite/runkite/releases/tag/v0.12.1)**
requires matching planes and runners. Preserve backups, approvals and
evidence of uncertain outcomes. There is no new Runkite-managed SQL
migration from v0.12.0. Before rolling back the TypeScript runner,
[finish tasks with grouped interrupts](docs/runners.md#typescript-interrupt-compatibility)
on the newer runner.

If upgrading from before v0.12.0, switch custom Compose services to the
[native readiness check](docs/deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
when replacing the control-plane image.
Older deployments crossing the 0.11.0 boundary require stopped writers, restorable backups,
Postgres/SQLite migration 24 or MySQL migration 25, and matching enforcing
planes, runners and custom integrations. Preserve approvals and reconcile
uncertain effects. Automatic SQL downgrade is refused. Read the
[coordinated upgrade procedure](docs/ops-runbook.md#v0110-policy-authority-upgrade)
before replacing a component.

## Why Runkite

- **Govern connector calls:** apply grants, destination rules, credential resolution and human approval where calls use Runkite's gate.
- **Review policy changes:** on SQL backends, preview declared cases, publish against explicit preconditions, inspect revision history and restore content as a fresh generation.
- **Choose recovery per agent:** retry with `reclaim`, or hold uncertain dispatched work for reconciliation with `reconcile`.
- [Investigate an operation](docs/admin.md#operator-timeline) across approvals, attempts and unknown outcomes. Export bounded, redacted evidence.
- **Interpret credential health:** separate registration, lifecycle and explicit provider observations from actual service access.
- **Operate your agents:** inspect runs in Admin, track reported usage and estimated cost, and export operational traces to your own backend.

## Choose an integration path

- **Run through Runkite.** Your app creates Threads/Runs; a separate framework runner executes the SDK loop. Runkite manages admission, streaming, cooperative cancellation and recovery. Start with the quickstart below.
- **Keep execution in your app.** Ask the decision API before a tool call using the independent Python or JavaScript `runkite-governance` helper. Your app executes after allow and owns pending continuation and idempotency. This path creates no managed Thread/Run and applies no run kill switch, break-glass or spend cap. See [app-owned governance](docs/app-owned-governance.md).

The components are a **Go control plane**, **Python/Node.js managed runners**
(`runkite-runner`), and **Python/JavaScript decision helpers**
(`runkite-governance`). A managed Node.js runner does not require the governance
helper. Choose binaries, images or registry packages through the
[installation map](https://getrunkite.com/support/install.html#packages).

## Quick start

**Using Docker Compose?** [Build a local starter](https://getrunkite.com/setup/)
([GitHub Pages mirror](https://getrunkite.github.io/runkite/setup/)) for Python
or TypeScript. Extract the project, run `docker compose up -d --wait`, then
use its README to verify the reply and open Try agent. Docker pulls the
matching images from GHCR. The demo is local, unauthenticated and disposable.
Runkite v0.12.0 adds [Run checks](docs/admin.md#playground) in
Try agent to show when a successful run left a tool waiting for approval.
The Admin UI includes local Playground exercises for
[model gateway usage](docs/admin.md#model-gateway),
[approval signatures and evidence](docs/admin.md#approval-evidence)
and [manual coding activity counts](docs/admin.md#coding-activity).
These examples work without a model key, a live approval or an editor connection.

Run a local echo agent without a model API key. This source-build walkthrough
uses **Git, Make, Go 1.26.12+ and Python 3.12+** (`python3`). Prebuilt Linux/macOS
[binaries](https://getrunkite.com/downloads/) and [container setup](docs/deployment.md)
are also available. Check `python3 --version` first. If it is older than 3.12,
use your installed newer executable (for example, `python3.14`) in the
virtual-environment command below.

Use fresh terminals without backend or credential settings from another Runkite
deployment. This example uses local SQLite and in-process transport without
authentication. The dev server listens on all interfaces. Use an isolated
machine or block inbound access to ports 2026 and 50051. See the
[production guide](https://getrunkite.com/support/production.html)
for Postgres + Redis, client authentication, runner tokens and TLS.

**Terminal 1: build the matching release and leave the plane running.**

```bash
git clone --branch v0.12.1 --depth 1 \
  https://github.com/getrunkite/runkite.git runkite-v0.12.1
cd runkite-v0.12.1
CGO_ENABLED=0 make build
./runkite dev --config examples/echo_agent/langgraph.json \
  --port 2026 --grpc-port 50051
```

**Terminal 2: from that same checkout, install and start the matching runner.**

```bash
python3 -m venv .venv
.venv/bin/python -m pip install "runkite-runner==0.12.1"
.venv/bin/runkite-runner --config examples/echo_agent/langgraph.json \
  --grpc-address 127.0.0.1:50051 --http-address http://127.0.0.1:2026
```

**Terminal 3: after the runner starts, submit a run and wait for its result.**

```bash
curl -fsS --max-time 60 http://127.0.0.1:2026/runs/wait \
  -H 'Content-Type: application/json' \
  -d '{"agent_id":"echo_agent","input":{"messages":[{"role":"user","content":"Hello, Runkite!"}]}}' \
  | python3 -m json.tool
```

Look for `run.status: "success"` and a final `values.messages` entry containing
`"Hello, Runkite!"`. Open **http://localhost:2026/admin/** to inspect the retained
run. Stop the plane and runner with Ctrl+C when finished.

[Full walkthrough](docs/quickstart.md) · [Client requests and streaming](docs/client-sdk.md) · [Production deployment](docs/deployment.md)

<a id="see-the-real-admin"></a>

### See the Admin UI

<details>
<summary>Recorded walkthrough with sample data</summary>

<p align="center">
  <img src="docs/assets/admin-walkthrough.gif" alt="Recorded Runkite Admin walkthrough with sample agents, runs, connectors, approvals and audit." width="920" loading="lazy" />
</p>

</details>

Admin ships inside the control-plane binary. The [shared demo](https://getrunkite.com/admin/)
is currently offline; the [demo guide](https://getrunkite.com/support/try.html)
and recorded walkthrough remain available. Use your local instance to interact
with the UI.

### Bring your framework

Published managed runner profiles cover **LangGraph, LangGraph.js, Vercel AI
SDK, Microsoft Agent Framework, OpenAI Agents SDK, Pydantic AI and Google ADK**.
Use each profile's [installation instructions and supported feature subset](https://getrunkite.com/support/sdk-integration.html).
The Python SDK profiles require optional extras; the stock Python image keeps
its LangGraph default. CrewAI, LlamaIndex, AutoGen and plain LangChain adapters
remain checkout-only. See [Runners](docs/runners.md).

Check each tool call before it runs with the [Strands Agents middleware](examples/governance_strands/README.md)
or the [FastMCP server decorator](examples/governance_fastmcp/README.md).
Both Python examples are in the v0.12.1 checkout and use the existing decision API.
Your agent or server keeps control of execution.

Connect **promptfoo** evaluations, **Langflow/Trinity** specialist callers,
**AG-UI/AI SDK UI** chat bridges, **Langfuse/OTLP** traces or **vLLM Semantic
Router** through the [integrations guide](https://getrunkite.com/support/integrations.html).
Each guide states setup, tested scope and availability. Caller applications and
UI bridges remain checkout examples; the OpenShell bridge remains experimental.

## Architecture

The plane retains operational state and coordinates work. Framework runners
pull assignments over Runkite's gRPC Runner Protocol and report events/results;
clients use the Agent Protocol HTTP/SSE/WebSocket surface. Model calls originate
in the runner or your app. The Supported HA backend pair is **Postgres + Redis**;
other backends have explicit [support tiers](docs/architecture.md#backend-support-tiers).

<p align="center">
  <img src="docs/assets/runkite-overview.svg" alt="Managed agents create Threads and Runs through separate runners. App-owned loops request individual tool decisions without creating managed runs." width="1120" />
</p>

[Architecture and run flow](docs/architecture.md) · [Runner Protocol](runner-protocol/PROTOCOL.md) · [Agent delegation](docs/a2a.md) · [MCP interface](docs/mcp-server.md)

<a id="what-runkite-is-not"></a>

## Boundaries

Connector and decision policy applies to cooperating gated calls. Local tools
and direct model requests need their own controls. Cancellation is cooperative;
external writes need target-side idempotency and reconciliation. Reported usage
and estimated cost are separate from provider-verified billing or a hard sandbox
budget. Standard runners are not automatically sandboxed.

Read [trust and governance](docs/trust-governance.md),
[known limitations](docs/limitations.md) and the
[assessment status](docs/security-assessment.md) before production use.

<a id="security-completion-in-current-source-unreleased"></a>
<a id="security-controls-introduced-in-v070"></a>
<a id="identity-and-distribution-in-v080-source"></a>
<a id="identity-and-distribution-in-v080"></a>

## Documentation

- **Build:** [Quickstart](docs/quickstart.md), [clients](docs/client-sdk.md), [configuration](docs/configuration.md), [authentication](docs/auth.md).
- **Operate:** [Admin](docs/admin.md), [connectors](docs/connectors.md), [operations and upgrades](docs/ops-runbook.md), [API reference](docs/api.md).
- **Understand decisions:** [Engineering notebook](docs/internal/engineering-notebook/README.md), [focused design records](docs/README.md), [release history](CHANGELOG.md).
- [v0.12.1 publication record](docs/internal/release-verification-v0121.md), [feature map](https://getrunkite.com/support/feature-map.html), [downloads and checksums](https://getrunkite.com/downloads/).

## Development

Start with [CONTRIBUTING.md](CONTRIBUTING.md) for prerequisites and the full
validation workflow. Common targets:

```bash
make test                 # SQLite/in-process tests and protocol fixtures
make smoke-governance     # Governance checks on Postgres
make test-e2e             # Binary + runner end to end
```

## Contributing

Contributions and bug reports are welcome. Read [Contributing](CONTRIBUTING.md),
the [Code of Conduct](CODE_OF_CONDUCT.md), [governance](GOVERNANCE.md) and
[maintainer responsibilities](MAINTAINERS.md). Report security issues privately
through [SECURITY.md](SECURITY.md).

## License

[Apache-2.0](LICENSE). Copyright 2026 Sharan Harsoor. See [NOTICE](NOTICE) for
attribution and third-party terms. Published v0.6.0 and earlier artifacts retain
their shipped [BUSL-1.1 terms](https://github.com/getrunkite/runkite/blob/v0.6.0/LICENSE);
see the [license transition record](docs/internal/apache-2.0-transition.md).
