# runkite-runner


## Per-agent crash recovery (v0.11.0)

The matching plane captures operator configuration such as
`"crash_recovery": {"invoice": "reconcile"}` in each admitted run manifest.
The default `reclaim` preserves existing bounded recovery. `reconcile` first
recovers a matching terminal delivered to the plane; otherwise a possibly
executed dispatch becomes an explicit unknown-outcome `error` before another
executable attempt is admitted. An adapter-only receipt is not automatically
recovered in this conservative mode. Existing isolated-launch restrictions
remain stricter under both modes. Run callers cannot override the policy.

Use matching plane and runner builds, investigate retained evidence and explicitly
create new work only when appropriate. This adds no force-resume API, downstream
idempotency or process-kill guarantee. See the [recovery guide](https://getrunkite.com/support/run-recovery.html)
and [engineering contract](https://github.com/getrunkite/runkite/blob/main/docs/internal/crash-recovery-policy.md).

**TypeScript runner for [Runkite](https://github.com/getrunkite/runkite)** supports
LangGraph.js and optional AI SDK agents through the self-hosted
[Agent Protocol](https://github.com/langchain-ai/agent-protocol) control plane.

Same Runner Protocol as the [Python package on PyPI](https://pypi.org/project/runkite-runner/):
connect over gRPC, load graphs from `langgraph.json`, stream events and cancels,
optional Postgres checkpoints. `runner_kind`: `typescript-langgraphjs`.

Requires Node.js 22.19 or newer, matching the locked Undici HTTP client.

The unreleased tooling candidate selects tsx 4.23.16 and Node declarations
26.6.12 while retaining that runtime floor. The compiled LangGraph CLI now
registers its loader before importing TypeScript agents, including enums and
namespaces. Node declaration versions do not upgrade your Node executable or
runtime fetch implementation. See the
[loader qualification](https://github.com/getrunkite/runkite/blob/main/docs/internal/runner-tooling-refresh-dec2026.md).

## Native interrupt responses (unreleased source repair)

The source repair for [#168](https://github.com/getrunkite/runkite/issues/168)
preserves false, zero, empty string and null without changing the graph's
response schema. An explicit resume_command.interrupt_id must match a saved
native interrupt. Otherwise a falsy answer requires one pending interrupt;
missing or ambiguous saved state fails before graph execution. Missing response
is distinct from null. Existing native response maps remain supported.

Admin Boolean buttons supply an answer to graph code, which decides what runs
next. They are separate from connector approval. Use matching source-built
plane/runner revisions for this repair and inspect the actual run result.
Public v0.11.0 is unchanged. See the
[runner guide](https://github.com/getrunkite/runkite/blob/main/docs/runners.md#typescript-graph-compatibility-unreleased-source)
and [qualification record](https://github.com/getrunkite/runkite/blob/main/docs/internal/langgraph-scalar-resume.md).

The 0.10.0 package contract requires matching record-aware planes and workers.
Version 0.9.0 packages do not implement that contract. For source development,
build the plane from the same checkout and run this package with
`npm ci && npm run build`, then `node dist/cli.js` from its directory. Unpinned
registry installation below selects the available published version; check it
against the plane before upgrading. Follow the
[coordinated upgrade](../../docs/ops-runbook.md#assignment-identity-upgrade).

| | |
|---|---|
| **Install** | `npm install -g runkite-runner` |
| **CLI** | `runkite-runner` |
| **Control plane** | [GitHub Releases](https://github.com/getrunkite/runkite/releases) · `ghcr.io/getrunkite/runkite` |
| **Docs** | [Runners](https://github.com/getrunkite/runkite/blob/main/docs/runners.md) · [Site](https://getrunkite.com/) |
| **License** | [Apache-2.0](./LICENSE) |

This source revision is licensed under Apache-2.0. Previously published releases,
including v0.6.0, retain the license shipped with their artifacts. The license
change applies to this checkout and future releases; it does not republish an
existing npm or PyPI version. See `LICENSE` and `NOTICE`. Third-party dependencies
retain their own licenses.

## Quick start

```bash
npm install -g runkite-runner

runkite-runner \
  --config path/to/langgraph.json \
  --grpc-address 127.0.0.1:50051 \
  --http-address http://127.0.0.1:2026
```

From a clone: `npm ci && npm run build` then `npx runkite-runner --config …`.

Run `runkite-runner --help` (or `-h`) for options without loading an agent
configuration or connecting to the plane. `--concurrency` and
`RUNKITE_CONCURRENCY` accept positive decimal integers up to JavaScript's safe
integer limit; the flag overrides the environment variable.

| Variable | Purpose |
|----------|---------|
| `POSTGRES_DSN` | Direct-mode LangGraph.js checkpoints + store |
| `RUNNER_TOKEN` | Authenticate to the control plane |
| `RUNKITE_GRPC_URL` | gRPC address, overridden by `--grpc-address` |
| `RUNKITE_HTTP_URL` | HTTP address for proxy calls and checkpoint persistence |
| `RUNKITE_EXECUTION_POOL` | Registered execution pool, overridden by `--execution-pool` |
| `RUNKITE_CONCURRENCY` | Concurrent jobs per process (default `1`) |
| `OTEL_EXPORTER_OTLP_*` | Optional OpenTelemetry export |

For a registered pool, keep the framework selection and set
`--execution-pool NAME` (or `RUNKITE_EXECUTION_POOL=NAME`). The queue identity
becomes `pool-NAME`; `RUNNER_TOKEN` must match that pool's credential on the plane.
Set `RUNKITE_HTTP_URL` to the plane's HTTP endpoint and leave `POSTGRES_DSN`
unset for proxy persistence. Pool workers reject control plane database and
queue settings such as `REDIS_URL`; do not pass the plane's environment to the
worker. A pool credential identifies a worker fleet, not an attested sandbox.

For gRPC TLS with system trust, set `RUNKITE_GRPC_TLS=1`. Custom certificate
trust uses `RUNKITE_TLS_CA_FILE`; mutual TLS additionally uses
`RUNKITE_TLS_CLIENT_CERT_FILE` and `RUNKITE_TLS_CLIENT_KEY_FILE`. Use an HTTPS
HTTP endpoint for encrypted proxy traffic.
On Node.js 26 or newer, use a DNS gRPC address such as
`controlplane.example.com:50051` with a matching certificate DNS SAN. The
current `@grpc/grpc-js` sends IP literals as SNI, which Node.js 26 rejects.
TLS IP targets fail at startup with a diagnostic; certificate verification is
never disabled or redirected to an unrelated DNS name. HTTPS IP addresses with
a matching IP SAN are unaffected.

The TypeScript runner container is a runtime image. It installs production
dependencies, including the pinned optional AI SDK through the managed example,
and retains local `tsx` for loading `.ts` agents. It omits development compilers,
global `npm` and `npx`. To add agent dependencies, install them with
`npm ci --omit=dev` in a separate Node builder stage, then copy that agent's
source, configuration and `node_modules` into a derived runner image. Match
the runtime Node major version and target platform, especially for native
dependencies. The repository package manifests and locks retain development
tools for contributors.

## Features

- Dynamic `.ts` graph loading via `tsx` (no separate build step for agent code)
- Streaming, cancel (`WatchCancels`), interrupt / resume
- Postgres checkpointer when `POSTGRES_DSN` is set
- Thin OTel under the control plane’s `traceparent`

## Managed Vercel AI SDK agents

Optional AI SDK backend alongside LangGraph.js (from v0.5.8). Install
`ai@7.0.155` next to `runkite-runner`. Select it with `--framework ai-sdk`;
the default runner kind is `typescript-ai-sdk`.

```sh
# From this checkout
npm ci
npm run build
node dist/cli.js --framework ai-sdk --config path/to/langgraph.json \
  --grpc-address localhost:50051 --http-address http://localhost:2026
```

The config uses `runner_kind: "typescript-ai-sdk"` and the existing `graphs`
mapping. Each export is a per-run factory returning `AiSdkAgentDefinition`
settings, imported from `runkite-runner/ai-sdk`. The runner constructs the native
`ToolLoopAgent`; the Go plane dispatches it through the existing Runner Protocol.
It records real managed threads/runs and reports native provider token usage.

Native model/tool message history persists through the plane's run-bound opaque
checkpoint API, using TLS, tenant/kind credentials, original-record proof, generation headers and CAS.
Success and UI finish follow the confirmed state commit. A committed turn can be
replayed after reclaim without invoking its model or tools again. A crash before
that commit can still repeat an external side effect; use downstream idempotency.

Initial support is new text user turns and local tools with JSON results.
Native approval/resume, provider/client-executed tools, streaming tool outputs,
binary attachments, time travel and whole-run caching are unsupported. A fresh
turn uses the last successfully committed history; interrupted partial turns
are not resumable. On cancellation the adapter emits known completed-call usage
or an explicit unmetered marker. The plane can settle cancellation before those
trailing events arrive, so complete canceled-run accounting is not guaranteed.
Cancellation remains cooperative after a tool starts. Native tool execution uses `allowed_tools`
when provided, but connector grants still require the actual connector path.

The native checkpoint is bounded by the plane's 16 MiB limit. This backend also
limits the per-turn UI receipt to 8 MiB and final output to 3 MiB so it fits the
existing gRPC message envelope. Oversized turns fail instead of committing an
output that cannot be delivered or replayed.

See the [managed AI SDK example](../../examples/managed_ai_sdk/README.md) for a
working offline factory and an application-owned `useChat` stream bridge. That
bridge keeps browser authentication and server credentials in your app.

## Assignment identity upgrade (0.10.0 source contract)

Use matching proof-aware runners and control planes. Workers advertise
`assignment_identity_version=1` for GetJob and WatchCancels, validate the
assignment's `run_incarnation_id` before agent work, and echo it on heartbeats,
events, completion and bound HTTP calls. Internal helpers send
`X-Runkite-Run-Incarnation` alongside the public run ID and generation.
The plane rejects missing or mismatched proof rather than borrowing authority
from a replacement record.

Back up and drain all writers and active/queued work before upgrading every plane,
worker and custom store together. Apply Postgres/SQLite migration 23 or MySQL
migration 24 before traffic resumes; startup also migrates. Keep legacy unbound
accounting and receipts for explicit reconciliation, rather than rewriting their
identity to force execution.
The AI SDK committed receipt includes original identity: same-record reclaim
replays without another model/tool cycle; a different record with the same public
ID executes a fresh turn. A legacy same-ID receipt without proof fails closed,
while legacy history from a different run remains readable.
See the [operations guide](../../docs/ops-runbook.md) and
[engineering rationale](../../docs/internal/assignment-identity.md).

## Contributor formatting

From this package directory, install the locked tools and use the package scripts:

```sh
npm ci
npm run format:check
npm run format
```

The formatter is pinned to exact Prettier 3.10.3. Formatting covers `src/**/*.ts`,
including tests, with the existing 120-column configuration. Generated `dist/`
comes from `npm run build`. Keep source formatting and compiled-output checks
separate. A formatter update can change output even within a patch release;
review its diff and the linked example's copied runner declarations together.
The [qualification record](../../docs/internal/formatter-refresh-dec2026.md)
includes the current debug-check limitation, actual commands and acceptance scope.

## Links

- Homepage: https://getrunkite.com/
- Source: https://github.com/getrunkite/runkite/tree/main/typescript/runkite-runner
- Python twin: https://pypi.org/project/runkite-runner/
- Changelog: https://github.com/getrunkite/runkite/blob/main/CHANGELOG.md
- Limitations: https://github.com/getrunkite/runkite/blob/main/docs/limitations.md
