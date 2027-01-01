# Check FastMCP tool calls with Runkite

A support agent asks to refund $500. While the request is under review, a
second call asks for $5,000. Can the second call use the first approval?

This [adapter](runkite_fastmcp.py) checks each call on the FastMCP server.
It snapshots the inputs after FastMCP validates the request, sends a copy to
Runkite and runs the handler with the snapshot only after an allow. The
second call gets its own decision, even while the first is pending.

## Try it locally

From the Runkite repository root, install the example package in an isolated
Python 3.12 environment. This builds from the checkout and installs FastMCP
4.2.12 and `runkite-governance` 0.12.0.

```sh
uv venv --python 3.12 examples/governance_fastmcp/.venv
uv pip install --python examples/governance_fastmcp/.venv/bin/python ./examples/governance_fastmcp
examples/governance_fastmcp/.venv/bin/python -m unittest discover -s examples/governance_fastmcp/tests -v
```

The [tests](tests/test_gate.py) use an in-process MCP client and server with
simulated decision and review responses. They check the writes made by the
handler. The concurrent test holds $500, denies $5,000 and records only $500
after approval. No model, credentials or running control plane are required.

## Connect a test server

Follow [app-owned governance setup](../../docs/app-owned-governance.md) for a
trusted plane and a key limited to `governance:decide`. In a test tenant, grant
`support` access to the `refund` tool on `payments`. Hold amounts over 100 for
review and deny amounts over 1,000. Use a separate reviewer account.

Use `@governance.tool` in place of `@server.tool`. This registers the function
under its Python name and preserves its input schema. Supply the plane URL
and key through the server environment.

```python
import asyncio
import os
from typing import Annotated

from fastmcp import Client, FastMCP
from pydantic import Field
from runkite_fastmcp import FastMCPGovernance


def build_server(governance: FastMCPGovernance, writes):
    server = FastMCP("Support")

    @governance.tool(server, agent_id="support", connector="payments")
    async def refund(amount: Annotated[int, Field(strict=True, gt=0, le=1_000_000)]) -> str:
        """Record a test refund in whole dollars."""
        writes.append(amount)
        return "Recorded"

    return server


async def main():
    governance = FastMCPGovernance(
        os.environ["RUNKITE_HTTP_URL"],
        api_key=os.environ["RUNKITE_API_KEY"],
        timeout_ms=60_000,
    )
    writes = []
    async with Client(build_server(governance, writes)) as client:
        for amount in (99, 500, 5000):
            result = await client.call_tool("refund", {"amount": amount}, raise_on_error=False)
            print(amount, result.is_error, writes)


asyncio.run(main())
```

Run with the environment above. For the $500 request, check the tenant,
agent, tool and amount in **Review > Approvals**, then approve within the
timeout. Expect `99 False [99]`, `500 False [99, 500]` and
`5000 True [99, 500]`. The list is the only simulated bank record.

## Stable identity for a retry

By default, every invocation gets a fresh correlation ID. If the caller has
an operation ID that it can retain across reconnects, pass a provider to the
decorator:

```python
@governance.tool(
    server,
    agent_id="support",
    connector="payments",
    run_id_provider=lambda args: args["operation_id"],
)
async def refund(operation_id: str, amount: int) -> str:
    result = await payment_provider.refund(amount, idempotency_key=operation_id)
    return result.receipt_id
```

The ID should come from the business intent (for example, a refund request ID),
not from the tool name and arguments or their hash. Reuse `operation_id` only
when retrying that same refund, and use a new ID for a second refund even when
its arguments happen to match. Identical call content can represent two
distinct operations.
Runkite can then reuse an open approval for the same run ID, tool, exact
argument digest and policy binding. It does not bind one run ID to one
argument digest across different requests, reject changed arguments under
that ID, or return a stored result after the handler has run. Keep the
operation ID and canonical arguments in application-owned durable storage,
reject an ID reused with different arguments, and return the stored result
for completed operations before performing another side effect. For an
external side effect, use the downstream provider's idempotency support or
an atomic application transaction where available; this adapter cannot
resolve a write whose acknowledgement was lost.

## Boundaries

- Each registration binds one trusted agent and connector. Authenticate and
  authorize callers before they reach that scope. All callers of this example
  share it. Keep credentials out of tool inputs, which go to the plane.
- Use uniquely named async tools with named, plain JSON parameters and valid
  defaults. Defaults are included in the decision. Use strict types where
  coercion would change the operation. Integers must fit the safe JSON range
  and floats must be finite. Avoid dependency injection, custom objects,
  aliases, background tasks and tools that reinterpret the approved values.
- Only decorated tools are covered. Calling the original function directly,
  exposing a second registration or replacing a tool bypasses this check.
  The adapter trusts the configured plane and checks the action ID on each poll.
- A denial, timeout, mismatched response or cancellation while waiting stops
  that attempt. Approval alone cannot restart it. A new call gets a fresh
  correlation ID unless `run_id_provider` supplies an application-owned stable
  operation ID. The application owns durable state, idempotency, reconciliation
  and any work already started.
