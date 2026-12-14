#!/usr/bin/env python3
"""Require a successful, complete runtime npm audit without an exception path."""

import json
import sys
from pathlib import Path

from npm_audit_policy import _admin_high_count, _load

MAX_REPORT_BYTES = 8 * 1024 * 1024


def validate(report, npm_status):
    """Retain the HIGH threshold while rejecting failed or incomplete audits."""
    if type(npm_status) is not int or npm_status != 0:
        raise ValueError("Runtime npm audit requires a successful command with status 0")
    high = _admin_high_count(report)
    if high is None:
        raise ValueError("Runtime npm audit requires a complete, consistent npm audit v2 report")
    if high:
        raise ValueError("Runtime npm audit reported high/critical vulnerabilities")
    return report["metadata"]["vulnerabilities"]


def main(argv=None):
    args = sys.argv[1:] if argv is None else argv
    if len(args) != 2 or args[1] != "0":
        print("Runtime npm audit requires a captured report and command status 0", file=sys.stderr)
        return 1
    try:
        with Path(args[0]).open("rb") as stream:
            raw = stream.read(MAX_REPORT_BYTES + 1)
        if len(raw) > MAX_REPORT_BYTES:
            raise ValueError("Runtime npm audit report exceeds its byte bound")
        counts = validate(_load(raw), 0)
    except (OSError, ValueError, TypeError, UnicodeError):
        # Do not echo private paths, HTTP error bodies or malformed input.
        print(
            "Runtime npm audit did not produce a safely parsed, complete report without high/critical findings",
            file=sys.stderr,
        )
        return 1
    print(json.dumps(counts, sort_keys=True))
    return 0


if __name__ == "__main__":
    sys.exit(main())
