"""Focused safeguards for the native caller probe, without importing LFX."""

from __future__ import annotations

import hashlib
import json
import socket
import stat
import tempfile
import unittest
from pathlib import Path
from unittest.mock import AsyncMock, Mock, patch

import langflow_client


class CallerEvidenceTests(unittest.TestCase):
    def test_intent_is_private_and_cannot_overwrite_a_previous_attempt(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "intent.json"
            intent = {"run_id": "owned-operation", "message": "qualification"}
            langflow_client.write_private(path, intent)
            self.assertEqual(json.loads(path.read_text()), intent)
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)
            with self.assertRaises(FileExistsError):
                langflow_client.write_private(path, {"run_id": "replacement"})
            self.assertEqual(json.loads(path.read_text()), intent)

    def test_caller_markers_are_separate_and_do_not_invent_missing_prior_work(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "caller.jsonl"
            with self.assertRaises(FileNotFoundError):
                langflow_client.append_marker(path, "after_specialist")
            langflow_client.append_marker(path, "before_specialist", first=True)
            with self.assertRaises(FileExistsError):
                langflow_client.append_marker(path, "before_specialist", first=True)
            langflow_client.append_marker(path, "after_specialist")
            self.assertEqual(
                [json.loads(line) for line in path.read_text().splitlines()],
                [
                    {"owner": "caller", "event": "before_specialist"},
                    {"owner": "caller", "event": "after_specialist"},
                ],
            )
            self.assertEqual(stat.S_IMODE(path.stat().st_mode), 0o600)

    def test_network_guard_rejects_external_targets_before_any_connect(self):
        with patch.object(socket.socket, "connect") as connect:
            langflow_client.local_connections_only()
            wrapper = socket.socket.connect
            with self.assertRaisesRegex(AssertionError, "non-loopback"):
                wrapper(None, ("192.0.2.1", 443))
            with self.assertRaisesRegex(AssertionError, "non-loopback"):
                wrapper(None, ("2001:db8::1", 443, 0, 0))
            connect.assert_not_called()
            wrapper(None, ("127.0.0.1", 1234))
            wrapper(None, ("::1", 1234, 0, 0))
            self.assertEqual(connect.call_count, 2)


class CallerTerminalBoundaryTests(unittest.IsolatedAsyncioTestCase):
    async def test_only_explicit_managed_reconciliation_error_produces_evidence(self):
        message = (
            'agent "milestone_agent" run errored: Crash recovery requires reconciliation: '
            "a prior dispatch may have executed; external outcome is unknown."
        )
        tool = Mock(ainvoke=AsyncMock(side_effect=ValueError(message)))
        intent = {"run_id": "owned-operation"}
        digest = await langflow_client.invoke_unknown_tool(tool, intent)
        self.assertEqual(digest, hashlib.sha256(message.encode()).hexdigest())
        tool.ainvoke.assert_awaited_once_with(intent)

    async def test_success_and_unrelated_errors_cannot_qualify_unknown_outcome(self):
        cases = (
            AsyncMock(return_value={"isError": False}),
            AsyncMock(side_effect=ValueError("transport unavailable")),
            AsyncMock(side_effect=ValueError('agent "milestone_agent" run errored: ordinary script error')),
            AsyncMock(side_effect=ValueError("reconciliation transport failed before run admission")),
            AsyncMock(
                side_effect=ValueError('agent "milestone_agent" run errored: ordinary reconciliation task failed')
            ),
        )
        for invoke in cases:
            with self.subTest(invoke=invoke), self.assertRaises(AssertionError):
                await langflow_client.invoke_unknown_tool(Mock(ainvoke=invoke), {"run_id": "owned-operation"})

    async def test_timeout_does_not_become_a_passing_terminal_result(self):
        tool = Mock(ainvoke=AsyncMock(side_effect=TimeoutError("bounded caller expired")))
        with self.assertRaises(TimeoutError):
            await langflow_client.invoke_unknown_tool(tool, {"run_id": "owned-operation"})


if __name__ == "__main__":
    unittest.main()
