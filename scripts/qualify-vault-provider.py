#!/usr/bin/env python3
"""Run only owned local Vault TLS qualification and retain sanitized evidence."""

import argparse
import hashlib
import ipaddress
import json
import os
import re
import select
import signal
import socket
import socketserver
import subprocess
import sys
import threading
import time
import uuid
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
VAULT_IMAGE = "hashicorp/vault:2.2.2@sha256:dfa48c2fa2b0099ccb47681ec5c4804bf5aec9d6879ecfee07ad4b92a5427ad6"
GO_IMAGE = "golang:1.26.11@sha256:957952ae74dc010608717144399a59a2c6e82ea03d63be1c7ff6577c5a135f93"
LABEL = "io.getrunkite.fixture"
REQUIRED_CASES = {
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
}


class QualificationFailure(Exception):
    pass


def source_snapshot():
    """Identify executable inputs even when qualification precedes a commit."""
    files = {ROOT / "go.mod", ROOT / "go.sum", Path(__file__).resolve()}
    for directory in (ROOT / "internal", ROOT / "test/e2e/vaultverification"):
        files.update(directory.rglob("*.go"))
    files.update(p for p in (ROOT / "internal/adminui/dist").rglob("*") if p.is_file())
    files.update((ROOT / "test/e2e/vaultverification" / name) for name in ("Dockerfile", ".dockerignore"))
    hashes = {str(p.relative_to(ROOT)): hashlib.sha256(p.read_bytes()).hexdigest() for p in sorted(files)}
    encoded = json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode()
    return {"sha256": hashlib.sha256(encoded).hexdigest(), "files_sha256": hashes}


def validate_provider_evidence(evidence, browser, container_user):
    filename = "vault-provider-browser.json" if browser else "vault-provider-qualification.json"
    report = json.loads((evidence / filename).read_text())
    if (
        not isinstance(report, dict)
        or report.get("schema_version") != 1
        or report.get("status") != "pass"
        or report.get("vault_version") != "2.2.2"
    ):
        raise QualificationFailure("real provider evidence is not a passing versioned report")
    if (
        type(report.get("process_uid")) is not int
        or type(report.get("process_gid")) is not int
        or (str(report["process_uid"]) + ":" + str(report["process_gid"]) != container_user)
    ):
        raise QualificationFailure("real provider evidence does not match the invoking host identity")
    cases = report.get("cases")
    if (
        not isinstance(cases, list)
        or not cases
        or any(not isinstance(case, dict) or not isinstance(case.get("name"), str) for case in cases)
    ):
        raise QualificationFailure("real provider evidence contains no valid cases")
    expected = {"TestLiveVaultProviderBrowser"} if browser else REQUIRED_CASES
    names = [case.get("name", "").split("/")[-1] for case in cases]
    if len(names) != len(expected) or set(names) != expected:
        raise QualificationFailure("real provider evidence does not contain the required case set")
    if any(
        case.get("status") != "pass"
        or case.get("lifecycle_unchanged") is not True
        or case.get("captured_snapshot_unchanged") is not True
        for case in cases
    ):
        raise QualificationFailure("real provider evidence contains a failed invariant")


def command(args, *, log=None, timeout=120, env=None):
    """Never echo container logs, commands containing tokens, or provider bodies."""
    if log is None:
        result = subprocess.run(args, capture_output=True, text=True, timeout=timeout, check=False, env=env)
    else:
        with log.open("w") as stream:
            result = subprocess.run(
                args, stdout=stream, stderr=subprocess.STDOUT, text=True, timeout=timeout, check=False, env=env
            )
    if result.returncode:
        raise QualificationFailure("owned fixture command failed; inspect sanitized qualification logs")
    return result.stdout if log is None else None


def inspect(kind, name):
    values = json.loads(command(["docker", kind, "inspect", name]))
    if len(values) != 1:
        raise QualificationFailure("owned fixture inspection returned an unexpected result")
    return values[0]


def owned_container(name, run_id):
    value = inspect("container", name)
    if (
        value.get("Config", {}).get("Labels", {}).get(LABEL) != run_id
        or re.fullmatch(r"[0-9a-f]{64}", value.get("Id", "")) is None
    ):
        raise QualificationFailure("cannot establish owned container identity")
    return value


def browser_forwarder(info, network, subnets):
    """Forward only the owned UI over the host's direct internal-network route."""
    networks = info.get("NetworkSettings", {}).get("Networks", {})
    if not isinstance(networks, dict) or set(networks) != {network}:
        raise QualificationFailure("browser fixture must remain on only its owned internal network")
    address = ipaddress.ip_address(networks[network].get("IPAddress", ""))
    if (
        address.version != 4
        or not address.is_private
        or address.is_loopback
        or address.is_link_local
        or address.is_unspecified
        or not any(address in ipaddress.ip_network(subnet) for subnet in subnets)
    ):
        raise QualificationFailure("browser fixture address is outside the owned private subnet")

    class Relay(socketserver.BaseRequestHandler):
        def handle(self):
            try:
                with socket.create_connection((str(address), 8787), timeout=5) as upstream:
                    self.request.settimeout(5)
                    deadline = time.monotonic() + 90
                    while time.monotonic() < deadline:
                        readable, _, _ = select.select([self.request, upstream], [], [], 15)
                        if not readable:
                            return
                        for source in readable:
                            data = source.recv(65536)
                            if not data:
                                return
                            (upstream if source is self.request else self.request).sendall(data)
            except OSError:
                # Never retain HTTP headers, session material or response bodies.
                return

    class LoopbackServer(socketserver.ThreadingTCPServer):
        daemon_threads = True
        block_on_close = False

    server = LoopbackServer(("127.0.0.1", 0), Relay)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    return server


def owned_cleanup(kind, name, run_id):
    """Refuse to remove anything whose run-specific ownership label differs."""
    result = subprocess.run(["docker", kind, "inspect", name], capture_output=True, text=True, timeout=15, check=False)
    if result.returncode:
        # Inspect can fail because the daemon is unavailable. Confirm absence
        # with an independent successful inventory instead of assuming cleanup.
        field = "Name" if kind == "network" else "Names"
        inventory = ["docker", kind, "ls"]
        if kind == "container":
            inventory.append("--all")
        names = command(inventory + ["--format", "{{." + field + "}}"], timeout=15)
        if name not in names.splitlines():
            return
        raise QualificationFailure("owned resource exists but cannot be inspected safely")
    values = json.loads(result.stdout)
    if len(values) != 1:
        raise QualificationFailure("cannot establish fixture ownership for cleanup")
    value = values[0]
    labels = value.get("Labels", {}) if kind == "network" else value.get("Config", {}).get("Labels", {})
    if labels.get(LABEL) != run_id:
        raise QualificationFailure("refusing to clean a resource without this run's ownership label")
    resource_id = value.get("Id", "")
    if re.fullmatch(r"[0-9a-f]{64}", resource_id) is None:
        raise QualificationFailure("cannot establish immutable fixture identity for cleanup")
    args = ["docker", kind, "rm"]
    if kind == "container":
        args.append("--force")
    command(args + [resource_id], timeout=30)


def arguments():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--evidence-dir", type=Path, required=True, help="new directory for sanitized logs, versions and receipts"
    )
    parser.add_argument("--race", action="store_true", help="run Go's race detector in the owned Linux container")
    parser.add_argument(
        "--browser",
        action="store_true",
        help="serve only the disposable Runkite UI on a random host loopback port; Vault stays private",
    )
    parser.add_argument(
        "--module-cache", type=Path, help="optional existing Go module cache for offline dependency reuse"
    )
    parser.add_argument("--build-cache", type=Path, help="optional existing Linux Go build cache")
    parser.add_argument(
        "--timeout-seconds", type=int, default=1800, help="overall owned test deadline, between 60 and 3600 seconds"
    )
    return parser.parse_args()


def main():
    args = arguments()
    if not 60 <= args.timeout_seconds <= 3600:
        raise QualificationFailure("timeout must be between 60 and 3600 seconds")
    evidence = args.evidence_dir.expanduser().resolve()
    # Reusing output can confuse a prior success or browser-stop marker with a
    # new run. Tests never inherit unrelated Vault/cloud credentials or targets.
    evidence.mkdir(parents=True, exist_ok=False)
    run_id = uuid.uuid4().hex
    network = "runkite-vault-qualification-" + run_id
    container = "runkite-vault-qualification-" + run_id
    preparation = container + "-deps"
    image = "runkite-vault-qualification:" + run_id
    container_user = str(os.getuid()) + ":" + str(os.getgid())
    result = {
        "schema_version": 1,
        "run_id": run_id,
        "status": "incomplete",
        "vault_image": VAULT_IMAGE,
        "go_image": GO_IMAGE,
        "race": args.race,
        "browser": args.browser,
        "container_user": container_user,
        "source_commit": command(["git", "-C", str(ROOT), "rev-parse", "HEAD"]).strip(),
        "scope": "owned local TLS Vault, production destination guard and synthetic SQLite lease rows",
        "limits": ["not production Vault, Enterprise namespaces, HA/fleet, database login or soak qualification"],
    }
    started = time.monotonic()
    result["source_snapshot"] = source_snapshot()
    forwarder = None

    def interruption(_signum, _frame):
        raise KeyboardInterrupt

    old_term = signal.signal(signal.SIGTERM, interruption)
    try:
        print("Building the pinned, credential-free qualification image", flush=True)
        build_env = dict(os.environ, BUILDX_CONFIG=str(evidence / "buildx-state"))
        image_id_file = evidence / "fixture-image.id"
        command(
            [
                "docker",
                "build",
                "--tag",
                image,
                "--iidfile",
                str(image_id_file),
                "--file",
                str(ROOT / "test/e2e/vaultverification/Dockerfile"),
                str(ROOT / "test/e2e/vaultverification"),
            ],
            log=evidence / "image-build.log",
            timeout=600,
            env=build_env,
        )
        image_id = image_id_file.read_text().strip()
        if re.fullmatch(r"sha256:[0-9a-f]{64}", image_id) is None:
            raise QualificationFailure("builder did not return an immutable fixture image ID")
        result["fixture_image_id"] = inspect("image", image_id)["Id"]
        if result["fixture_image_id"] != image_id:
            raise QualificationFailure("fixture image identity differs from the builder receipt")
        result["vault_version"] = command(
            [
                "docker",
                "run",
                "--rm",
                "--user",
                container_user,
                "--network",
                "none",
                image_id,
                "/usr/local/bin/vault",
                "version",
            ]
        ).strip()
        modules = args.module_cache.expanduser().resolve() if args.module_cache else evidence / "module-cache"
        cache = args.build_cache.expanduser().resolve() if args.build_cache else evidence / "build-cache"
        modules.mkdir(parents=True, exist_ok=True)
        cache.mkdir(parents=True, exist_ok=True)
        for source in (ROOT, evidence, modules, cache):
            if "," in str(source):
                raise QualificationFailure("Docker bind paths must not contain a comma")
        # Download checksummed public build dependencies before the isolated
        # phase. No Vault process, token or fixture key exists in this phase.
        command(
            [
                "docker",
                "run",
                "--rm",
                "--user",
                container_user,
                "--name",
                preparation,
                "--label",
                LABEL + "=" + run_id,
                "--mount",
                "type=bind,source=" + str(ROOT) + ",target=/src,readonly",
                "--mount",
                "type=bind,source=" + str(modules) + ",target=/go/pkg/mod",
                "--mount",
                "type=bind,source=" + str(cache) + ",target=/gocache",
                "--env",
                "GOTOOLCHAIN=local",
                "--env",
                "GOENV=off",
                "--env",
                "GOPATH=/gocache/gopath",
                "--env",
                "GOMODCACHE=/go/pkg/mod",
                "--env",
                "GOCACHE=/gocache",
                image_id,
                "go",
                "mod",
                "download",
            ],
            log=evidence / "dependency-preparation.log",
            timeout=600,
        )
        command(["docker", "network", "create", "--internal", "--label", LABEL + "=" + run_id, network])
        network_info = inspect("network", network)
        if network_info.get("Internal") is not True:
            raise QualificationFailure("qualification network is not internal")
        result["network_subnets"] = [c.get("Subnet") for c in network_info["IPAM"]["Config"]]
        run = [
            "docker",
            "run",
            "--detach",
            "--user",
            container_user,
            "--name",
            container,
            "--network",
            network,
            "--network-alias",
            "vault-qualification",
            "--label",
            LABEL + "=" + run_id,
            "--mount",
            "type=bind,source=" + str(ROOT) + ",target=/src,readonly",
            "--mount",
            "type=bind,source=" + str(evidence) + ",target=/evidence",
            "--mount",
            "type=bind,source=" + str(modules) + ",target=/go/pkg/mod",
            "--mount",
            "type=bind,source=" + str(cache) + ",target=/gocache",
            "--env",
            "GOTOOLCHAIN=local",
            "--env",
            "GOENV=off",
            "--env",
            "GOPATH=/gocache/gopath",
            "--env",
            "CGO_ENABLED=1",
            "--env",
            "GOMODCACHE=/go/pkg/mod",
            "--env",
            "GOCACHE=/gocache",
            "--env",
            "RUNKITE_TEST_VAULT_PROVIDER=1",
            "--env",
            "RUNKITE_VAULT_EXPECTED_VERSION=2.2.2",
            "--env",
            "RUNKITE_VAULT_TEST_HOST=vault-qualification",
            "--env",
            "RUNKITE_VAULT_EVIDENCE_DIR=/evidence",
        ]
        if args.browser:
            run += ["--env", "RUNKITE_VAULT_BROWSER_FIXTURE=1"]
        selection = "^TestLiveVaultProviderBrowser$" if args.browser else "^TestLiveVaultProviderQualification$"
        run += [
            image_id,
            "go",
            "test",
            "-mod=readonly",
            "-json",
            "-count=1",
            "-timeout=" + str(args.timeout_seconds) + "s",
        ]
        if args.race:
            run.append("-race")
        run += ["./test/e2e/vaultverification", "-run", selection]
        command(run)
        if args.browser:
            forwarder = browser_forwarder(owned_container(container, run_id), network, result["network_subnets"])
            browser_base = "http://127.0.0.1:" + str(forwarder.server_address[1])
            (evidence / "browser-base-url.txt").write_text(browser_base + "\n")
            print("Disposable UI base: " + browser_base + " (wait for browser-ready.json)", flush=True)
        while True:
            info = owned_container(container, run_id)
            state = info["State"]
            if not state["Running"]:
                result["exit_code"] = state["ExitCode"]
                command(["docker", "logs", info["Id"]], log=evidence / "go-test.jsonl")
                if state["ExitCode"] != 0:
                    raise QualificationFailure("live qualification failed; inspect sanitized test output")
                actions = [
                    json.loads(line)
                    for line in (evidence / "go-test.jsonl").read_text().splitlines()
                    if line.startswith("{")
                ]
                passed = [a["Test"] for a in actions if a.get("Action") == "pass" and a.get("Test")]
                if not passed or not any(t == selection.removeprefix("^").removesuffix("$") for t in passed):
                    raise QualificationFailure("test command passed without the required live case")
                result["passed_tests"] = passed
                validate_provider_evidence(evidence, args.browser, container_user)
                if source_snapshot() != result["source_snapshot"]:
                    raise QualificationFailure("qualification source changed during this run")
                result["status"] = "passed"
                break
            if time.monotonic() - started > args.timeout_seconds + 600:
                raise QualificationFailure("owned qualification exceeded its overall deadline")
            time.sleep(1)
    except KeyboardInterrupt:
        result["status"] = "interrupted"
        return 130
    except (QualificationFailure, subprocess.TimeoutExpired, OSError, ValueError, KeyError) as exc:
        result["status"] = "failed"
        result["failure_class"] = type(exc).__name__
        # Do not include exception/command output. Those can contain provider
        # data if a future external dependency changes its error formatting.
        print("Qualification did not pass; inspect the sanitized evidence directory", file=sys.stderr)
        return 1
    finally:
        if forwarder is not None:
            forwarder.shutdown()
            forwarder.server_close()
        # Preserve sanitized Go diagnostics if launch or readiness failed before
        # the normal completion branch. Never collect logs from a foreign name.
        if not (evidence / "go-test.jsonl").exists():
            try:
                owned = inspect("container", container)
                owned_id = owned.get("Id", "")
                if owned.get("Config", {}).get("Labels", {}).get(LABEL) == run_id and re.fullmatch(
                    r"[0-9a-f]{64}", owned_id
                ):
                    command(["docker", "logs", owned_id], log=evidence / "go-test.jsonl")
            except (QualificationFailure, subprocess.TimeoutExpired, OSError, ValueError):
                pass
        failures = []
        for kind, name in (("container", container), ("container", preparation), ("network", network)):
            try:
                owned_cleanup(kind, name, run_id)
            except (QualificationFailure, subprocess.TimeoutExpired, OSError, ValueError):
                failures.append(kind)
        result["cleanup_failures"] = failures
        if failures:
            result["test_status"] = result["status"]
            result["status"] = "cleanup_failed"
        result["elapsed_seconds"] = round(time.monotonic() - started, 3)
        retained = list(evidence.glob("*.log")) + [
            evidence / name
            for name in ("go-test.jsonl", "vault-provider-qualification.json", "vault-provider-browser.json")
            if (evidence / name).is_file()
        ]
        result["logs_sha256"] = {}
        result["evidence_hash_failures"] = []
        for path in retained:
            try:
                result["logs_sha256"][path.name] = hashlib.sha256(path.read_bytes()).hexdigest()
            except OSError:
                result["evidence_hash_failures"].append(path.name)
        if result["evidence_hash_failures"]:
            if result["status"] == "passed":
                result["test_status"] = "passed"
                result["status"] = "failed"
            result.setdefault("failure_class", "EvidenceReadError")
        (evidence / "runner-result.json").write_text(json.dumps(result, indent=2) + "\n")
        signal.signal(signal.SIGTERM, old_term)
        if failures:
            print("Owned fixture cleanup needs attention: " + ", ".join(failures), file=sys.stderr)
    if result["cleanup_failures"] or result["evidence_hash_failures"]:
        return 1
    print("Live Vault qualification passed; only sanitized evidence was retained", flush=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
