#!/usr/bin/env python3
"""Qualify installed consumers on owned local Postgres and Redis fixtures."""

import argparse
import ast
import hashlib
import importlib.util
import json
import os
import re
import shutil
import signal
import subprocess
import sys
import time
import uuid
from pathlib import Path
from zipfile import ZipFile

ROOT = Path(__file__).resolve().parents[1]
LABEL = "io.getrunkite.milestone"
POSTGRES_IMAGE = "postgres:17-alpine"
REDIS_IMAGE = "redis:7-alpine"
AI_VERSION = "7.0.155"
REQUIRED_CASES = {
    "denied_connector",
    "changed_policy",
    "stale_approval",
    "rotated_credential",
    "uncertain_worker_outcome",
}
SPEC = importlib.util.spec_from_file_location("milestone_process_guard", ROOT / "scripts/review-ha-supervisor.py")
GUARD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(GUARD)


class QualificationFailure(Exception):
    pass


def clean_environment(source):
    """Inherit executable discovery and explicit local caches, never app secrets."""
    allowed = ("PATH", "LANG", "LC_ALL", "TMPDIR", "SYSTEMROOT", "HOME", "SSL_CERT_FILE", "SSL_CERT_DIR")
    return {key: source[key] for key in allowed if key in source}


def sha256(path):
    return hashlib.sha256(Path(path).read_bytes()).hexdigest()


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def source_snapshot():
    inputs = {ROOT / "go.mod", ROOT / "go.sum", Path(__file__).resolve(), ROOT / "scripts/review-ha-supervisor.py"}
    for directory in ("internal", "cmd", "proto", "python", "typescript/runkite-runner", "test/e2e/milestone"):
        for path in (ROOT / directory).rglob("*"):
            if not path.is_file() or set(path.parts) & {"node_modules", ".venv", "__pycache__", ".git"}:
                continue
            if path.suffix in {".go", ".py", ".proto", ".json", ".toml", ".ts", ".js", ".mjs", ".html", ".css"}:
                inputs.add(path)
    hashes = {str(path.relative_to(ROOT)): sha256(path) for path in sorted(inputs)}
    encoded = json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode()
    return {"sha256": hashlib.sha256(encoded).hexdigest(), "files_sha256": hashes}


def native_pins():
    """Read the native caller's literal pins without importing or executing it."""
    source = ast.parse((ROOT / "test/e2e/milestone/langflow_client.py").read_text())
    names = {
        "LANGFLOW_REVISION": "langflow_revision",
        "UTIL_SHA256": "native_client_sha256",
        "COMPONENT_SHA256": "native_component_sha256",
    }
    pins = {}
    for statement in source.body:
        if (
            isinstance(statement, ast.Assign)
            and len(statement.targets) == 1
            and isinstance(statement.targets[0], ast.Name)
        ):
            name = statement.targets[0].id
            if name in names:
                value = ast.literal_eval(statement.value)
                if not isinstance(value, str) or not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", value):
                    raise QualificationFailure("Invalid native caller source pin")
                pins[names[name]] = value
    if set(pins) != set(names.values()):
        raise QualificationFailure("The native caller source pins are incomplete")
    return pins


def consumed_runtime_snapshot(wheel, typescript_cli, python_config, typescript_config):
    """Bind the actual installed runner bodies and copied app-owned graphs."""
    python_root = Path(wheel["module"]).parent
    typescript_root = Path(typescript_cli).parent.parent
    files = set(python_root.rglob("*.py"))
    for directory in (typescript_root / "dist", typescript_root / "proto"):
        files.update(path for path in directory.rglob("*") if path.is_file())
    files.update(
        {
            typescript_root / "package.json",
            Path(python_config),
            Path(typescript_config),
            Path(python_config).with_name("consumer.py"),
            Path(typescript_config).with_name("consumer.mjs"),
        }
    )
    return {str(path): sha256(path) for path in sorted(files)}


def require_unchanged(expected, actual, label):
    if actual != expected:
        raise QualificationFailure("The " + label + " changed during consuming qualification")


def validate_receipt(observed, provenance):
    """A passing command alone does not establish complete current evidence."""
    consumers = observed.get("consumers", []) if isinstance(observed, dict) else []
    if (
        not isinstance(observed, dict)
        or observed.get("schema_version") != 1
        or observed.get("passed") is not True
        or observed.get("backend") != "Postgres + Redis"
        or observed.get("provenance") != provenance
        or not isinstance(consumers, list)
        or len(consumers) != 3
    ):
        raise QualificationFailure("The consuming milestone receipt is incomplete or belongs to different inputs")
    names = []
    run_ids = []
    for item in consumers:
        if not isinstance(item, dict) or item.get("passed") is not True:
            raise QualificationFailure("A consuming milestone case did not pass")
        name, cases = item.get("consumer"), item.get("cases")
        if not isinstance(name, str) or not isinstance(cases, list) or any(not isinstance(case, str) for case in cases):
            raise QualificationFailure("A consuming milestone receipt has invalid case identifiers")
        if len(cases) != len(REQUIRED_CASES) or set(cases) != REQUIRED_CASES:
            raise QualificationFailure("A consuming milestone receipt is missing a required policy case")
        run_id = item.get("run_id")
        if not isinstance(run_id, str) or not run_id.startswith("milestone-" + name + "-"):
            raise QualificationFailure("A consuming milestone receipt has no bound operation identity")
        for field, expected in (("external_effects", 4), ("runner_assignments", 1), ("connector_actions", 6)):
            if type(item.get(field)) is not int or item[field] != expected:
                raise QualificationFailure("A consuming milestone receipt has incorrect effect or dispatch accounting")
        if (
            type(item.get("generation")) is not int
            or item["generation"] <= 0
            or item.get("recovery_outcome") != "unknown"
        ):
            raise QualificationFailure("A consuming milestone receipt did not preserve an uncertain original attempt")
        native = item.get("native_evidence")
        if name == "langflow":
            expected_markers = [
                {"owner": "caller", "event": event}
                for event in ("before_specialist", "caught_unknown_outcome", "after_specialist")
            ]
            if (
                item.get("native_langflow") is not True
                or not isinstance(native, dict)
                or native.get("passed") is not True
                or native.get("caller") != "langflow_native_lfx"
                or native.get("operation_id") != run_id
                or native.get("agent_id") != "milestone_agent"
                or native.get("retry_same_operation") is not True
                or native.get("retry_same_terminal_error") is not True
                or native.get("transport") != "streamable_http"
                or native.get("terminal_error_category") != "run_errored_reconciliation_required"
                or native.get("caller_markers") != expected_markers
                or native.get("protocol_versions") != ["2025-11-25"]
            ):
                raise QualificationFailure("The native Langflow evidence does not preserve the exact caller boundary")
            if not isinstance(native.get("terminal_error_sha256"), str) or not re.fullmatch(
                r"[0-9a-f]{64}", native["terminal_error_sha256"]
            ):
                raise QualificationFailure("The native caller retained no terminal-error digest")
            versions = native.get("versions")
            if not isinstance(versions, dict) or versions.get("lfx") != "1.13.2" or versions.get("mcp") != "1.30.0":
                raise QualificationFailure("The native caller runtime versions do not match the qualified client")
            if any(native.get(key) != value for key, value in native_pins().items()):
                raise QualificationFailure("The native caller source pins do not match the qualified client")
        elif item.get("native_langflow") is not False or native is not None:
            raise QualificationFailure("A managed worker receipt incorrectly claims the native Langflow caller")
        names.append(name)
        run_ids.append(run_id)
    if set(names) != {"python", "typescript", "langflow"}:
        raise QualificationFailure("The milestone receipt does not cover the three distinct consuming clients")
    if len(set(run_ids)) != 3:
        raise QualificationFailure("The consuming milestone receipts borrowed another client's operation")


def executable(value):
    resolved = shutil.which(value)
    if resolved is None:
        raise QualificationFailure("A required qualification executable is unavailable")
    # A virtualenv's Python launcher is commonly a symlink. Resolving it
    # changes sys.prefix and silently discards the selected installed packages.
    return str(Path(resolved).absolute())


def validate_owned_container(value, run_id, name):
    if not isinstance(value, dict) or value.get("Config", {}).get("Labels", {}).get(LABEL) != run_id:
        raise QualificationFailure("Refusing a container without this run's ownership label")
    container_id = value.get("Id", "")
    if not re.fullmatch(r"[0-9a-f]{64}", container_id) or value.get("Name") != "/" + name:
        raise QualificationFailure("Cannot establish immutable fixture container identity")
    return container_id


def loopback_port(info, port):
    bindings = info.get("NetworkSettings", {}).get("Ports", {}).get(f"{port}/tcp", [])
    if len(bindings) != 1 or bindings[0].get("HostIp") != "127.0.0.1":
        raise QualificationFailure("The fixture port must be published only on IPv4 loopback")
    value = bindings[0].get("HostPort", "")
    if not value.isdecimal() or not 0 < int(value) < 65536:
        raise QualificationFailure("The fixture did not receive a valid ephemeral host port")
    return int(value)


class Supervisor:
    def __init__(self, output, environment, timeout=600):
        self.output = output
        self.environment = environment
        self.deadline = time.monotonic() + timeout
        self.interrupted = None
        self.sequence = 0
        self.run_id = uuid.uuid4().hex
        self.containers = []
        self.command_failure = None

    def on_signal(self, number, _frame):
        self.interrupted = number

    def run(self, arguments, name, *, cwd=ROOT, timeout=120, environment=None, cleanup=False, allow_failure=False):
        """Capture only sanitized commands and terminate their entire owned group."""
        self.sequence += 1
        log = self.output / f"{self.sequence:02d}-{name}.log"
        remaining = timeout if cleanup else min(timeout, self.deadline - time.monotonic())
        if remaining <= 0:
            if self.command_failure is None and not cleanup:
                self.command_failure = {"command": name, "reason": "global_deadline", "elapsed_seconds": 0}
            raise QualificationFailure(f"The milestone qualification deadline expired before command {name}")
        process = None
        started = time.monotonic()
        with log.open("wb") as stream:
            try:
                process = subprocess.Popen(
                    arguments,
                    cwd=cwd,
                    env=self.environment if environment is None else environment,
                    stdin=subprocess.DEVNULL,
                    stdout=stream,
                    stderr=subprocess.STDOUT,
                    start_new_session=True,
                )
                deadline = time.monotonic() + remaining
                while process.poll() is None:
                    if self.interrupted is not None and not cleanup:
                        raise QualificationFailure("Milestone qualification was interrupted")
                    if time.monotonic() >= deadline:
                        elapsed = round(time.monotonic() - started, 3)
                        if self.command_failure is None and not cleanup:
                            self.command_failure = {
                                "command": name,
                                "reason": "timeout",
                                "elapsed_seconds": elapsed,
                                "limit_seconds": round(remaining, 3),
                            }
                        raise QualificationFailure(
                            f"Milestone command {name} timed out after {elapsed:.3f} seconds within its bounded deadline"
                        )
                    time.sleep(0.05)
                code = process.wait()
            finally:
                if process is not None:
                    GUARD.cleanup_group(process.pid, grace=0.5, leader=process)
                    process.wait(timeout=2)
                    # SIGKILL delivery is asynchronous. Do not report cleanup
                    # complete merely because the original leader was reaped.
                    try:
                        stopped = time.monotonic() + 2
                        while GUARD.group_exists(process.pid) and time.monotonic() < stopped:
                            time.sleep(0.02)
                        if GUARD.group_exists(process.pid):
                            raise QualificationFailure("Owned milestone process-group cleanup is unconfirmed")
                    except OSError as error:
                        raise QualificationFailure("Owned milestone process-group cleanup is unconfirmed") from error
        if code and not allow_failure:
            if self.command_failure is None and not cleanup:
                self.command_failure = {
                    "command": name,
                    "reason": "exit_status",
                    "elapsed_seconds": round(time.monotonic() - started, 3),
                    "exit_code": code,
                }
            raise QualificationFailure(f"Milestone command {name} failed; inspect its sanitized log")
        if log.stat().st_size > 16_000_000:
            raise QualificationFailure("A qualification log exceeded its bounded evidence size")
        return code, log.read_text(encoding="utf-8", errors="replace")

    def docker_info(self, name, *, cleanup=False):
        _, output = self.run(["docker", "container", "inspect", name], "container-inspect", cleanup=cleanup)
        values = json.loads(output)
        if not isinstance(values, list) or len(values) != 1:
            raise QualificationFailure("Unexpected owned fixture inspection response")
        validate_owned_container(values[0], self.run_id, name)
        return values[0]

    def prepare_image(self, image):
        code, _ = self.run(["docker", "image", "inspect", image], "image-existing", allow_failure=True)
        if code:
            self.run(["docker", "pull", image], "image-pull", timeout=180)
        _, output = self.run(["docker", "image", "inspect", image], "image-inspect")
        info = json.loads(output)[0]
        if not re.fullmatch(r"sha256:[0-9a-f]{64}", info.get("Id", "")):
            raise QualificationFailure("The fixture image has no immutable local identity")
        return {"requested": image, "id": info["Id"], "repo_digests": info.get("RepoDigests", [])}

    def start_container(self, image, role, port, *arguments):
        name = "runkite-milestone-" + role + "-" + self.run_id
        # Record intent before creation so interruption never forgets an owned container.
        self.containers.append(name)
        self.run(
            [
                "docker",
                "run",
                "--detach",
                "--name",
                name,
                "--label",
                LABEL + "=" + self.run_id,
                "--publish",
                f"127.0.0.1::{port}",
                "--security-opt",
                "no-new-privileges",
                *arguments,
                image["id"],
            ],
            "start-" + role,
        )
        return name, loopback_port(self.docker_info(name), port)

    def wait_backend(self, name, command, expected=None):
        deadline = min(self.deadline, time.monotonic() + 45)
        while time.monotonic() < deadline:
            code, output = self.run(["docker", "exec", name, *command], "backend-ready", timeout=5, allow_failure=True)
            if code == 0 and (expected is None or expected in output):
                return
            time.sleep(0.1)
        raise QualificationFailure("An owned local backend did not become ready")

    def wait_postgres_version(self, name):
        # The image's temporary initialization server accepts Unix-socket
        # connections before the final TCP server and fixture database are ready.
        # Use an actual SQL read on the same TCP endpoint the consumers require.
        deadline = min(self.deadline, time.monotonic() + 45)
        while time.monotonic() < deadline:
            code, output = self.run(
                [
                    "docker",
                    "exec",
                    name,
                    "psql",
                    "--host",
                    "127.0.0.1",
                    "--username",
                    "postgres",
                    "--dbname",
                    "milestone",
                    "--no-psqlrc",
                    "--tuples-only",
                    "--no-align",
                    "--command",
                    "SELECT version()",
                ],
                "postgres-version",
                timeout=5,
                allow_failure=True,
            )
            if code == 0 and output.strip().startswith("PostgreSQL "):
                return output
            time.sleep(0.1)
        raise QualificationFailure("The owned PostgreSQL final TCP server did not complete its fixture SQL read")

    def cleanup(self):
        failures = []
        for name in reversed(self.containers):
            try:
                code, output = self.run(
                    ["docker", "container", "inspect", name], "cleanup-inspect", cleanup=True, allow_failure=True
                )
                if code:
                    _, inventory = self.run(
                        ["docker", "container", "ls", "--all", "--format", "{{.Names}}"],
                        "cleanup-inventory",
                        cleanup=True,
                    )
                    if name in inventory.splitlines():
                        raise QualificationFailure("Owned container remains but cannot be inspected")
                    continue
                values = json.loads(output)
                if not isinstance(values, list) or len(values) != 1:
                    raise QualificationFailure("Unexpected cleanup inspection")
                container_id = validate_owned_container(values[0], self.run_id, name)
                self.run(
                    ["docker", "container", "rm", "--force", container_id], "cleanup-remove", timeout=20, cleanup=True
                )
                _, inventory = self.run(
                    ["docker", "container", "ls", "--all", "--format", "{{.ID}}"], "cleanup-confirm", cleanup=True
                )
                if any(container_id.startswith(value) for value in inventory.splitlines()):
                    raise QualificationFailure("Owned container removal was not confirmed")
            except (OSError, ValueError, QualificationFailure, subprocess.SubprocessError):
                failures.append(name)
        return failures


def install_python(supervisor, interpreter):
    output = supervisor.output
    artifacts = output / "wheels"
    supervisor.run(
        ["uv", "--no-config", "build", "--wheel", "--out-dir", str(artifacts), "python"], "python-wheel", timeout=120
    )
    wheels = list(artifacts.glob("runkite_runner-*.whl"))
    if len(wheels) != 1:
        raise QualificationFailure("Expected exactly one freshly built runner wheel")
    wheel = wheels[0]
    consumer = output / "python-consumer"
    supervisor.run(["uv", "--no-config", "venv", "--python", interpreter, str(consumer)], "python-consumer")
    python = consumer / "bin/python"
    supervisor.run(
        ["uv", "--no-config", "pip", "install", "--python", str(python), str(wheel)], "python-install", timeout=180
    )
    probe = (
        "import importlib.metadata as m,json,sys,runkite_runner,langgraph;"
        "print(json.dumps({'prefix':sys.prefix,'module':runkite_runner.__file__,"
        "'version':m.version('runkite-runner'),'langgraph':m.version('langgraph'),'python':sys.version}))"
    )
    _, observation = supervisor.run([str(python), "-I", "-c", probe], "python-installed-probe", cwd=output)
    details = json.loads(observation)
    module = Path(details["module"]).resolve()
    if Path(details["prefix"]).resolve() != consumer.resolve() or not module.is_relative_to(consumer.resolve()):
        raise QualificationFailure("The Python runtime did not import the fresh installed consumer")
    installed_root = module.parent.parent
    verified = 0
    with ZipFile(wheel) as archive:
        for member in archive.namelist():
            if member.startswith("runkite_runner/") and member.endswith(".py"):
                if (installed_root / member).read_bytes() != archive.read(member):
                    raise QualificationFailure("Installed Python runtime bytes differ from the fresh wheel")
                verified += 1
    if not verified:
        raise QualificationFailure("The wheel contained no Python runtime modules")
    shutil.copyfile(ROOT / "test/e2e/milestone/consumer.py", consumer / "consumer.py")
    config = consumer / "runkite.json"
    write_json(config, {"graphs": {"milestone_agent": "./consumer.py:graph"}})
    return str(python), str(config), {"sha256": sha256(wheel), "runtime_files_verified": verified, **details}


def install_typescript(supervisor, node):
    source = ROOT / "typescript/runkite-runner"
    supervisor.run(
        ["npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"], "typescript-dependencies", cwd=source, timeout=180
    )
    supervisor.run(["npm", "run", "build"], "typescript-build", cwd=source, timeout=120)
    artifacts = supervisor.output / "npm-artifacts"
    artifacts.mkdir()
    _, packed = supervisor.run(
        ["npm", "pack", "--ignore-scripts", "--json", "--pack-destination", str(artifacts)],
        "typescript-pack",
        cwd=source,
    )
    records = json.loads(packed)
    if not isinstance(records, list) or len(records) != 1:
        raise QualificationFailure("Expected exactly one freshly packed TypeScript runner")
    record = records[0]
    filename = record.get("filename", "")
    if Path(filename).name != filename or not filename.endswith(".tgz"):
        raise QualificationFailure("Invalid npm artifact filename")
    artifact = artifacts / filename
    consumer = supervisor.output / "typescript-consumer"
    consumer.mkdir()
    write_json(consumer / "package.json", {"private": True, "type": "module"})
    supervisor.run(
        [
            "npm",
            "install",
            "--ignore-scripts",
            "--no-audit",
            "--no-fund",
            "--package-lock=false",
            "--save-exact",
            str(artifact),
            "ai@" + AI_VERSION,
        ],
        "typescript-install",
        cwd=consumer,
        timeout=180,
    )
    installed = consumer / "node_modules/runkite-runner"
    manifest = json.loads((installed / "package.json").read_text())
    expected = json.loads((source / "package.json").read_text())
    if manifest.get("name") != "runkite-runner" or manifest.get("version") != expected.get("version"):
        raise QualificationFailure("The installed TypeScript package has unexpected metadata")
    verified = 0
    for item in record.get("files", []):
        name = item.get("path", "")
        if name.startswith(("dist/", "proto/")):
            relative = Path(name)
            if relative.is_absolute() or ".." in relative.parts:
                raise QualificationFailure("Invalid npm runtime artifact path")
            if (installed / relative).read_bytes() != (source / relative).read_bytes():
                raise QualificationFailure("Installed TypeScript runtime bytes differ from the fresh distribution")
            verified += 1
    if not verified or not (installed / "dist/cli.js").is_file():
        raise QualificationFailure("The npm package contained no usable worker runtime")
    if json.loads((consumer / "node_modules/ai/package.json").read_text()).get("version") != AI_VERSION:
        raise QualificationFailure("The installed AI SDK did not match the pinned native fixture")
    shutil.copyfile(ROOT / "test/e2e/milestone/consumer.mjs", consumer / "consumer.mjs")
    config = consumer / "runkite.json"
    write_json(config, {"runner_kind": "typescript-ai-sdk", "graphs": {"milestone_agent": "./consumer.mjs:agent"}})
    _, node_version = supervisor.run([node, "--version"], "node-version")
    return (
        str(installed / "dist/cli.js"),
        str(config),
        {
            "sha256": sha256(artifact),
            "version": manifest["version"],
            "runtime_files_verified": verified,
            "ai_sdk": AI_VERSION,
            "node": node_version.strip(),
        },
    )


def arguments():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--output-dir", required=True, type=Path, help="new local directory, never reused")
    parser.add_argument("--langflow-python", required=True, help="separate native LFX/MCP consumer interpreter")
    parser.add_argument("--python", default=sys.executable, help="Python 3.11 or later for the fresh wheel consumer")
    parser.add_argument("--node", default="node", help="Node executable for the fresh npm consumer")
    parser.add_argument("--go", default="go", help="Go executable selected before the Node-specific PATH change")
    for cache in ("uv", "npm", "go-module", "go-build"):
        parser.add_argument("--" + cache + "-cache", type=Path)
    return parser.parse_args()


def main():
    args = arguments()
    output = args.output_dir.expanduser().resolve()
    output.mkdir(parents=True, exist_ok=False)
    environment = clean_environment(os.environ)
    environment.update(
        {
            "UV_PYTHON_DOWNLOADS": "never",
            "PYTHONDONTWRITEBYTECODE": "1",
            "PIP_CONFIG_FILE": os.devnull,
            "PYTHONNOUSERSITE": "1",
            "CGO_ENABLED": "0",
            "GOTOOLCHAIN": "local",
        }
    )
    for option, name in (
        (args.uv_cache, "UV_CACHE_DIR"),
        (args.npm_cache, "NPM_CONFIG_CACHE"),
        (args.go_module_cache, "GOMODCACHE"),
        (args.go_build_cache, "GOCACHE"),
    ):
        if option is not None:
            environment[name] = str(option.expanduser().resolve())
    # Anonymous public package installation must never consult a personal npmrc.
    for key, filename in (("NPM_CONFIG_USERCONFIG", "npmrc"), ("NPM_CONFIG_GLOBALCONFIG", "npm-globalrc")):
        (output / filename).write_text("")
        environment[key] = str(output / filename)
    supervisor = Supervisor(output, environment)
    for number in (signal.SIGINT, signal.SIGTERM):
        signal.signal(number, supervisor.on_signal)
    report = {
        "schema_version": 1,
        "status": "fail",
        "source_only": True,
        "profile": "Postgres + Redis",
        "cleanup_failures": [],
    }
    try:
        python, node, langflow, go = (
            executable(args.python),
            executable(args.node),
            executable(args.langflow_python),
            executable(args.go),
        )
        # Resolving node also ensures npm invokes this same selected interpreter.
        environment["PATH"] = str(Path(node).parent) + os.pathsep + environment.get("PATH", "")
        _, go_version = supervisor.run([go, "version"], "go-version")
        required_go = re.search(r"^go (\S+)$", (ROOT / "go.mod").read_text(), re.MULTILINE).group(1)
        if not go_version.startswith("go version go" + required_go + " "):
            raise QualificationFailure("The qualification Go version must match go.mod exactly")
        _, python_version = supervisor.run(
            [python, "-I", "-c", "import sys; assert sys.version_info >= (3,11); print(sys.version)"], "python-version"
        )
        _, native = supervisor.run(
            [
                langflow,
                "-I",
                "-c",
                "import importlib.metadata as m,json; from lfx.base.mcp import util; print(json.dumps({'lfx':m.version('lfx'),'mcp':m.version('mcp')}))",
            ],
            "langflow-version",
        )
        # An explicit remote daemon is outside this local-only fixture contract.
        _, endpoint = supervisor.run(
            ["docker", "context", "inspect", "--format", "{{json .Endpoints.docker.Host}}"], "docker-endpoint"
        )
        if not json.loads(endpoint).startswith("unix://"):
            raise QualificationFailure("Milestone qualification requires a local Unix Docker engine")
        postgres = supervisor.prepare_image(POSTGRES_IMAGE)
        redis = supervisor.prepare_image(REDIS_IMAGE)
        postgres_name, postgres_port = supervisor.start_container(
            postgres,
            "postgres",
            5432,
            "--env",
            "POSTGRES_HOST_AUTH_METHOD=trust",
            "--env",
            "POSTGRES_DB=milestone",
            "--tmpfs",
            "/var/lib/postgresql/data:rw,nosuid,nodev",
        )
        redis_name, redis_port = supervisor.start_container(
            redis, "redis", 6379, "--read-only", "--tmpfs", "/data:rw,nosuid,nodev"
        )
        postgres_version = supervisor.wait_postgres_version(postgres_name)
        supervisor.wait_backend(redis_name, ["redis-cli", "ping"], "PONG")
        _, redis_version = supervisor.run(["docker", "exec", redis_name, "redis-server", "--version"], "redis-version")
        python_consumer, python_config, wheel = install_python(supervisor, python)
        typescript_cli, typescript_config, package = install_typescript(supervisor, node)
        runtime_bodies = consumed_runtime_snapshot(wheel, typescript_cli, python_config, typescript_config)
        _, commit = supervisor.run(["git", "rev-parse", "HEAD"], "source-commit")
        provenance = {
            "source_commit": commit.strip(),
            "source_snapshot": source_snapshot(),
            "source_only": True,
            "wheel": wheel,
            "npm": package,
            "langflow": json.loads(native),
            "builder_python": python_version.strip(),
            "go": {"version": go_version.strip(), "cgo_enabled": False, "toolchain": "local"},
            "images": {"postgres": postgres, "redis": redis},
            "backends": {"postgres": postgres_version.strip(), "redis": redis_version.strip()},
            "consumed_runtime_bodies_sha256": runtime_bodies,
        }
        report["provenance"] = provenance
        receipt = output / "milestone-receipt.json"
        fixture = {
            "python": python_consumer,
            "node": node,
            "typescript_cli": typescript_cli,
            "python_config": python_config,
            "typescript_config": typescript_config,
            "langflow_python": langflow,
            "postgres_dsn": f"postgres://postgres@127.0.0.1:{postgres_port}/milestone?sslmode=disable",
            "redis_url": f"redis://127.0.0.1:{redis_port}/0",
            "output": str(receipt),
            "provenance": provenance,
        }
        config = output / "fixture-config.json"
        write_json(config, fixture)
        config.chmod(0o600)
        test_environment = {**environment, "RUNKITE_MILESTONE_CONFIG": str(config)}
        supervisor.run(
            [
                go,
                "test",
                "-v",
                "./test/e2e/milestone",
                "-run",
                "^TestControlPlaneMilestone$",
                "-count=1",
                "-timeout=8m",
            ],
            "milestone-tests",
            timeout=480,
            environment=test_environment,
        )
        if not receipt.is_file():
            raise QualificationFailure("The consuming tests produced no milestone receipt")
        observed = json.loads(receipt.read_text())
        validate_receipt(observed, provenance)
        require_unchanged(provenance["source_snapshot"], source_snapshot(), "source snapshot")
        require_unchanged(
            runtime_bodies,
            consumed_runtime_snapshot(wheel, typescript_cli, python_config, typescript_config),
            "installed runtime or copied fixture",
        )
        report.update(status="pass", receipt_sha256=sha256(receipt))
    except (OSError, ValueError, KeyError, QualificationFailure, subprocess.SubprocessError) as error:
        report["error"] = type(error).__name__
        if supervisor.command_failure is not None:
            report["command_failure"] = supervisor.command_failure
        detail = str(error) if isinstance(error, QualificationFailure) else type(error).__name__
        report["failure_detail"] = detail
        print("Milestone qualification did not pass: " + detail, file=sys.stderr)
    finally:
        report["cleanup_failures"] = supervisor.cleanup()
        if report["cleanup_failures"]:
            report["status"] = "cleanup_failed"
        write_json(output / "report.json", report)
    if report["status"] == "pass":
        print("Installed-consumer milestone passed; owned local fixture cleanup completed")
        return 0
    return 1


if __name__ == "__main__":
    sys.exit(main())
