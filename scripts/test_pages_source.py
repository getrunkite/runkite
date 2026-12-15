"""Publication cannot select a stale, foreign or unqualified source."""

import copy
import io
import unittest
from unittest.mock import patch

import pages_source as pages


class PagesSourceTests(unittest.TestCase):
    revision = "a" * 40

    def setUp(self):
        self.runs = {}
        for index, (filename, name) in enumerate(pages.WORKFLOWS.items(), 1):
            self.runs[filename] = [{"id": index, "name": name,
                                    "path": ".github/workflows/" + filename,
                                    "head_sha": self.revision, "head_branch": "main",
                                    "head_repository": {"full_name": pages.REPOSITORY},
                                    "created_at": "2026-12-15T00:00:00Z",
                                    "run_started_at": "2026-12-15T00:00:00Z",
                                    "updated_at": "2026-12-15T00:01:00Z",
                                    "event": "push", "status": "completed", "conclusion": "success"}]
        self.event = {"workflow_run": copy.deepcopy(self.runs["ci.yml"][0])}
        self.calls = []

    def fetch(self, path):
        self.calls.append(path)
        if path.endswith("/git/ref/heads/main"):
            return {"object": {"type": "commit", "sha": self.revision}}
        for filename, runs in self.runs.items():
            if "/workflows/" + filename + "/runs?" in path:
                return {"workflow_runs": copy.deepcopy(runs), "total_count": len(runs)}
        raise AssertionError("unexpected metadata request")

    def select(self, event_name="workflow_run", **kwargs):
        return pages.select_source(event_name, kwargs.get("event", self.event),
                                   kwargs.get("reference", "refs/heads/main"),
                                   kwargs.get("revision", self.revision), self.fetch)

    def test_exact_current_main_requires_both_qualified_workflows(self):
        result = self.select()
        self.assertEqual(result, {"source_sha": self.revision, "ci_run_id": 1, "review_ha_run_id": 2})
        self.assertEqual(len(self.calls), 3)
        self.assertTrue(all("head_sha=" + self.revision in path for path in self.calls[1:]))

    def test_either_completion_can_trigger_once_both_are_qualified(self):
        self.event = {"workflow_run": self.runs["review-ha.yml"][0]}
        self.assertIsNotNone(self.select())

    def test_failed_running_missing_or_foreign_qualification_does_not_publish(self):
        good = copy.deepcopy(self.runs)
        changes = ({"conclusion": "failure"}, {"status": "in_progress", "conclusion": None},
                   {"head_branch": "topic"}, {"event": "pull_request"},
                   {"head_repository": {"full_name": "untrusted/fork"}}, {"id": True},
                   {"path": ".github/workflows/other.yml"})
        for filename in pages.WORKFLOWS:
            for change in changes:
                self.runs = copy.deepcopy(good)
                self.runs[filename][0].update(change)
                with self.subTest(filename=filename, change=change):
                    self.assertIsNone(self.select())
            self.runs = copy.deepcopy(good)
            self.runs[filename] = []
            self.assertIsNone(self.select())

    def test_newer_failed_run_cannot_be_hidden_by_older_success(self):
        newer = copy.deepcopy(self.runs["ci.yml"][0])
        newer.update(id=99, conclusion="failure")
        self.runs["ci.yml"].append(newer)
        self.assertIsNone(self.select())
        newer["conclusion"] = "success"
        self.assertEqual(self.select()["ci_run_id"], 99)

    def test_foreign_or_different_revision_trigger_is_skipped_before_network(self):
        for change in ({"head_repository": {"full_name": "untrusted/fork"}},
                       {"head_sha": "b" * 40}, {"path": ".github/workflows/unrelated.yml"},
                       {"event": "pull_request"}):
            event = copy.deepcopy(self.event)
            event["workflow_run"].update(change)
            self.assertIsNone(self.select(event=event))
        self.assertEqual(self.calls, [])

    def test_later_rerun_of_older_id_cannot_be_hidden_by_earlier_success(self):
        older = copy.deepcopy(self.runs["ci.yml"][0])
        self.runs["ci.yml"][0]["id"] = 99
        older.update(updated_at="2026-12-15T01:00:00Z", conclusion="failure")
        self.runs["ci.yml"].append(older)
        self.assertIsNone(self.select())
        older["conclusion"] = "success"
        self.assertEqual(self.select()["ci_run_id"], 1)

    def test_unknown_execution_time_is_not_treated_as_a_qualified_run(self):
        self.runs["ci.yml"][0]["updated_at"] = "PRIVATE-MARKER"
        with self.assertRaisesRegex(pages.SourceError, "execution time") as error:
            self.select()
        self.assertNotIn("PRIVATE-MARKER", str(error.exception))

    def test_old_late_success_cannot_hide_newer_failed_or_running_execution(self):
        self.runs["ci.yml"][0]["updated_at"] = "2026-12-15T01:05:00Z"
        newer = copy.deepcopy(self.runs["ci.yml"][0])
        newer.update(id=99, created_at="2026-12-15T01:00:00Z",
                     run_started_at="2026-12-15T01:00:00Z",
                     updated_at="2026-12-15T01:02:00Z", conclusion="failure")
        self.runs["ci.yml"].append(newer)
        self.assertIsNone(self.select())
        newer.update(status="in_progress", conclusion=None)
        self.assertIsNone(self.select())
        newer.update(status="completed", conclusion="success")
        self.assertIsNotNone(self.select())

    def test_new_main_skips_old_completion_and_refuses_stale_final_guard(self):
        self.revision = "b" * 40
        self.assertIsNone(self.select(revision="a" * 40))
        with self.assertRaisesRegex(pages.SourceError, "stale"):
            pages.verify_current("a" * 40, self.fetch)

    def test_manual_dispatch_requires_current_qualified_main(self):
        self.assertIsNotNone(self.select("workflow_dispatch"))
        self.runs["review-ha.yml"][0]["conclusion"] = "failure"
        with self.assertRaisesRegex(pages.SourceError, "not qualified"):
            self.select("workflow_dispatch")

    def test_non_main_or_invalid_workflow_revision_fails_before_network(self):
        for kwargs in ({"reference": "refs/heads/topic"}, {"revision": "a" * 40 + "\n"}):
            with self.assertRaises(pages.SourceError):
                self.select(**kwargs)
        with self.assertRaises(pages.SourceError):
            self.select("pull_request")
        self.assertEqual(self.calls, [])

    def test_final_guard_rechecks_both_workflows_and_current_main(self):
        self.assertEqual(pages.verify_current(self.revision, self.fetch)["source_sha"], self.revision)
        self.runs["ci.yml"][0]["status"] = "in_progress"
        with self.assertRaisesRegex(pages.SourceError, "no longer qualified"):
            pages.verify_current(self.revision, self.fetch)

    def test_metadata_is_bounded_and_errors_do_not_expose_body_or_token(self):
        for body in (b"not-json PRIVATE-MARKER", b"x" * (pages.MAX_METADATA + 1)):
            response = io.BytesIO(body)
            response.status = 200
            response.headers = {}
            with patch.object(pages.urllib.request, "build_opener") as opener:
                opener.return_value.open.return_value = response
                with self.assertRaises(pages.SourceError) as error:
                    pages.api_json("/repos/getrunkite/runkite/git/ref/heads/main")
                self.assertNotIn("PRIVATE-MARKER", str(error.exception))
        with self.assertRaisesRegex(pages.SourceError, "endpoint"):
            pages.api_json("//untrusted.invalid/secret")
        with self.assertRaisesRegex(pages.SourceError, "redirect"):
            pages.NoRedirect().redirect_request(None, None, 302, "", {}, "https://untrusted.invalid")

    def test_partial_run_listing_cannot_hide_an_older_id_rerun(self):
        def truncated(path):
            data = self.fetch(path)
            if "workflow_runs" in data:
                data["total_count"] += 1
            return data
        with self.assertRaisesRegex(pages.SourceError, "incomplete"):
            pages.qualified_main(truncated)


if __name__ == "__main__":
    unittest.main()
