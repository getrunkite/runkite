# Quickstart

This walkthrough uses the published LangGraph runner path. If your app keeps its
own SDK loop, use the [decision-only helper](client-sdk.md#embedded-governance-helper)
instead; it does not create Threads/Runs. For managed Vercel AI SDK execution,
the [managed AI SDK example](../examples/managed_ai_sdk/README.md) includes
the runner factory and app-side UI stream bridge. That TypeScript backend ships
from v0.5.8. The v0.12.0 packages also include optional managed Microsoft,
OpenAI Agents, Pydantic AI and Google ADK Python profiles. Compare their install
commands and execution boundaries in
[client integration guidance](client-sdk.md#choose-who-owns-execution).

The commands below use the verified v0.12.0 artifacts. For the v0.12.1
source, keep the plane and runner on the same revision. Managed AI SDK users
need `ai@7.1.7` instead of `ai@7.0.155`. Before rolling back a TypeScript
runner, [finish tasks with grouped interrupts](runners.md#typescript-interrupt-compatibility).

**Upgrading from 0.11.1 to 0.12.0:** no new Runkite-managed SQL migration is
added. Use matching components and retain backups and uncertain-outcome evidence.
For a custom Compose stack, [update the probe with the plane](deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane).
See the [publication record](internal/release-verification-v0120.md).

**Crossing the v0.11.0 policy-authority boundary:** pause affected traffic and app-owned continuations,
drain work, stop all policy/database and queue writers, and verify restorable
backups. Apply Postgres/SQLite migration 24 or MySQL migration 25 with the matching
plane. Upgrade all enforcing replicas, runners and custom integrations together;
preserve prior approvals and reconcile uncertain effects. Automatic SQL downgrade
is refused; software rollback requires a reviewed backup restore. Follow the
[coordinated upgrade](ops-runbook.md#v0110-policy-authority-upgrade), including
older releases' prerequisites.
See the [publication record](internal/release-verification-v0110.md).

End-to-end walkthrough: build the control plane, run an agent, stream results via SDK. Short path: [root README](../README.md#quick-start).

## Install (published artifacts)

| Piece | Command |
|-------|---------|
| Control plane (binary) | [v0.12.0 binaries](https://github.com/getrunkite/runkite/releases/tag/v0.12.0) · or `make build` below |
| Control plane (Docker) | `docker pull ghcr.io/getrunkite/runkite:0.12.0` |
| Python runner | `pip install runkite-runner==0.12.0` · [PyPI](https://pypi.org/project/runkite-runner/) |
| TypeScript runner | `npm install -g runkite-runner@0.12.0` · [npm](https://www.npmjs.com/package/runkite-runner) |
| Helm | [v0.12.0 chart](https://github.com/getrunkite/runkite/tree/v0.12.0/deploy/helm/runkite) with matching GHCR images |

The walkthrough pins source and runner to v0.12.0. Use matching versioned binaries or image tags when selecting another installation form. Binaries and GHCR images publish through the Release workflow, separately from a source push.

## Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| Go | 1.26.12+ | Build the control plane |
| Python | 3.12+ | Run agents |
| Docker | Any recent | Optional, for Postgres/Redis |

Check `python3 --version` before creating the virtual environment. If it is
older than 3.12, use an installed newer executable such as `python3.14` for
`-m venv`; subsequent commands use the environment's own Python.

## 1. Clone and Build

```bash
git clone --branch v0.12.0 --depth 1 \
  https://github.com/getrunkite/runkite.git runkite-v0.12.0
cd runkite-v0.12.0
CGO_ENABLED=0 make build
python3 -m venv .venv
```

This produces a `./runkite` binary in the project root and a Python virtual
environment. Use fresh terminals without inherited Runkite backend or credential
settings. The example below uses SQLite/in-process transport without client
authentication and needs no model API key. The dev server listens on all
interfaces. Use an isolated machine or block inbound access to ports 2026
and 50051. See the production setup at the end of this guide.

## 2. Create a Simple Agent

Create a file `my_agent/graph.py`:

```python
from typing import Annotated, TypedDict
from langgraph.graph import StateGraph, START, END


class State(TypedDict):
    messages: Annotated[list[dict], lambda a, b: a + b]


def echo_node(state: State) -> State:
    last_message = state["messages"][-1]
    return {
        "messages": [{"role": "ai", "content": f"Echo: {last_message['content']}"}]
    }


builder = StateGraph(State)
builder.add_node("echo", echo_node)
builder.add_edge(START, "echo")
builder.add_edge("echo", END)

graph = builder.compile()
```

## 3. Create langgraph.json

In the same directory as `my_agent/`, create `langgraph.json`:

```json
{
  "graphs": {
    "echo_agent": "./my_agent/graph.py:graph"
  },
  "dependencies": ["./my_agent"]
}
```

The format is `"<graph_id>": "<path>:<symbol>"`. The path is relative to the JSON file. The symbol is the compiled graph variable in that module.

## 4. Start the Control Plane

```bash
./runkite dev --config langgraph.json --port 2026 --grpc-port 50051
```

The `dev` command auto-discovers `langgraph.json` in the current directory. Output:

```
  Runkite Control Plane (dev)
  HTTP API:    http://localhost:2026
  gRPC bridge: localhost:50051
  Admin UI:    http://localhost:2026/admin/
  Health:      http://localhost:2026/health
  Metrics:     http://localhost:2026/metrics

INF state store: sqlite path=./runkite.db
INF transport: in-memory
INF registered agent graph_id=echo_agent source=./langgraph.json
INF gRPC bridge listening port=50051
INF control plane starting http_port=2026 grpc_port=50051
```

Verify it's running:
```bash
curl http://localhost:2026/health
# {"status":"ok"}

curl -s http://localhost:2026/agents/echo_agent | .venv/bin/python -m json.tool
# {
#   "agent_id": "echo_agent",
#   "name": "echo_agent",
#   "description": "Graph loaded from ./langgraph.json (./my_agent/graph.py:graph)",
#   ...
# }
```

## 5. Start the Python Runner

In a second terminal:

```bash
# From the same runkite-v0.12.0 checkout used in terminal 1
.venv/bin/python -m pip install "runkite-runner==0.12.0"
.venv/bin/runkite-runner --config langgraph.json \
  --grpc-address 127.0.0.1:50051 --http-address http://127.0.0.1:2026
```

The package installs LangGraph, gRPC and the runner dependencies. An editable
checkout installation is a separate [contributor workflow](../CONTRIBUTING.md).
Keep the plane and runner at matching versions.

The runner connects to the control plane's gRPC bridge and waits for jobs.

## 6. Use the SDK

Install the LangGraph client SDK to call the plane over its Agent Protocol HTTP
and SSE surface. The LangGraph framework executes separately in the runner from
step 5. This remains the original managed Thread/Run path, alongside the newer
framework runner profiles. There is no separate Runkite client package yet; see
[client integration guidance](client-sdk.md#agent-protocol-clients-come-first)
for the client/runner distinction, curl/OpenAPI usage and the first-party SDK
plan.

```bash
.venv/bin/python -m pip install langgraph-sdk
```

### Streaming example

Save an example as `client.py` in the checkout and run
`.venv/bin/python client.py` while both services are running. Each example
below includes its imports.

```python
import asyncio
from langgraph_sdk import get_client


async def main():
    client = get_client(url="http://localhost:2026")

    # Create a thread
    thread = await client.threads.create()
    print(f"Thread: {thread['thread_id']}")

    # Stream a run
    async for event in client.runs.stream(
        thread["thread_id"],
        "echo_agent",
        input={"messages": [{"role": "user", "content": "Hello, Runkite!"}]},
    ):
        if event.event == "values":
            messages = event.data.get("messages", [])
            for msg in messages:
                print(f"  [{msg['role']}] {msg['content']}")


asyncio.run(main())
```

Expected output:
```
Thread: 550e8400-e29b-41d4-a716-446655440000
  [user] Hello, Runkite!
  [ai] Echo: Hello, Runkite!
```

### Wait (non-streaming) example

```python
import asyncio
from langgraph_sdk import get_client


async def main():
    client = get_client(url="http://localhost:2026")
    thread = await client.threads.create()

    # Wait for completion (blocks until done)
    result = await client.runs.wait(
        thread["thread_id"],
        "echo_agent",
        input={"messages": [{"role": "user", "content": "ping"}]},
    )
    print(result["run"]["status"])
    print(result["values"])


asyncio.run(main())
```

### HITL (Human-in-the-Loop) example

The echo agent does not interrupt. For this separate local example, stop both
processes, then select the bundled approval config in each terminal. Keep the
runner alive across interruption and resume; this toy graph uses in-memory
checkpoints and only returns text. It does not send an email.

```bash
# Terminal 1, from the same checkout
./runkite dev --config examples/approval_agent/langgraph.json \
  --port 2026 --grpc-port 50051
```

```bash
# Terminal 2, from that checkout
.venv/bin/runkite-runner --config examples/approval_agent/langgraph.json \
  --grpc-address 127.0.0.1:50051 --http-address http://127.0.0.1:2026
```

Run this with `.venv/bin/python`. Runkite's wait response contains `run` metadata
and `values`; inspect the nested run status. The `resume` below simulates the
application supplying the graph's approval value on the same thread.

```python
import asyncio
from langgraph_sdk import get_client


async def main():
    client = get_client(url="http://localhost:2026")
    thread = await client.threads.create()
    run = await client.runs.wait(
        thread["thread_id"],
        "approval_agent",
        input={"messages": [{"role": "user", "content": "send the email"}]},
    )
    print(f"Status: {run['run']['status']}")  # interrupted

    resumed = await client.runs.wait(
        thread["thread_id"],
        "approval_agent",
        input=None,
        command={"resume": True},
    )
    print(f"Final: {resumed['run']['status']}")  # success


asyncio.run(main())
```

[Try a $500 refund in the browser](https://getrunkite.com/#refund-demo)
and select **Approve**. The agent has already finished, so the tool never
runs. Use **Replay** and **Deny** to see the other reason for zero calls.
Open **Compare with a $99 refund** to see a call reach the fake bank
without a review. This simulation leaves your local instance untouched.

In a [separate active run](https://getrunkite.com/#refund-amount), approve
$500, then request $5,000. Both amounts meet the review threshold. The
larger request needs a separate decision. Retry the original $500 to see
one call reach the fake bank. Trying it again needs another review.

Both refund tests below were added after v0.12.0. In a separate checkout
of [main](https://github.com/getrunkite/runkite/tree/main), run each command
from the repository root with Go installed. Neither test requires Compose.
Look for a `PASS` line naming each test. Go can exit successfully when no
tests match.

```sh
go test ./internal/api -run '^TestRefundApprovalAmountBinding$' -count=1 -v
```

In the [dropped response example](https://getrunkite.com/#refund-timeout),
choose **Send $500**. The fake bank records the refund but the agent
gets no reply. The outcome is **Unconfirmed**. Choose **Check bank record**,
then **Check again**. Both lookups use the same reference, `RF-0044`,
and show one refund. Neither sends another payment.

Run the second test from the same checkout of `main`.

```sh
go test ./internal/api -run '^TestRefundDroppedResponseReconciliation$' -count=1 -v
```

Connector pending is a different path. `pending_agent` calls a fake bank
`refund` through the plane; amounts at or over 100 land in Admin Pending.
This demo ends after reporting the hold. Approval updates the record and audit
trail but does not resume the graph. A new run has a different binding and
cannot consume the old approval; a real caller must retry within the same active
run/generation using the approved arguments. Compose starts the fake MCP service
for you. Graph `interrupt()` / `command.resume` above does not create a Pending
row, and embedded app-owned decisions use their own stored-operation continuation.

## 7. Verify with curl

Switch both processes back to the `langgraph.json` echo configuration from
steps 4 and 5 if you ran the approval example. Then use the HTTP API directly:

```bash
# Create a thread
THREAD=$(curl -fsS --max-time 10 http://localhost:2026/threads \
  -H 'Content-Type: application/json' -d '{}' \
  | .venv/bin/python -c "import sys,json; print(json.load(sys.stdin)['thread_id'])")

# Create a run and wait for its result (with echo_agent running)
curl -fsS --max-time 60 "http://localhost:2026/threads/$THREAD/runs/wait" \
  -H 'Content-Type: application/json' \
  -d '{
    "agent_id": "echo_agent",
    "input": {"messages": [{"role": "user", "content": "hello from curl"}]}
  }' | .venv/bin/python -m json.tool
```

<a id="plane-governance-optional"></a>
<a id="enable-postgres-persistent-state-across-restarts"></a>
<a id="enable-redis-scalable-transport-for-multiple-runners"></a>
<a id="add-authentication"></a>
<a id="add-a-connector"></a>
<a id="run-with-production-infrastructure"></a>
<a id="secure-runner-communication"></a>

## Next Steps

Choose a complete setup guide rather than adding isolated production settings
to the unauthenticated local example:

- **Deploy the Supported profile:** [Postgres + Redis deployment](deployment.md), [client and runner authentication](auth.md) and [production day-0](../site/support/production.html). Include TLS, kind-scoped runner tokens, tenant allowlists and operational controls.
- **Govern connector calls:** [connector configuration and credential boundaries](connectors.md), [grants and review](trust-governance.md) and the [Admin workflow](admin.md). Non-MCP sessions can return credentials to a runner; MCP proxy credentials stay at the plane. Use run-bound helpers for managed calls.
- **Keep your own agent loop:** [app-owned governance](app-owned-governance.md) explains the separate decision helpers and application-owned execution/continuation.
- **Choose another framework or interface:** [runner profiles](runners.md), [client contracts](client-sdk.md) and [integrations](integrations.md) state supported features and checkout-only examples.
- **Understand operation and recovery:** [operations runbook](ops-runbook.md), [known limitations](limitations.md) and [engineering notes](internal/engineering-notebook/README.md).

Stop both local processes with Ctrl+C when finished. A successful echo run is a
local setup check, not production HA or external-provider qualification.
