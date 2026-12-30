# Runners

The v0.8.0 TypeScript runner requires Node.js 22.19 or newer, matching
its locked Undici HTTP client. Custom-CA and client-certificate HTTP calls use
the installed client's compatibility adapter for Node's built-in fetch.
An older build failing HTTPS with `UND_ERR_INVALID_ARG` and
`invalid onRequestStart method` needs the runner compatibility fix, rather than
weaker certificate checks. See the [transport design and regression](internal/node-fetch-tls-compatibility.md).

On Node.js 26 or newer, configure a DNS gRPC
endpoint with a matching certificate DNS SAN for TLS: the current
`@grpc/grpc-js` sends literal IP addresses as SNI, which Node.js 26 rejects.
Runkite reports this incompatibility at startup. HTTPS IP SAN verification is
unaffected. Use matching plane/runner revisions when enabling
the v0.8.0 strict workload identity profile. Its direct mTLS HTTP listener
also requires a trusted client certificate for Admin/public API access; see the
[public ingress boundary](internal/workload-identity.md#expiry-rotation-and-revocation).

> Deep dive moved from the root README. For a 60-second overview see the [root README](../README.md).

The v0.6.0 heartbeat update bounds each RPC to one second by default. A
hung request cannot block later renewals. Stopping a TypeScript loop cancels its
active call and suppresses late superseded callbacks. The normal heartbeat cadence
and reclaim age remain independent; partitions can still cause reclaim. Connector
helpers now use one operation deadline and explicit safe-renewal reasons, and
credential-bearing HTTP clients refuse redirects. See
[Connectors](connectors.md#deadlines-cancellation-and-retry-safety-v060).

## Identity and native checkpoint guard (v0.6.0)

The pre-execution status lookup now uses the assignment tenant and encodes the
run ID as one URL component. Empty tenant still selects `default`; nonempty
identities are preserved exactly. Raw printable ASCII headers remain compatible.
Unicode and legacy header-unsafe identities use `X-Runkite-Run-Id-B64` or
`X-Runkite-Tenant-Id-B64` with unpadded base64url UTF-8, omitting the corresponding
raw header. Upgrade the plane before runners that send these representations.
The status lookup remains advisory; this does not change its failure policy.

**Direct Postgres LangGraph now permits only the default tenant with thread IDs
without `:`.** Every named tenant is refused before graph factory, state access
or execution, even if its new identity is delimiter-safe: a legacy default thread
such as `acme:target` could otherwise be read by named tenant `acme` / `target`.
There is no trusted ownership marker on those old saver rows. Named LangGraph
tenants must use HTTP proxy checkpoints and explicitly resolve prior native
history. Safe default direct keys remain reachable without renaming.

Fresh shared memory still permits named tenants under its delimiter guard:
default-tenant thread IDs cannot contain `:`, named tenant IDs cannot contain `:`,
and tenant IDs cannot have outer whitespace or ASCII controls. Named-tenant memory
thread IDs may contain colons. Proxy checkpoints support all tenants without
these native saver restrictions. Managed AI SDK, Microsoft, OpenAI Agents,
Pydantic AI and Google ADK already use opaque HTTP state and are unaffected.

Default cron uses `cron:<name>` threads and must use proxy checkpoints too.
Unset runner `POSTGRES_DSN` and set `RUNKITE_HTTP_URL`. Switching modes imports no
native history and does not repair previously mixed data. Resolve ownership and
continuity explicitly before continuing; no blank-namespace or memory fallback
is automatic. See [upgrade guidance](ops-runbook.md#follow-up-identity-and-completion-upgrade)
and [engineering rationale](internal/atomic-results-and-identities.md).

The bridge also verifies the actual dequeued assignment's kind before advancing
its durable attempt or delivering input. Authenticated cross-kind misroutes are
rejected and generation-Nacked; trusted no-token local behavior is unchanged.
For NATS, choose kinds with distinct derived durable names: `.` maps to `_`, so
`a.b` and `a_b` conflict. An existing durable with a different filter now produces
an error instead of being retargeted. Reconcile queued work before a consistent
kind rename; no automatic consumer/history migration occurs.

In-process return/reclaim also keeps the original lease when its ready buffer is
full or the caller is already cancelled. These paths fail without blocking or
advancing a generation for an unqueued assignment, allowing normal later retry.
Memory still does not survive process exit.

## Install (published packages)


```bash
# Python — LangGraph runner (+ importable SDK)
pip install runkite-runner
runkite-runner --config path/to/langgraph.json \
  --grpc-address 127.0.0.1:50051 \
  --http-address http://127.0.0.1:2026

# TypeScript — LangGraph.js runner
npm install -g runkite-runner
runkite-runner --config path/to/langgraph.json \
  --grpc-address 127.0.0.1:50051 \
  --http-address http://127.0.0.1:2026
```

Pin with `==` / `@` when you need a fixed release. From a clone (dev),
`pip install -e python/` then `python -m runkite_runner` works the same way
(`PYTHONPATH=python python -m runkite_runner` also works once dependencies
are installed some other way, e.g. `uv pip install -e python/`); TypeScript's
`npx tsx src/cli.ts` needs `npm ci` in `typescript/runkite-runner/` first.
CrewAI, LlamaIndex, AutoGen and plain LangChain adapters under `python/adapters/`
remain checkout-only. Use `PYTHONPATH` as below after installing each adapter's
own dependencies. Python packages from v0.6.1 also provide the optional
`agent-framework`, `openai-agents`, `pydantic-ai` and `google-adk` install profiles
described below. Each has its own command and documented native-feature subset.

Configure the model gateway in the agent's SDK client. The control plane
assigns the run to a worker. The worker calls the gateway, which chooses the
upstream model. Runkite's agent aliases and the gateway's model aliases are separate.

In the [local LiteLLM pilot](internal/model-gateway.md), the managed Python
OpenAI Agents Chat Completions client needed `ModelSettings(include_usage=True)`
for usable streaming counts. The model ID in terminal usage was the gateway
alias. Check that ID and its pricebook rate in a finished test run before
relying on USD budgets. [Example agent](../scripts/model-gateway/agent.py)
uses a disposable test service and synthetic input only.

<a id="typescript-interrupt-compatibility-unreleased"></a>

### TypeScript interrupt compatibility

The v0.12.1 and v0.12.2 runners and their echo examples lock LangGraph.js 1.8.1 and checkpoint
1.2.3. The Postgres saver remains at 1.0.6. Install both projects from
their own lockfiles when testing a rolling upgrade.

LangGraph.js 1.8.1 groups interrupt writes by task. For each task with
one interrupt, the runner stores the original object in Postgres and
in the HTTP checkpoint proxy. The 1.4.21 reader can then match the saved
ID when resuming an explicit target or a response such as `false`.
This also covers parallel tasks that each pause on one interrupt.

The HTTP proxy keeps the latest interrupt and response history per task.
For sequential questions, a response must match the current question. Use
the ID from the latest `input.requested` event, or a native map of pending
IDs for parallel questions. With one visible prompt the runner targets its
ID, including for a `true` answer. An untargeted answer with more than one
pending prompt is rejected before the graph runs.

Finish nested approvals before changing runner versions when possible.
Multiple interrupts from a single task stay together in one row. Drain
those tasks on the newer runner before a rollback. Older readers expect
one interrupt object per row. This change only affects new writes and
does not migrate existing checkpoints.

<a id="typescript-graph-compatibility-unreleased-source"></a>

### TypeScript graph compatibility (v0.11.1)

The v0.11.1 [bounded tooling update](internal/runner-tooling-refresh-dec2026.md)
selects tsx 4.23.16 and Node types 26.6.12. The runtime minimum remains Node
22.19. Its compiled LangGraph command registers the loader before importing
TypeScript agents, including enums and namespaces; no parent tsx command is
required for that source-built CLI. Keep the graph project's dependencies
installed separately. A declaration update does not add newer Node APIs to an
older runtime. Public v0.11.0 retains its original compiled CLI behavior.

The v0.11.1 profile qualifies core 1.3.7, LangGraph.js 1.4.21,
checkpoint 1.1.6, Postgres saver 1.0.6 and SDK 1.12.10 on Node 22.19/26.11.
Direct LangChain family declarations use tilde bounds. Keep the graph project's
own installation and lock compatible too; loading a graph can resolve its local
packages independently from a globally installed runner. The stock echo example
has its own qualified lock. Inspect actual selections with
`npm ls @langchain/core @langchain/langgraph @langchain/langgraph-checkpoint`
in both installations. Graph 1.5+, checkpoint 1.2 and Postgres saver 1.1+ require
separate replay/storage qualification. This source profile does not update
published v0.11.0 packages or migrate existing native history.

The v0.11.1 [#168 repair](internal/langgraph-scalar-resume.md)
preserves literal `false`, `0`, `""` and `null` using the actual saved interrupt
ID. Supply a matching `resume_command.interrupt_id`, or omit it only when one
native interrupt is pending. Ambiguous or unavailable saved state fails before
graph execution. Existing native response maps remain supported; a missing
response is distinct from null. See [API shapes](api.md#native-interrupt-responses-unreleased-repair).
The earlier dependency-only baseline retains its reproduced scalar-false bug.

Admin Try Agent already sends Boolean decisions. The graph must implement the
meaning of that answer; the runner does not turn false into approval or enforce
a denial branch in arbitrary application code. The stock TypeScript approval
example now explicitly stops its synthetic action for false. Match each graph's
expected response schema and inspect the actual run result after resuming.

The published Python and TypeScript runner runtimes implement the same Runner
Protocol. The install commands above describe their LangGraph defaults. The
managed AI SDK backend described below ships in `runkite-runner` from `v0.5.8`
(`--framework ai-sdk`). The optional peer is `ai@7.0.155` for v0.12.0 and
`ai@7.1.7` for v0.12.1 or v0.12.2.

| | Python (`python/runkite_runner/`) | TypeScript (`typescript/runkite-runner/`) |
|---|---|---|
| Framework | LangGraph | LangGraph.js |
| `runner_kind` | `python-langgraph` (default) | `typescript-langgraphjs` |
| gRPC client | `grpcio` | `@grpc/grpc-js` + `@grpc/proto-loader` (dynamic proto loading, no codegen step) |
| Checkpoint direct mode | `AsyncPostgresSaver` | `PostgresSaver` (`@langchain/langgraph-checkpoint-postgres`) |
| Store dual mode | `RunkiteStore` (`BaseStore`) | `RunkiteStore` (`BaseStore`, same `batch()`-only abstract surface) |
| Dynamic graph loading | `importlib` | `tsx` (esbuild-based, no build step for agent code) |
| Custom routes (in-runner) | any ASGI app via `uvicorn` | any `(req, res) => void` handler -- covers plain `node:http` and Express directly; Koa needs `app.callback()` exported instead of `app` itself |

A run is routed to whichever runner declared the target agent: `langgraph.json`'s top-level `runner_kind` is stashed into that agent's metadata at bootstrap, and `createRun` reads it back to set `RunAssignment.runner_kind` -- not hardcoded, so a single control plane can serve a Python runner and a TypeScript runner side by side, each only ever receiving jobs for the agents its own config declared. An existing agent without this field retains `python-langgraph`. Current source refuses admission when the registered agent lookup fails: missing trusted recovery policy cannot be replaced with a weaker default.

v0.10.0 also publishes an advisory configured-profile
descriptor in `Agent.Capabilities`. Agent Detail and Try Agent distinguish
checkpoint-dependent LangGraph features, managed successful-turn HTTP state
and unknown profiles. This is not live runner discovery or an authorization
grant. See [descriptor fields and boundaries](internal/agent-capabilities.md).

<a id="per-agent-crash-recovery-unreleased"></a>

### Per-agent crash recovery (v0.11.0)

The plane freezes the operator's `crash_recovery` selection in the admitted run
manifest. `reclaim` is the compatible default, including legacy manifests without
the field. It allows existing bounded recovery, not exactly-once external effects.
`reconcile` allows recovery of an eligible terminal already delivered to the
plane, but an uncertain prior dispatch must not reach another executable worker
attempt. Duplicate same-generation delivery is guarded too.

A reconciliation result is a durable `error` with reserved run metadata
`_runkite_crash_recovery` describing `reconciliation_required` and `outcome:
"unknown"`. This does not mean the external tool failed or did nothing. Known
usage is preserved, and uncertain business values do not become thread values.
An adapter-local receipt alone does not authorize a replacement worker under
`reconcile`; ordinary committed-receipt replay remains a `reclaim` behavior.
The isolated worker's stricter uncertain-launch guard applies under both modes.

These rules apply to matching Python and TypeScript runner builds and the plane.
Coordinate the upgrade for every participating plane/runner. The new mode does
not kill an old process or undo an external action. There is no manual resume
endpoint: investigate and intentionally start new work only when appropriate.
See the [operator procedure](ops-runbook.md#per-agent-crash-recovery-unreleased)
and [engineering contract](internal/crash-recovery-policy.md).

### Dispatch generations and completion delivery

v0.10.0 requires assignment identity protocol 1. Workers
advertise `assignment_identity_version: 1` on `GetJob` and `WatchCancels` before
receiving work, then echo the exact `(run_id, run_incarnation_id, generation)`
on lifecycle RPCs and bound HTTP calls. HTTP uses
`X-Runkite-Run-Incarnation`; the existing raw/base64url run-ID headers remain.
Generation starts at 1 and advances on reclaim while incarnation stays fixed.
A zero generation is never a wildcard. Missing proof never inherits a current
record's identity, including after same-ID deletion/recreation. Older workers
without capability 1 are rejected before dequeue, rather than executing work
and discovering incompatibility at its first checkpoint. Use matching builds;
published v0.9.0 workers are not upgraded by installing a new plane.

The runner waits for event-stream acknowledgement before reporting completion.
If stream delivery fails or its acknowledgement is lost, completion stays
unconfirmed and the lease remains recoverable. The runner must not invent an
agent `error` result solely because delivery failed. ReportStatus delivery can
be retried with the same attempt and result, without rerunning the agent. A
confirmed terminal stream can be recovered by the plane if the final status
report was interrupted, including at the reclaim generation ceiling.

At that ceiling, the plane retains the assignment at its current generation and
does not re-enqueue it. It retries durable completion and finalization before
acknowledging the lease. A matching delivered terminal is recovered first;
otherwise the plane attempts an `error` result. A same-attempt late ReportStatus
can race that fallback, and the first durable terminal transaction wins. A
terminal arriving after the recovery check is not guaranteed to win. NATS keeps
the exhausted delivery leased with `+WPI`; any native redelivery still passes the
existing generation fence and completion recovery before execution. See
[Runner Protocol](../runner-protocol/PROTOCOL.md).

<a id="assignment-identity-rollout-unreleased"></a>

### Assignment identity rollout (v0.10.0)

Drain older queued/inflight assignments before switching all planes and runners
in a coordinated maintenance window. Verify database, queue and receipt backups,
stop every writer, and apply SQL migration 23 on Postgres/SQLite or 24 on MySQL
with `runkite db upgrade` before traffic resumes. Startup also applies migrations;
do not mix old and new writers around this upgrade. Keep retained history and
receipts; an old receipt for the same public run ID without its original identity is ambiguous
and must not be replayed as proof for a replacement. Reconcile the operation or
use a fresh run ID for intentional new work. Do not delete or rewrite receipts
to force execution. Record-aware native turn IDs separate intentional same-ID
replacement from same-record reclaim.

Custom runners must update generated protobuf clients, capability negotiation,
HTTP task bindings, event/status/heartbeat fields and record-scoped cancellation.
Custom Go queues must implement identity-aware `Ack`/`Renew`/`Nack` and record-wide
`Cancel`; event brokers namespace publish/subscribe/replay/close by run and
record identity. Stores must fence attempt admission and completion against the
original immutable record. There is no permissive old-interface fallback.
SQL finalization also needs `state.RunUsageEventStore` and
`state.RunUsageHoldStore`; terminal-hook delivery needs
`state.RunTerminalHookStore`. These optional capabilities bind their mutations to
the captured original record atomically. Custom stores must implement the
capabilities used by their deployment; the plane does not fall back to an
unfenced accounting or terminal-hook write. Legacy unbound accounting rows and
bare run-ID hook claims remain intact and can block finalization. Reconcile the
operation and estimated accounting explicitly. Use fresh operation IDs for
intentional new work, without deleting evidence to force a replay.
See the [engineering contract](internal/assignment-identity.md) and
[operator procedure](ops-runbook.md#assignment-identity-upgrade).

### Live streaming during reclaim (v0.6.0)

Run SSE, thread SSE and WebSocket streams confirm terminal events through the
existing durable completion fence. A delayed terminal from a superseded attempt
does not end the stream while its replacement runs. If the broker subscription
closes early, the stream checks retained replay and durable state for the current
result. Normal delivery still uses the existing push subscription. Sequence
cursors apply to the initial attempt; a replacement can restart its sequence
without having its events hidden by the previous attempt's cursor.

Current-source event streams are also namespaced by original run record, and
event identity is stamped and checked before consumption. Event IDs preserve the
attempt boundary. Raw nonterminal events remain advisory
because generation checking and broker publication are separate operations.
Clients cannot undo old text already displayed, so they must detect attempt
changes and avoid merging output across generations. The managed AI SDK bridge
keeps that safeguard. Retained history and request cancellation still bound live
recovery; `/wait` and persisted output remain authoritative. This adds no new
external-effect idempotency or exactly-once guarantee.

### Concurrency (both runners)

By default a runner process (Python's `worker.py` and every `generic_worker`-based adapter, or the TypeScript runner) handles exactly one job at a time -- `--concurrency N` / `RUNKITE_CONCURRENCY=N` (default `1`, fully backward compatible) lets it dispatch up to `N` jobs concurrently instead, via a semaphore-bounded dispatcher (one `asyncio.Task` per job in Python; one un-awaited promise per job, tracked by a small hand-rolled `Semaphore` class, in TypeScript -- Node has no `asyncio.Semaphore` equivalent built in). The control plane needs zero changes for this: `GetJob`/`StreamEvents`/`WatchCancels` were already safe for multiple concurrent calls from one runner connection, and the job queue's dequeue is already atomic across concurrent callers. Setting `N` also sizes each runner's direct-mode Postgres connection pool (Python: `psycopg_pool.AsyncConnectionPool`, replacing a single shared connection behind a lock; TypeScript: `pg.Pool`'s own `max`, floored at node-postgres's default of 10 so a low `N` can't shrink it below that) for both the store and the checkpointer, so concurrent jobs' store/checkpoint I/O don't serialize on one connection either.

```bash
python -m runkite_runner --config langgraph.json --grpc-address localhost:50051 --concurrency 10

# TypeScript
npx tsx src/cli.ts --config langgraph.json --grpc-address localhost:50051 --concurrency 10
```

**What this actually helps, and what it doesn't**: genuinely effective for agents whose wall-clock time is dominated by *waiting* (slow LLM API calls, tool calls, external HTTP requests) -- many concurrent jobs can overlap productively since each spends most of its time not touching the CPU at all (proven for Python: 20 concurrent runs against the same static graph, zero cross-contamination, combined wall time ~14x faster than the sequential sum -- see `bench/REPORT.md`'s finding 1d; proven for TypeScript: 5 concurrent runs against `slow_agent_ts`'s 3-step, 2s-per-step graph all created and completed within the same 6-second window, not staggered 6s apart as concurrency=1 would produce). It does **not** let one process exceed one CPU core's worth of throughput for a CPU-bound or near-zero-compute agent (`asyncio` only overlaps I/O waiting, not CPU work, and Python's GIL means one process uses one core at a time; Node's single-threaded event loop has the same ceiling for CPU-bound work) -- confirmed via direct measurement in `bench/REPORT.md` for Python. For that case, run multiple runner processes (replicas) of the same `runner_kind` against the same control plane instead -- already fully supported, zero config changes, since the queue's dispatch is fair across any runner of that kind.

**CrewAI/AutoGen-specific caveat**: a shared `Crew` (CrewAI) or `AssistantAgent` (AutoGen) instance is not safe for concurrent invocation -- confirmed by reading each framework's own source: CrewAI's `kickoff`/`akickoff` write results onto shared instance attributes like `self.usage_metrics`; AutoGen's `AssistantAgent.run()` appends to a shared, mutable `model_context` (conversation history). Both adapters serialize concurrent calls on the same `graph_id` via a per-graph lock. AutoGen's adapter additionally `clear()`s that context before each run so sequential jobs on the same long-lived agent do not leak history across unrelated threads (LlamaIndex avoids the equivalent by reconstructing `chat_history` per call). CrewAI/AutoGen runs sharing a `graph_id` don't get real parallelism from `--concurrency`, only correctness -- LangGraph, LlamaIndex, and plain LangChain runs do get real parallelism.

```bash
cd typescript/runkite-runner
npm install
npx tsx src/cli.ts --config ../../examples/echo_agent_ts/langgraph.json --grpc-address localhost:50051
```

Same environment variables as the Python runner (`POSTGRES_DSN` for direct-mode checkpoint/store, `RUNKITE_GRPC_URL`/`RUNKITE_HTTP_URL`, `RUNNER_TOKEN`). `npm run build` compiles to `dist/` for production; `npx tsx` runs directly from TypeScript source for local development, matching the Python runner's zero-build-step DX.

Dockerized via `Dockerfile.runner-ts` (same zero-build-step pattern as `Dockerfile.runner`'s Python image -- `tsx` loads a user's `graph.ts` directly, no separate `tsc` compile). `docker-compose.yml`/`docker-compose.dev.yml` (the Python-focused stack) are unchanged; a standalone `docker-compose.ts.yml` demonstrates the TS runner instead, fully self-contained (SQLite + in-memory transport, no postgres/redis needed):

```bash
docker compose -f docker-compose.ts.yml up --build
```

The TypeScript image installs only production dependencies and keeps local
`tsx` for runtime `.ts` loading. Its pinned AI SDK remains available through
the managed example's production dependency. Development compilers and global
`npm`/`npx` are absent. Custom agents should install dependencies with
`npm ci --omit=dev` in a separate Node builder stage, then copy their source,
configuration and `node_modules` into a derived runner image. Match the runtime
Node major version and target platform for native dependencies. Contributor
package manifests and locks are unchanged.

Kept separate rather than merged into the main compose file because a single control-plane instance's `LANGGRAPH_CONFIG` binds to one `runner_kind` at a time (see `internal/config/loader.go`'s `RunnerKind` field) -- mixing Python and TS agents in one deployment means auto-discovering multiple `langgraph.json` files (leaving `LANGGRAPH_CONFIG` unset), not something this demo needed to prove the image itself works.

Live-verified end to end against a real control plane: the TypeScript runner dynamically loads a `.ts` graph, executes it with direct-mode Postgres checkpointing and store attached, streams events back, a cancel mid-execution correctly propagates through a real `WatchCancels` gRPC stream, and a full interrupt -> human approval -> `Command(resume)` -> completion round trip persists correctly across two separate runs on the same thread -- the exact same three validation gates already verified for the Python runner (VG-001/002/003), now proven independently in a second language. Happy-path TS × backend combinations are also regression-guarded by `make test-matrix` / the nightly Matrix workflow; cancel and HITL for TypeScript remain manual (matrix's cancel/HITL scenarios are LangGraph-Python example agents today).

<a id="static-graph-schema-publication-recovery-unreleased"></a>

### Static graph schema publication recovery (v0.10.0)

The Python LangGraph worker caches its loaded static graphs' real schemas once.
Its existing startup PUT remains, while a separate bounded task repeats
bootstrap-only recovery rounds with a 60-second interval, whether the worker is
idle or busy. A matching plane atomically fills only an existing all-stub row;
useful/partial reports stay intact. Older planes return 404 and unsupported
custom stores 501, with no recovery fallback to PUT. Startup PUT still has its
original replacement semantics.

This does not add introspection for factories, TypeScript, generic/other Python
adapters or named tenants. A recovered schema does not prove worker/code
freshness, and existing MCP sessions need reconnection to see a changed report.
Follow the [publication and recovery contract](internal/schema-publication-recovery.md)
for cache bounds, privacy, rollout and operator checks.

### Managed AI SDK TypeScript runner

The optional `typescript-ai-sdk` backend runs native Vercel AI SDK agents as
Runkite-managed runs. It uses a per-run factory returning public SDK settings,
the existing Runner Protocol worker, and the plane's opaque checkpoint API.
Use `--framework ai-sdk` and install the runner's exact optional peer.
Use `ai@7.1.7` for v0.12.1 or v0.12.2 and `ai@7.0.155` for v0.12.0.
See the [managed AI SDK example](../examples/managed_ai_sdk/README.md).

These runs appear in Admin Threads and Runs. Admission, queueing, cancel and
usage follow the existing managed-run path. Native text and local JSON-result
tools are supported. The runner checks `allowed_tools` before local execution,
but arbitrary tools do not automatically acquire connector grants or HITL.
Native approval resume, binary/client/provider tools, streaming tool outputs,
`checkpoint_ref`, whole-run caching and partial-turn resume are unsupported.
AI SDK UI clients need the example's application-side stream bridge.

History stays in its native message format, with framework/agent validation,
run/tenant/generation binding and conditional writes. State must commit before
terminal success. Reclaim can replay an already-committed turn without repeating
tools. Earlier crashes remain subject to downstream side-effect idempotency.

### Managed Microsoft Agent Framework Python runner (v0.6.1)

The `python-agent-framework` adapter executes a per-run factory
returning a public `agent_framework.Agent`. Load a config declaring
`runner_kind: python-agent-framework` in both the plane and runner. Source-built
`runkite-runner` wheels and sdists include the adapter; the `agent-framework`
extra pins `agent-framework-core==1.23.0`. This packaging ships in published
PyPI `0.6.1`. From the repository root, or with
`pip install 'runkite-runner[agent-framework]'`:

```bash
python3.12 -m venv .venv-agent-framework
.venv-agent-framework/bin/python -m pip install './python[agent-framework]'
.venv-agent-framework/bin/runkite-runner-agent-framework \
  --config examples/managed_agent_framework/langgraph.json \
  --grpc-address 127.0.0.1:50051 \
  --http-address http://127.0.0.1:2026
```

The installed module alternative is `python -m agent_framework_adapter`; no
`PYTHONPATH` is needed. Python 3.11+ remains supported. The ordinary
`runkite-runner` command still starts LangGraph, and its stock Python image
installs `[otel]` without the Microsoft SDK. Use your own environment or image
with this extra and entrypoint. Setup and the offline factory are in the
[managed Microsoft example](../examples/managed_agent_framework/README.md).

These executions create ordinary Threads/Runs and use managed dispatch, cancel
and usage. `RUNNER_TOKEN` authenticates both gRPC and run-bound checkpoint HTTP.
Native session history and successful-turn receipts use conditional opaque
writes. The runner validates framework, graph, session and CAS metadata before
model or tool execution. Reclaim replays an already committed turn using the
current generation without repeating the factory, model or tools.

Input is this turn's new user/system text messages, ending with a user message.
The session supplies previous history. Failed or interrupted turns retain the
last committed history and report usage already observed. Workflows, .NET,
non-text input, caller-supplied assistant/tool history, time travel and native
approval/resume are unsupported. Native approval/resume fails explicitly.

The v0.6.0 Microsoft profile enforces the dispatched `allowed_tools` snapshot
at the native function invocation boundary, before a local tool body runs. An
omitted graph entry is unrestricted, `[]` denies all local tools, and a nonempty
list permits only those names. A configured restriction fails before model
execution if a custom client lacks the supported native invocation boundary.
Denials emit `tool_auth` with `reason_code: tool_not_allowed`. This cooperative
check does not sandbox agent code or add connector grants or HITL. Local tools
need the existing connector helpers for connector policy. External effects before
a successful state commit require downstream idempotency.

Usage identifies a model only when all contributing requests have one consistent
identity. The configured pricebook can then estimate USD for the plane's existing
spend accounting and limits. Unknown or mixed model totals remain unpriced with
token accounting intact. Cancellation, errors and receipt replay preserve the
observed attribution; estimates are not provider invoices.

API cancellation retains usage already delivered to the plane by the current
attempt. Usage still buffered in the runner or provider when cancellation
commits is unavailable. Cancellation does not undo completed external effects.

### Managed OpenAI Agents SDK Python runner (v0.6.1)

The optional `python-openai-agents` profile executes per-run factories returning
public `agents.Agent` objects through the existing generic worker. Its native
model loop stays in the Python runner. The plane owns Threads/Runs, dispatch,
cancel and usage through the existing Runner Protocol. No hosted Agents API
session service is used.

Source-built `runkite-runner` wheels and sdists include the runtime adapter and
`runkite-runner-openai-agents` CLI. Install `./python[openai-agents]` from a source
checkout in a clean environment; its optional SDK is pinned to
`openai-agents==0.24.0`. This profile ships in published PyPI `0.6.1` via
`pip install 'runkite-runner[openai-agents]'`. The stock Python image
continues to use LangGraph and does not install this optional SDK.

Load `runner_kind: python-openai-agents` in the plane's agent config. Send only
new user/system text for each turn, ending with a user message. Native
successful-turn history and receipts use run/tenant/generation-bound opaque
state with conditional writes. The runner
validates native history before execution and replays a committed run without
repeating its model or tools. Failures and interruption retain the previous
committed history; external effects before commit still need idempotency.

The first profile supports one text agent and local function tools. A supplied
`allowed_tools` list is checked before local function bodies run. Connector
grants/HITL require the existing connector helpers. Native approval/resume,
handoffs, agents-as-tools, hosted/MCP tools, structured final outputs, non-text
input and unfinished-turn restoration are unsupported. Native reasoning remains
in checkpoints rather than assistant text. Native SDK trace export is disabled;
generic-worker OTLP run spans use the existing exporter variables. See the
[offline example](../examples/managed_openai_agents/README.md) and
[adapter contract](../python/adapters/openai_agents_adapter/README.md).

### Managed Pydantic AI Python runner (v0.6.1)

`python-pydantic-ai` executes native per-run agent factories through the generic
worker. The model loop stays in Python; Runkite owns dispatch, Threads/Runs,
cancel and reported usage. Text can stream while typed final results are
validated by the SDK and stored as JSON. The runner waits for native execution
and validation to finish before committing success.

The source-built `pydantic-ai` extra pins `pydantic-ai-slim==2.63.0` and includes
the `pydantic_ai_adapter` module and `runkite-runner-pydantic-ai` command.
Applications install their chosen providers separately. The ordinary CLI and
stock image keep their LangGraph defaults. This profile ships in published
PyPI `0.6.1`; follow the
[offline example](../examples/managed_pydantic_ai/README.md).

Native conversations retain message/tool history and cumulative SDK usage.
Runkite receives only new usage for the current run. Successful turns commit
through opaque CAS writes; a committed receipt recovers a reclaimed run without
another factory/model/tool cycle. Errors or interruption keep the previous
committed conversation. Effects before commit still need downstream idempotency.

The initial scope is text input, ordinary local tools and validated JSON output.
Local tool allowlisting is distinct from synthetic SDK output-schema tools.
Connector policy and HITL require the existing connector helpers. Native deferred
approval/resume, output functions, multimodal input and additional workflow
engines are unsupported. See the
[adapter contract](../python/adapters/pydantic_ai_adapter/README.md).

### Managed Google ADK Python runner (v0.6.1)

`python-google-adk` runs fresh ordinary `LlmAgent` factories through the generic
worker. It uses public ADK `Runner.run_async`, model/tool plugins and a run-local
`BaseSessionService`. Runkite's opaque CAS API remains the durable store; there
is no second session database or hosted Agent Engine deployment.

The source-built `google-adk` extra pins `google-adk==2.13.0`, includes
`google_adk_adapter` and provides `runkite-runner-google-adk`. Published PyPI
`0.6.1` includes this profile; the stock image does not install its optional SDK.
The default Python command remains LangGraph. See the
[offline example](../examples/managed_google_adk/README.md).

Input is exactly one new user text message. The session retains native event and
local tool history plus session-local state across successful turns. Temporary
state stays invocation-local. Cross-session `app:`/`user:` state is rejected.
The app retains UI authentication and presentation history.

The runner deduplicates native partial/aggregate text, observes model usage before
tool effects and commits only a settled successful invocation. Receipts replay
under the replacement generation without another factory/model/tool cycle.
Errors and interruption retain the previous committed session and report usage
already observed. External effects before commit still need idempotency.

The first slice excludes workflows, delegation, native confirmation/resume,
long-running tools, memory/artifact services, structured output and live audio.
Local allowlisting is cooperative; connector grants and HITL require the existing
connector helpers. Content capture on ADK-owned telemetry is disabled for managed
invocations using public run configuration. See the
[adapter boundaries](../python/adapters/google_adk_adapter/README.md).

### Framework Adapters

Opaque-state hardening (from v0.5.8) stops execution when configured state
cannot be loaded and withholds completion when a required save fails. A rejected
`403 run_not_inflight` write is not treated as saved state. Invalid versioned
message blobs fail before agent execution. This replaces warning-and-continue
behavior; it does not add full framework HITL resume.

The older CrewAI, LlamaIndex, AutoGen and plain LangChain adapter path still
saves through unconditional PUT. Managed AI SDK, Microsoft, OpenAI Agents,
Pydantic AI and Google ADK use CAS and committed-turn receipts. Those stronger
recovery properties do not apply to every adapter. None of these paths
guarantees exactly once external effects before state commit.

**Opaque multi-turn (proxy):** when an adapter sets `checkpoint_framework` and `RUNKITE_HTTP_URL` (or the worker http address) is set, `generic_worker` loads `GET /internal/checkpoints/{thread}/adapter-state` before execute and `PUT`s that same id after success/interrupted — so clients can send only the new turn. This is **message continuity**, not LangGraph channel-state HITL: LlamaIndex restores native chat history; CrewAI / LangChain typically fold prior turns into the next prompt; AutoGen seeds model context. Not full CrewAI crew-memory restore. `checkpoint_ref` stays LangGraph-only (adapters reject it). Without an HTTP base URL, adapters stay single-shot. Same `/internal/checkpoints` surface as LangGraph proxy mode; adapters must not use `.../latest` on shared threads. See Runner Protocol §6.5 and `docs/limitations.md`.

Four more Python runners (`python/adapters/{crewai_adapter,llamaindex_adapter,autogen_adapter,langchain_adapter}/`), each proving the control plane never assumed LangGraph -- built on a new shared, framework-agnostic loop (`runkite_runner.generic_worker`, extracted from but not replacing `worker.py`'s LangGraph-specific one) that handles only the gRPC polling/streaming/status-reporting mechanics. Each adapter is a thin translation layer implementing just two methods (`load_config`, `execute`) -- a small framework-adapter shim:

| | CrewAI | LlamaIndex | AutoGen | Plain LangChain |
|---|---|---|---|---|
| `runner_kind` | `python-crewai` | `python-llamaindex` | `python-autogen` | `python-langchain` |
| Loads | a `Crew` (`./crew.py:crew`) | a chat engine/agent (`./chat_engine.py:chat_engine`) | an `AssistantAgent` (`./agent.py:agent`) | any `Runnable` (`./chain.py:chain`) |
| Executes via | `crew.akickoff(inputs={"input": ...})` | `engine.achat(text, chat_history=...)` | `agent.run(task=...)` | `runnable.ainvoke({"input": ...})` |
| Venv | isolated (`python/adapters/crewai_adapter/.venv`) | isolated (`python/adapters/llamaindex_adapter/.venv`) | isolated (`python/adapters/autogen_adapter/.venv`) | shared `python/.venv` (`langchain-core` already a dependency) |
| Example | `examples/crewai_agent/` | `examples/llamaindex_agent/` | `examples/autogen_agent/` | `examples/langchain_agent/` |

All four examples are offline and deterministic (a hand-written fake LLM/model-client subclass returning a fixed response) -- no API key needed, same convention as `examples/vector_agent`'s fake embeddings. Input/output convention matches the LangGraph runner: extract the last human message's text from `RunAssignment.input.messages`, invoke the framework, append the reply as `{"role": "ai", "content": ...}` -- so client code built against one `runner_kind` doesn't need to change to talk to another.

Cancellation is wired into all four via `generic_worker.run_cancellable` -- each adapter races its single framework call (`akickoff`/`achat`/`run`/`ainvoke`) against `cancel_event`, calling `.cancel()` on the underlying task and reporting `interrupted` (not `error`) if the cancel wins, the same outcome a cancelled LangGraph run reports. Live-verified against a real gRPC `WatchCancels` signal, not just a unit-test mock.

**Why CrewAI, LlamaIndex, and AutoGen get their own isolated venv** (plain LangChain doesn't need one): confirmed live during development -- installing `crewai` into the shared `python/.venv` silently downgraded `protobuf`, a dependency the production LangGraph runner's generated gRPC stubs are version-sensitive about (see the Runner Protocol section's protobuf note). AutoGen's own dependencies didn't conflict during development, but an isolated venv is kept anyway for consistency and future-proofing. Real deployments would run each framework's runner as a genuinely separate process anyway (arguably a separate container), so an isolated venv here matches that reality rather than fighting it. Setup:

```bash
cd python/adapters/crewai_adapter        # or llamaindex_adapter / autogen_adapter
uv venv --python 3.12 .venv
uv pip install --python .venv/bin/python crewai grpcio protobuf httpx   # or: llama-index-core ... / autogen-agentchat ... (+ httpx)

cd ../../../examples/crewai_agent
PYTHONPATH=<repo>/python:<repo>/python/adapters \
  <repo>/python/adapters/crewai_adapter/.venv/bin/python -m crewai_adapter \
  --config langgraph.json --grpc-address localhost:50051
```

Live-verified end to end for all four: a real control plane, a real runner process for each framework, a real `POST /threads/{id}/runs` request through to a real thread-values response containing that framework's actual output. `make test-adapters` runs the CrewAI/LlamaIndex/AutoGen unit tests once their venvs exist (`test_generic_worker.py`/`test_langchain_adapter.py` cover the shared loop and plain LangChain respectively, and run in CI/`make test-python` alongside the rest of the Python suite -- CrewAI/LlamaIndex/AutoGen's isolated-venv tests run in a dedicated CI step instead, for the same shared-venv-isolation reason above). Plain LangChain additionally has automated, PR-CI-gated end-to-end coverage (`test/e2e/adapters/`, part of `make test-e2e`) -- a real control plane dispatching to a real `langchain_adapter` runner subprocess over real gRPC, including cancellation via a real `WatchCancels` signal. Happy-path coverage for CrewAI/LlamaIndex/AutoGen (and LangChain/LangGraph/TS) across every state+transport cell is the nightly `make test-matrix` / Matrix workflow. CrewAI/LlamaIndex/AutoGen don't have the equivalent PR-CI e2e tier yet (their isolated venvs make it more setup than LangChain's shared one) -- live-verified manually during development, same as before, just not CI-gated.

<a id="separately-credentialed-execution-pools-unreleased"></a>

## Separately credentialed execution pools (v0.7.0)

v0.7.0 lets a graph file select an operator-registered
`execution_pool` without replacing its SDK adapter. Pools specify the framework
kind plus exact tenant and agent membership and use distinct plane-side
`RUNNER_TOKEN_POOL_<NAME>` credentials. Workers select their pool using
`--execution-pool` or `RUNKITE_EXECUTION_POOL` and its matching `RUNNER_TOKEN`.
The plane refuses misroutes before input; pooled preflight status failure is
closed. A pool does not isolate arbitrary code inside an ordinary SDK worker.

A separate experimental Python `python-isolated` profile keeps its trusted
worker outside an external OpenShell 0.1.8 workload. Use the explicit JSONL
input/state/events/tool/result contract, immutable image/policy and proxy
checkpoints. The original SQL run-incarnation receipt binds launch state; an
uncertain launch intent is not automatically launched again. The workload gets
no runner token, assignment environment or provider cleanup handle.

Published v0.7.0 has no workload usage-reporting contract. v0.8.0
adds [versioned cumulative reports](internal/isolated-usage.md), durable SQL
acknowledgements, explicit unknown versus reported zero, and receipt/cancellation
settlement. Reports remain workload claims. Zero recorded spend cannot establish
free execution, and unreported calls cannot enforce a trustworthy provider-spend
ceiling. Keep provider accounting and limits; native SDK usage remains separate.

Historical v0.7.0 qualification passed using an installed Python runner, real SQLite
plane, pooled worker and OpenShell 0.1.8 with Landlock `hard_requirement`, including
state/reclaim/cancel and confirmed cleanup. The chart's egress rules separately
passed on kind 0.33.0/Kubernetes 1.37.0 with default kindnet. This does not make
existing SDK adapters automatically compatible or qualify another deployment.
The separate v0.8.0 combined fixture already exercises two real Postgres/Redis
planes, HTTP/gRPC and gateway TLS, installed-parent identity, reclaim/receipt
replay, cancellation, partial usage and bounded failover cycles. Its historical
hosted pass is recorded in the [combined qualification](internal/constrained-execution.md#hosted-linux-evidence-november-15-2026).
v0.10.0 hardens fixture environment isolation, structured acceptance
and worker-cancellation absence observations before final cleanup. That candidate
needs its own measured receipts; a prior pass or zero process exit is not new
qualification. Neither path supplies production gateway HA, continuous PKI
rotation, universal SDK containment or independent assessment.
Follow the [example](../examples/isolated_agent/README.md),
[design and qualification record](internal/constrained-execution.md) and
[operator rollout](ops-runbook.md#security-completion-upgrade). Published v0.6.1
runner packages do not contain this new profile.

The v0.10.0 source qualifier adds an optional effective-policy comparison to the
disposable qualifier, not to production runner execution. Pass an explicit
OpenShell 0.1.8 prover path to capture matching current/loaded sandbox policy
around fixture exec and compare it with the configured boundary. A baseline
without the flag reports `not_requested`. This is observed configuration under
the pinned checker's model, not atomic exec binding, continuous enforcement or
universal SDK isolation. See the
[qualification commands and measured scope](internal/openshell-effective-policy.md).

<a id="certificate-bound-workload-ownership-unreleased-after-v070"></a>

## Certificate-bound workload ownership (v0.8.0)

The optional [verified workload identity profile](internal/workload-identity.md)
uses an externally issued short-lived client certificate on both gRPC and
internal HTTPS. `RUNKITE_TLS_CLIENT_CERT_FILE` and
`RUNKITE_TLS_CLIENT_KEY_FILE` must identify the same holder for both transports.
Use `RUNKITE_TLS_CA_FILE` for a private server CA; otherwise normal system server
trust applies. A client pair enables secure gRPC even without a custom CA.
No SDK-supplied worker ID or identity header becomes proof.
Configured client certificates now require HTTPS on HTTP helpers as well, even
without the strict profile. Upgrade older gRPC-only mTLS/plain-HTTP deployments
to HTTPS proxies before updating their runner package.

An owned assignment carries additive `workload_owner` metadata. Its exact URI,
public key and expiry remain bound through event delivery, status, HTTP proxy
calls and durable completion. A peer using the same fleet token with another
key is refused. Owned retries advance generation; reclaim can then bind a fresh
holder. Expired or rotated original credentials require drain/reclaim. Workers
signal cooperative cancellation after permanent authorization failures, and
certificate-owned pre-execution status checks fail closed.

Use SQL plus Redis/inprocess and proxy checkpoints/storage for this profile.
Direct SQL access remains outside its protection. Upgrade all plane replicas
and runner clients together before enabling it. Existing fleet-only deployments
retain their previous behavior. The profile neither issues certificates nor
turns ordinary SDK workers into hostile-code sandboxes.
