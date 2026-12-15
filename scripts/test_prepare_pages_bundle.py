"""Offline Pages bundle, mounted-link and no-JavaScript recovery guards."""

import importlib.util
from html.parser import HTMLParser
from pathlib import Path
import tempfile
import unittest
from urllib.parse import unquote, urljoin, urlsplit
from unittest.mock import patch


def module(name, filename):
    spec = importlib.util.spec_from_file_location(name, Path(__file__).with_name(filename))
    result = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(result)
    return result


bundle = module("pages_bundle", "prepare-pages-bundle.py")
links = module("pages_doc_links", "check-doc-links.py")
REPOSITORY = Path(__file__).resolve().parents[1]


class RecoveryLinks(HTMLParser):
    def __init__(self, text):
        super().__init__()
        self.links = []
        self.feed(text)

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        if tag == "a" and "data-site-path" in attrs:
            self.links.append(attrs["href"])


class PagesBundleTests(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.site, self.output = self.root / "site", self.root / "pages"
        files = {
            "index.html": b'<html><head><link rel="canonical" href="https://getrunkite.com/"><meta property="og:image" content="https://getrunkite.com/assets/still.png"></head><body><main id="product-image"><a href="./support/">Docs</a></main></body></html>',
            "support/index.html": b'<html><main id="main-content">Docs</main></html>',
            "support/try.html": b'<html><main id="local-compose">Local demo</main></html>',
            "support/admin-guide.html": b"<html>Admin guide</html>",
            "admin/index.html": b"<html>Shared demo offline</html>",
            "design/index.html": b"<html>Engineering</html>",
            "assets/still.png": b"recorded preview bytes",
            "_headers": b"/*\n  X-Content-Type-Options: nosniff\n",
            "downloads/v0.11.0/manifest.json": b'{"immutable":"https://getrunkite.com/original"}',
            "downloads/v0.11.0/original.tar.gz": b"\x1f\x8bimmutable release bytes",
            "CNAME": b"getrunkite.com\n",
            ".deploy-stamp": b"production deployment marker",
            "robots.txt": b"Sitemap: https://getrunkite.com/sitemap.xml\n",
            "sitemap.xml": b"<urlset><url><loc>https://getrunkite.com/support/</loc></url></urlset>",
            "404.html": (REPOSITORY / "site/404.html").read_bytes(),
        }
        for name, data in files.items():
            path = self.site / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(data)
        self.original = files

    def test_copy_preserves_source_and_immutable_payloads_and_headers(self):
        bundle.prepare(self.site, self.output)
        for name, data in self.original.items():
            self.assertEqual((self.site / name).read_bytes(), data)
        for name in ("_headers", "downloads/v0.11.0/manifest.json", "downloads/v0.11.0/original.tar.gz"):
            self.assertEqual((self.output / name).read_bytes(), self.original[name])
        self.assertFalse((self.output / "CNAME").exists())
        self.assertFalse((self.output / ".deploy-stamp").exists())

    def test_metadata_is_pages_specific_without_rewriting_source(self):
        bundle.prepare(self.site, self.output)
        text = (self.output / "index.html").read_text()
        self.assertIn('href="https://getrunkite.github.io/runkite/"', text)
        self.assertIn('content="https://getrunkite.github.io/runkite/assets/still.png"', text)
        self.assertIn('href="./support/"', text)
        for name in ("robots.txt", "sitemap.xml"):
            self.assertNotIn("https://getrunkite.com/", (self.output / name).read_text())

    def test_no_js_recovery_links_work_at_arbitrary_depths(self):
        bundle.prepare(self.site, self.output)
        text = (self.output / "404.html").read_text()
        self.assertIn('data-site-prefix="/runkite/"', text)
        targets = RecoveryLinks(text).links
        self.assertGreater(len(targets), 0)
        for base in ("https://getrunkite.github.io/runkite/missing/deep/path",
                     "https://getrunkite.github.io/runkite/admin/runs/saved-run"):
            for href in targets:
                target = urlsplit(urljoin(base, href))
                self.assertEqual(target.netloc, "getrunkite.github.io")
                self.assertTrue(target.path.startswith("/runkite/"))
                relative = unquote(target.path[len("/runkite/"):])
                if not relative or relative.endswith("/"):
                    relative += "index.html"
                file = self.output / relative
                self.assertTrue(file.is_file(), href)
                if target.fragment:
                    self.assertIn('id="' + target.fragment + '"', file.read_text())
        self.assertEqual(links.check(self.output, mount_prefix="/runkite/")["errors"], [])

    def test_existing_nested_and_symlinked_outputs_or_sources_are_rejected(self):
        self.output.mkdir()
        with self.assertRaises(ValueError):
            bundle.prepare(self.site, self.output)
        with self.assertRaises(ValueError):
            bundle.prepare(self.site, self.site / "nested")
        (self.site / "linked.png").symlink_to(self.site / "assets/still.png")
        with self.assertRaises(ValueError):
            bundle.prepare(self.site, self.root / "other")
        self.assertFalse((self.root / "other").exists())

    def test_concurrent_output_creation_is_not_removed(self):
        original_mkdir = Path.mkdir
        selected_output = self.output.resolve()

        def competing_mkdir(path, *args, **kwargs):
            if path == selected_output:
                original_mkdir(path)
                (path / "foreign.txt").write_text("keep this concurrent output")
                raise FileExistsError(path)
            return original_mkdir(path, *args, **kwargs)

        with patch.object(Path, "mkdir", competing_mkdir), self.assertRaises(FileExistsError):
            bundle.prepare(self.site, self.output)
        self.assertEqual((self.output / "foreign.txt").read_text(), "keep this concurrent output")

    def test_mount_is_opt_in_and_does_not_admit_other_root_or_parent_paths(self):
        page = self.site / "index.html"

        def index(target):
            page.write_text('<main id="product-image"><a href="' + target + '">Docs</a></main>')

        index("/runkite/support/#main-content")
        self.assertTrue(links.check(self.site)["errors"])
        self.assertEqual(links.check(self.site, mount_prefix="/runkite/")["errors"], [])
        index("/runkite/#product-image")
        self.assertEqual(links.check(self.site, mount_prefix="/runkite/")["errors"], [])
        for target in ("/runkite-other/support/", "/admin-api/runs", "/runkite/../../outside", "/%72unkite/support/", "/runkite/%2fadmin-api/runs"):
            with self.subTest(target=target):
                index(target)
                self.assertTrue(links.check(self.site, mount_prefix="/runkite/")["errors"])
        index("/runkite/support/#missing")
        self.assertTrue(links.check(self.site, mount_prefix="/runkite/")["errors"])
        for prefix in ("runkite/", "/runkite", "/runkite/../", "//runkite/", "/%72unkite/"):
            with self.subTest(prefix=prefix), self.assertRaises(ValueError):
                links.check(self.site, mount_prefix=prefix)


if __name__ == "__main__":
    unittest.main()
