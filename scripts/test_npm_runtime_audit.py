"""Exercise the strict runtime audit gate without registry calls or credentials."""

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

import npm_runtime_audit as audit


def report(*severities):
    counts = dict.fromkeys(("info", "low", "moderate", "high", "critical"), 0)
    findings = {}
    for index, severity in enumerate(severities):
        name = f"fixture-{index}"
        findings[name] = {"name": name, "severity": severity}
        counts[severity] += 1
    counts["total"] = len(findings)
    return {
        "auditReportVersion": 2,
        "vulnerabilities": findings,
        "metadata": {
            "vulnerabilities": counts,
            "dependencies": {"prod": 8, "dev": 2, "optional": 0, "peer": 0, "peerOptional": 0, "total": 10},
        },
    }


class RuntimeAuditTests(unittest.TestCase):
    def test_clean_report_requires_exact_success_status(self):
        self.assertEqual(audit.validate(report(), 0)["total"], 0)
        for status in (1, 42, -1, True, False, "0", "1", None):
            with self.subTest(status=status), self.assertRaises(ValueError):
                audit.validate(report(), status)

    def test_high_and_critical_findings_block_even_with_a_success_status(self):
        for severity in ("high", "critical"):
            with self.subTest(severity=severity), self.assertRaises(ValueError):
                audit.validate(report(severity), 0)

    def test_lower_severities_remain_allowed_at_the_high_threshold(self):
        counts = audit.validate(report("info", "low", "moderate"), 0)
        self.assertEqual((counts["info"], counts["low"], counts["moderate"], counts["total"]), (1, 1, 1, 3))

    def test_missing_error_or_malformed_report_never_qualifies(self):
        for value in (
            None,
            [],
            {},
            {"error": {"code": "EAI_AGAIN"}},
            {"auditReportVersion": 2, "vulnerabilities": {}, "metadata": {"vulnerabilities": {}}},
        ):
            with self.subTest(value=value), self.assertRaises(ValueError):
                audit.validate(value, 0)
        value = report()
        value["metadata"]["dependencies"] = []
        with self.assertRaises(ValueError):
            audit.validate(value, 0)

    def test_boolean_versions_counts_and_dependencies_are_rejected(self):
        for field in ("version", "count", "dependency"):
            with self.subTest(field=field), self.assertRaises(ValueError):
                value = report()
                if field == "version":
                    value["auditReportVersion"] = True
                elif field == "count":
                    value["metadata"]["vulnerabilities"]["high"] = False
                else:
                    value["metadata"]["dependencies"]["prod"] = True
                audit.validate(value, 0)

    def test_inconsistent_counts_or_severity_nodes_are_rejected(self):
        for change in (
            "missing_count",
            "wrong_total",
            "hidden_finding",
            "wrong_name",
            "unknown_severity",
            "negative_dependency",
        ):
            with self.subTest(change=change), self.assertRaises(ValueError):
                value = report("moderate")
                if change == "missing_count":
                    del value["metadata"]["vulnerabilities"]["critical"]
                elif change == "wrong_total":
                    value["metadata"]["vulnerabilities"]["total"] = 0
                elif change == "hidden_finding":
                    value["vulnerabilities"]["fixture-0"]["severity"] = "high"
                elif change == "wrong_name":
                    value["vulnerabilities"]["fixture-0"]["name"] = "another-package"
                elif change == "unknown_severity":
                    value["vulnerabilities"]["fixture-0"]["severity"] = "unknown"
                else:
                    value["metadata"]["dependencies"]["prod"] = -1
                audit.validate(value, 0)

    def cli(self, raw, status="0"):
        with tempfile.TemporaryDirectory(prefix="runkite-runtime-audit-") as directory:
            path = Path(directory) / "private-report.json"
            path.write_bytes(raw)
            result = subprocess.run(
                [sys.executable, str(Path(audit.__file__)), str(path), status],
                check=False,
                capture_output=True,
                text=True,
                timeout=10,
            )
            self.assertNotIn(directory, result.stdout + result.stderr)
            self.assertNotIn("Traceback", result.stderr)
            return result

    def test_cli_preserves_npm_failure_and_rejects_malformed_status(self):
        body = json.dumps(report()).encode()
        self.assertEqual(self.cli(body).returncode, 0)
        for status in ("1", "42", "00", "-1", "1.0", "invalid", ""):
            with self.subTest(status=status):
                self.assertNotEqual(self.cli(body, status).returncode, 0)

    def test_cli_rejects_duplicate_nonfinite_error_and_truncated_json(self):
        duplicate = json.dumps(report()).replace(
            '"auditReportVersion": 2', '"auditReportVersion": 2, "auditReportVersion": 2'
        )
        for raw in (duplicate.encode(), b'{"metadata":NaN}', b'{"error":{"code":"unavailable"}}', b"{"):
            with self.subTest(raw=raw):
                self.assertNotEqual(self.cli(raw).returncode, 0)

    def test_cli_reports_lower_severity_counts_and_blocks_high_findings(self):
        low = self.cli(json.dumps(report("low", "moderate")).encode())
        self.assertEqual(low.returncode, 0)
        self.assertEqual(json.loads(low.stdout)["total"], 2)
        high = self.cli(json.dumps(report("high")).encode())
        self.assertNotEqual(high.returncode, 0)


if __name__ == "__main__":
    unittest.main()
