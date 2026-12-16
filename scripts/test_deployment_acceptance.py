"""Host-specific static delivery, confinement and independence regressions."""

from contextlib import redirect_stdout
from email.message import Message
import hashlib
import importlib.util
import io
import json
from pathlib import Path
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

SPEC = importlib.util.spec_from_file_location("deployment_acceptance", Path(__file__).with_name("check-cloudflare-deployment.py"))
checker = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(checker)


class DeploymentAcceptanceTests(unittest.TestCase):
    def test_pages_mount_and_default_cloudflare_origin_contract(self):
        self.assertEqual(checker.deployment_base("https://getrunkite.github.io/runkite/", "pages"),
                         ("https://getrunkite.github.io/runkite", "/runkite/"))
        self.assertEqual(checker.deployment_base("https://preview.invalid", "cloudflare"),
                         ("https://preview.invalid", "/"))
        for url in ("https://preview.invalid/runkite/", "https://user:password@preview.invalid/",
                    "https://preview.invalid/?token=secret", "https://preview.invalid/%2e%2e/"):
            with self.subTest(url=url), self.assertRaises(ValueError):
                checker.deployment_base(url, "cloudflare")

    def test_pages_profile_cannot_use_the_custom_domain_as_its_base(self):
        for host in ("getrunkite.com", "www.getrunkite.com"):
            with self.assertRaisesRegex(ValueError, "independent"):
                checker.deployment_base("https://" + host + "/", "pages")

    def test_mount_confinement_rejects_root_escape_encoded_traversal_and_credentials(self):
        allowed = checker.origin("https://getrunkite.github.io")
        for url in ("https://getrunkite.github.io/runkite", "https://getrunkite.github.io/runkite/support/"):
            self.assertTrue(checker.confined(url, allowed, "/runkite/"))
        for url in ("https://getrunkite.github.io/support/", "https://getrunkite.github.io/runkite-other/",
                    "https://getrunkite.github.io/runkite/%2e%2e/private",
                    "https://getrunkite.github.io/runkite/%252e%252e/private",
                    "https://getrunkite.github.io/runkite/%5cprivate",
                    "https://evil.invalid/runkite/", "https://user@getrunkite.github.io/runkite/",
                    "https://@getrunkite.github.io/runkite/"):
            with self.subTest(url=url):
                self.assertFalse(checker.confined(url, allowed, "/runkite/"))

    def test_metadata_is_distinct_from_browser_dependencies(self):
        page = checker.PagesReferences('<link rel="canonical" href="https://getrunkite.com/">'
                                       '<meta property="og:image" content="https://getrunkite.com/card.png">'
                                       '<a href="support/">Docs</a><video poster="media/poster.png"></video>'
                                       '<meta http-equiv="refresh" content="0;url=support/">'
                                       '<script>location.href="https://getrunkite.com/admin/";</script>')
        self.assertEqual(len(page.metadata), 2)
        self.assertIn(("support/", "navigation"), page.refs)
        self.assertIn(("media/poster.png", "asset"), page.refs)
        self.assertIn(("support/", "refresh"), page.refs)
        self.assertIn(("https://getrunkite.com/admin/", "script"), page.refs)
        alternate = checker.PagesReferences('<link rel="alternate stylesheet" href="https://getrunkite.com/theme.css">')
        self.assertEqual(alternate.metadata, [])
        self.assertIn(("https://getrunkite.com/theme.css", "asset"), alternate.refs)
        preload = checker.PagesReferences('<link rel="alternate preload" as="style" href="https://getrunkite.com/theme.css">')
        self.assertEqual(preload.metadata, [])
        self.assertIn(("https://getrunkite.com/theme.css", "asset"), preload.refs)

    def test_inline_handlers_css_and_srcset_are_inspected(self):
        page = checker.PagesReferences('<a onclick="location.assign(&quot;https://getrunkite.com/&quot;)">Go</a>'
                                       '<div style="background:url(https://getrunkite.com/background.png)"></div>'
                                       '<img srcset="data:image/png;base64,AAAA 1x, https://getrunkite.com/image.png 2x">')
        self.assertIn(("https://getrunkite.com/", "script"), page.refs)
        self.assertIn(("https://getrunkite.com/background.png", "asset"), page.refs)
        self.assertIn(("data:image/png;base64,AAAA", "asset"), page.refs)
        self.assertIn(("https://getrunkite.com/image.png", "asset"), page.refs)
        self.assertEqual(checker.css_references('@import "theme.css"; body { background:url(image.png); }'),
                         ["image.png", "theme.css"])

    def delivery(self, profile="pages", data=b"\x1f\x8bverified", headers=None, responses=None, url=None):
        body = b"\x1f\x8bverified"
        expected = SimpleNamespace(name="fixture.tar.gz", suffix=".gz", stat=lambda: SimpleNamespace(st_size=len(body)))
        task = {"url": url or "https://getrunkite.github.io/runkite/downloads/fixture.tar.gz",
                "kind": "archive", "file": expected, "sha256": hashlib.sha256(body).hexdigest(),
                "profile": profile, "mount": "/runkite/"}
        headers = {"Content-Type": "application/gzip"} if headers is None else headers

        def response(status, response_headers, content):
            value = io.BytesIO(content)
            value.code, value.headers = status, Message()
            for key, item in response_headers.items():
                value.headers[key] = item
            return value

        opener = Mock()
        opener.open.side_effect = ([response(*item) for item in responses] if responses is not None
                                   else [response(200, headers, data)])
        with patch.object(checker, "build_opener", return_value=opener):
            result = checker.fetch(task, checker.origin(task["url"]), SimpleNamespace(wait=lambda: None))
        return result, opener

    def test_cloudflare_requires_attachment_and_immutable_while_pages_records_delivery(self):
        pages, _ = self.delivery()
        self.assertTrue(pages["passed"], pages)
        cloudflare, _ = self.delivery("cloudflare")
        self.assertIn("attachment filename missing or incorrect", cloudflare["errors"])
        self.assertIn("versioned release file lacks immutable cache policy", cloudflare["errors"])
        valid, _ = self.delivery("cloudflare", headers={"Content-Type": "application/gzip",
                              "Content-Disposition": 'attachment; filename="fixture.tar.gz"',
                              "Cache-Control": "public, max-age=31536000, immutable"})
        self.assertTrue(valid["passed"], valid)

    def test_pages_rejects_incorrect_attachment_when_host_supplies_one(self):
        result, _ = self.delivery(headers={"Content-Type": "application/gzip",
                                          "Content-Disposition": 'attachment; filename="wrong.tar.gz"'})
        self.assertIn("attachment filename missing or incorrect", result["errors"])

    def test_pages_preserves_complete_bytes_hash_and_gzip_gates(self):
        for body, mime in ((b"<html>", "text/html"), (b"\x1f\x8bdifferent", "application/gzip")):
            with self.subTest(body=body):
                result, _ = self.delivery(data=body, headers={"Content-Type": mime})
                self.assertFalse(result["passed"])
                self.assertIn("response bytes differ from verified local file", result["errors"])

    def test_redirect_must_stay_on_origin_and_under_mount_before_second_request(self):
        for location in ("/downloads/file.tar.gz", "/runkite-other/file.tar.gz",
                         "https://evil.invalid/runkite/file.tar.gz"):
            with self.subTest(location=location):
                result, opener = self.delivery(responses=[(302, {"Location": location}, b"")])
                self.assertFalse(result["passed"])
                self.assertEqual(opener.open.call_count, 1)
                self.assertIn("redirect would leave allowed origin or mount", result["errors"])

    def test_mounted_redirect_checks_complete_final_archive(self):
        result, opener = self.delivery(responses=[
            (302, {"Location": "/runkite/downloads/checked.tar.gz"}, b""),
            (200, {"Content-Type": "application/gzip"}, b"\x1f\x8bverified")])
        self.assertTrue(result["passed"], result)
        self.assertEqual(opener.open.call_count, 2)
        self.assertEqual(result["redirects"], ["/runkite/downloads/checked.tar.gz"])


class MountedReleaseAcceptanceTests(unittest.TestCase):
    def setUp(self):
        spec = importlib.util.spec_from_file_location("release_fixtures", Path(__file__).with_name("test_release_mirror.py"))
        fixture_module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(fixture_module)
        self.fixture = fixture_module.ReleaseMirrorTest("test_prepare_and_offline_cache_preserve_exact_bytes")
        self.fixture.setUp()
        self.addCleanup(self.fixture.doCleanups)
        _, source, _, _ = self.fixture.second_release()
        _, third_source, _, _ = self.fixture.second_release("0.11.1", 2000)
        fixture_module.mirror.prepare_versions(self.fixture.site, fixture_module.mirror.RELEASES,
                                              {"0.10.0": self.fixture.source, "0.11.0": source, "0.11.1": third_source})
        (self.fixture.site / "index.html").write_text('<a href="downloads/">Downloads</a>')
        (self.fixture.site / "downloads/index.html").write_text("<h1>Downloads</h1>")
        self.report = self.fixture.root / "pages-acceptance.json"

    def run_checker(self, fetch):
        argv = ["checker", "--profile", "pages", "--base-url", "https://getrunkite.github.io/runkite/",
                "--site-root", str(self.fixture.site), "--report", str(self.report)]
        with patch.object(checker.sys, "argv", argv), patch.object(checker, "fetch", side_effect=fetch), redirect_stdout(io.StringIO()):
            return checker.main()

    def test_both_release_sets_and_negative_routes_stay_mounted(self):
        tasks = []

        def checked(task, allowed_origin, limiter):
            tasks.append(task)
            return {"kind": task["kind"], "version": task.get("version"), "passed": True, "errors": []}

        self.assertEqual(self.run_checker(checked), 0)
        report = json.loads(self.report.read_text())
        self.assertEqual(report["summary"]["complete_archives"], 12)
        self.assertEqual(report["summary"]["complete_archives_by_version"], {"0.10.0": 4, "0.11.0": 4, "0.11.1": 4})
        self.assertTrue(all(checker.urlsplit(task["url"]).path.startswith("/runkite/") for task in tasks))
        self.assertTrue(any("/runkite/healthz" in task["url"] and task["kind"] == "negative" for task in tasks))
        self.assertTrue(any(task["url"].endswith("/runkite/downloads/v0.11.1/missing-file.tar.gz")
                            and task["kind"] == "negative" for task in tasks))
        self.assertTrue(all("/runkite/runkite/" not in task["url"] for task in tasks))

    def test_canonical_dependency_or_root_escape_fails_before_http(self):
        for html in ('<a href="https://getrunkite.com/">Home</a>',
                     '<video poster="https://getrunkite.com/image.png"></video>',
                     '<script>location.href="https://getrunkite.com/admin/";</script>',
                     '<a href="/downloads/">Downloads</a>',
                     '<meta http-equiv="refresh" content="0;url=https://getrunkite.com/">'):
            with self.subTest(html=html):
                (self.fixture.site / "index.html").write_text(html)
                self.assertEqual(self.run_checker(AssertionError("unexpected HTTP")), 1)
                report = json.loads(self.report.read_text())
                self.assertFalse(report["passed"])
                self.assertEqual(report["checks"], [])
                self.assertEqual(report["remapped_canonical_references"], 0)


if __name__ == "__main__":
    unittest.main()
