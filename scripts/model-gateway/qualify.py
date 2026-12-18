"""Opt-in local LiteLLM pilot. See docs/internal/model-gateway.md."""

from __future__ import annotations

import contextlib
import json
import os
import secrets
import sqlite3
import subprocess
import sys
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "python/adapters/openai_agents_adapter"))
import test_e2e as managed  # noqa: E402


class Model(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        model = request["model"]
        self.server.calls.append((self.path, model, request["stream"]))
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()

        def chunk(choices, **extra):
            data = dict(
                id="chatcmpl-pilot", object="chat.completion.chunk", created=1, model=model, choices=choices, **extra
            )
            self.wfile.write(f"data: {json.dumps(data)}\n\n".encode())
            self.wfile.flush()

        for delta in [{"role": "assistant"}, {"content": "Local "}, {"content": "reply"}]:
            chunk([{"index": 0, "delta": delta, "finish_reason": None}])
        if not self.server.release.wait(timeout=12):
            self.server.stalled.set()
            return
        chunk([{"index": 0, "delta": {}, "finish_reason": "stop"}])
        chunk([], usage={"prompt_tokens": 10, "completion_tokens": 4, "total_tokens": 14})
        self.wfile.write(b"data: [DONE]\n\n")


class Pilot(managed.ManagedOpenAIAgentsE2E):
    fixture = Path(__file__).with_name("agent.py")
    extra_graph_factories = ("unpriced", "unknown", "sdk_defaults")

    def additional_configuration(self):
        return {
            "finops": {
                "pricebook": {"pilot-priced": {"input_per_1k": 1, "output_per_1k": 2}},
                "budgets": {"agents": {f"{self.tenant_a}/{self.agent}": {"max_usd_per_day": 0.01}}},
            }
        }

    def setUp(self):
        self.assertFalse(os.getenv("RUNKITE_TEST_POSTGRES_DSN") or os.getenv("RUNKITE_TEST_REDIS_URL"))
        gateway_cli = Path(os.environ["PILOT_LITELLM"]).resolve()
        version = subprocess.check_output(
            [
                str(gateway_cli.with_name("python")),
                "-I",
                "-c",
                "from importlib.metadata import version; print(version('litellm'))",
            ],
            text=True,
            timeout=10,
        ).strip()
        self.assertEqual(version, "1.109.5", "The Admin pilot describes this exact LiteLLM version")
        port = managed._base.free_port()
        key = "sk-" + secrets.token_hex(32)
        self.extra_worker_environment = {
            "PILOT_KEY": key,
            "OPENAI_AGENTS_DISABLE_TRACING": "1",
            "PILOT_PORT": str(port),
        }
        super().setUp()
        self.model = ThreadingHTTPServer(("127.0.0.1", 0), Model)
        self.relays.append(self.model)
        self.model.calls = []
        self.model.release = threading.Event()
        self.model.stalled = threading.Event()
        self.addCleanup(self.model.release.set)
        threading.Thread(target=self.model.serve_forever, daemon=True).start()
        config = self.directory / "pilot.yaml"
        config.write_text(
            json.dumps(
                {
                    "model_list": [
                        {
                            "model_name": alias,
                            "litellm_params": {
                                "model": "openai/" + model,
                                "api_base": f"http://127.0.0.1:{self.model.server_port}/v1",
                                "api_key": "local-synthetic",
                            },
                        }
                        for alias, model in [("pilot-priced", "fixture-a"), ("pilot-unpriced", "fixture-b")]
                    ],
                    "litellm_settings": {"telemetry": False, "num_retries": 0},
                }
            )
        )
        gateway = self.launch(
            [str(gateway_cli), "--config", str(config), "--host", "127.0.0.1", "--port", str(port)],
            {
                **self.environment,
                "LITELLM_MASTER_KEY": key,
                "HOME": str(self.directory),
                "LITELLM_LOCAL_MODEL_COST_MAP": "True",
                "LITELLM_OFFLINE_MODE": "true",
            },
        )

        def ready():
            if gateway.child.poll() is not None:
                raise RuntimeError("Local gateway startup failed")
            return self.http.get(f"http://127.0.0.1:{port}/health/liveliness").is_success

        managed._base.wait_for("LiteLLM startup", ready, timeout=60)

    def rows(self):
        with contextlib.closing(sqlite3.connect((self.directory / "state.db").as_uri() + "?mode=ro", uri=True)) as db:
            return db.execute(
                "SELECT tenant_id, agent_id, run_id, model, tokens_in, tokens_out, usd_estimate FROM usage_events ORDER BY id"
            ).fetchall()

    def check_stream(self, thread, run, key):
        # Keep the model open until both fragments reach the plane. A buffered final answer cannot pass.
        deltas = []
        event = None
        with self.http.stream(
            "GET", f"{self.base}/threads/{thread}/runs/{run}/stream", headers={"Authorization": f"Bearer {key}"}
        ) as response:
            self.assertEqual(response.status_code, 200)
            for line in response.iter_lines():
                if line.startswith("event: "):
                    event = line[7:]
                elif event == "messages" and line.startswith("data: "):
                    deltas.append(json.loads(line[6:])[0]["content"])
                    if len(deltas) == 2:
                        self.model.release.set()
        self.assertFalse(self.model.stalled.is_set(), "The model closed before both fragments arrived")
        self.assertEqual(deltas, ["Local ", "reply"])
        self.assertEqual(event, "end")

    def check_case(self, case, graph):
        key, tenant, other = {
            "A": ("e2e-a", self.tenant_a, "e2e-b"),
            "B": ("e2e-b", self.tenant_b, "e2e-a"),
        }[case["tenant"]]
        thread = self.new_thread(key=key)
        before = list(self.model.calls)
        if case["id"] == "budget":
            sent, rows = self.counters.read_bytes(), self.rows()
            denied = self.request(
                f"/threads/{thread}/runs",
                {"agent_id": graph, "input": {"messages": [{"role": "user", "content": "synthetic"}]}},
                key=key,
                status=403,
            )
            self.assertIn("usd budget exceeded", json.dumps(denied).lower())
            self.assertEqual(self.request(f"/threads/{thread}/runs", key=key), [])
            self.assertEqual(self.counters.read_bytes(), sent)
            self.assertEqual(self.rows(), rows)
        else:
            self.model.release.clear()
            run = self.new_run(thread, "synthetic", agent=graph, key=key)["run_id"]
            if case["upstream"]:
                self.check_stream(thread, run, key)
                before.append(("/v1/chat/completions", case["upstream"], True))
            final = self.completed(thread, run, key=key)
            self.assertEqual(final["status"], "success" if case["upstream"] else "error")
            self.request(f"/threads/{thread}/runs/{run}", key=other, status=404)

            (sent,) = self.records(run, "sent")
            (received,) = self.records(run, "received")
            self.assertEqual(sent["requested"], case["alias"])
            self.assertEqual(sent["options"], {"include_usage": True} if case["includeUsage"] else None)
            self.assertEqual(received["status"], case["gatewayStatus"])
            self.assertTrue(sent["call"])
            self.assertNotIn(sent["call"], self.calls)
            self.calls.add(sent["call"])
            self.assertEqual(received["call"], sent["call"])

            usage = final["output"]["usage"]
            model = case["alias"] if case["upstream"] else ""
            self.assertEqual(usage.get("model", ""), model)
            self.assertEqual(usage.get("unmetered", False), case["tokens"] is None)
            counts = case["tokens"] or [0, 0]
            self.assertEqual([usage["prompt_tokens"], usage["completion_tokens"]], counts)
            self.expect_usage(graph, (1, *counts))
            self.expect_cost(graph, case["usd"] or 0)
            self.request(f"/threads/{thread}/runs/{run}/wait", key=key)
            (row,) = [item for item in self.rows() if item[2] == run]
            self.assertEqual(row[:-1], (tenant, graph, run, model, *counts))
            self.assertAlmostEqual(row[-1], case["usd"] or 0, places=9)

        self.assertEqual(self.model.calls, before)
        alerts = self.request(f"/admin-api/usage/alerts?tenant_id={tenant}&agent_id={graph}", key="e2e-admin")
        codes = {row["reason_code"] for row in alerts}
        if case["alert"]:
            self.assertIn(case["alert"], codes)
        else:
            self.assertFalse(codes & {"usage_unpriced", "usage_unmetered"})
        print("PASS", case["id"], flush=True)

    def test_gateway(self):
        self.calls = set()
        # Compare live observations with the public, redacted Admin fixture. Never export raw traces.
        cases = json.loads((Path(__file__).resolve().parents[2] / "admin-ui/src/lib/gatewayPilot.json").read_text())
        graphs = {
            "priced": self.agent,
            "defaults": self.extra_graphs["sdk_defaults"],
            "unpriced": self.extra_graphs["unpriced"],
            "budget": self.agent,
            "unknown": self.extra_graphs["unknown"],
        }
        self.assertEqual([c["id"] for c in cases], list(graphs))
        for case in cases:
            self.check_case(case, graphs[case["id"]])
        self.assertEqual((len(self.calls), len(self.model.calls), len(self.rows())), (4, 3, 4))


if __name__ == "__main__":
    if not os.environ.get("RUNKITE_TEST_BINARY"):
        sys.exit("Missing installed runner test setup")
    unittest.main(argv=[sys.argv[0], "Pilot.test_gateway"], verbosity=2)
