"""Regression coverage for immutable release preparation and fail-closed validation."""

import copy
from contextlib import redirect_stdout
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
            "files": [{"name": name, "asset_id": index + 1, "size": len(data),
                       "digest": "sha256:" + hashlib.sha256(data).hexdigest()}
                      for index, (name, data) in enumerate(sorted(self.data.items()))],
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
                             ("digest", "sha256:bad"), ("asset_id", True), ("asset_id", 0),
                             ("asset_id", -1)):
            manifest = copy.deepcopy(self.manifest)
            manifest["files"][0][field] = value
            variants.append(manifest)
        duplicate = copy.deepcopy(self.manifest)
        duplicate["files"][-1] = duplicate["files"][0]
        variants.append(duplicate)
        duplicate_id = copy.deepcopy(self.manifest)
        duplicate_id["files"][-1]["asset_id"] = duplicate_id["files"][0]["asset_id"]
        variants.append(duplicate_id)
        malformed = copy.deepcopy(self.manifest)
        malformed["files"][0] = None
        variants.append(malformed)
        wrong_version = copy.deepcopy(self.manifest)
        wrong_version["version"] = "0.11.0"
        variants.append(wrong_version)
        wrong_source = copy.deepcopy(self.manifest)
        wrong_source["source_commit"] = "wrong"
        variants.append(wrong_source)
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

    def second_release(self):
        version = "0.11.0"
        destination = self.site / "downloads" / ("v" + version)
        destination.mkdir()
        source = self.root / "originals-v0110"
        source.mkdir()
        data = {name: (json.dumps({"example": name}).encode() if name.endswith(".json")
                       else ("published v0.11.0 " + name).encode()) for name in mirror.names_for(version)}
        data["checksums.txt"] = "".join(
            hashlib.sha256(data[name]).hexdigest() + "  " + name + "\n"
            for name in sorted(mirror.archives_for(version))
        ).encode()
        manifest = {"version": version, "source_commit": mirror.RELEASES[version],
                    "original_release": "https://github.com/getrunkite/runkite/releases/tag/v" + version,
                    "files": [{"name": name, "asset_id": index + 1000, "size": len(body),
                               "digest": "sha256:" + hashlib.sha256(body).hexdigest()}
                              for index, (name, body) in enumerate(sorted(data.items()))]}
        (destination / "manifest.json").write_text(json.dumps(manifest))
        for name, body in data.items():
            (source / name).write_bytes(body)
        return destination, source, data, manifest

    def test_versions_coexist_and_preserve_existing_bytes_and_inodes(self):
        destination, source, data, _ = self.second_release()
        mirror.prepare(self.site, self.source)
        inodes = {name: (self.destination / name).stat().st_ino for name in self.data}
        results = mirror.prepare_versions(self.site, mirror.RELEASES, {"0.11.0": source})
        self.assertEqual([(item["version"], item["verified_files"]) for item in results],
                         [("0.10.0", 8), ("0.11.0", 8)])
        for name, body in data.items():
            self.assertEqual((destination / name).read_bytes(), body)
        for name, body in self.data.items():
            self.assertEqual((self.destination / name).read_bytes(), body)
            self.assertEqual((self.destination / name).stat().st_ino, inodes[name])
        with patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected network")):
            mirror.prepare_versions(self.site, mirror.RELEASES)

    def test_final_new_input_prevents_publication_of_either_release(self):
        destination, source, _, manifest = self.second_release()
        (source / manifest["files"][-1]["name"]).write_bytes(b"invalid new release")
        with self.assertRaisesRegex(ValueError, "differs"):
            mirror.prepare_versions(self.site, mirror.RELEASES,
                                    {"0.10.0": self.source, "0.11.0": source})
        self.assert_no_downloads()
        self.assertEqual({path.name for path in destination.iterdir()}, {"manifest.json"})

    def test_new_manifest_cannot_reuse_old_source_identity(self):
        destination, source, _, manifest = self.second_release()
        manifest["source_commit"] = self.manifest["source_commit"]
        (destination / "manifest.json").write_text(json.dumps(manifest))
        with self.assertRaisesRegex(ValueError, "unexpected release identity"):
            mirror.prepare(self.site, source, version="0.11.0")
        self.assertEqual({path.name for path in destination.iterdir()}, {"manifest.json"})

    def test_new_checksums_cannot_be_replaced_by_old_release_checksums(self):
        destination, source, _, manifest = self.second_release()
        body = self.data["checksums.txt"]
        (source / "checksums.txt").write_bytes(body)
        for entry in manifest["files"]:
            if entry["name"] == "checksums.txt":
                entry.update(size=len(body), digest="sha256:" + hashlib.sha256(body).hexdigest())
        (destination / "manifest.json").write_text(json.dumps(manifest))
        with self.assertRaisesRegex(ValueError, "checksum"):
            mirror.prepare(self.site, source, version="0.11.0")

    def test_new_fetch_is_pinned_to_its_own_version(self):
        _, _, data, manifest = self.second_release()
        entry = manifest["files"][0]
        response = io.BytesIO(data[entry["name"]])
        response.status, response.headers = 200, {"Content-Encoding": "identity"}
        with patch.object(mirror.urllib.request, "build_opener") as opener:
            opener.return_value.open.return_value = response
            self.assertEqual(mirror.fetch_asset(entry, "0.11.0"), data[entry["name"]])
            request = opener.return_value.open.call_args.args[0]
            self.assertEqual(request.full_url, "https://getrunkite.com/downloads/v0.11.0/" + entry["name"])

    def test_flat_input_requires_an_explicit_version(self):
        result = subprocess.run(
            [sys.executable, "-B", str(Path(__file__).with_name("prepare-release-mirror.py")),
             "--assets-dir", str(self.source), "--site-root", str(self.site)],
            capture_output=True, text=True, timeout=10,
        )
        self.assertEqual(result.returncode, 2)
        self.assertIn("requires --version", result.stderr)
        self.assert_no_downloads()

    def test_unsupported_and_duplicate_version_selection_fails_before_network(self):
        with patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected network")):
            for versions in ([], ["0.99.0"], ["0.10.0", "0.99.0"], ["0.10.0", "0.10.0"]):
                with self.subTest(versions=versions), self.assertRaises(ValueError):
                    mirror.prepare_versions(self.site, versions)

    def acceptance_checker(self):
        spec = importlib.util.spec_from_file_location("cloudflare_acceptance", Path(__file__).with_name("check-cloudflare-deployment.py"))
        checker = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(checker)
        return checker

    def test_acceptance_classifies_four_archives_for_each_release(self):
        _, source, _, _ = self.second_release()
        mirror.prepare_versions(self.site, mirror.RELEASES, {"0.10.0": self.source, "0.11.0": source})
        checker = self.acceptance_checker()
        report = self.root / "acceptance.json"
        tasks = []

        def checked(task, allowed_origin, limiter):
            tasks.append(task)
            return {"kind": task["kind"], "version": task.get("version"), "passed": True, "errors": []}

        argv = ["checker", "--base-url", "https://preview.invalid", "--site-root", str(self.site), "--report", str(report)]
        with patch.object(sys, "argv", argv), patch.object(checker, "fetch", side_effect=checked), redirect_stdout(io.StringIO()):
            self.assertEqual(checker.main(), 0)
        result = json.loads(report.read_text())
        self.assertEqual(result["summary"]["complete_archives"], 8)
        self.assertEqual(result["summary"]["complete_archives_by_version"], {"0.10.0": 4, "0.11.0": 4})
        new_archive = next(task for task in tasks if task["url"].endswith("/v0.11.0/runkite_0.11.0_Linux_x86_64.tar.gz"))
        self.assertEqual(new_archive["kind"], "archive")
        self.assertTrue(any("/v0.99.0/" in task["url"] and task["kind"] == "negative" for task in tasks))

    def test_acceptance_rejects_corrupt_new_release_before_http(self):
        destination, source, _, _ = self.second_release()
        mirror.prepare_versions(self.site, mirror.RELEASES, {"0.10.0": self.source, "0.11.0": source})
        (destination / "runkite_0.11.0_Linux_x86_64.tar.gz").write_bytes(b"corrupt")
        checker = self.acceptance_checker()
        argv = ["checker", "--base-url", "https://must-not-be-contacted.invalid", "--site-root", str(self.site),
                "--report", str(self.root / "acceptance.json")]
        with patch.object(sys, "argv", argv), patch.object(checker, "fetch", side_effect=AssertionError("unexpected network")):
            with self.assertRaisesRegex(ValueError, "differs"):
                checker.main()


if __name__ == "__main__":
    unittest.main()
