#!/usr/bin/env python3
"""Check isolation and owned cleanup before running the heavier SQL milestone."""

import fcntl
import importlib.util
import json
import os
import subprocess
import sys
import tempfile
import time
import unittest
from pathlib import Path

SCRIPT = Path(__file__).with_name("qualify-control-plane-milestone.py")
SPEC = importlib.util.spec_from_file_location("milestone_supervisor", SCRIPT)
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


def lock_held(path):
    with path.open("a") as handle:
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
            return False
        except BlockingIOError:
            return True


class MilestoneSupervisorTests(unittest.TestCase):
    def test_postgres_readiness_ignores_the_temporary_unix_socket_server(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-ready-") as temporary:
            supervisor = MODULE.Supervisor(Path(temporary), MODULE.clean_environment(os.environ))
            queries = []

            def run(command, _name, **_options):
                queries.append(command)
                if "--host" not in command or command[command.index("--host") + 1] != "127.0.0.1":
                    return 0, "PostgreSQL temporary bootstrap server"
                self.assertIn("--dbname", command)
                self.assertEqual(command[command.index("--dbname") + 1], "milestone")
                self.assertEqual(command[command.index("--command") + 1], "SELECT version()")
                if len(queries) == 1:
                    return 2, "connection refused before final TCP startup"
                return 0, "PostgreSQL 17.12 final TCP server\n"

            supervisor.run = run
            self.assertEqual(supervisor.wait_postgres_version("owned-postgres"), "PostgreSQL 17.12 final TCP server\n")
            self.assertEqual(len(queries), 2, "a temporary bootstrap server was accepted as ready")

    def test_postgres_readiness_requires_a_successful_version_read(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-read-") as temporary:
            supervisor = MODULE.Supervisor(Path(temporary), MODULE.clean_environment(os.environ))
            observations = iter([(2, "PostgreSQL query failed"), (0, "no SQL result"), (0, "PostgreSQL 17.12\n")])
            supervisor.run = lambda *_args, **_kwargs: next(observations)
            self.assertEqual(supervisor.wait_postgres_version("owned-postgres"), "PostgreSQL 17.12\n")

    def valid_receipt(self):
        provenance = {"source_snapshot": {"sha256": "fixture-current-source"}}
        receipt = {
            "schema_version": 1,
            "passed": True,
            "backend": "Postgres + Redis",
            "provenance": provenance,
            "consumers": [
                {
                    "consumer": name,
                    "passed": True,
                    "cases": sorted(MODULE.REQUIRED_CASES),
                    "run_id": "milestone-" + name + "-fixture",
                    "external_effects": 4,
                    "runner_assignments": 1,
                    "connector_actions": 6,
                    "generation": 2,
                    "recovery_outcome": "unknown",
                    "native_langflow": False,
                    "native_evidence": None,
                }
                for name in ("python", "typescript", "langflow")
            ],
        }
        receipt["consumers"][2].update(
            native_langflow=True,
            native_evidence={
                "passed": True,
                "caller": "langflow_native_lfx",
                "operation_id": "milestone-langflow-fixture",
                "agent_id": "milestone_agent",
                "retry_same_operation": True,
                "retry_same_terminal_error": True,
                "transport": "streamable_http",
                "terminal_error_category": "run_errored_reconciliation_required",
                "terminal_error_sha256": "a" * 64,
                "protocol_versions": ["2025-11-25"],
                "caller_markers": [
                    {"owner": "caller", "event": event}
                    for event in ("before_specialist", "caught_unknown_outcome", "after_specialist")
                ],
                "versions": {"lfx": "1.13.2", "mcp": "1.30.0"},
                **MODULE.native_pins(),
            },
        )
        return receipt, provenance

    def test_receipt_requires_all_consumers_all_cases_and_current_source(self):
        receipt, provenance = self.valid_receipt()
        MODULE.validate_receipt(receipt, provenance)
        for change in ("missing_consumer", "missing_case", "duplicate_consumer", "failed_case", "stale_source"):
            with self.subTest(change=change), self.assertRaises(MODULE.QualificationFailure):
                invalid = json.loads(json.dumps(receipt))
                if change == "missing_consumer":
                    invalid["consumers"].pop()
                elif change == "missing_case":
                    invalid["consumers"][0]["cases"].pop()
                elif change == "duplicate_consumer":
                    invalid["consumers"][0]["consumer"] = "typescript"
                elif change == "failed_case":
                    invalid["consumers"][1]["passed"] = False
                else:
                    invalid["provenance"]["source_snapshot"]["sha256"] = "fixture-prior-source"
                MODULE.validate_receipt(invalid, provenance)

    def test_receipt_rejects_missing_or_incorrect_execution_proof(self):
        receipt, provenance = self.valid_receipt()
        for field, value in (
            ("external_effects", None),
            ("external_effects", 5),
            ("runner_assignments", 2),
            ("connector_actions", 5),
            ("generation", 0),
            ("generation", True),
            ("recovery_outcome", "success"),
            ("native_langflow", True),
        ):
            with self.subTest(field=field, value=value), self.assertRaises(MODULE.QualificationFailure):
                invalid = json.loads(json.dumps(receipt))
                invalid["consumers"][0][field] = value
                MODULE.validate_receipt(invalid, provenance)

    def test_receipt_rejects_unbound_or_unpinned_native_caller_evidence(self):
        receipt, provenance = self.valid_receipt()
        evidence = receipt["consumers"][2]["native_evidence"]
        for field in evidence:
            with self.subTest(omitted=field), self.assertRaises(MODULE.QualificationFailure):
                invalid = json.loads(json.dumps(receipt))
                del invalid["consumers"][2]["native_evidence"][field]
                MODULE.validate_receipt(invalid, provenance)
        for field, value in (
            ("operation_id", "another-operation"),
            ("agent_id", "another-agent"),
            ("retry_same_operation", False),
            ("native_client_sha256", "b" * 64),
            ("versions", {"lfx": "1.13.1", "mcp": "1.30.0"}),
        ):
            with self.subTest(field=field), self.assertRaises(MODULE.QualificationFailure):
                invalid = json.loads(json.dumps(receipt))
                invalid["consumers"][2]["native_evidence"][field] = value
                MODULE.validate_receipt(invalid, provenance)

    def test_consumed_runtime_body_change_cannot_reuse_the_initial_snapshot(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-body-") as temporary:
            directory = Path(temporary)
            module = directory / "python/site-packages/runkite_runner/__init__.py"
            cli = directory / "typescript/node_modules/runkite-runner/dist/cli.js"
            python_config, typescript_config = directory / "python/runkite.json", directory / "typescript/runkite.json"
            for path in (
                module,
                cli,
                cli.parent.parent / "package.json",
                python_config,
                typescript_config,
                python_config.with_name("consumer.py"),
                typescript_config.with_name("consumer.mjs"),
            ):
                path.parent.mkdir(parents=True, exist_ok=True)
                path.write_text("fixture initial body")
            snapshot = MODULE.consumed_runtime_snapshot(
                {"module": str(module)}, str(cli), str(python_config), str(typescript_config)
            )
            cli.write_text("changed installed worker body")
            actual = MODULE.consumed_runtime_snapshot(
                {"module": str(module)}, str(cli), str(python_config), str(typescript_config)
            )
            with self.assertRaisesRegex(MODULE.QualificationFailure, "changed during"):
                MODULE.require_unchanged(snapshot, actual, "consumed body")

    def test_selected_virtualenv_launcher_preserves_the_consuming_environment(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-venv-") as temporary:
            consumer = Path(temporary) / "consumer"
            subprocess.run([sys.executable, "-m", "venv", "--without-pip", str(consumer)], check=True, timeout=20)
            selected = MODULE.executable(str(consumer / "bin/python"))
            actual = subprocess.check_output(
                [selected, "-I", "-c", "import sys;print(sys.prefix)"], text=True, timeout=10
            )
            self.assertEqual(Path(actual.strip()).resolve(), consumer.resolve())

    def test_ambient_application_credentials_and_targets_are_not_inherited(self):
        source = {
            "PATH": "/fixture/bin",
            "LANG": "C.UTF-8",
            "HOME": "/fixture/home",
            "POSTGRES_DSN": "unrelated",
            "REDIS_URL": "unrelated",
            "RUNNER_TOKEN": "unrelated",
            "NPM_TOKEN": "unrelated",
            "NODE_AUTH_TOKEN": "unrelated",
            "PYTHONPATH": "unrelated",
            "RUNKITE_MILESTONE_CONFIG": "unrelated",
            "DOCKER_HOST": "tcp://unrelated:2375",
            "AWS_ACCESS_KEY_ID": "unrelated",
            "HTTPS_PROXY": "unrelated",
        }
        self.assertEqual(
            MODULE.clean_environment(source),
            {
                "PATH": "/fixture/bin",
                "LANG": "C.UTF-8",
                "HOME": "/fixture/home",
            },
        )

    def test_refuses_unowned_cleanup_even_when_container_name_matches(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-guard-") as temporary:
            supervisor = MODULE.Supervisor(Path(temporary), MODULE.clean_environment(os.environ))
            name = "runkite-milestone-postgres-" + supervisor.run_id
            supervisor.containers = [name]
            commands = []

            def run(command, _name, **_options):
                commands.append(command)
                return 0, json.dumps(
                    [{"Id": "a" * 64, "Name": "/" + name, "Config": {"Labels": {MODULE.LABEL: "another-run"}}}]
                )

            supervisor.run = run
            self.assertEqual(supervisor.cleanup(), [name])
            self.assertEqual(len(commands), 1)
            self.assertNotIn("rm", commands[0])

    def test_rejects_externally_published_backend_port(self):
        for address in ("0.0.0.0", "::", "192.0.2.10"):
            with self.subTest(address=address), self.assertRaises(MODULE.QualificationFailure):
                MODULE.loopback_port(
                    {"NetworkSettings": {"Ports": {"5432/tcp": [{"HostIp": address, "HostPort": "12345"}]}}}, 5432
                )

    def test_timeout_stops_the_owned_process_group(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-timeout-") as temporary:
            directory = Path(temporary)
            lock = directory / "held.lock"
            source = (
                "import fcntl,signal,time; handle=open("
                + repr(str(lock))
                + ",'a'); fcntl.flock(handle,fcntl.LOCK_EX); signal.signal(signal.SIGTERM,signal.SIG_IGN); print('controlled fixture is waiting',flush=True); time.sleep(30)"
            )
            supervisor = MODULE.Supervisor(directory, MODULE.clean_environment(os.environ))
            with self.assertRaisesRegex(MODULE.QualificationFailure, "held-command timed out"):
                supervisor.run([sys.executable, "-c", source], "held-command", timeout=0.3)
            self.assertFalse(lock_held(lock), "owned timed-out process still holds its external lock")
            self.assertEqual(supervisor.command_failure["command"], "held-command")
            self.assertEqual(supervisor.command_failure["reason"], "timeout")
            self.assertGreaterEqual(supervisor.command_failure["elapsed_seconds"], 0.3)
            self.assertEqual(supervisor.command_failure["limit_seconds"], 0.3)
            self.assertIn("controlled fixture is waiting", (directory / "01-held-command.log").read_text())

    def test_successful_leader_exit_still_stops_its_owned_descendant(self):
        with tempfile.TemporaryDirectory(prefix="runkite-milestone-child-") as temporary:
            directory = Path(temporary)
            ready, lock = directory / "ready", directory / "held.lock"
            child = (
                "import fcntl,pathlib,signal,time; handle=open("
                + repr(str(lock))
                + ",'a'); fcntl.flock(handle,fcntl.LOCK_EX); signal.signal(signal.SIGTERM,signal.SIG_IGN); pathlib.Path("
                + repr(str(ready))
                + ").touch(); time.sleep(30)"
            )
            leader = (
                "import pathlib,subprocess,sys,time\n"
                "subprocess.Popen([sys.executable,'-c'," + repr(child) + "])\n"
                "deadline=time.monotonic()+3\n"
                "while not pathlib.Path(" + repr(str(ready)) + ").exists():\n"
                " if time.monotonic()>deadline: raise RuntimeError('fixture child did not start')\n"
                " time.sleep(0.01)\n"
            )
            supervisor = MODULE.Supervisor(directory, MODULE.clean_environment(os.environ))
            try:
                supervisor.run([sys.executable, "-c", leader], "leader-exit", timeout=5)
            except MODULE.QualificationFailure as error:
                # Some managed hosts forbid the final group-existence probe
                # after an orphan exits. The supervisor must report that limit.
                self.assertIn("process-group cleanup is unconfirmed", str(error))
            self.assertTrue(ready.exists())
            deadline = time.monotonic() + 2
            while lock_held(lock) and time.monotonic() < deadline:
                time.sleep(0.02)
            self.assertFalse(lock_held(lock), "owned descendant survived its successful leader")


if __name__ == "__main__":
    unittest.main()
