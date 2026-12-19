#!/usr/bin/env python3
"""Verify a built Linux control plane without requiring a shell in the image."""

import argparse
import hashlib
import json
import subprocess
import tarfile
import tempfile
import time
from pathlib import Path

BINARY = "/usr/local/bin/runkite"
ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = "/app/examples/echo_agent/langgraph.json"


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True, timeout=60).strip()


def check_files(container, arch):
    # Inspect the actual merged filesystem without extracting image paths on the host.
    licenses = "usr/local/share/licenses/runkite"
    sources = {f"{licenses}/{f}": ROOT / f for f in ("LICENSE", "NOTICE")}
    for subdir, source in (("fonts", ROOT / "internal/adminui/dist/licenses"), ("spec", ROOT / "spec/third-party")):
        for path in source.rglob("*"):
            if path.is_file():
                sources[f"{licenses}/{subdir}/{path.relative_to(source)}"] = path
    required = {
        EXAMPLE.lstrip("/"),
        "etc/ssl/certs/ca-certificates.crt",
        "usr/share/zoneinfo/Asia/Kolkata",
        BINARY.lstrip("/"),
        *sources,
    }
    with tempfile.TemporaryFile() as fs:
        subprocess.run(["docker", "export", container], stdout=fs, check=True, timeout=90)
        fs.seek(0)
        with tarfile.open(fileobj=fs, mode="r:") as image:
            for entry in image:
                name = entry.name.removeprefix("./")
                if name in {"bin/sh", "bin/busybox", "bin/bash", "sbin/apk", "usr/bin/wget"}:
                    raise RuntimeError(f"Unexpected runtime utility: {name}")
                if name.startswith("app/examples/") and name.endswith("/package-lock.json"):
                    raise RuntimeError(f"Unexpected example lockfile: {name}")
                if name not in required or not entry.isfile() or entry.size == 0:
                    continue
                required.remove(name)
                if name in sources:
                    with image.extractfile(entry) as stream:
                        if (
                            hashlib.sha256(stream.read()).digest()
                            != hashlib.sha256(sources[name].read_bytes()).digest()
                        ):
                            raise RuntimeError(f"License mismatch: {name}")
                elif name == BINARY.lstrip("/"):
                    with image.extractfile(entry) as stream:
                        header = stream.read(20)
                    if (
                        header[:6] != b"\x7fELF\x02\x01"
                        or int.from_bytes(header[18:20], "little") != {"arm64": 183, "amd64": 62}[arch]
                    ):
                        raise RuntimeError(f"Unexpected binary architecture for {arch}")
    if required:
        raise RuntimeError(f"Missing image files: {sorted(required)}")
    return len(sources)


def check_plane(image, port):
    # No published ports or external services. Use the default user and the image's own entrypoint.
    # Check SQLite in the image's own /tmp as well as on a read-only root with a writable mount.
    storage = ["--read-only", "--tmpfs", "/tmp:rw,nosuid,nodev,size=64m"] if port == 2027 else []
    container = docker(
        "run",
        "-d",
        "--pull=never",
        "--platform",
        "linux/" + image["Architecture"],
        "--network",
        "none",
        *storage,
        "--cap-drop",
        "ALL",
        "--security-opt",
        "no-new-privileges",
        "-e",
        f"HTTP_PORT={port}",
        image["Id"],
        "dev",
        "--config",
        EXAMPLE,
    )
    try:
        deadline = time.monotonic() + 30
        while True:
            probe = subprocess.run(
                ["docker", "exec", container, BINARY, "healthcheck"], capture_output=True, timeout=10
            )
            if probe.returncode == 0:
                break
            if time.monotonic() >= deadline or docker("inspect", "-f", "{{.State.Running}}", container) != "true":
                raise RuntimeError(f"Readiness failed on {port}: {probe.stderr.decode(errors='replace')}")
            time.sleep(0.5)
        wrong_port = "2027" if port == 2026 else "2026"
        failure = subprocess.run(
            ["docker", "exec", container, BINARY, "healthcheck", "--port", wrong_port], capture_output=True, timeout=10
        )
        if failure.returncode != 1 or b"no response" not in failure.stderr:
            raise RuntimeError("Closed-port check did not fail as expected")
        if port == 2026:
            print(f"Checked {check_files(container, image['Architecture'])} legal files")
        print(f"Readiness passed on {port} and failed on {wrong_port}")
    finally:
        docker("rm", "-f", container)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--image", required=True)
    args = parser.parse_args()
    image = json.loads(docker("image", "inspect", args.image))[0]
    config = image["Config"]
    if image["Os"] != "linux" or image["Architecture"] not in {"arm64", "amd64"}:
        raise RuntimeError("Expected a supported Linux image")
    if config["User"] != "65532:65532" or config["Entrypoint"] != [BINARY] or config["Cmd"] != ["serve"]:
        raise RuntimeError("Unexpected default user, entrypoint or command")
    print(
        docker(
            "run",
            "--rm",
            "--pull=never",
            "--platform",
            "linux/" + image["Architecture"],
            "--network",
            "none",
            image["Id"],
            "version",
        )
    )
    for port in (2026, 2027):
        check_plane(image, port)


if __name__ == "__main__":
    main()
