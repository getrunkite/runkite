"""Offline checks for the synthetic fixture validator, not browser Save proof."""

from __future__ import annotations

import argparse
import contextlib
import importlib.util
import io
import json
import os
import stat
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

SCRIPT = Path(__file__).with_name("validate-browser-evidence-save.py")
SPEC = importlib.util.spec_from_file_location("browser_save_check", SCRIPT)
MODULE = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MODULE)


def encoded(value):
    return json.dumps(value, separators=(",", ":")).encode() + b"\n"


def fixture_records(ready):
    """Build only the fixture fields consumed by this independent checker."""
    export_id = "22222222-2222-4222-8222-222222222222"
    subject = {"kind": "connector-actions", "id": ready["unknown_action_id"]}
    rows = [
        {"type": "manifest", "schema_version": 1, "export_id": export_id, "tenant_id": "acme", "subject": subject},
        {
            "type": "investigation",
            "export_id": export_id,
            "summary": {
                "schema_version": 1,
                "tenant_id": "acme",
                "subject": subject,
                "ownership": "managed",
                "operation": {
                    "run_id": "run",
                    "agent_id": "agent",
                    "generation": "2",
                    "connector": "fixture",
                    "tool": "write",
                    "run_incarnation_id": "synthetic-run-incarnation",
                },
                "approval": {"id": ready["pending_id"], "recorded_status": "consumed", "effective_status": "consumed"},
                "attempts": [
                    {
                        "action_id": ready["unknown_action_id"],
                        "generation": "2",
                        "version": "4",
                        "recorded_state": "outcome_unknown",
                        "evidence_state": "outcome_unknown",
                        "original_run": {"state": "matched"},
                    }
                ],
            },
        },
        {
            "type": "source",
            "export_id": export_id,
            "action_id": ready["unknown_action_id"],
            "captured_version": "4",
            "state": "complete",
            "rows_read": 4,
            "events_returned": 4,
            "first_sequence": "1",
            "last_sequence": "4",
        },
    ]
    rows.extend(
        {
            "type": "event",
            "export_id": export_id,
            "event": {"action_id": ready["unknown_action_id"], "sequence": str(sequence)},
        }
        for sequence in range(1, 5)
    )
    prefix = b"".join(encoded(row) for row in rows)
    terminal = {
        "type": "completeness",
        "schema_version": 1,
        "export_id": export_id,
        "tenant_id": "acme",
        "subject": subject,
        "prefix_bytes": len(prefix),
        "prefix_sha256": MODULE.digest(prefix),
        "records_before_terminal": len(rows),
        "collection_complete": True,
        "history_complete": False,
        "sources_declared": 1,
        "sources_complete": 1,
        "events_returned": 4,
        "reason_codes": [],
    }
    return prefix + encoded(terminal), terminal


class BrowserEvidenceSaveTests(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="runkite-browser-save-check-")
        self.addCleanup(self.temporary.cleanup)
        self.root = Path(self.temporary.name)
        self.git = patch.object(MODULE.subprocess, "check_output", return_value="f" * 40 + "\n")
        self.git.start()
        self.addCleanup(self.git.stop)
        source = self.root / "source"
        for relative in ("internal/api", "admin-ui/src", "internal/adminui/dist"):
            (source / relative).mkdir(parents=True)
        for relative, body in {
            "go.mod": "module synthetic-fixture\n",
            "go.sum": "synthetic fixture\n",
            "internal/api/fixture.go": "package api\n",
            "admin-ui/src/fixture.ts": "export const fixture = true;\n",
            "internal/adminui/dist/index.html": "<html>synthetic fixture</html>\n",
        }.items():
            (source / relative).write_text(body)
        self.args = argparse.Namespace(
            **{
                name: self.root / filename
                for name, filename in {
                    "download": "runkite-evidence.ndjson",
                    "served": "server-capture.ndjson",
                    "ready": "ready.json",
                    "result": "result.json",
                    "snapshot": "source-before.json",
                    "output": "checked.json",
                }.items()
            },
            source=source,
        )
        self.ready = {
            "schema_version": 1,
            "tenant_id": "acme",
            "unknown_action_id": "11111111-1111-4111-8111-111111111111",
            "pending_id": "pending-v2-owned",
            "app_pending_id": "pending-v2-browser-app",
        }
        self.body, terminal = fixture_records(self.ready)
        self.args.download.write_bytes(self.body)
        self.args.served.write_bytes(self.body)
        self.args.ready.write_bytes(encoded(self.ready))
        anchor = "/admin-api/operation-investigations/connector-actions/" + self.ready["unknown_action_id"]
        self.result = {
            "schema_version": 1,
            "pass": True,
            "records_unchanged": True,
            "effects": 1,
            "investigation_mutations": 0,
            "export_transfer_encoding": "gzip",
            "observed_reads": {
                anchor: 1,
                "/review-api/operation-investigations/connector-actions/" + self.ready["unknown_action_id"]: 1,
                "/admin-api/operation-investigations/pending-actions/" + self.ready["app_pending_id"]: 1,
            },
            "export_receipts": {
                anchor + "/export": {
                    "size": len(self.body),
                    "prefix_sha256": terminal["prefix_sha256"],
                    "collection_complete": True,
                    "events_returned": 4,
                }
            },
        }
        self.args.result.write_bytes(encoded(self.result))
        self.args.snapshot.write_bytes(encoded(MODULE.snapshot(source)))

    def validate(self):
        with contextlib.redirect_stdout(io.StringIO()):
            MODULE.validate(self.args)

    def assert_rejected(self):
        with self.assertRaises((ValueError, OSError, KeyError, TypeError)):
            self.validate()
        self.assertFalse(self.args.output.exists())

    def changed_records(self, mutate):
        rows = [json.loads(line) for line in self.body.splitlines()]
        mutate(rows)
        prefix = b"".join(encoded(row) for row in rows[:-1])
        rows[-1]["prefix_bytes"] = len(prefix)
        rows[-1]["prefix_sha256"] = MODULE.digest(prefix)
        return prefix + encoded(rows[-1])

    def test_created_offline_files_validate_without_claiming_browser_observation(self):
        self.validate()
        receipt = json.loads(self.args.output.read_text())
        self.assertEqual(receipt["status"], "pass")
        self.assertEqual(receipt["checked"]["events"], 4)
        self.assertFalse(receipt["checked"]["history_complete"])
        self.assertEqual(receipt["checked"]["sha256"], MODULE.digest(self.body))
        self.assertIn("browser Save observation recorded separately", receipt["scope"])
        self.assertNotIn(str(self.root), self.args.output.read_text())
        self.assertEqual(stat.S_IMODE(self.args.output.stat().st_mode), 0o600)

    def test_browser_collision_suffix_is_accepted_but_incomplete_filename_is_not(self):
        collision = self.root / "runkite-evidence (2).ndjson"
        self.args.download.rename(collision)
        self.args.download = collision
        self.validate()
        self.args.output.unlink()
        incomplete = self.root / "runkite-evidence.ndjson.crdownload"
        collision.rename(incomplete)
        self.args.download = incomplete
        self.assert_rejected()

    def test_saved_bytes_must_match_the_server_capture(self):
        self.args.download.write_bytes(self.body[:-1] + b" ")
        self.assert_rejected()

    def test_truncation_and_equal_capture_tampering_fail_terminal_integrity(self):
        for body in (self.body[:-1], self.body.replace(b'"run_id":"run"', b'"run_id":"other"', 1)):
            with self.subTest(body_size=len(body)):
                self.args.download.write_bytes(body)
                self.args.served.write_bytes(body)
                self.assert_rejected()

    def test_wrong_fresh_anchor_and_unrelated_server_result_are_rejected(self):
        self.args.ready.write_bytes(encoded({**self.ready, "unknown_action_id": "another-anchor"}))
        self.assert_rejected()
        self.args.ready.write_bytes(encoded(self.ready))
        altered = json.loads(json.dumps(self.result))
        next(iter(altered["export_receipts"].values()))["prefix_sha256"] = "0" * 64
        self.args.result.write_bytes(encoded(altered))
        self.assert_rejected()

    def test_stale_mutated_or_incomplete_end_state_does_not_qualify(self):
        for field, value in (
            ("pass", False),
            ("records_unchanged", False),
            ("effects", 2),
            ("effects", True),
            ("investigation_mutations", 1),
            ("investigation_mutations", False),
        ):
            with self.subTest(field=field):
                self.args.result.write_bytes(encoded({**self.result, field: value}))
                self.assert_rejected()
        missing_review = json.loads(json.dumps(self.result))
        missing_review["observed_reads"] = {}
        self.args.result.write_bytes(encoded(missing_review))
        self.assert_rejected()

    def test_record_versions_require_json_integers_even_with_valid_prefix_integrity(self):
        for target in ("manifest", "summary", "terminal"):
            for value in (True, 1.0, "1"):
                with self.subTest(target=target, value=value):

                    def mutate(rows, target=target, value=value):
                        record = {"manifest": rows[0], "summary": rows[1]["summary"], "terminal": rows[-1]}[target]
                        record["schema_version"] = value

                    body = self.changed_records(mutate)
                    with self.assertRaises(ValueError):
                        MODULE.inspect_records(body, self.ready)

    def test_fixture_metadata_versions_require_json_integers(self):
        for name, original in (("ready", self.ready), ("result", self.result)):
            for value in (True, 1.0, "1"):
                with self.subTest(name=name, value=value):
                    path = getattr(self.args, name)
                    path.write_bytes(encoded({**original, "schema_version": value}))
                    self.assert_rejected()
                    path.write_bytes(encoded(original))

    def test_positive_read_counters_reject_booleans_floats_and_strings(self):
        for path in self.result["observed_reads"]:
            for value in (True, 1.0, "1"):
                with self.subTest(path=path, value=value):
                    altered = json.loads(json.dumps(self.result))
                    altered["observed_reads"][path] = value
                    self.args.result.write_bytes(encoded(altered))
                    self.assert_rejected()

    def test_source_and_terminal_counts_reject_numeric_lookalikes(self):
        for index, field, value in (
            (2, "rows_read", 4.0),
            (2, "events_returned", 4.0),
            (-1, "sources_declared", True),
            (-1, "sources_complete", True),
            (-1, "sources_declared", 1.0),
            (-1, "sources_complete", 1.0),
            (-1, "events_returned", 4.0),
            (-1, "records_before_terminal", 7.0),
        ):
            with self.subTest(index=index, field=field, value=value):

                def mutate(rows, index=index, field=field, value=value):
                    rows[index][field] = value

                with self.assertRaises(ValueError):
                    MODULE.inspect_records(self.changed_records(mutate), self.ready)
        rows = [json.loads(line) for line in self.body.splitlines()]
        rows[-1]["prefix_bytes"] = float(rows[-1]["prefix_bytes"])
        with self.assertRaises(ValueError):
            MODULE.inspect_records(b"".join(encoded(row) for row in rows), self.ready)

    def test_server_receipt_counters_require_json_integers(self):
        for field in ("size", "events_returned"):
            with self.subTest(field=field):
                altered = json.loads(json.dumps(self.result))
                receipt = next(iter(altered["export_receipts"].values()))
                receipt[field] = float(receipt[field])
                self.args.result.write_bytes(encoded(altered))
                self.assert_rejected()

    def test_changed_source_and_changed_embedded_assets_are_rejected(self):
        for relative in ("internal/api/fixture.go", "internal/adminui/dist/index.html"):
            with self.subTest(relative=relative):
                path = self.args.source / relative
                original = path.read_bytes()
                path.write_bytes(original + b"changed\n")
                self.assert_rejected()
                path.write_bytes(original)

    def test_capture_cannot_be_relabelled_as_an_independent_download(self):
        original = self.args.served
        self.args.served = self.args.download
        self.assert_rejected()
        self.args.served = original
        self.args.download.unlink()
        os.link(self.args.served, self.args.download)
        self.assert_rejected()

    def test_byte_caps_apply_to_evidence_and_metadata_before_parsing(self):
        for name, limit in (
            ("download", MODULE.MAX_EVIDENCE_BYTES),
            ("ready", MODULE.MAX_READY_BYTES),
            ("result", MODULE.MAX_RESULT_BYTES),
            ("snapshot", MODULE.MAX_SNAPSHOT_BYTES),
        ):
            with self.subTest(name=name):
                path = getattr(self.args, name)
                original = path.read_bytes()
                with path.open("wb") as stream:
                    stream.truncate(limit + 1)
                self.assert_rejected()
                path.write_bytes(original)

    def test_duplicate_keys_nonfinite_json_and_symlink_inputs_are_rejected(self):
        original = self.args.ready.read_bytes()
        for raw in (b'{"tenant_id":"acme","tenant_id":"other"}', b'{"value":NaN}'):
            with self.subTest(raw=raw):
                self.args.ready.write_bytes(raw)
                self.assert_rejected()
        self.args.ready.write_bytes(original)
        symlink = self.root / "metadata-link.json"
        symlink.symlink_to(self.args.ready)
        with self.assertRaises(ValueError):
            MODULE.read_bounded(symlink, MODULE.MAX_READY_BYTES)

    def test_existing_output_cannot_be_overwritten(self):
        self.args.output.write_bytes(b"prior evidence\n")
        with self.assertRaises(FileExistsError):
            self.validate()
        self.assertEqual(self.args.output.read_bytes(), b"prior evidence\n")

    def test_cli_failure_redacts_private_input_paths(self):
        self.args.download.write_bytes(b"truncated")
        command = [sys.executable, "-B", str(SCRIPT), "validate"]
        for name, value in vars(self.args).items():
            command.extend(["--" + name, str(value)])
        completed = subprocess.run(command, capture_output=True, text=True, timeout=10)
        self.assertNotEqual(completed.returncode, 0)
        self.assertNotIn(str(self.root), completed.stdout + completed.stderr)
        self.assertNotIn("Traceback", completed.stderr)


if __name__ == "__main__":
    unittest.main()
