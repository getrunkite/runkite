"""Regression coverage for immutable release preparation and fail-closed validation."""

import copy
import hashlib
import importlib.util
import io
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

SPEC = importlib.util.spec_from_file_location("release_mirror", Path(__file__).with_name("prepare-release-mirror.py"))
mirror = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(mirror)


class ReleaseMirrorTest(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.addCleanup(self.temp.cleanup)
        self.root = Path(self.temp.name)
        self.site = self.root / "site"
        self.destination = self.site / "downloads/v0.10.0"
        self.destination.mkdir(parents=True)
        self.source = self.root / "originals"
        self.source.mkdir()
        self.data = {name: (json.dumps({"example": name}).encode() if name.endswith(".json")
                            else ("published " + name).encode()) for name in mirror.NAMES}
        self.data["checksums.txt"] = "".join(
            hashlib.sha256(self.data[name]).hexdigest() + "  " + name + "\n"
            for name in sorted(mirror.ARCHIVES)
        ).encode()
        self.manifest = {
            "version": "0.10.0",
            "source_commit": "33cf561355e3b7284e1964de4b7f763d2925233b",
            "original_release": "https://github.com/getrunkite/runkite/releases/tag/v0.10.0",
            "files": [{"name": name, "size": len(data),
                       "digest": "sha256:" + hashlib.sha256(data).hexdigest()}
                      for name, data in sorted(self.data.items())],
        }
        for name, data in self.data.items():
            (self.source / name).write_bytes(data)
        self.save_manifest()

    def save_manifest(self, manifest=None):
        (self.destination / "manifest.json").write_text(json.dumps(self.manifest if manifest is None else manifest))

    def assert_no_downloads(self):
        self.assertEqual({p.name for p in self.destination.iterdir()}, {"manifest.json"})

    def test_prepare_and_offline_cache_preserve_exact_bytes(self):
        result = mirror.prepare(self.site, self.source)
        self.assertEqual(result["verified_files"], 8)
        inodes = {name: (self.destination / name).stat().st_ino for name in self.data}
        with patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected network")):
            mirror.prepare(self.site)
        for name, data in self.data.items():
            self.assertEqual((self.destination / name).read_bytes(), data)
            self.assertEqual((self.destination / name).stat().st_ino, inodes[name])

    def test_check_only_does_not_publish(self):
        mirror.prepare(self.site, self.source, check_only=True)
        self.assert_no_downloads()

    def test_invalid_last_input_prevents_all_publication(self):
        name = self.manifest["files"][-1]["name"]
        (self.source / name).write_bytes(b"wrong bytes")
        with self.assertRaisesRegex(ValueError, "differs"):
            mirror.prepare(self.site, self.source)
        self.assert_no_downloads()

    def test_changed_source_after_validation_cannot_change_published_bytes(self):
        original_publish = mirror.publish

        def mutate_then_publish(path, data, entry):
            (self.source / entry["name"]).write_bytes(b"changed after validation")
            original_publish(path, data, entry)

        with patch.object(mirror, "publish", side_effect=mutate_then_publish):
            mirror.prepare(self.site, self.source)
        for name, data in self.data.items():
            self.assertEqual((self.destination / name).read_bytes(), data)

    def test_different_existing_immutable_file_is_never_replaced(self):
        name = next(iter(self.data))
        target = self.destination / name
        target.write_bytes(b"existing different bytes")
        with self.assertRaisesRegex(ValueError, "differs"):
            mirror.prepare(self.site, self.source)
        self.assertEqual(target.read_bytes(), b"existing different bytes")
        self.assertEqual(len(list(self.destination.iterdir())), 2)

    def test_source_and_destination_symlinks_are_rejected(self):
        name = "openapi.json"
        source = self.source / name
        source.unlink()
        source.symlink_to(self.source / "openapi-admin.json")
        with self.assertRaisesRegex(ValueError, "regular file"):
            mirror.prepare(self.site, self.source)
        self.assert_no_downloads()
        source.unlink()
        source.write_bytes(self.data[name])
        target = self.destination / name
        target.symlink_to(self.root / "not-created")
        with self.assertRaisesRegex(ValueError, "regular file"):
            mirror.prepare(self.site, self.source)
        self.assertFalse((self.root / "not-created").exists())

    def test_symlinked_download_directory_is_rejected(self):
        original = self.site / "downloads"
        moved = self.root / "moved"
        original.rename(moved)
        original.symlink_to(moved, target_is_directory=True)
        with self.assertRaisesRegex(ValueError, "symbolic links"):
            mirror.prepare(self.site, self.source)

    def test_publish_does_not_clobber_a_concurrent_immutable_file(self):
        entry = self.manifest["files"][0]
        target = self.destination / entry["name"]
        real_link = mirror.os.link

        def competing_link(source, destination):
            Path(destination).write_bytes(b"concurrent writer")
            return real_link(source, destination)

        with patch.object(mirror.os, "link", side_effect=competing_link):
            with self.assertRaisesRegex(ValueError, "differs"):
                mirror.publish(target, self.data[entry["name"]], entry)
        self.assertEqual(target.read_bytes(), b"concurrent writer")
        self.assertFalse(list(self.destination.glob(".release-*")))

    def test_invalid_manifest_rejected_before_network_or_copy(self):
        variants = [[], {"version": "0.10.0", "files": [None] * 8}]
        for field, value in (("name", "../escape"), ("size", True), ("size", mirror.MAX_SIZE + 1),
                             ("digest", "sha256:bad")):
            manifest = copy.deepcopy(self.manifest)
            manifest["files"][0][field] = value
            variants.append(manifest)
        duplicate = copy.deepcopy(self.manifest)
        duplicate["files"][-1] = duplicate["files"][0]
        variants.append(duplicate)
        malformed = copy.deepcopy(self.manifest)
        malformed["files"][0] = None
        variants.append(malformed)
        wrong_version = copy.deepcopy(self.manifest)
        wrong_version["version"] = "0.11.0"
        variants.append(wrong_version)
        with patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected network")):
            for manifest in variants:
                with self.subTest(manifest=manifest):
                    self.save_manifest(manifest)
                    with self.assertRaises(ValueError):
                        mirror.prepare(self.site)
                    self.assert_no_downloads()

    def test_original_checksum_file_must_agree_with_archives(self):
        name = "checksums.txt"
        data = b"unrelated checksum file\n"
        (self.source / name).write_bytes(data)
        for entry in self.manifest["files"]:
            if entry["name"] == name:
                entry.update(size=len(data), digest="sha256:" + hashlib.sha256(data).hexdigest())
        self.save_manifest()
        with self.assertRaisesRegex(ValueError, "checksum"):
            mirror.prepare(self.site, self.source)
        self.assert_no_downloads()

    def test_fetch_verifies_bounded_response_and_fixed_destination(self):
        entry = self.manifest["files"][0]
        valid = self.data[entry["name"]]
        for body, encoding in ((valid, "identity"), (valid + b"x", "identity"), (valid, "gzip")):
            response = io.BytesIO(body)
            response.status = 200
            response.headers = {"Content-Encoding": encoding}
            with patch.object(mirror.urllib.request, "build_opener") as opener:
                opener.return_value.open.return_value = response
                if body == valid and encoding == "identity":
                    self.assertEqual(mirror.fetch_asset(entry), valid)
                else:
                    with self.assertRaises(ValueError):
                        mirror.fetch_asset(entry)
                request = opener.return_value.open.call_args.args[0]
                self.assertEqual(request.full_url, mirror.BASE_URL + entry["name"])
                self.assertIn("Runkite", request.get_header("User-agent"))
        with self.assertRaisesRegex(ValueError, "redirect"):
            mirror.NoRedirect().redirect_request(None, None, 302, "", {}, "http://other.invalid/")

    def test_optimized_acceptance_checker_still_rejects_wrong_release(self):
        mirror.prepare(self.site, self.source)
        manifest = copy.deepcopy(self.manifest)
        manifest["version"] = "0.11.0"
        self.save_manifest(manifest)
        result = subprocess.run(
            [sys.executable, "-O", "-B", str(Path(__file__).with_name("check-cloudflare-deployment.py")),
             "--base-url", "https://must-not-be-contacted.invalid",
             "--site-root", str(self.site), "--report", str(self.root / "report.json")],
            capture_output=True, text=True, timeout=10,
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("unexpected release identity", result.stderr)
        self.assertNotIn("urlopen error", result.stderr)


if __name__ == "__main__":
    unittest.main()
