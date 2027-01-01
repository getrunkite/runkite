"""Register a FastMCP tool that checks Runkite before running its async handler."""

from __future__ import annotations

import asyncio
import inspect
import json
import threading
from collections.abc import Awaitable, Callable
from functools import wraps
from typing import Any
from uuid import uuid4

from fastmcp import FastMCP
from fastmcp.exceptions import ToolError
from runkite_governance import GovernanceClient, GovernanceError

Handler = Callable[..., Awaitable[Any]]


def _plain_json(value: Any) -> bool:
    # Don't silently change handler types (e.g. tuples or integer keys) on the wire.
    if type(value) is dict:
        return all(type(key) is str and _plain_json(item) for key, item in value.items())
    if type(value) is list:
        return all(_plain_json(item) for item in value)
    if type(value) is int:
        return abs(value) < 2**53
    return value is None or type(value) in (str, bool, float)


def _snapshot(arguments: dict[str, Any]) -> bytes:
    try:
        if not _plain_json(arguments):
            raise ValueError
        return json.dumps(arguments, allow_nan=False, ensure_ascii=False).encode()
    except (ValueError, RecursionError):
        raise ToolError("Expected plain JSON tool arguments.") from None


class FastMCPGovernance(GovernanceClient):
    """Runkite client with a registration decorator for async FastMCP tools."""

    def action(self, action_id: str, **kwargs: Any) -> dict[str, Any]:
        # v0.12.0 validates the response shape. Also bind each poll to its request.
        action = super().action(action_id, **kwargs)
        if action["action_id"] != action_id:
            raise GovernanceError("Mismatched governance action", 502)
        return action

    def tool(
        self,
        server: FastMCP,
        *,
        agent_id: str,
        connector: str,
        run_id_provider: Callable[[dict[str, Any]], str] | None = None,
    ) -> Callable[[Handler], Handler]:
        """Register a governed tool, optionally with a caller-owned stable run ID.

        A stable ID lets Runkite reuse an exact matching pending review. The
        application must still persist the ID-to-arguments binding and completed
        result if it needs safe retries after execution.
        """
        if not agent_id.strip() or not connector.strip():
            raise ValueError("Provide an agent ID and connector")

        def register(handler: Handler) -> Handler:
            signature = inspect.signature(handler)
            if not inspect.iscoroutinefunction(handler) or any(
                p.kind not in (inspect.Parameter.POSITIONAL_OR_KEYWORD, inspect.Parameter.KEYWORD_ONLY)
                for p in signature.parameters.values()
            ):
                raise TypeError("Expected an async tool with named parameters")
            name = handler.__name__

            @wraps(handler)
            async def guarded(*args: Any, **kwargs: Any) -> Any:
                # FastMCP has validated the call. Include defaults and isolate both
                # policy and execution from mutations during the wait.
                bound = signature.bind(*args, **kwargs)
                bound.apply_defaults()
                proposal = _snapshot(bound.arguments)
                try:
                    run_id = run_id_provider(json.loads(proposal)) if run_id_provider is not None else uuid4().hex
                except Exception:
                    raise ToolError("Could not identify tool operation.") from None
                if (
                    not isinstance(run_id, str)
                    or not run_id
                    or run_id != run_id.strip()
                    or len(run_id.encode("utf-8")) > 256
                ):
                    raise ToolError("Could not identify tool operation.")
                await self._authorize(agent_id, connector, name, json.loads(proposal), run_id)
                return await handler(**json.loads(proposal))

            server.tool(guarded, name=name, task=False)
            return guarded

        return register

    async def _authorize(
        self, agent_id: str, connector: str, name: str, arguments: dict[str, Any], run_id: str
    ) -> None:
        cancelled = threading.Event()
        try:
            decision = await asyncio.to_thread(
                self.resolve,
                agent_id=agent_id,
                connector=connector,
                tool=name,
                args=arguments,
                run_id=run_id,
                cancelled=cancelled,
            )
        except Exception:
            # Tool errors are visible to the MCP client. Keep transport details private.
            raise ToolError("Could not confirm tool authorization.") from None
        finally:
            cancelled.set()

        if not isinstance(decision, dict) or decision.get("effect") != "allow":
            raise ToolError("Tool execution was not authorized.")
