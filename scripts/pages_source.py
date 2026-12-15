#!/usr/bin/env python3
"""Select only current main with successful CI and Review HA for Pages."""

import argparse
from datetime import datetime
import json
import os
from pathlib import Path
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

REPOSITORY = "getrunkite/runkite"
WORKFLOWS = {"ci.yml": "CI", "review-ha.yml": "Review HA"}
SHA = re.compile(r"[0-9a-f]{40}\Z")
MAX_METADATA = 4 * 1024 * 1024


class SourceError(Exception):
    """A fixed diagnostic without credentials, HTTP bodies or event content."""


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise SourceError("GitHub metadata redirect refused")


def api_json(path):
    if not path.startswith("/repos/" + REPOSITORY + "/") or "#" in path:
        raise SourceError("Unexpected metadata endpoint")
    headers = {"Accept": "application/vnd.github+json", "Accept-Encoding": "identity",
               "User-Agent": "Runkite-Pages-source/1.0"}
    token = os.environ.get("GH_TOKEN") or os.environ.get("GITHUB_TOKEN")
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request("https://api.github.com" + path, headers=headers)
    try:
        with urllib.request.build_opener(NoRedirect()).open(request, timeout=20) as response:
            if response.status != 200 or response.headers.get("Content-Encoding", "identity") != "identity":
                raise SourceError("Unexpected GitHub metadata response")
            body = response.read(MAX_METADATA + 1)
            if len(body) > MAX_METADATA:
                raise SourceError("GitHub metadata exceeds limit")
            return json.loads(body)
    except SourceError:
        raise
    except (urllib.error.URLError, OSError, ValueError, UnicodeError):
        raise SourceError("GitHub metadata read failed") from None


def valid_run(run, filename, revision):
    return (isinstance(run, dict) and type(run.get("id")) is int and run["id"] > 0
            and run.get("path") == ".github/workflows/" + filename
            and run.get("name") == WORKFLOWS[filename]
            and run.get("head_sha") == revision and run.get("head_branch") == "main"
            and run.get("event") in ("push", "workflow_dispatch")
            and isinstance(run.get("head_repository"), dict)
            and run["head_repository"].get("full_name") == REPOSITORY)


def run_order(run, *, started=False):
    observed = []
    for key in ("created_at", "run_started_at", "updated_at"):
        value = run.get(key)
        if value is None and key == "run_started_at":
            continue
        try:
            if not isinstance(value, str) or len(value) > 40:
                raise ValueError()
            parsed = datetime.fromisoformat(value.replace("Z", "+00:00"))
            if parsed.tzinfo is None:
                raise ValueError()
            observed.append(parsed)
        except ValueError:
            raise SourceError("Invalid workflow execution time") from None
    return max(observed[:-1] if started else observed), run["id"]


def qualified_main(fetch=api_json):
    prefix = "/repos/" + REPOSITORY
    ref = fetch(prefix + "/git/ref/heads/main")
    obj = ref.get("object") if isinstance(ref, dict) else None
    if not isinstance(obj, dict) or obj.get("type") != "commit" or not SHA.fullmatch(str(obj.get("sha", ""))):
        raise SourceError("Invalid main revision metadata")
    revision = obj["sha"]
    selected = {}
    for filename in WORKFLOWS:
        query = urllib.parse.urlencode({"branch": "main", "head_sha": revision, "per_page": 100})
        data = fetch(prefix + "/actions/workflows/" + filename + "/runs?" + query)
        runs = data.get("workflow_runs") if isinstance(data, dict) else None
        if not isinstance(runs, list):
            raise SourceError("Invalid workflow metadata")
        count = data.get("total_count")
        if type(count) is not int or count != len(runs):
            raise SourceError("Workflow metadata is incomplete for bounded qualification")
        matches = [run for run in runs if valid_run(run, filename, revision)]
        if not matches:
            return revision, None
        # Completion order and start order can differ. Require both frontiers
        # to pass: an old late completion cannot hide a newer failed execution,
        # and a later rerun of an older ID cannot hide behind an earlier pass.
        latest = max(matches, key=run_order)
        latest_started = max(matches, key=lambda run: run_order(run, started=True))
        if any(run.get("status") != "completed" or run.get("conclusion") != "success"
               for run in (latest, latest_started)):
            return revision, None
        selected[filename] = latest["id"]
    return revision, selected


def select_source(event_name, event, reference, workflow_sha, fetch=api_json):
    if reference != "refs/heads/main" or not SHA.fullmatch(workflow_sha):
        raise SourceError("Pages publication requires the main workflow revision")
    if event_name == "workflow_run":
        run = event.get("workflow_run") if isinstance(event, dict) else None
        if not any(valid_run(run, filename, workflow_sha) for filename in WORKFLOWS):
            return None
    elif event_name != "workflow_dispatch":
        raise SourceError("Unsupported Pages event")
    revision, runs = qualified_main(fetch)
    if revision != workflow_sha or runs is None:
        if event_name == "workflow_dispatch":
            raise SourceError("Current main is not qualified for manual Pages publication")
        return None
    return {"source_sha": revision, "ci_run_id": runs["ci.yml"],
            "review_ha_run_id": runs["review-ha.yml"]}


def verify_current(revision, fetch=api_json):
    if not SHA.fullmatch(revision):
        raise SourceError("Invalid selected source revision")
    current, runs = qualified_main(fetch)
    if current != revision or runs is None:
        raise SourceError("Selected Pages source is stale or no longer qualified")
    return {"source_sha": revision, "ci_run_id": runs["ci.yml"],
            "review_ha_run_id": runs["review-ha.yml"]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verify-current", metavar="SHA")
    args = parser.parse_args()
    try:
        if os.environ.get("GITHUB_REPOSITORY", REPOSITORY) != REPOSITORY:
            raise SourceError("Unexpected Pages repository")
        if args.verify_current:
            result = verify_current(args.verify_current)
        else:
            path = Path(os.environ["GITHUB_EVENT_PATH"])
            if path.stat().st_size > MAX_METADATA:
                raise SourceError("Pages event exceeds limit")
            try:
                event = json.loads(path.read_bytes())
            except (ValueError, UnicodeError):
                raise SourceError("Invalid Pages event") from None
            result = select_source(os.environ.get("GITHUB_EVENT_NAME", ""), event,
                                   os.environ.get("GITHUB_REF", ""), os.environ.get("GITHUB_SHA", ""))
        if output := os.environ.get("GITHUB_OUTPUT"):
            with Path(output).open("a", encoding="utf-8") as stream:
                stream.write("deploy=" + ("true" if result else "false") + "\n")
                if result:
                    for name, value in result.items():
                        stream.write(f"{name}={value}\n")
        print(json.dumps({"eligible_for_deployment": result is not None,
                          "operation": "qualification_check_only", **(result or {})}))
    except (SourceError, OSError, KeyError) as error:
        message = str(error) if isinstance(error, SourceError) else "Pages event or output unavailable"
        print("Pages source guard failed: " + message, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
