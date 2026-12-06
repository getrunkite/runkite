#!/usr/bin/env python3
"""Check one saved file from TestEvidenceExportBrowserFixture (RFE #144).

This bounded synthetic-fixture checker compares filesystem bytes and persisted
test observations. It does not observe a browser click, attest to an independent
source, authorize execution or establish a real business outcome.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import re
import stat
import subprocess
import sys
from datetime import UTC, datetime
from pathlib import Path

MAX_EVIDENCE_BYTES = 1_048_576
MAX_READY_BYTES = 16_384
MAX_RESULT_BYTES = 65_536
MAX_SNAPSHOT_BYTES = 2_097_152
MAX_SOURCE_FILE_BYTES = 67_108_864
MAX_SOURCE_BYTES = 268_435_456
MAX_SOURCE_FILES = 10_000


def require(condition, message):
    if not condition:
        raise ValueError(message)


def count_is(value, expected):
    """JSON booleans and floats must not stand in for integer metadata."""
    return type(value) is int and value == expected


def unique_object(pairs):
    value = {}
    for key, item in pairs:
        require(key not in value, "duplicate JSON key")
        value[key] = item
    return value


def load_json(raw):
    def invalid_constant(_value):
        raise ValueError("invalid JSON numeric constant")

    return json.loads(raw, object_pairs_hook=unique_object, parse_constant=invalid_constant)


def open_regular(path):
    """Refuse special files and symlinks before reading any bytes."""
    require(not path.is_symlink(), "input symlinks are not accepted")
    descriptor = os.open(path, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0) | getattr(os, "O_NONBLOCK", 0))
    stream = os.fdopen(descriptor, "rb")
    try:
        require(stat.S_ISREG(os.fstat(stream.fileno()).st_mode), "input must be a regular file")
    except BaseException:
        stream.close()
        raise
    return stream


def read_bounded(path, limit):
    """Check a regular file's size first and cap the subsequent read too."""
    with open_regular(path) as stream:
        before = os.fstat(stream.fileno())
        require(0 < before.st_size <= limit, "input exceeds its declared byte bound or is empty")
        raw = stream.read(limit + 1)
        after = os.fstat(stream.fileno())
        require(
            len(raw) == before.st_size <= limit
            and (before.st_size, before.st_mtime_ns) == (after.st_size, after.st_mtime_ns),
            "input changed while being read",
        )
        return raw, after


def hash_source_file(path):
    """Stream source hashing with an explicit per-file bound."""
    value, size = hashlib.sha256(), 0
    with open_regular(path) as stream:
        before = os.fstat(stream.fileno())
        require(before.st_size <= MAX_SOURCE_FILE_BYTES, "source file exceeds its byte bound")
        while chunk := stream.read(65_536):
            size += len(chunk)
            require(size <= MAX_SOURCE_FILE_BYTES, "source file grew past its byte bound")
            value.update(chunk)
        after = os.fstat(stream.fileno())
        require(
            size == before.st_size and (before.st_size, before.st_mtime_ns) == (after.st_size, after.st_mtime_ns),
            "source file changed while being hashed",
        )
    return value.hexdigest(), size


def digest(raw):
    return hashlib.sha256(raw).hexdigest()


def write_new(path, value):
    descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, "w", encoding="utf-8") as stream:
        json.dump(value, stream, indent=2, sort_keys=True)
        stream.write("\n")


def snapshot(source):
    inputs = {source / "go.mod", source / "go.sum"}

    def include(path):
        inputs.add(path)
        require(len(inputs) <= MAX_SOURCE_FILES, "source file count exceeds its bound")

    require((source / "internal").is_dir(), "required source directory is missing")
    for path in (source / "internal").rglob("*.go"):
        include(path)
    for directory in (source / "admin-ui/src", source / "internal/adminui/dist"):
        require(directory.is_dir(), "required source or embedded-asset directory is missing")
        for path in directory.rglob("*"):
            if path.is_file():
                include(path)
    hashes, total = {}, 0
    for path in sorted(inputs):
        value, size = hash_source_file(path)
        hashes[str(path.relative_to(source))] = value
        total += size
        require(total <= MAX_SOURCE_BYTES, "source tree exceeds its byte bound")
    commit = subprocess.check_output(
        ["git", "-C", str(source), "rev-parse", "HEAD"], text=True, timeout=10, stderr=subprocess.DEVNULL
    ).strip()
    require(re.fullmatch(r"[0-9a-f]{40,64}", commit), "source commit identity is invalid")
    return {
        "commit": commit,
        "files_sha256": hashes,
        "sha256": digest(json.dumps(hashes, sort_keys=True, separators=(",", ":")).encode()),
    }


def inspect_records(raw, ready):
    require(count_is(ready.get("schema_version"), 1), "fixture readiness schema version invalid")
    require(0 < len(raw) <= MAX_EVIDENCE_BYTES and raw.endswith(b"\n"), "file size or final newline invalid")
    lines = raw.splitlines(keepends=True)
    require(all(line.endswith(b"\n") and not line.endswith(b"\r\n") for line in lines), "noncanonical line endings")
    records = [load_json(line.decode("utf-8", errors="strict")) for line in lines]
    require(len(records) >= 3 and all(isinstance(row, dict) for row in records), "NDJSON record sequence invalid")
    manifest, investigation, terminal = records[0], records[1], records[-1]
    subject = {"kind": "connector-actions", "id": ready["unknown_action_id"]}
    require(manifest["type"] == "manifest" and investigation["type"] == "investigation", "opening records invalid")
    require(terminal["type"] == "completeness", "last record is not terminal completeness")
    export_id = manifest["export_id"]
    require(all(row.get("export_id") == export_id for row in records), "cross-export record detected")
    for row in (manifest, terminal):
        require(
            count_is(row["schema_version"], 1) and row["tenant_id"] == ready["tenant_id"] == "acme",
            "tenant/schema mismatch",
        )
        require(row["subject"] == subject, "file is not bound to the fresh investigation anchor")
    summary = investigation["summary"]
    require(count_is(summary.get("schema_version"), 1), "investigation schema version invalid")
    require(summary["tenant_id"] == "acme" and summary["subject"] == subject, "summary scope mismatch")
    operation = summary["operation"]
    require(
        operation["run_id"] == "run"
        and operation["agent_id"] == "agent"
        and operation["generation"] == "2"
        and operation["connector"] == "fixture"
        and operation["tool"] == "write"
        and bool(operation["run_incarnation_id"]),
        "file does not describe the actual synthetic managed run and attempt",
    )
    require(summary["ownership"] == "managed", "managed ownership missing")
    approval = summary["approval"]
    require(
        approval["id"] == ready["pending_id"]
        and approval["recorded_status"] == "consumed"
        and approval["effective_status"] == "consumed",
        "consumed approval identity/state lost",
    )
    attempts = summary["attempts"]
    require(len(attempts) == 1 and attempts[0]["action_id"] == subject["id"], "attempt identity mismatch")
    require(
        attempts[0]["generation"] == "2"
        and attempts[0]["recorded_state"] == "outcome_unknown"
        and attempts[0]["evidence_state"] == "outcome_unknown"
        and attempts[0]["original_run"]["state"] == "matched",
        "unknown execution outcome or original-run match lost",
    )
    sources = [row for row in records if row["type"] == "source"]
    events = [row["event"] for row in records if row["type"] == "event"]
    require(len(records) == 8 and len(sources) == 1 and len(events) == 4, "unexpected bounded record counts")
    source = sources[0]
    require(
        source["action_id"] == subject["id"]
        and source["captured_version"] == attempts[0]["version"]
        and source["state"] == "complete"
        and count_is(source["rows_read"], 4)
        and count_is(source["events_returned"], 4)
        and source["first_sequence"] == "1"
        and source["last_sequence"] == "4",
        "action-source completeness metadata invalid",
    )
    require([event["sequence"] for event in events] == ["1", "2", "3", "4"], "event order invalid")
    require(all(event["action_id"] == subject["id"] for event in events), "event action escaped anchor")
    prefix = b"".join(lines[:-1])
    prefix_sha256 = digest(prefix)
    require(
        count_is(terminal["prefix_bytes"], len(prefix))
        and terminal["prefix_sha256"] == prefix_sha256
        and count_is(terminal["records_before_terminal"], len(records) - 1),
        "terminal prefix byte integrity invalid",
    )
    require(
        terminal["collection_complete"] is True
        and terminal["history_complete"] is False
        and count_is(terminal["sources_declared"], 1)
        and count_is(terminal["sources_complete"], 1)
        and count_is(terminal["events_returned"], 4)
        and terminal["reason_codes"] == [],
        "collection completeness or historical limitation invalid",
    )
    return {
        "size": len(raw),
        "sha256": digest(raw),
        "prefix_sha256": prefix_sha256,
        "prefix_bytes": len(prefix),
        "records": len(records),
        "events": len(events),
        "export_id": export_id,
        "tenant_id": "acme",
        "subject": subject,
        "run_id": operation["run_id"],
        "run_incarnation_id": operation["run_incarnation_id"],
        "generation": operation["generation"],
        "collection_complete": True,
        "history_complete": False,
    }


def validate(args):
    ready_raw, _ = read_bounded(args.ready, MAX_READY_BYTES)
    ready = load_json(ready_raw)
    require(re.fullmatch(r"runkite-evidence(?: \([0-9]+\))?\.ndjson", args.download.name), "unexpected saved filename")
    require(args.download.resolve() != args.served.resolve(), "download and server capture must be distinct files")
    raw, download_info = read_bounded(args.download, MAX_EVIDENCE_BYTES)
    served, served_info = read_bounded(args.served, MAX_EVIDENCE_BYTES)
    require(
        (download_info.st_dev, download_info.st_ino) != (served_info.st_dev, served_info.st_ino),
        "download and server capture must be distinct file identities",
    )
    require(raw == served, "saved bytes differ from the authenticated server capture")
    checked = inspect_records(raw, ready)
    result_raw, _ = read_bounded(args.result, MAX_RESULT_BYTES)
    result = load_json(result_raw)
    require(
        count_is(result.get("schema_version"), 1)
        and result["pass"] is True
        and result["records_unchanged"] is True
        and count_is(result["effects"], 1)
        and count_is(result["investigation_mutations"], 0)
        and result["export_transfer_encoding"] == "gzip",
        "fixture did not finish with immutable evidence and a single original effect",
    )
    anchor = ready["unknown_action_id"]
    required_reads = (
        f"/admin-api/operation-investigations/connector-actions/{anchor}",
        f"/review-api/operation-investigations/connector-actions/{anchor}",
        "/admin-api/operation-investigations/pending-actions/" + ready["app_pending_id"],
    )
    require(
        all(
            type(result["observed_reads"].get(path)) is int and result["observed_reads"][path] > 0
            for path in required_reads
        ),
        "required view read missing",
    )
    export_path = required_reads[0] + "/export"
    receipt = result["export_receipts"][export_path]
    require(
        count_is(receipt["size"], checked["size"])
        and receipt["prefix_sha256"] == checked["prefix_sha256"]
        and receipt["collection_complete"] is True
        and count_is(receipt["events_returned"], 4),
        "final server receipt does not describe the saved collection",
    )
    snapshot_raw, _ = read_bounded(args.snapshot, MAX_SNAPSHOT_BYTES)
    prior_snapshot = load_json(snapshot_raw)
    require(snapshot(args.source.resolve()) == prior_snapshot, "qualified source or embedded assets changed")
    write_new(
        args.output,
        {
            "schema_version": 1,
            "status": "pass",
            "checked_at": datetime.now(UTC).isoformat(),
            "scope": "Independent filesystem-byte and persisted-fixture checks; browser Save observation recorded separately",
            "download_filename": args.download.name,
            "download_mtime_ns": download_info.st_mtime_ns,
            "served_sha256": digest(served),
            "ready_sha256": digest(ready_raw),
            "fixture_result_sha256": digest(result_raw),
            "validator_sha256": hash_source_file(Path(__file__))[0],
            "source": prior_snapshot,
            "checked": checked,
            "records_unchanged": True,
            "effects": 1,
            "investigation_mutations": 0,
            "non_claims": [
                "file hash is not independent source attestation",
                "no production services",
                "no business success inference",
            ],
        },
    )
    print(json.dumps({"status": "pass", "size": checked["size"], "sha256": checked["sha256"]}))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="mode", required=True)
    before = sub.add_parser("snapshot")
    before.add_argument("--source", required=True, type=Path)
    before.add_argument("--output", required=True, type=Path)
    check = sub.add_parser("validate")
    for name in ("download", "served", "ready", "result", "source", "snapshot", "output"):
        check.add_argument("--" + name, required=True, type=Path)
    args = parser.parse_args()
    if args.mode == "snapshot":
        write_new(args.output, snapshot(args.source.resolve()))
    else:
        validate(args)
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (OSError, ValueError, KeyError, TypeError, RecursionError, subprocess.SubprocessError) as error:
        print("Browser evidence file check did not pass: " + type(error).__name__, file=sys.stderr)
        sys.exit(1)
