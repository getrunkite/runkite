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

EXPECTED_VERSIONS = ("0.10.0", "0.11.0", "0.11.1", "0.12.0", "0.12.1", "0.12.2")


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

    def second_release(self, version="0.11.0", asset_id_base=1000):
        destination = self.site / "downloads" / ("v" + version)
        destination.mkdir()
        source = self.root / ("originals-v" + version.replace(".", ""))
        source.mkdir()
        data = {name: (json.dumps({"example": name}).encode() if name.endswith(".json")
                       else ("published v" + version + " " + name).encode()) for name in mirror.names_for(version)}
        data["checksums.txt"] = "".join(
            hashlib.sha256(data[name]).hexdigest() + "  " + name + "\n"
            for name in sorted(mirror.archives_for(version))
        ).encode()
        manifest = {"version": version, "source_commit": mirror.RELEASES[version],
                    "original_release": "https://github.com/getrunkite/runkite/releases/tag/v" + version,
                    "files": [{"name": name, "asset_id": index + asset_id_base, "size": len(body),
                               "digest": "sha256:" + hashlib.sha256(body).hexdigest()}
                              for index, (name, body) in enumerate(sorted(data.items()))]}
        (destination / "manifest.json").write_text(json.dumps(manifest))
        for name, body in data.items():
            (source / name).write_bytes(body)
        return destination, source, data, manifest

    def release_sources(self):
        sources = {"0.10.0": self.source}
        for index, version in enumerate(EXPECTED_VERSIONS[1:], start=1):
            _, sources[version], _, _ = self.second_release(version, index * 1000)
        return sources

    def test_all_release_payloads_have_immutable_headers_and_stay_out_of_git(self):
        self.assertEqual(tuple(mirror.RELEASES), EXPECTED_VERSIONS)
        root = Path(__file__).resolve().parents[1]
        ignored = (root / ".gitignore").read_text().splitlines()
        headers = (root / "site/_headers").read_text().strip().split("\n\n")
        rules = {block.splitlines()[0]: block.splitlines()[1:] for block in headers}
        for version in EXPECTED_VERSIONS:
            directory = f"/downloads/v{version}/"
            self.assertNotIn("/site" + directory + "manifest.json", ignored)
            for name in mirror.names_for(version):
                with self.subTest(version=version, name=name):
                    self.assertIn("/site" + directory + name, ignored)
                    rule = rules[directory + name]
                    self.assertIn("  Cache-Control: public, max-age=31536000, immutable", rule)
                    if name.endswith(".tar.gz"):
                        self.assertIn("  Content-Type: application/gzip", rule)
                        self.assertIn(f'  Content-Disposition: attachment; filename="{name}"', rule)

    def test_versions_coexist_and_preserve_existing_bytes_and_inodes(self):
        sources = self.release_sources()
        previous = EXPECTED_VERSIONS[:-1]
        mirror.prepare_versions(self.site, previous, {v: sources[v] for v in previous})
        inodes = {file: file.stat().st_ino for v in previous
                  for file in mirror.destination_for(self.site, v).iterdir()}
        latest = EXPECTED_VERSIONS[-1]
        with patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected network")):
            results = mirror.prepare_versions(self.site, mirror.RELEASES, {latest: sources[latest]})
            mirror.prepare_versions(self.site, mirror.RELEASES)
        self.assertEqual([(item["version"], item["verified_files"]) for item in results],
                         [(version, 8) for version in EXPECTED_VERSIONS])
        for version, source in sources.items():
            destination = mirror.destination_for(self.site, version)
            for file in source.iterdir():
                self.assertEqual((destination / file.name).read_bytes(), file.read_bytes())
        for file, inode in inodes.items():
            self.assertEqual(file.stat().st_ino, inode)

    def test_final_new_input_prevents_publication_of_any_release(self):
        sources = self.release_sources()
        latest = EXPECTED_VERSIONS[-1]
        manifest = mirror.load_manifest(self.site, latest)
        (sources[latest] / manifest["files"][-1]["name"]).write_bytes(b"invalid new release")
        with self.assertRaisesRegex(ValueError, "differs"):
            mirror.prepare_versions(self.site, mirror.RELEASES, sources)
        for version in EXPECTED_VERSIONS:
            release = mirror.destination_for(self.site, version)
            self.assertEqual({path.name for path in release.iterdir()}, {"manifest.json"})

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
        mirror.prepare_versions(self.site, mirror.RELEASES, self.release_sources())
        checker = self.acceptance_checker()
        report = self.root / "acceptance.json"
        tasks = []

        def checked(task, allowed_origin, limiter):
            tasks.append(task)
            return {"kind": task["kind"], "version": task.get("version"), "passed": True, "errors": [],
                    "client_profile": checker.request_client(task["url"], task["mount"],
                                                            task.get("preview_content_only", False))}

        argv = ["checker", "--base-url", "https://preview.invalid", "--site-root", str(self.site), "--report", str(report)]
        with patch.object(sys, "argv", argv), patch.object(checker, "fetch", side_effect=checked), redirect_stdout(io.StringIO()):
            self.assertEqual(checker.main(), 0)
        result = json.loads(report.read_text())
        self.assertEqual(result["summary"]["complete_archives"], 4 * len(EXPECTED_VERSIONS))
        self.assertEqual(result["summary"]["complete_archives_by_version"],
                         {version: 4 for version in EXPECTED_VERSIONS})
        self.assertTrue(any("/v0.99.0/" in task["url"] and task["kind"] == "negative" for task in tasks))
        negative = {checker.urlsplit(task["url"]).path for task in tasks if task["kind"] == "negative"}
        for version in EXPECTED_VERSIONS:
            directory = f"/downloads/v{version}/"
            actual = {checker.urlsplit(task["url"]).path: task["kind"] for task in tasks
                      if task.get("version") == version}
            expected = {directory + name: "archive" if name.endswith(".tar.gz") else "release"
                        for name in mirror.names_for(version)}
            self.assertEqual(actual, expected)
            if version != "0.10.0":
                self.assertIn(directory, negative)
            self.assertIn(directory + "missing-file.tar.gz", negative)

    def test_acceptance_rejects_corrupt_new_release_before_http(self):
        mirror.prepare_versions(self.site, mirror.RELEASES, self.release_sources())
        destination = mirror.destination_for(self.site, "0.12.2")
        (destination / "runkite_0.12.2_Linux_x86_64.tar.gz").write_bytes(b"corrupt")
        checker = self.acceptance_checker()
        argv = ["checker", "--base-url", "https://must-not-be-contacted.invalid", "--site-root", str(self.site),
                "--report", str(self.root / "acceptance.json")]
        with patch.object(sys, "argv", argv), patch.object(checker, "fetch", side_effect=AssertionError("unexpected network")):
            with self.assertRaisesRegex(ValueError, "differs"):
                checker.main()


class GitHubOriginalTransportTests(unittest.TestCase):
    def setUp(self):
        self.version = "0.10.0"
        self.body = b"original"
        self.manifest = {
            "version": self.version, "source_commit": mirror.RELEASES[self.version],
            "original_release": "https://github.com/getrunkite/runkite/releases/tag/v" + self.version,
            "release_id": 42,
            "files": [{"name": name, "asset_id": index + 1, "size": len(self.body),
                       "digest": "sha256:" + hashlib.sha256(self.body).hexdigest()}
                      for index, name in enumerate(sorted(mirror.names_for(self.version)))],
        }
        self.ref = {"ref": "refs/tags/v" + self.version,
                    "object": {"type": "commit", "sha": mirror.RELEASES[self.version]}}
        self.release = {
            "id": 42, "tag_name": "v" + self.version, "draft": False, "prerelease": False,
            "published_at": "2026-11-18T00:00:00Z", "html_url": self.manifest["original_release"],
            "assets": [{**entry, "id": entry["asset_id"], "state": "uploaded",
                        "url": mirror.GITHUB_API + "/releases/assets/" + str(entry["asset_id"]),
                        "browser_download_url": mirror.GITHUB_DOWNLOAD + "v" + self.version + "/" + entry["name"]}
                       for entry in self.manifest["files"]],
        }

    def metadata(self, path):
        if path == "/git/ref/tags/v" + self.version:
            return self.ref
        if path == "/releases/tags/v" + self.version:
            return self.release
        raise AssertionError("unexpected metadata path")

    def response(self, body):
        response = io.BytesIO(body)
        response.status, response.headers = 200, {"Content-Encoding": "identity"}
        return response

    def test_metadata_requires_fixed_source_release_and_every_original_asset(self):
        with patch.object(mirror, "github_json", side_effect=self.metadata):
            mirror.verify_github_release(self.manifest, self.version)
            for field, value in [("id", 43), ("tag_name", "v0.99.0"), ("draft", True),
                                 ("prerelease", True), ("published_at", None), ("html_url", "https://evil.invalid/")]:
                original = self.release[field]
                self.release[field] = value
                with self.subTest(field=field), self.assertRaises(ValueError):
                    mirror.verify_github_release(self.manifest, self.version)
                self.release[field] = original
            for field, value in [("id", True), ("id", 999), ("name", "unexpected"),
                                 ("size", True), ("size", 1), ("digest", "sha256:bad"),
                                 ("state", "new"), ("url", "https://evil.invalid/"),
                                 ("browser_download_url", "https://evil.invalid/")]:
                original = self.release["assets"][0][field]
                self.release["assets"][0][field] = value
                with self.subTest(field=field), self.assertRaises(ValueError):
                    mirror.verify_github_release(self.manifest, self.version)
                self.release["assets"][0][field] = original
            self.ref["object"]["sha"] = "a" * 40
            with self.assertRaisesRegex(ValueError, "source commit"):
                mirror.verify_github_release(self.manifest, self.version)

    def test_annotated_tags_are_verified_and_cycles_bounded(self):
        sha = "a" * 40
        self.ref["object"] = {"type": "tag", "sha": sha}

        def metadata(path):
            if path == "/git/tags/" + sha:
                return {"sha": sha, "object": {"type": "commit", "sha": mirror.RELEASES[self.version]}}
            return self.metadata(path)

        with patch.object(mirror, "github_json", side_effect=metadata):
            mirror.verify_github_release(self.manifest, self.version)
        with patch.object(mirror, "github_json", side_effect=lambda path: self.ref if "/git/ref/" in path
                          else {"sha": sha, "object": {"type": "tag", "sha": sha}}) as request:
            with self.assertRaisesRegex(ValueError, "depth"):
                mirror.verify_github_release(self.manifest, self.version)
            self.assertEqual(request.call_count, 5)

    def test_api_token_is_never_forwarded_to_asset_or_signed_cdn_request(self):
        requests = []
        url = mirror.GITHUB_DOWNLOAD + "v" + self.version + "/" + self.manifest["files"][0]["name"]
        cdn = "https://release-assets.githubusercontent.com/release.bin?signature=synthetic-canary"

        def opened(request, timeout):
            requests.append(request)
            if request.full_url.startswith(mirror.GITHUB_API):
                return self.response(b"{}")
            if request.full_url == url:
                raise mirror.urllib.error.HTTPError(url, 302, "", {"Location": cdn}, io.BytesIO())
            self.assertEqual(request.full_url, cdn)
            return self.response(self.body)

        with patch.object(mirror.os, "environ", {"GH_TOKEN": "synthetic-token"}), \
             patch.object(mirror.urllib.request, "build_opener") as factory:
            factory.return_value.open.side_effect = opened
            self.assertEqual(mirror.github_read(mirror.GITHUB_API + "/releases/tags/v0.10.0", 100, metadata=True), b"{}")
            self.assertEqual(mirror.github_read(url, len(self.body)), self.body)
        self.assertEqual(requests[0].get_header("Authorization"), "Bearer synthetic-token")
        self.assertTrue(all(r.get_header("Authorization") is None for r in requests[1:]))

    def test_metadata_redirects_and_untrusted_download_redirects_are_rejected(self):
        url = mirror.GITHUB_DOWNLOAD + "v" + self.version + "/checksums.txt"
        for target in ["http://release-assets.githubusercontent.com/a",
                       "https://evil.invalid/a?signature=synthetic-canary",
                       "https://github.com:synthetic-canary/a",
                       "https://github.com/other/repository",
                       "https://user:synthetic-canary@github.com/a",
                       "https://@github.com/a"]:
            with self.subTest(target=target), patch.object(mirror.os, "environ", {}), \
                 patch.object(mirror.urllib.request, "build_opener") as factory:
                factory.return_value.open.side_effect = mirror.urllib.error.HTTPError(
                    url, 302, "", {"Location": target}, io.BytesIO(b"synthetic-canary"))
                with self.assertRaises(ValueError) as error:
                    mirror.github_read(url, 100)
                self.assertNotIn("synthetic-canary", str(error.exception))
                self.assertEqual(factory.return_value.open.call_count, 1)
        with patch.object(mirror.os, "environ", {}), patch.object(mirror.urllib.request, "build_opener") as factory:
            factory.return_value.open.side_effect = mirror.urllib.error.HTTPError(
                mirror.GITHUB_API, 302, "", {"Location": url}, io.BytesIO())
            with self.assertRaisesRegex(ValueError, "metadata redirect"):
                mirror.github_read(mirror.GITHUB_API + "/releases/tags/v0.10.0", 100, metadata=True)

    def test_sizes_encoding_and_remote_errors_are_bounded_and_sanitized(self):
        url = mirror.GITHUB_DOWNLOAD + "v" + self.version + "/checksums.txt"
        for body, encoding in [(b"abcd", "identity"), (b"abc", "gzip")]:
            response = self.response(body)
            response.headers["Content-Encoding"] = encoding
            with patch.object(mirror.os, "environ", {}), patch.object(mirror.urllib.request, "build_opener") as factory:
                factory.return_value.open.return_value = response
                with self.assertRaises(ValueError):
                    mirror.github_read(url, 3)
        with patch.object(mirror.os, "environ", {}), patch.object(mirror.urllib.request, "build_opener") as factory:
            factory.return_value.open.side_effect = OSError("synthetic-canary")
            with self.assertRaises(ValueError) as error:
                mirror.github_read(url, 3)
            self.assertNotIn("synthetic-canary", str(error.exception))
        for body in [b'{"x":1,"x":2}', b'{"secret":"synthetic-canary"']:
            with patch.object(mirror, "github_read", return_value=body):
                with self.assertRaises(ValueError) as error:
                    mirror.github_json("/releases/tags/v0.10.0")
                self.assertNotIn("synthetic-canary", str(error.exception))

    def test_original_payload_bytes_are_required(self):
        entry = self.manifest["files"][0]
        with patch.object(mirror, "github_read", return_value=self.body):
            self.assertEqual(mirror.fetch_github_asset(entry, self.version), self.body)
        with patch.object(mirror, "github_read", return_value=b"tampered"):
            with self.assertRaises(ValueError):
                mirror.fetch_github_asset(entry, self.version)


class GitHubOriginalPreparationTests(unittest.TestCase):
    setUp = ReleaseMirrorTest.setUp
    save_manifest = ReleaseMirrorTest.save_manifest
    assert_no_downloads = ReleaseMirrorTest.assert_no_downloads
    second_release = ReleaseMirrorTest.second_release
    release_sources = ReleaseMirrorTest.release_sources

    def test_valid_local_cache_is_reused_without_any_network(self):
        mirror.prepare(self.site, self.source)
        inodes = {name: (self.destination / name).stat().st_ino for name in self.data}
        with patch.object(mirror, "verify_github_release", side_effect=AssertionError("unexpected metadata")), \
             patch.object(mirror, "fetch_github_asset", side_effect=AssertionError("unexpected download")), \
             patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected custom domain")):
            mirror.prepare_versions(self.site, ["0.10.0"], fetch_github=True)
        self.assertEqual(inodes, {name: (self.destination / name).stat().st_ino for name in self.data})

    def test_partial_cache_checks_metadata_and_fetches_only_missing_originals(self):
        cached = self.manifest["files"][0]["name"]
        (self.destination / cached).write_bytes(self.data[cached])
        inode = (self.destination / cached).stat().st_ino
        with patch.object(mirror, "verify_github_release") as metadata, \
             patch.object(mirror, "fetch_github_asset", side_effect=lambda entry, version: self.data[entry["name"]]) as fetch, \
             patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected custom domain")):
            mirror.prepare_versions(self.site, ["0.10.0"], fetch_github=True)
        metadata.assert_called_once_with(self.manifest, "0.10.0")
        self.assertEqual(fetch.call_count, 7)
        self.assertEqual(inode, (self.destination / cached).stat().st_ino)

    def test_last_release_metadata_failure_prevents_writes_to_all_versions(self):
        sources = self.release_sources()

        def fetch(entry, version):
            return (sources[version] / entry["name"]).read_bytes()

        failure = [None] * (len(EXPECTED_VERSIONS) - 1) + [ValueError("last release rejected")]
        with patch.object(mirror, "verify_github_release", side_effect=failure), \
             patch.object(mirror, "fetch_github_asset", side_effect=fetch), \
             patch.object(mirror, "fetch_asset", side_effect=AssertionError("unexpected custom domain")):
            with self.assertRaisesRegex(ValueError, "last release"):
                mirror.prepare_versions(self.site, mirror.RELEASES, fetch_github=True)
        for version in EXPECTED_VERSIONS:
            release = mirror.destination_for(self.site, version)
            self.assertEqual({p.name for p in release.iterdir()}, {"manifest.json"})

    def test_optional_release_id_must_be_valid_even_with_complete_cached_files(self):
        mirror.prepare(self.site, self.source)
        for invalid in (True, 0, -1, "42"):
            manifest = copy.deepcopy(self.manifest)
            manifest["release_id"] = invalid
            self.save_manifest(manifest)
            with self.assertRaisesRegex(ValueError, "release ID"):
                mirror.load_manifest(self.site)

    def test_github_cli_mode_is_explicit_and_does_not_change_legacy_default(self):
        argv = ["mirror", "--fetch-github", "--site-root", str(self.site)]
        with patch.object(sys, "argv", argv), patch.object(mirror, "prepare_versions", return_value=[]) as prepare, \
             redirect_stdout(io.StringIO()):
            self.assertEqual(mirror.main(), 0)
        self.assertTrue(prepare.call_args.kwargs["fetch_github"])
        with self.assertRaisesRegex(ValueError, "cannot be combined"):
            mirror.prepare_versions(self.site, ["0.10.0"], {"0.10.0": self.source}, fetch_github=True)


if __name__ == "__main__":
    unittest.main()
