# Govern Python tool calls in Strands Agents with Runkite

Use [Runkite](https://getrunkite.com/) to check a tool call before a Strands agent runs it.
Your app keeps its model, tools and credentials. This guide uses the Python SDK's
[ExecuteToolStage middleware](https://strandsagents.com/docs/user-guide/sdk/agents/middleware/)
and the published `runkite-governance` client. The [adapter](runkite_strands.py) is reusable
source in this directory. It requires no changes to Strands or a Runkite runner.

## Try it offline

Use Python 3.12 from the Runkite repository root. If you are reading a pinned GitHub
guide, check out that revision first. These are the versions tested together.

```sh
python3.12 -m venv .venv
.venv/bin/python -m pip install strands-agents==1.71.0 pydantic==2.14.4 runkite-governance==0.12.0
.venv/bin/python -m unittest discover -s examples/governance_strands -v
```

The [tests](test_gate.py) run the Strands tool executor and the client's polling logic.
They simulate the decision and action responses and count writes to an in-memory list.
They need no model provider, API key or running server. One test changes the proposed
refund during review and then requests a larger amount. Only the original $500 reaches
the tool. The $5,000 request receives its own decision and is denied.

## Add the gate to your agent

Follow [app-owned governance setup](../../docs/app-owned-governance.md) to configure a
trusted Runkite endpoint, an application key with `governance:decide` and a separate
reviewer. Use HTTPS outside local tests. For this example, grant the `support` agent
access to `payments.refund` in the app's tenant. To try the same three outcomes, set a
pending predicate for `amount > 100` and a deny predicate for `amount > 1000`. See the
[sample policy](../policy_fixtures/refunds.json) for predicate syntax and adjust its
tenant and agent IDs to match your configuration.

Copy `runkite_strands.py` into your server application. Pass your own Strands model to
`build_agent`. This tool only records amounts in memory.

```python
import os

from pydantic import BaseModel, Field
from runkite_governance import GovernanceClient
from runkite_strands import GovernedTool, runkite_gate
from strands import Agent, tool
from strands.middleware import ExecuteToolStage


class RefundInputs(BaseModel):
    amount: int = Field(gt=0, le=1_000_000)


def build_agent(model, writes):
    @tool
    def refund(amount: int) -> str:
        """Record a synthetic refund in whole dollars."""
        writes.append(amount)
        return "Recorded"

    client = GovernanceClient(
        os.environ["RUNKITE_HTTP_URL"],
        api_key=os.environ["RUNKITE_API_KEY"],
        timeout_ms=60_000,
    )
    agent = Agent(model=model, tools=[refund])
    agent.add_middleware(
        ExecuteToolStage,
        runkite_gate(
            client,
            agent_id="support",
            tools=[GovernedTool(refund, "payments", RefundInputs)],
        ),
    )
    return agent
```

With a separate reviewer ready, start with `writes = []`, then call
`agent = build_agent(model, writes)` and `agent.tool.refund(amount=500)`. In **Review > Approvals**, check the tenant, agent,
tool and amount. While review is pending the list stays empty. Approve within the
timeout to see `[500]`. A new call with `amount=5000` should return an error and leave
the list unchanged under the policy above.

## Execution limits

- Register the gate last, after any tool or argument rewrites. Bind every permitted
  tool by its actual object. An unbound or replaced tool is blocked. Calls that bypass
  this Strands agent also bypass its middleware.
- Use plain JSON inputs. Match the input model to the tool's types, defaults and
  constraints. Strands may validate again. Avoid aliases, custom serializers, injected
  arguments and later code that changes the meaning of a validated value.
- The gate validates strictly and snapshots the arguments before waiting. The client
  polls a pending action on the trusted plane within its deadline. Only an allow
  proceeds. Denial, cancellation before execution, timeout and transport errors stop
  that attempt. Approval after timeout cannot restart it.
- Each invocation gets a new correlation ID. A model can request the tool again.
  Use a durable application operation ID, downstream idempotency and reconciliation
  before connecting real writes. The gate provides no durable resume or rollback.
