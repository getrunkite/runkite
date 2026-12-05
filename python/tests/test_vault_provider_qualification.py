"""Owned Vault runner failure paths with mocked Docker, not provider qualification."""

import contextlib
import hashlib
import importlib.util
import io
import json
import subprocess
import sys
import tempfile
import types
import unittest
import uuid
from pathlib import Path
from unittest.mock import MagicMock, Mock, patch

ROOT = Path(__file__).resolve().parents[2]
SOURCE = ROOT / "scripts/qualify-vault-provider.py"
DEFAULT_REPORT = object()
QUALIFICATION_CASES = (
    "normal_full_capabilities",
    "mixed_capabilities",
    "self_lookup_denied",
    "capabilities_self_denied",
    "parameter_constraints",
    "token_rotation",
    "revoked_token",
    "expired_token",
    "limited_four_uses",
    "limited_final_use",
    "wrong_tls_identity",
    "untrusted_ca",
    "denied_subnet",
    "page_reads",
)


def synthetic_provider_report(browser=False):
    names = ("TestLiveVaultProviderBrowser",) if browser else QUALIFICATION_CASES
    return {
        "schema_version": 1,
        "status": "pass",
        "vault_version": "2.2.2",
        "process_uid": 1001,
        "process_gid": 1001,
        "cases": [
            {"name": name, "status": "pass", "lifecycle_unchanged": True, "captured_snapshot_unchanged": True}
            for name in names
        ],
    }


def load_runner():
    name = "vault_provider_qualification_" + uuid.uuid4().hex
    spec = importlib.util.spec_from_file_location(name, SOURCE)
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    try:
        spec.loader.exec_module(module)
    finally:
        sys.modules.pop(name, None)
    return module


class MockDocker:
    """Model only this runner's Docker contract; unexpected commands fail the test."""

    image_id = "sha256:" + "b" * 64

    def __init__(
        self,
        evidence,
        *,
        actions=None,
        exit_code=0,
        cleanup_fail=False,
        container_ip="172.30.0.2",
        running=False,
        internal=True,
        prep_timeout=False,
        provider_report=DEFAULT_REPORT,
        provider_report_filename=None,
    ):
        self.evidence = evidence
        self.actions = actions
        self.exit_code = exit_code
        self.cleanup_fail = cleanup_fail
        self.container_ip = container_ip
        self.running = running
        self.internal = internal
        self.prep_timeout = prep_timeout
        self.provider_report = provider_report
        self.provider_report_filename = provider_report_filename
        self.forwarder = None
        self.forwarded = None
        self.report_bytes = None
        self.calls = []
        self.resources = {}
        self.resource_ids = {}
        self.run_id = None
        self.container_run = None
        self.log_completed = False

    def run(self, args, **kwargs):
        args = list(args)
        self.calls.append((args, kwargs))
        output = ""
        error = ""
        code = 0
        if args[:3] == ["git", "-C", str(ROOT)]:
            output = "e15f604af8e3f0d5a0f268127978f9ae210a23a3\n"
        elif args[:2] == ["docker", "build"]:
            if "--iidfile" in args:
                Path(args[args.index("--iidfile") + 1]).write_text(self.image_id + "\n")
            output = "synthetic sanitized image build\n"
        elif args[:3] == ["docker", "image", "inspect"]:
            output = json.dumps([{"Id": self.image_id}])
        elif args[:3] == ["docker", "network", "create"]:
            self.run_id = args[args.index("--label") + 1].split("=", 1)[1]
            self.resources[("network", args[-1])] = self.run_id
            self.resource_ids[self.resource_id("network", args[-1])] = ("network", args[-1])
            output = "synthetic-owned-network\n"
        elif args[:3] in (["docker", "network", "inspect"], ["docker", "container", "inspect"]):
            kind, name = args[1], args[-1]
            owner = self.resources.get((kind, name))
            if owner is None:
                code, error = 1, f"Error response from daemon: No such {kind}: {name}\n"
                output = "[]\n"
            elif kind == "network":
                output = json.dumps(
                    [
                        {
                            "Id": self.resource_id(kind, name),
                            "Internal": self.internal,
                            "Labels": {"io.getrunkite.fixture": owner},
                            "IPAM": {"Config": [{"Subnet": "172.30.0.0/24"}]},
                        }
                    ]
                )
            else:
                output = json.dumps(
                    [
                        {
                            "Id": self.resource_id(kind, name),
                            "Config": {"Labels": {"io.getrunkite.fixture": owner}},
                            "State": {"Running": self.running, "ExitCode": self.exit_code},
                            "NetworkSettings": {
                                "Networks": {
                                    "runkite-vault-qualification-" + self.run_id: {"IPAddress": self.container_ip}
                                }
                                if self.run_id is not None
                                else {},
                                "Ports": None,
                            },
                        }
                    ]
                )
        elif len(args) >= 3 and args[0] == "docker" and args[1] in {"container", "network"} and args[2] == "ls":
            output = "".join(name + "\n" for kind, name in self.resources if kind == args[1])
        elif args[:2] == ["docker", "run"] and args[-3:] == ["go", "mod", "download"]:
            name = args[args.index("--name") + 1]
            label = args[args.index("--label") + 1].split("=", 1)[1]
            self.resources[("container", name)] = label
            self.resource_ids[self.resource_id("container", name)] = ("container", name)
            if self.prep_timeout:
                raise subprocess.TimeoutExpired(args, 600)
            self.resources.pop(("container", name))
            output = "synthetic public module preparation complete\n"
        elif args[:2] == ["docker", "run"] and "--detach" not in args:
            self.assert_version_probe(args)
            output = "Vault v2.2.2 (synthetic-version-metadata)\n"
        elif args[:2] == ["docker", "run"] and "--detach" in args:
            self.container_run = args
            name = args[args.index("--name") + 1]
            label = args[args.index("--label") + 1].split("=", 1)[1]
            self.resources[("container", name)] = label
            self.resource_ids[self.resource_id("container", name)] = ("container", name)
            output = "synthetic-owned-container\n"
        elif args[:2] == ["docker", "logs"]:
            self.log_completed = True
            selected = self.container_run[-1].strip("^$")
            actions = (
                self.actions
                if self.actions is not None
                else [
                    {"Action": "run", "Test": selected},
                    {"Action": "pass", "Test": selected},
                    {"Action": "pass", "Package": "fixture"},
                ]
            )
            output = "".join(json.dumps(action) + "\n" for action in actions)
            browser = selected == "TestLiveVaultProviderBrowser"
            report = (
                synthetic_provider_report(browser) if self.provider_report is DEFAULT_REPORT else self.provider_report
            )
            if report is not None:
                filename = self.provider_report_filename or (
                    "vault-provider-browser.json" if browser else "vault-provider-qualification.json"
                )
                self.report_bytes = (report if isinstance(report, str) else json.dumps(report)) + "\n"
                (self.evidence / filename).write_text(self.report_bytes)
        elif len(args) >= 3 and args[:1] == ["docker"] and args[1] in {"container", "network"} and args[2] == "rm":
            if self.cleanup_fail and args[1] == "container":
                code, error = 1, "synthetic cleanup failure must not become a passing receipt"
            else:
                target = self.resource_ids.get(args[-1], (args[1], args[-1]))
                self.resources.pop(target, None)
                output = "synthetic-owned-resource-removed\n"
        else:
            raise AssertionError("Unexpected mocked command: " + repr(args))
        stream = kwargs.get("stdout")
        if stream is not None:
            stream.write(output)
            return subprocess.CompletedProcess(args, code, None, None)
        return subprocess.CompletedProcess(args, code, output, error)

    @staticmethod
    def resource_id(kind, name):
        return hashlib.sha256((kind + ":" + name).encode()).hexdigest()

    @staticmethod
    def assert_version_probe(args):
        if (
            "--network" not in args
            or args[args.index("--network") + 1] != "none"
            or args[-2:] != ["/usr/local/bin/vault", "version"]
        ):
            raise AssertionError("Version probe must use no network and only request version metadata")


class VaultQualificationRunnerTests(unittest.TestCase):
    def invoke(
        self,
        *,
        actions=None,
        exit_code=0,
        cleanup_fail=False,
        browser=False,
        container_ip="172.30.0.2",
        race=False,
        running=False,
        internal=True,
        timeout=60,
        clock=None,
        evidence_name="new-evidence",
        prep_timeout=False,
        snapshots=None,
        provider_report=DEFAULT_REPORT,
        provider_report_filename=None,
        forwarder_error=False,
        denied_hash=None,
    ):
        runner = load_runner()
        with tempfile.TemporaryDirectory(prefix="vault-qualification-unit-") as directory:
            evidence = Path(directory) / evidence_name
            args = types.SimpleNamespace(
                evidence_dir=evidence,
                race=race,
                browser=browser,
                module_cache=None,
                build_cache=None,
                timeout_seconds=timeout,
            )
            docker = MockDocker(
                evidence,
                actions=actions,
                exit_code=exit_code,
                cleanup_fail=cleanup_fail,
                container_ip=container_ip,
                running=running,
                internal=internal,
                prep_timeout=prep_timeout,
                provider_report=provider_report,
                provider_report_filename=provider_report_filename,
            )

            def forward(info, network, subnets):
                docker.forwarded = (info, network, subnets)
                if forwarder_error:
                    raise OSError("synthetic unavailable host route")
                docker.forwarder = types.SimpleNamespace(
                    server_address=("127.0.0.1", 49199), shutdown=Mock(), server_close=Mock()
                )
                return docker.forwarder

            output, error = io.StringIO(), io.StringIO()
            # Supply only synthetic host-command metadata. Never inspect ambient
            # environment variables or run a Docker/provider command in unit tests.
            synthetic_os = types.SimpleNamespace(
                environ={"PATH": "/synthetic/tools"}, getuid=lambda: 1001, getgid=lambda: 1001
            )
            stable_snapshot = {"sha256": "a" * 64, "files_sha256": {"go.mod": "b" * 64}}
            original_read_bytes = Path.read_bytes

            def read_bytes(path):
                if path.name == denied_hash:
                    raise PermissionError("synthetic unreadable retained evidence")
                return original_read_bytes(path)

            with (
                patch.object(runner, "arguments", return_value=args),
                patch.object(runner, "os", synthetic_os),
                patch.object(runner.subprocess, "run", side_effect=docker.run),
                patch.object(runner.signal, "signal", return_value=object()),
                patch.object(runner.time, "monotonic", side_effect=clock if clock else None, return_value=100.0),
                patch.object(runner.time, "sleep", side_effect=AssertionError("Unit fixture must not wait")),
                patch.object(runner, "source_snapshot", side_effect=snapshots, return_value=stable_snapshot),
                patch.object(runner, "browser_forwarder", side_effect=forward),
                patch.object(Path, "read_bytes", new=read_bytes),
                contextlib.redirect_stdout(output),
                contextlib.redirect_stderr(error),
            ):
                status = runner.main()
            receipt = json.loads((evidence / "runner-result.json").read_text())
            browser_base = (
                (evidence / "browser-base-url.txt").read_text()
                if (evidence / "browser-base-url.txt").exists()
                else None
            )
            records = [
                (argv, {key: value for key, value in options.items() if key != "stdout"})
                for argv, options in docker.calls
            ]
            return status, receipt, docker, records, output.getvalue(), error.getvalue(), browser_base

    def test_pass_requires_selected_case_and_owned_cleanup_on_private_network(self):
        status, receipt, docker, calls, output, _error, browser_base = self.invoke()
        self.assertEqual(status, 0)
        self.assertEqual(receipt["status"], "passed")
        self.assertEqual(receipt["cleanup_failures"], [])
        self.assertEqual(receipt["passed_tests"], ["TestLiveVaultProviderQualification"])
        self.assertEqual(docker.resources, {})
        self.assertIsNone(browser_base)
        run = docker.container_run
        self.assertNotIn("--publish", run)
        self.assertIn("type=bind,source=" + str(ROOT) + ",target=/src,readonly", run)
        self.assertNotIn("-race", run)
        self.assertIn("RUNKITE_TEST_VAULT_PROVIDER=1", run)
        self.assertIn("RUNKITE_VAULT_TEST_HOST=vault-qualification", run)
        self.assertIn("--internal", next(argv for argv, _ in calls if argv[:3] == ["docker", "network", "create"]))
        removals = [argv for argv, _ in calls if len(argv) >= 3 and argv[0] == "docker" and argv[2] == "rm"]
        self.assertEqual([argv[1] for argv in removals], ["container", "network"])
        self.assertTrue(all(argv[-1] in docker.resource_ids for argv in removals))
        logs = [argv for argv, _ in calls if argv[:2] == ["docker", "logs"]]
        self.assertEqual(len(logs), 1)
        self.assertIn(logs[0][-1], docker.resource_ids, "normal diagnostic collection must use the owned immutable ID")
        build_options = next(options for argv, options in calls if argv[:2] == ["docker", "build"])
        self.assertTrue(build_options["env"]["BUILDX_CONFIG"].endswith("/new-evidence/buildx-state"))
        self.assertIn("qualification passed", output)
        self.assertEqual(receipt["source_snapshot"], {"sha256": "a" * 64, "files_sha256": {"go.mod": "b" * 64}})

    def test_missing_or_malformed_provider_report_cannot_pass(self):
        for browser in (False, True):
            for report in (None, "{", "null", "[]", "42", {"schema_version": 1}):
                with self.subTest(browser=browser, report=report):
                    status, receipt, docker, _calls, output, _error, _base = self.invoke(
                        browser=browser, provider_report=report
                    )
                    self.assertEqual(status, 1)
                    self.assertEqual(receipt["status"], "failed")
                    self.assertEqual(receipt["cleanup_failures"], [])
                    self.assertEqual(docker.resources, {})
                    self.assertNotIn("qualification passed", output)

    def test_failed_wrong_version_or_unsupported_provider_report_cannot_pass(self):
        for browser in (False, True):
            for field, value in (
                ("status", "fail"),
                ("status", "running"),
                ("vault_version", "2.2.3"),
                ("schema_version", 2),
            ):
                report = synthetic_provider_report(browser)
                report[field] = value
                with self.subTest(browser=browser, field=field, value=value):
                    status, receipt, docker, _calls, output, _error, _base = self.invoke(
                        browser=browser, provider_report=report
                    )
                    self.assertEqual(status, 1)
                    self.assertEqual(receipt["status"], "failed")
                    self.assertEqual(docker.resources, {})
                    self.assertNotIn("qualification passed", output)

    def test_report_must_confirm_expected_numeric_process_uid_and_gid(self):
        for browser in (False, True):
            for field in ("process_uid", "process_gid"):
                for value in (None, 0, 1002, "1001"):
                    report = synthetic_provider_report(browser)
                    if value is None:
                        report.pop(field)
                    else:
                        report[field] = value
                    with self.subTest(browser=browser, field=field, value=value):
                        status, receipt, docker, _calls, output, _error, _base = self.invoke(
                            browser=browser, provider_report=report
                        )
                        self.assertEqual(status, 1)
                        self.assertEqual(receipt["status"], "failed")
                        self.assertEqual(docker.resources, {})
                        self.assertNotIn("qualification passed", output)

    def test_incomplete_duplicate_or_unrelated_provider_cases_cannot_pass(self):
        for browser in (False, True):
            valid = synthetic_provider_report(browser)
            case_sets = [
                [],
                None,
                {},
                [None],
                [{"name": 7}],
                valid["cases"][:-1],
                valid["cases"] + [valid["cases"][0]],
                [dict(case, name="unrelated") for case in valid["cases"]],
            ]
            for cases in case_sets:
                report = dict(valid, cases=cases)
                with self.subTest(browser=browser, cases=cases):
                    status, receipt, docker, _calls, output, _error, _base = self.invoke(
                        browser=browser, provider_report=report
                    )
                    self.assertEqual(status, 1)
                    self.assertEqual(receipt["status"], "failed")
                    self.assertEqual(docker.resources, {})
                    self.assertNotIn("qualification passed", output)

    def test_failed_or_unproven_provider_case_invariants_cannot_pass(self):
        for browser in (False, True):
            for field, value in (
                ("status", "fail"),
                ("lifecycle_unchanged", False),
                ("captured_snapshot_unchanged", False),
                ("lifecycle_unchanged", 1),
                ("captured_snapshot_unchanged", "true"),
                ("lifecycle_unchanged", None),
            ):
                report = synthetic_provider_report(browser)
                report["cases"][0][field] = value
                with self.subTest(browser=browser, field=field, value=value):
                    status, receipt, docker, _calls, output, _error, _base = self.invoke(
                        browser=browser, provider_report=report
                    )
                    self.assertEqual(status, 1)
                    self.assertEqual(receipt["status"], "failed")
                    self.assertEqual(docker.resources, {})
                    self.assertNotIn("qualification passed", output)

    def test_each_mode_requires_its_own_provider_report_and_hashes_actual_evidence(self):
        for browser in (False, True):
            expected = "vault-provider-browser.json" if browser else "vault-provider-qualification.json"
            wrong = "vault-provider-qualification.json" if browser else "vault-provider-browser.json"
            with self.subTest(browser=browser, report="wrong-mode"):
                status, receipt, _docker, _calls, _output, _error, _base = self.invoke(
                    browser=browser, provider_report_filename=wrong
                )
                self.assertEqual(status, 1)
                self.assertEqual(receipt["status"], "failed")
            with self.subTest(browser=browser, report="correct-mode"):
                status, receipt, docker, _calls, _output, _error, _base = self.invoke(browser=browser)
                self.assertEqual(status, 0)
                self.assertEqual(
                    receipt["logs_sha256"][expected], hashlib.sha256(docker.report_bytes.encode()).hexdigest()
                )
                self.assertIn("go-test.jsonl", receipt["logs_sha256"])

    def test_source_changed_during_qualification_never_passes(self):
        initial = {"sha256": "a" * 64, "files_sha256": {"internal/credentials/provider.go": "b" * 64}}
        changed = {"sha256": "c" * 64, "files_sha256": {"internal/credentials/provider.go": "d" * 64}}
        status, receipt, docker, _calls, output, _error, _base = self.invoke(snapshots=[initial, changed])
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(receipt["source_snapshot"], initial)
        self.assertEqual(receipt["cleanup_failures"], [])
        self.assertEqual(docker.resources, {})
        self.assertNotIn("qualification passed", output)

    def test_source_snapshot_binds_actual_dirty_inputs_and_ignores_unrelated_output(self):
        runner = load_runner()
        with tempfile.TemporaryDirectory(prefix="vault-source-snapshot-") as directory:
            root = Path(directory).resolve()
            inputs = {
                "go.mod": "module synthetic\n",
                "go.sum": "synthetic checked dependency\n",
                "scripts/qualify-vault-provider.py": "# synthetic runner\n",
                "internal/credentials/provider.go": "package credentials\n",
                "internal/adminui/dist/index.html": "<title>Fixture</title>\n",
                "test/e2e/vaultverification/qualification_test.go": "package vaultverification\n",
                "test/e2e/vaultverification/Dockerfile": "FROM synthetic\n",
                "test/e2e/vaultverification/.dockerignore": "*\n",
            }
            for name, contents in inputs.items():
                source = root / name
                source.parent.mkdir(parents=True, exist_ok=True)
                source.write_text(contents)
            with (
                patch.object(runner, "ROOT", root),
                patch.object(runner, "__file__", str(root / "scripts/qualify-vault-provider.py")),
            ):
                before = runner.source_snapshot()
                self.assertEqual(set(before["files_sha256"]), set(inputs))
                self.assertEqual(before, runner.source_snapshot())
                unrelated = root / "evidence/not-an-input.json"
                unrelated.parent.mkdir()
                unrelated.write_text("synthetic retained result\n")
                self.assertEqual(before, runner.source_snapshot())
                (root / "internal/credentials/provider.go").write_text("package changed\n")
                after = runner.source_snapshot()
                self.assertNotEqual(before["sha256"], after["sha256"])
                self.assertNotEqual(
                    before["files_sha256"]["internal/credentials/provider.go"],
                    after["files_sha256"]["internal/credentials/provider.go"],
                )

    def test_nonzero_test_exit_stays_failed_even_when_cleanup_succeeds(self):
        status, receipt, docker, _calls, output, _error, _base = self.invoke(exit_code=1)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(receipt["cleanup_failures"], [])
        self.assertEqual(docker.resources, {})
        self.assertNotIn("qualification passed", output)

    def test_empty_skipped_or_different_test_results_cannot_pass(self):
        selections = [
            [],
            [{"Action": "pass", "Package": "fixture"}],
            [
                {"Action": "skip", "Test": "TestLiveVaultProviderQualification"},
                {"Action": "pass", "Package": "fixture"},
            ],
            [{"Action": "pass", "Test": "TestUnrelatedCase"}],
        ]
        for actions in selections:
            with self.subTest(actions=actions):
                status, receipt, docker, _calls, output, _error, _base = self.invoke(actions=actions)
                self.assertEqual(status, 1)
                self.assertEqual(receipt["status"], "failed")
                self.assertEqual(docker.resources, {})
                self.assertNotIn("qualification passed", output)

    def test_failed_cleanup_invalidates_selected_test_success(self):
        status, receipt, docker, _calls, output, _error, _base = self.invoke(cleanup_fail=True)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "cleanup_failed")
        self.assertEqual(receipt["test_status"], "passed")
        self.assertEqual(receipt["cleanup_failures"], ["container"])
        self.assertEqual([kind for kind, _name in docker.resources], ["container"])
        self.assertNotIn("qualification passed", output)

    def test_race_and_browser_mode_select_exact_test_and_relay_only_owned_ui(self):
        status, receipt, docker, _calls, _output, _error, base = self.invoke(browser=True, race=True)
        self.assertEqual(status, 0)
        self.assertTrue(receipt["race"])
        run = docker.container_run
        self.assertEqual(run.count("-race"), 1)
        self.assertIn("CGO_ENABLED=1", run)
        self.assertNotIn("--publish", run)
        self.assertEqual(run.count("--network"), 1)
        self.assertEqual(run[-1], "^TestLiveVaultProviderBrowser$")
        self.assertNotIn("8200", " ".join(run))
        self.assertEqual(base, "http://127.0.0.1:49199\n")
        info, network, subnets = docker.forwarded
        self.assertEqual(info["Config"]["Labels"], {"io.getrunkite.fixture": receipt["run_id"]})
        self.assertEqual(network, "runkite-vault-qualification-" + receipt["run_id"])
        self.assertEqual(info["NetworkSettings"]["Networks"], {network: {"IPAddress": "172.30.0.2"}})
        self.assertEqual(subnets, ["172.30.0.0/24"])
        docker.forwarder.shutdown.assert_called_once_with()
        docker.forwarder.server_close.assert_called_once_with()

    def test_browser_relay_is_closed_when_later_qualification_fails(self):
        status, receipt, docker, _calls, output, _error, _base = self.invoke(browser=True, provider_report=None)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(docker.resources, {})
        docker.forwarder.shutdown.assert_called_once_with()
        docker.forwarder.server_close.assert_called_once_with()
        self.assertNotIn("qualification passed", output)

    def test_browser_relay_start_failure_retains_owned_logs_before_cleanup_without_reporting_a_url(self):
        status, receipt, docker, calls, output, _error, base = self.invoke(browser=True, forwarder_error=True)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(receipt["cleanup_failures"], [])
        self.assertIsNone(base)
        self.assertEqual(docker.resources, {})
        self.assertTrue(docker.log_completed)
        self.assertIn("go-test.jsonl", receipt["logs_sha256"])
        log_index = next(index for index, (argv, _) in enumerate(calls) if argv[:2] == ["docker", "logs"])
        remove_index = next(index for index, (argv, _) in enumerate(calls) if argv[:3] == ["docker", "container", "rm"])
        self.assertLess(log_index, remove_index)
        self.assertIn(calls[log_index][0][-1], docker.resource_ids, "retained logs must use the owned immutable ID")
        self.assertNotIn("Disposable UI base:", output)
        self.assertNotIn("qualification passed", output)

    def test_noninternal_network_is_rejected_and_only_created_network_is_cleaned(self):
        status, receipt, docker, _calls, _output, _error, _base = self.invoke(internal=False)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertIsNone(docker.container_run)
        self.assertEqual(docker.resources, {})

    def test_deadline_failure_cleans_owned_resources_without_claiming_test_success(self):
        status, receipt, docker, _calls, output, _error, _base = self.invoke(
            running=True, clock=[0.0, 1_000.0, 1_001.0]
        )
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(docker.resources, {})
        self.assertNotIn("qualification passed", output)

    def test_existing_evidence_is_never_overwritten_and_invalid_timeout_never_reaches_docker(self):
        runner = load_runner()
        with tempfile.TemporaryDirectory(prefix="vault-evidence-existing-") as directory:
            existing = Path(directory)
            previous = existing / "runner-result.json"
            previous.write_text('{"status":"previous"}\n')
            for timeout in (59, 3601, 60):
                args = types.SimpleNamespace(evidence_dir=existing, timeout_seconds=timeout)
                with (
                    self.subTest(timeout=timeout),
                    patch.object(runner, "arguments", return_value=args),
                    patch.object(runner.subprocess, "run") as execute,
                ):
                    with self.assertRaises((runner.QualificationFailure, FileExistsError)):
                        runner.main()
                    execute.assert_not_called()
                self.assertEqual(previous.read_text(), '{"status":"previous"}\n')

    def test_comma_bind_path_never_launches_a_workload(self):
        status, receipt, docker, _calls, _output, _error, _base = self.invoke(evidence_name="new,evidence")
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertIsNone(docker.container_run)
        self.assertEqual(docker.resources, {})

    def test_version_and_workload_use_the_captured_immutable_image_id(self):
        _status, receipt, _docker, calls, _output, _error, _base = self.invoke()
        image_id = receipt["fixture_image_id"]
        runs = [argv for argv, _ in calls if argv[:2] == ["docker", "run"]]
        self.assertEqual(len(runs), 3)
        self.assertTrue(all(image_id in argv for argv in runs))

    def test_every_container_uses_host_uid_gid_and_go_paths_are_owned_writable_mounts(self):
        status, receipt, _docker, calls, _output, _error, _base = self.invoke()
        self.assertEqual(status, 0)
        self.assertEqual(receipt["container_user"], "1001:1001")
        runs = [argv for argv, _ in calls if argv[:2] == ["docker", "run"]]
        self.assertEqual(len(runs), 3)
        for run in runs:
            with self.subTest(run=run[-3:]):
                self.assertEqual(run.count("--user"), 1)
                self.assertEqual(run[run.index("--user") + 1], "1001:1001")
                self.assertNotIn("--privileged", run)
        go_runs = [run for run in runs if "go" in run]
        self.assertEqual(len(go_runs), 2)
        for run in go_runs:
            with self.subTest(run=run[-3:]):
                self.assertIn("GOCACHE=/gocache", run)
                self.assertIn("GOPATH=/gocache/gopath", run)
                self.assertIn("GOMODCACHE=/go/pkg/mod", run)
                self.assertIn("GOENV=off", run)
                for target in ("/gocache", "/go/pkg/mod"):
                    mount = next(
                        value for value in run if value.startswith("type=bind,") and "target=" + target in value
                    )
                    self.assertNotIn("readonly", mount)

    def test_unreadable_retained_evidence_never_passes_and_still_writes_runner_receipt(self):
        for browser, denied in (
            (False, "vault-provider-qualification.json"),
            (True, "vault-provider-browser.json"),
            (False, "go-test.jsonl"),
            (False, "dependency-preparation.log"),
        ):
            with self.subTest(browser=browser, denied=denied):
                status, receipt, docker, _calls, output, error, _base = self.invoke(browser=browser, denied_hash=denied)
                self.assertEqual(status, 1)
                self.assertNotEqual(receipt["status"], "passed")
                self.assertEqual(receipt["cleanup_failures"], [])
                self.assertEqual(docker.resources, {})
                self.assertEqual(receipt["test_status"], "passed")
                self.assertEqual(receipt["failure_class"], "EvidenceReadError")
                self.assertEqual(receipt["evidence_hash_failures"], [denied])
                self.assertNotIn(denied, receipt["logs_sha256"])
                self.assertNotIn("qualification passed", output)
                self.assertNotIn("synthetic unreadable retained evidence", output + error)

    def test_evidence_hash_failure_preserves_prior_test_failure_and_cleanup_failure(self):
        for options, expected_status in (({"exit_code": 1}, "failed"), ({"cleanup_fail": True}, "cleanup_failed")):
            with self.subTest(options=options):
                status, receipt, _docker, _calls, output, _error, _base = self.invoke(
                    denied_hash="go-test.jsonl", **options
                )
                self.assertEqual(status, 1)
                self.assertEqual(receipt["status"], expected_status)
                self.assertEqual(receipt["evidence_hash_failures"], ["go-test.jsonl"])
                if options.get("exit_code"):
                    self.assertEqual(receipt["failure_class"], "QualificationFailure")
                else:
                    self.assertEqual(receipt["cleanup_failures"], ["container"])
                self.assertNotIn("qualification passed", output)

    def test_build_tags_are_unique_to_each_run_to_keep_captured_image_ids_anchored(self):
        tags = []
        for _ in range(2):
            status, receipt, _docker, calls, _output, _error, _base = self.invoke()
            self.assertEqual(status, 0)
            build = next(argv for argv, _ in calls if argv[:2] == ["docker", "build"])
            tag = build[build.index("--tag") + 1]
            self.assertIn(receipt["run_id"], tag)
            tags.append(tag)
        self.assertNotEqual(tags[0], tags[1])

    def test_dependency_preparation_has_no_vault_flags_and_precedes_internal_runtime(self):
        status, _receipt, _docker, calls, _output, _error, _base = self.invoke()
        self.assertEqual(status, 0)
        prep_index = next(index for index, (argv, _) in enumerate(calls) if argv[-3:] == ["go", "mod", "download"])
        network_index = next(
            index for index, (argv, _) in enumerate(calls) if argv[:3] == ["docker", "network", "create"]
        )
        prep = calls[prep_index][0]
        self.assertLess(prep_index, network_index)
        self.assertNotIn("--publish", prep)
        self.assertIn("--rm", prep)
        self.assertTrue(prep[prep.index("--name") + 1].endswith("-deps"))
        self.assertFalse(any(value.startswith("RUNKITE_VAULT_") or value.startswith("RUNKITE_TEST_") for value in prep))
        self.assertFalse(any("target=/evidence" in value for value in prep))

    def test_interrupted_dependency_preparation_is_owned_and_cleaned_without_starting_vault(self):
        status, receipt, docker, calls, output, _error, _base = self.invoke(prep_timeout=True)
        self.assertEqual(status, 1)
        self.assertEqual(receipt["status"], "failed")
        self.assertEqual(docker.resources, {})
        self.assertIsNone(docker.container_run)
        self.assertFalse(any(argv[:3] == ["docker", "network", "create"] for argv, _ in calls))
        self.assertNotIn("qualification passed", output)


class VaultQualificationForwarderTests(unittest.TestCase):
    @staticmethod
    def info(network="owned-network", address="172.30.0.2"):
        return {"NetworkSettings": {"Networks": {network: {"IPAddress": address}}}}

    @staticmethod
    def fake_server_class():
        class FakeLoopbackServer:
            def __init__(self, address, handler):
                self.bound_address = address
                self.handler = handler
                self.server_address = (address[0], 49199)
                self.serve_forever = Mock()

        return FakeLoopbackServer

    def test_forwarder_binds_only_loopback_and_starts_daemon_without_opening_a_real_socket(self):
        runner = load_runner()
        thread = Mock()
        with (
            patch.object(runner.socketserver, "ThreadingTCPServer", self.fake_server_class()),
            patch.object(runner.threading, "Thread", return_value=thread) as start_thread,
            patch.object(
                runner.socket, "create_connection", side_effect=AssertionError("No real unit-test socket")
            ) as connect,
        ):
            server = runner.browser_forwarder(self.info(), "owned-network", ["172.30.0.0/24"])
            self.assertEqual(server.bound_address, ("127.0.0.1", 0))
            self.assertTrue(server.daemon_threads)
            self.assertFalse(server.block_on_close)
            start_thread.assert_called_once_with(target=server.serve_forever, daemon=True)
            thread.start.assert_called_once_with()
            connect.assert_not_called()

    def test_forwarder_rejects_unknown_extra_or_nonprivate_network_before_creating_a_listener(self):
        runner = load_runner()
        invalid = [
            {},
            {"NetworkSettings": {"Networks": None}},
            self.info("foreign-network"),
            {"NetworkSettings": {"Networks": {"owned-network": {"IPAddress": "172.30.0.2"}, "second-network": {}}}},
        ]
        invalid.extend(
            self.info(address=address)
            for address in ("0.0.0.0", "127.0.0.1", "169.254.1.2", "8.8.8.8", "172.31.0.2", "::1", "not-an-address")
        )
        for info in invalid:
            with (
                self.subTest(info=info),
                patch.object(runner.socketserver, "ThreadingTCPServer") as listener,
                patch.object(runner.threading, "Thread") as thread,
            ):
                with self.assertRaises((runner.QualificationFailure, ValueError)):
                    runner.browser_forwarder(info, "owned-network", ["172.30.0.0/24"])
                listener.assert_not_called()
                thread.assert_not_called()

    def test_relay_uses_only_fixed_ui_destination_and_bounded_transparent_io(self):
        runner = load_runner()
        request, upstream = Mock(), Mock()
        request.recv.return_value, upstream.recv.return_value = b"synthetic request", b"synthetic response"
        connection = MagicMock()
        connection.__enter__.return_value = upstream
        with (
            patch.object(runner.socketserver, "ThreadingTCPServer", self.fake_server_class()),
            patch.object(runner.threading, "Thread"),
            patch.object(runner.socket, "create_connection", return_value=connection) as connect,
            patch.object(runner.time, "monotonic", side_effect=[0, 1, 2]),
            patch.object(
                runner.select, "select", side_effect=[([request, upstream], [], []), ([], [], [])]
            ) as readable,
        ):
            server = runner.browser_forwarder(self.info(), "owned-network", ["172.30.0.0/24"])
            server.handler(request, ("127.0.0.1", 49999), server)
            connect.assert_called_once_with(("172.30.0.2", 8787), timeout=5)
            request.settimeout.assert_called_once_with(5)
            request.recv.assert_called_once_with(65536)
            upstream.recv.assert_called_once_with(65536)
            request.sendall.assert_called_once_with(b"synthetic response")
            upstream.sendall.assert_called_once_with(b"synthetic request")
            self.assertEqual(readable.call_count, 2)
            readable.assert_called_with([request, upstream], [], [], 15)

    def test_relay_suppresses_connection_error_details_and_stops_at_its_deadline(self):
        runner = load_runner()
        output, error = io.StringIO(), io.StringIO()
        connection = MagicMock()
        with (
            patch.object(runner.socketserver, "ThreadingTCPServer", self.fake_server_class()),
            patch.object(runner.threading, "Thread"),
            patch.object(
                runner.socket, "create_connection", side_effect=OSError("synthetic private detail")
            ) as connect,
            patch.object(runner.select, "select") as readable,
            contextlib.redirect_stdout(output),
            contextlib.redirect_stderr(error),
        ):
            server = runner.browser_forwarder(self.info(), "owned-network", ["172.30.0.0/24"])
            server.handler(Mock(), ("127.0.0.1", 49999), server)
            connect.side_effect, connect.return_value = None, connection
            with patch.object(runner.time, "monotonic", side_effect=[0, 91]):
                server.handler(Mock(), ("127.0.0.1", 49999), server)
            readable.assert_not_called()
        self.assertEqual(output.getvalue(), "")
        self.assertEqual(error.getvalue(), "")


class VaultQualificationCleanupTests(unittest.TestCase):
    def test_container_observations_require_exact_run_label_and_immutable_identity(self):
        runner = load_runner()
        valid = {"Id": "c" * 64, "Config": {"Labels": {runner.LABEL: "selected-run"}}}
        with patch.object(runner, "inspect", return_value=valid):
            self.assertEqual(runner.owned_container("synthetic-resource", "selected-run"), valid)
        invalid = [
            {},
            {"Id": "c" * 64, "Config": {"Labels": {runner.LABEL: "foreign-run"}}},
            {"Id": "not-an-immutable-id", "Config": valid["Config"]},
        ]
        for value in invalid:
            with self.subTest(value=value), patch.object(runner, "inspect", return_value=value):
                with self.assertRaises(runner.QualificationFailure):
                    runner.owned_container("synthetic-resource", "selected-run")

    def test_cleanup_requires_exact_ownership_for_container_and_network(self):
        for kind in ("container", "network"):
            runner = load_runner()
            value = (
                {"Labels": {runner.LABEL: "another-run"}}
                if kind == "network"
                else {"Config": {"Labels": {runner.LABEL: "another-run"}}}
            )
            inspected = subprocess.CompletedProcess([], 0, json.dumps([value]), "")
            with (
                self.subTest(kind=kind),
                patch.object(runner.subprocess, "run", return_value=inspected),
                patch.object(runner, "command") as remove,
            ):
                with self.assertRaises(runner.QualificationFailure):
                    runner.owned_cleanup(kind, "synthetic-resource", "selected-run")
                remove.assert_not_called()

    def test_absent_resource_needs_confirmed_inventory_and_unknown_inspection_is_not_clean(self):
        runner = load_runner()
        absent = subprocess.CompletedProcess([], 1, "[]\n", "synthetic inspect could not establish the resource")
        empty_inventory = subprocess.CompletedProcess([], 0, "", "")
        with patch.object(runner.subprocess, "run", side_effect=[absent, empty_inventory]) as execute:
            runner.owned_cleanup("container", "synthetic-resource", "selected-run")
            self.assertEqual(execute.call_count, 2)
            self.assertIn("--all", execute.call_args_list[1].args[0], "absence must include stopped containers")
            self.assertFalse(any("rm" in call.args[0] for call in execute.call_args_list))
        unknown = subprocess.CompletedProcess([], 1, "", "synthetic daemon unavailable")
        for inventory in (unknown, subprocess.CompletedProcess([], 0, "synthetic-resource\n", "")):
            with (
                self.subTest(inventory=inventory.returncode),
                patch.object(runner.subprocess, "run", side_effect=[absent, inventory]) as execute,
            ):
                with self.assertRaises(runner.QualificationFailure):
                    runner.owned_cleanup("container", "synthetic-resource", "selected-run")
                self.assertFalse(any("rm" in call.args[0] for call in execute.call_args_list))

    def test_cleanup_removes_only_inspected_immutable_resource_even_if_name_is_rebound(self):
        runner = load_runner()
        owned_id = "c" * 64
        inspected = subprocess.CompletedProcess(
            [], 0, json.dumps([{"Id": owned_id, "Config": {"Labels": {runner.LABEL: "selected-run"}}}]), ""
        )
        with (
            patch.object(runner.subprocess, "run", return_value=inspected),
            patch.object(runner, "command", new=Mock()) as remove,
        ):
            runner.owned_cleanup("container", "synthetic-resource", "selected-run")
            remove.assert_called_once_with(["docker", "container", "rm", "--force", owned_id], timeout=30)


if __name__ == "__main__":
    unittest.main()
