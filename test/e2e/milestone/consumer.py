"""App-owned graph loaded by the freshly installed milestone Python worker.

The test controller chooses the next connector call only after checking the
previous observation. All policy decisions and upstream delivery use the
installed production connector helper. No model or external provider is used.
"""

from __future__ import annotations

import os
from typing import Annotated, Any, TypedDict
from urllib.parse import urlsplit

import httpx
from langchain_core.runnables import RunnableConfig
from langgraph.graph import END, START, StateGraph
from runkite_runner.connectors import ConnectorError, proxy_connector_mcp


class State(TypedDict):
    messages: Annotated[list[dict[str, Any]], lambda before, after: before + after]


def control_url() -> str:
    """Limit the test-only controller to the local orchestrator."""
    value = os.environ["RUNKITE_MILESTONE_CONTROL"].rstrip("/")
    parsed = urlsplit(value)
    if parsed.scheme != "http" or parsed.hostname not in {"127.0.0.1", "::1", "localhost"}:
        raise ValueError("The milestone controller must be a local HTTP endpoint")
    if parsed.username is not None or parsed.password is not None or parsed.query or parsed.fragment:
        raise ValueError("The milestone controller must not contain credentials, query or fragment")
    return value


async def exercise_contract(_state: State, config: RunnableConfig) -> State:
    """Keep the same managed run alive through the controller's policy phases."""
    run_id = config["configurable"]["run_id"]
    endpoint = control_url()
    # The final hold call remains in flight until the actual worker is killed.
    # Bound each await anyway so a lost controller cannot leave an idle worker.
    async with httpx.AsyncClient(timeout=120, trust_env=False) as controller:
        for step in range(32):
            request = {"run_id": run_id, "step": step}
            command_response = await controller.post(endpoint + "/next", json=request)
            command_response.raise_for_status()
            command = command_response.json()
            tool = command.get("tool")
            arguments = command.get("arguments")
            if not isinstance(tool, str) or not tool or not isinstance(arguments, dict):
                raise ValueError("Invalid milestone connector command")
            try:
                response = await proxy_connector_mcp(
                    config,
                    "fixture",
                    {
                        "jsonrpc": "2.0",
                        "id": step + 1,
                        "method": "tools/call",
                        "params": {"name": tool, "arguments": arguments},
                    },
                    timeout=120,
                )
            except ConnectorError as error:
                # Session denials are HTTP failures. Tool denials are JSON-RPC
                # responses. Keep both visible to the common contract assertions.
                response = {"transport_error": str(error)}
            observed = await controller.post(endpoint + "/result", json={**request, "response": response})
            observed.raise_for_status()
            if observed.json() != {"ok": True}:
                raise ValueError("The milestone controller did not acknowledge the observation")
    raise RuntimeError("The milestone contract exceeded its bounded phase count")


builder = StateGraph(State)
builder.add_node("exercise_contract", exercise_contract)
builder.add_edge(START, "exercise_contract")
builder.add_edge("exercise_contract", END)
graph = builder.compile()
