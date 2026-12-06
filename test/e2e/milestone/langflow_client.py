#!/usr/bin/env python3
"""Qualify the installed native LFX caller against an owned milestone fixture.

The Go harness owns the managed worker, policy transitions and SQL evidence.
This caller observes the MCP boundary only. It does not start Langflow's server,
canvas, model loop or surrounding workflow, and it never governs their tools.
"""

from __future__ import annotations

import asyncio
import hashlib
import importlib.metadata
import ipaddress
import json
import os
import socket
from pathlib import Path
from urllib.parse import urlsplit

LANGFLOW_REVISION = "260cbf347cc5563cc48c79094c175ca31532ea2b"
UTIL_SHA256 = "fc967fe3a496a682d67119404a3d4280dfbe1bc831b21d65f9e4f8e0f39e4e1f"
COMPONENT_SHA256 = "e125822930136495277cddf45a2ea5a5588b8a5f8f3f2e00ead8f16f9f56273e"
AGENT_ID = "milestone_agent"


def local_connections_only() -> None:
    """Keep actual TCP transport, while refusing external connection attempts."""
    original = socket.socket.connect

    def connect(sock, address):
        if isinstance(address, tuple) and not ipaddress.ip_address(address[0]).is_loopback:
            raise AssertionError("milestone caller attempted a non-loopback connection")
        return original(sock, address)

    socket.socket.connect = connect


def write_private(path: Path, payload: dict) -> None:
    """Retain a new bounded fixture record without overwriting prior evidence."""
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, "w", encoding="utf-8") as file:
        json.dump(payload, file, sort_keys=True)
        file.write("\n")
        file.flush()
        os.fsync(file.fileno())


def append_marker(path: Path, name: str, *, first: bool = False) -> None:
    """Record local caller work separately from the specialist's managed run."""
    flags = os.O_WRONLY | (os.O_CREAT | os.O_EXCL if first else os.O_APPEND)
    descriptor = os.open(path, flags, 0o600)
    with os.fdopen(descriptor, "a", encoding="utf-8") as file:
        json.dump({"owner": "caller", "event": name}, file, sort_keys=True)
        file.write("\n")
        file.flush()
        os.fsync(file.fileno())


async def invoke_unknown_tool(tool, intent: dict) -> str:
    """Require the native error boundary, rather than accepting any failure."""
    try:
        await tool.ainvoke(intent)
    except ValueError as error:
        message = str(error)
        if not all(
            marker in message
            for marker in (
                'agent "milestone_agent" run errored:',
                "Crash recovery requires reconciliation:",
                "external outcome is unknown.",
            )
        ):
            raise AssertionError("native caller did not return the conservative reconciliation error") from None
        return hashlib.sha256(message.encode("utf-8")).hexdigest()
    raise AssertionError("native caller converted an uncertain managed outcome into success")


async def main() -> None:
    local_connections_only()
    from lfx.base.mcp import util

    versions = {name: importlib.metadata.version(name) for name in ("lfx", "mcp", "langchain-core", "pydantic")}
    assert versions["lfx"] == "1.13.2" and versions["mcp"] == "1.30.0", "unqualified native caller version"
    source = Path(util.__file__).resolve()
    distribution = Path(importlib.metadata.distribution("lfx").locate_file("")).resolve()
    assert source.is_relative_to(distribution), "native caller was not imported from its installed distribution"
    component = source.parents[2] / "components/models_and_agents/mcp_component.py"
    assert hashlib.sha256(source.read_bytes()).hexdigest() == UTIL_SHA256, "native utility source changed"
    assert hashlib.sha256(component.read_bytes()).hexdigest() == COMPONENT_SHA256, "native component source changed"

    endpoint = os.environ["RUNKITE_MILESTONE_URL"].rstrip("/")
    parsed = urlsplit(endpoint)
    assert parsed.scheme == "http" and parsed.hostname and ipaddress.ip_address(parsed.hostname).is_loopback
    assert not parsed.username and not parsed.password and not parsed.path and not parsed.query and not parsed.fragment
    credential = os.environ["RUNKITE_MILESTONE_KEY"]
    operation_id = os.environ["RUNKITE_MILESTONE_OPERATION_ID"]
    assert operation_id and len(operation_id) <= 200, "invalid qualification operation identity"
    output = Path(os.environ["RUNKITE_MILESTONE_RECEIPT"])
    assert not output.exists(), "qualification receipt already exists"
    intent_path = output.with_suffix(".intent.json")
    marker_path = output.with_suffix(".caller.jsonl")
    intent = {
        "message": "Exercise the owned milestone policy contract",
        "thread_id": operation_id + "-thread",
        "run_id": operation_id,
    }
    write_private(intent_path, intent)
    append_marker(marker_path, "before_specialist", first=True)
    protocols: list[str] = []

    async def close(client) -> None:
        try:
            await client.disconnect()
        finally:
            manager = getattr(client, "_session_manager", None)
            if manager is not None:
                await manager.cleanup_all()

    async def connect():
        client = util.MCPStreamableHttpClient(tool_execution_timeout=150)
        try:
            mode, tools, cache = await util.update_tools(
                "runkite-milestone-qualification",
                {
                    "url": endpoint + "/mcp",
                    "mode": "Streamable_HTTP",
                    "headers": {"Authorization": "Bearer " + credential},
                    "allow_sse_fallback": False,
                },
                mcp_streamable_http_client=client,
            )
            assert mode == "Streamable_HTTP" and {tool.name for tool in tools} == {AGENT_ID}
            tool = cache[AGENT_ID]
            assert {"run_id", "thread_id", "message"}.issubset(tool.args_schema.model_fields)
            initialized = client.session._lf_initialize_result
            protocols.append(initialized.protocolVersion)
            return client, tool
        except BaseException:
            await close(client)
            raise

    async def invoke_unknown() -> str:
        client, tool = await connect()
        try:
            saved = json.loads(intent_path.read_text(encoding="utf-8"))
            assert saved == intent, "persisted caller intent changed"
            return await invoke_unknown_tool(tool, saved)
        finally:
            await close(client)

    async with asyncio.timeout(150):
        first_error = await invoke_unknown()
        append_marker(marker_path, "caught_unknown_outcome")
        retry_error = await invoke_unknown()
        assert first_error == retry_error, "same-operation retry did not return the retained terminal error"
        append_marker(marker_path, "after_specialist")

    markers = [json.loads(line) for line in marker_path.read_text(encoding="utf-8").splitlines()]
    assert markers == [
        {"owner": "caller", "event": name}
        for name in ("before_specialist", "caught_unknown_outcome", "after_specialist")
    ]
    write_private(
        output,
        {
            "passed": True,
            "caller": "langflow_native_lfx",
            "operation_id": operation_id,
            "agent_id": AGENT_ID,
            "langflow_revision": LANGFLOW_REVISION,
            "versions": versions,
            "native_client_sha256": UTIL_SHA256,
            "native_component_sha256": COMPONENT_SHA256,
            "protocol_versions": sorted(set(protocols)),
            "transport": "streamable_http",
            "terminal_error_category": "run_errored_reconciliation_required",
            "terminal_error_sha256": first_error,
            "retry_same_operation": True,
            "retry_same_terminal_error": True,
            "caller_markers": markers,
            "scope": (
                "Installed native LFX update_tools, schema conversion and StructuredTool.ainvoke against the "
                "owned managed specialist. The Go harness separately verifies policy phases, SQL unknown "
                "disposition, dispatch and effect counts. Caller markers remain outside the managed run. "
                "No Langflow canvas, server, model loop or governance of surrounding workflow tools."
            ),
        },
    )


if __name__ == "__main__":
    asyncio.run(main())
