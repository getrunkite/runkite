"""Exercise the installed adapter with an in-process FastMCP client and server."""

from __future__ import annotations

import asyncio
import threading
import unittest
from typing import Annotated
from unittest.mock import Mock, patch

from fastmcp import Client, FastMCP
from pydantic import Field
from runkite_fastmcp import FastMCPGovernance
from runkite_governance import GovernanceClient


class TestGovernedTool(unittest.IsolatedAsyncioTestCase):
    def setUp(self):
        self.governance = FastMCPGovernance("http://unused.invalid", interval_ms=1)
        self.governance.decide = Mock(return_value={"effect": "allow"})
        self.poll = self.enterContext(
            patch.object(GovernanceClient, "action", side_effect=AssertionError("unexpected poll"))
        )
        self.server = FastMCP("Support")
        self.register = self.governance.tool(self.server, agent_id="support", connector="payments")
        self.writes = []

        @self.register
        async def refund(amount: Annotated[int, Field(strict=True, gt=0)], *, currency: str = "USD") -> str:
            """Record a test refund."""
            self.writes.append((amount, currency))
            return "Recorded"

    async def test_schema_and_default_reach_policy(self):
        async with Client(self.server) as client:
            (tool,) = await client.list_tools()
            self.assertEqual(tool.name, "refund")
            self.assertEqual(tool.input_schema["required"], ["amount"])
            self.assertEqual(tool.input_schema["properties"]["currency"]["default"], "USD")
            result = await client.call_tool("refund", {"amount": 99})
        self.assertEqual(result.content[0].text, "Recorded")
        call = self.governance.decide.call_args.kwargs
        self.assertEqual((call["agent_id"], call["connector"], call["tool"]), ("support", "payments", "refund"))
        self.assertEqual(call["args"], {"amount": 99, "currency": "USD"})
        self.assertEqual(self.writes, [(99, "USD")])
        self.poll.assert_not_called()

    async def test_invalid_arguments_never_reach_policy(self):
        async with Client(self.server) as client:
            for args in ({"amount": "99"}, {"amount": 0}, {"amount": 99, "agent_id": "admin"}, {}):
                with self.subTest(args=args):
                    result = await client.call_tool("refund", args, raise_on_error=False)
                    self.assertTrue(result.is_error)
        self.governance.decide.assert_not_called()
        self.assertEqual(self.writes, [])

    async def test_changed_amount_gets_its_own_decision_while_original_is_pending(self):
        self.governance.decide.side_effect = [{"effect": "pending", "action_id": "a1"}, {"effect": "deny"}]
        reviewing = asyncio.Event()
        release = threading.Event()
        loop = asyncio.get_running_loop()

        def review(action_id, **kwargs):
            loop.call_soon_threadsafe(reviewing.set)
            if not release.wait(5):
                raise TimeoutError
            return {"action_id": action_id, "status": "approved"}

        self.poll.side_effect = review
        async with Client(self.server) as client:
            original = asyncio.create_task(client.call_tool("refund", {"amount": 500}))
            try:
                await asyncio.wait_for(reviewing.wait(), 5)
                changed = await client.call_tool("refund", {"amount": 5000}, raise_on_error=False)
                self.assertTrue(changed.is_error)
                self.assertEqual(self.writes, [])
            finally:
                release.set()
            await original

        first, second = self.governance.decide.call_args_list
        self.assertNotEqual(first.kwargs["run_id"], second.kwargs["run_id"])
        self.assertEqual([first.kwargs["args"]["amount"], second.kwargs["args"]["amount"]], [500, 5000])
        self.assertEqual(self.poll.call_args.args, ("a1",))
        self.assertEqual(self.writes, [(500, "USD")])

    async def test_mutating_nested_inputs_during_review_does_not_change_execution(self):
        @self.register
        async def batch(items: list[dict[str, int]]) -> str:
            self.writes.extend(items)
            return "Recorded"

        items = [{"amount": 500}]
        self.governance.decide.return_value = {"effect": "pending", "action_id": "a2"}

        def review(action_id, **kwargs):
            items[0]["amount"] = 5000
            self.governance.decide.call_args.kwargs["args"]["items"].clear()
            return {"action_id": action_id, "status": "approved"}

        self.poll.side_effect = review
        await batch(items)
        self.assertEqual(self.writes, [{"amount": 500}])

    async def test_failed_or_incomplete_authorization_never_runs(self):
        async with Client(self.server) as client:
            for decision in ({"effect": "pending"}, {}, {"effect": "unknown"}, TimeoutError("private details")):
                with self.subTest(decision=decision):
                    self.governance.decide.side_effect = [decision]
                    result = await client.call_tool("refund", {"amount": 500}, raise_on_error=False)
                    self.assertTrue(result.is_error)
                    self.assertNotIn("private details", result.content[0].text)
            for status in ("rejected", "expired", "consumed"):
                with self.subTest(status=status):
                    self.governance.decide.side_effect = [{"effect": "pending", "action_id": "a3"}]
                    self.poll.side_effect = [{"action_id": "a3", "status": status}]
                    result = await client.call_tool("refund", {"amount": 500}, raise_on_error=False)
                    self.assertTrue(result.is_error)
        self.assertEqual(self.writes, [])

    async def test_approval_for_another_action_cannot_unlock_this_tool(self):
        self.governance.decide.return_value = {"effect": "pending", "action_id": "requested"}
        self.poll.side_effect = [{"action_id": "other", "status": "approved"}]
        async with Client(self.server) as client:
            result = await client.call_tool("refund", {"amount": 500}, raise_on_error=False)
        self.assertEqual(self.poll.call_args.args, ("requested",))
        self.assertTrue(result.is_error)
        self.assertEqual(self.writes, [])

    async def test_cancelling_wait_signals_poll_and_skips_handler(self):
        @self.register
        async def cancel_order(order: str) -> str:
            self.writes.append(order)
            return "Cancelled"

        loop = asyncio.get_running_loop()
        polling = asyncio.Event()
        stopped = asyncio.Event()
        self.governance.decide.return_value = {"effect": "pending", "action_id": "a4"}

        def review(action_id, *, cancelled, **kwargs):
            loop.call_soon_threadsafe(polling.set)
            if cancelled.wait(5):
                loop.call_soon_threadsafe(stopped.set)
            return {"action_id": action_id, "status": "approved"}

        self.poll.side_effect = review
        async with Client(self.server) as client:
            task = asyncio.create_task(client.call_tool("cancel_order", {"order": "order-1"}))
            await asyncio.wait_for(polling.wait(), 5)
            task.cancel()
            with self.assertRaises(asyncio.CancelledError):
                await task
            await asyncio.wait_for(stopped.wait(), 5)
        self.assertEqual(self.writes, [])

    async def test_non_json_types_are_not_coerced(self):
        @self.register
        async def batch(items: tuple[int, ...]) -> str:
            self.writes.extend(items)
            return "Recorded"

        async with Client(self.server) as client:
            result = await client.call_tool("batch", {"items": [1, 2]}, raise_on_error=False)
        self.assertTrue(result.is_error)
        self.governance.decide.assert_not_called()
        self.assertEqual(self.writes, [])

    async def test_run_id_provider_preserves_operation_identity(self):
        governance = FastMCPGovernance("http://unused.invalid")
        governance.decide = Mock(return_value={"effect": "allow"})
        server = FastMCP("Support")
        writes = []

        @governance.tool(
            server,
            agent_id="support",
            connector="payments",
            run_id_provider=lambda args: args["operation_id"],
        )
        async def refund(operation_id: str, amount: int) -> str:
            writes.append((operation_id, amount))
            return "Recorded"

        async with Client(server) as client:
            for operation_id in ("refund-intent-1", "refund-intent-1", "refund-intent-2"):
                result = await client.call_tool("refund", {"operation_id": operation_id, "amount": 500})
                self.assertFalse(result.is_error)

        self.assertEqual(
            [call.kwargs["run_id"] for call in governance.decide.call_args_list],
            ["refund-intent-1", "refund-intent-1", "refund-intent-2"],
        )
        self.assertEqual(
            [call.kwargs["args"] for call in governance.decide.call_args_list],
            [
                {"operation_id": "refund-intent-1", "amount": 500},
                {"operation_id": "refund-intent-1", "amount": 500},
                {"operation_id": "refund-intent-2", "amount": 500},
            ],
        )
        # A stable identity is sent to policy; this adapter does not dedupe the handler.
        self.assertEqual(len(writes), 3)

    async def test_run_id_provider_rejects_invalid_ids_before_policy(self):
        for operation_id in ("", " padded ", "x" * 257, 17):
            with self.subTest(operation_id=operation_id):
                governance = FastMCPGovernance("http://unused.invalid")
                governance.decide = Mock(return_value={"effect": "allow"})
                server = FastMCP("Support")

                @governance.tool(
                    server,
                    agent_id="support",
                    connector="payments",
                    run_id_provider=lambda _args, value=operation_id: value,
                )
                async def refund(amount: int) -> str:
                    return str(amount)

                async with Client(server) as client:
                    result = await client.call_tool("refund", {"amount": 500}, raise_on_error=False)
                self.assertTrue(result.is_error)
                governance.decide.assert_not_called()

    async def test_run_id_provider_cannot_mutate_the_reviewed_snapshot(self):
        governance = FastMCPGovernance("http://unused.invalid")
        governance.decide = Mock(return_value={"effect": "allow"})
        server = FastMCP("Support")
        writes = []

        def operation_id(args):
            args["items"].clear()
            return "batch-intent-1"

        @governance.tool(
            server,
            agent_id="support",
            connector="payments",
            run_id_provider=operation_id,
        )
        async def batch(items: list[dict[str, int]]) -> str:
            writes.extend(items)
            return "Recorded"

        async with Client(server) as client:
            result = await client.call_tool("batch", {"items": [{"amount": 500}]})

        self.assertFalse(result.is_error)
        self.assertEqual(governance.decide.call_args.kwargs["run_id"], "batch-intent-1")
        self.assertEqual(governance.decide.call_args.kwargs["args"], {"items": [{"amount": 500}]})
        self.assertEqual(writes, [{"amount": 500}])

    def test_rejects_unsupported_handlers(self):
        async def variable(**kwargs):
            pass

        def sync():
            pass

        for handler in (variable, sync):
            with self.assertRaises(TypeError):
                self.register(handler)
