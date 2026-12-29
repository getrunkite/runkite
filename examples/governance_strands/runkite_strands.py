"""Runkite tool authorization for the Strands Agents Python SDK."""

from __future__ import annotations

import asyncio
import json
from collections.abc import AsyncGenerator
from dataclasses import dataclass
from uuid import uuid4

from pydantic import BaseModel
from runkite_governance import GovernanceClient
from strands.middleware import ExecuteToolContext, MiddlewareHandler, MiddlewareNext, ToolResultEvent, TypedEvent
from strands.types.tools import AgentTool


@dataclass(frozen=True)
class GovernedTool:
    tool: AgentTool
    connector: str
    inputs: type[BaseModel]


def runkite_gate(
    client: GovernanceClient, *, agent_id: str, tools: list[GovernedTool]
) -> MiddlewareHandler[ExecuteToolContext, TypedEvent]:
    """Install last on ExecuteToolStage. Only allow a bound tool with a resolved decision."""
    bindings = {item.tool.tool_name: item for item in tools}
    if not agent_id.strip() or not bindings or len(bindings) != len(tools):
        raise ValueError("Provide an agent ID and distinct tool names")
    if any(not item.connector.strip() for item in tools):
        raise ValueError("Each tool needs a connector")

    async def gate(
        context: ExecuteToolContext, next_fn: MiddlewareNext[ExecuteToolContext, TypedEvent]
    ) -> AsyncGenerator[TypedEvent, None]:
        call = context.tool_use.copy()

        def blocked(message: str) -> ToolResultEvent:
            return ToolResultEvent({"toolUseId": call["toolUseId"], "status": "error", "content": [{"text": message}]})

        binding = bindings.get(call["name"])
        if binding is None or context.tool is not binding.tool or binding.tool.tool_name != call["name"]:
            yield blocked("Tool is not registered for this agent.")
            return

        try:
            inputs = binding.inputs.model_validate(call["input"], strict=True, extra="forbid")
            # Freeze the proposal before waiting. Give policy and execution separate copies.
            proposal = json.dumps(inputs.model_dump(mode="python"), allow_nan=False)
        except (KeyError, TypeError, ValueError):
            yield blocked("Invalid tool arguments.")
            return

        try:
            decision = await asyncio.to_thread(
                client.resolve,
                agent_id=agent_id,
                connector=binding.connector,
                tool=call["name"],
                args=json.loads(proposal),
                run_id=uuid4().hex,
                cancelled=context.cancel_signal,
            )
        except Exception:
            # Strands can send tool errors to the model. Keep transport details private.
            yield blocked("Could not confirm authorization. No tool ran.")
            return

        if context.cancel_signal.is_set() or not isinstance(decision, dict) or decision.get("effect") != "allow":
            yield blocked("Tool execution was not authorized.")
            return

        call["input"] = json.loads(proposal)
        async for event in next_fn(context.replace(tool_use=call)):
            yield event

    return gate
