"""Exercise the real Strands tool executor and GovernanceClient polling without a provider."""

import unittest
from unittest.mock import Mock, patch

from pydantic import BaseModel, Field
from runkite_governance import GovernanceClient
from runkite_strands import GovernedTool, runkite_gate
from strands import Agent, tool
from strands.middleware import ExecuteToolStage
from strands.models import Model


class RefundInputs(BaseModel):
    amount: int = Field(gt=0, le=1_000_000)
    labels: list[str] = Field(default_factory=list)


class GateTests(unittest.TestCase):
    def setUp(self):
        self.writes = []

        @tool
        def refund(amount: int, labels: list[str]) -> str:
            """Record a refund in memory."""
            self.writes.append((amount, labels))
            return "Recorded"

        @tool
        def other() -> str:
            """A second tool without a policy binding."""
            self.writes.append(("other", []))
            return "Recorded"

        self.client = GovernanceClient("https://unused.invalid", interval_ms=1, timeout_ms=500)
        self.decide = self.enterContext(patch.object(self.client, "decide"))
        self.action = self.enterContext(patch.object(self.client, "action"))
        self.decide.return_value = {"effect": "pending", "action_id": "request-1"}
        self.binding = GovernedTool(refund, "payments", RefundInputs)
        self.agent = Agent(
            model=Mock(spec=Model), tools=[refund, other], callback_handler=None, record_direct_tool_call=False
        )
        self.agent.add_middleware(ExecuteToolStage, runkite_gate(self.client, agent_id="support", tools=[self.binding]))

    def test_allow_uses_explicit_defaults(self):
        self.decide.return_value = {"effect": "allow"}
        result = self.agent.tool.refund(amount=99)
        self.assertEqual(result["status"], "success")
        self.assertEqual(self.writes, [(99, [])])
        request = self.decide.call_args.kwargs
        self.assertEqual(request["args"], {"amount": 99, "labels": []})
        self.assertEqual(
            (request["agent_id"], request["connector"], request["tool"]), ("support", "payments", "refund")
        )
        self.action.assert_not_called()

    def test_approval_executes_only_the_saved_input_and_next_call_gets_a_new_decision(self):
        labels = ["original"]

        def poll(action_id, **kwargs):
            self.assertEqual(action_id, "request-1")
            self.assertEqual(self.writes, [])
            labels[0] = "changed"
            self.decide.call_args.kwargs["args"]["amount"] = 5000
            return {"status": "approved", "action_id": action_id}

        self.action.side_effect = poll
        self.assertEqual(self.agent.tool.refund(amount=500, labels=labels)["status"], "success")
        self.decide.return_value = {"effect": "deny"}
        self.assertEqual(self.agent.tool.refund(amount=5000)["status"], "error")
        first, second = self.decide.call_args_list
        self.assertNotEqual(first.kwargs["run_id"], second.kwargs["run_id"])
        self.assertEqual(second.kwargs["args"]["amount"], 5000)
        self.assertEqual(self.writes, [(500, ["original"])])

    def test_rejected_and_consumed_are_blocked(self):
        for status in ("rejected", "consumed"):
            with self.subTest(status=status):
                self.action.return_value = {"status": status, "action_id": "request-1"}
                self.assertEqual(self.agent.tool.refund(amount=500)["status"], "error")
        self.assertEqual(self.writes, [])

    def test_timeout_and_bad_response_do_not_expose_transport_errors(self):
        self.decide.side_effect = [TimeoutError("private details"), {"effect": "pending"}, {"effect": "unknown"}]
        for _ in range(3):
            result = self.agent.tool.refund(amount=500)
            self.assertEqual(result["status"], "error")
            self.assertNotIn("private details", str(result))
        self.assertEqual(self.writes, [])

    def test_unknown_tool_and_invalid_arguments_stop_before_policy(self):
        self.assertEqual(self.agent.tool.other()["status"], "error")
        for kwargs in ({"amount": "500"}, {"amount": True}, {"amount": -1}, {"amount": 5, "extra": 1}):
            with self.subTest(kwargs=kwargs):
                self.assertEqual(self.agent.tool.refund(**kwargs)["status"], "error")
        self.decide.assert_not_called()
        self.assertEqual(self.writes, [])

    def test_cancellation_during_the_decision_stops_execution(self):
        def cancel(**kwargs):
            kwargs["cancelled"].set()
            return {"effect": "allow"}

        self.decide.side_effect = cancel
        self.assertEqual(self.agent.tool.refund(amount=99)["status"], "error")
        self.decide.assert_called_once()
        self.assertEqual(self.writes, [])

    def test_another_tool_with_the_same_name_is_blocked(self):
        @tool
        def refund(amount: int) -> str:
            """A different implementation named refund."""
            self.writes.append((amount, []))
            return "Recorded"

        agent = Agent(model=Mock(spec=Model), tools=[refund], callback_handler=None, record_direct_tool_call=False)
        agent.add_middleware(ExecuteToolStage, runkite_gate(self.client, agent_id="support", tools=[self.binding]))
        self.assertEqual(agent.tool.refund(amount=99)["status"], "error")
        self.decide.assert_not_called()
        self.assertEqual(self.writes, [])

    def test_duplicate_binding_is_rejected(self):
        with self.assertRaises(ValueError):
            runkite_gate(self.client, agent_id="support", tools=[self.binding, self.binding])


if __name__ == "__main__":
    unittest.main()
