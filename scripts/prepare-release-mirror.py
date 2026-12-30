#!/usr/bin/env python3
"""Prepare original release downloads against their versioned tracked manifests."""

import argparse
import hashlib
import http.client
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request

VERSION = "0.10.0"
BASE_URL = "https://getrunkite.com/downloads/v0.10.0/"
RELEASES = {
    "0.10.0": "33cf561355e3b7284e1964de4b7f763d2925233b",
    "0.11.0": "836f9b51a55a4858e38728fa5fc6388eeec073a8",
    "0.11.1": "d65d7a39da87a72a323bff485c5cd6478868d5ed",
    "0.12.0": "7313425f88c6c79ec6f8a3beda6efa6854937789",
    "0.12.1": "bc80df53fc9047b96b1c1f3aed3b7532e3bb9580",
    "0.12.2": "51a7cc80e39839e5e9ad6046911f02de5aa8d1da",
}
MAX_SIZE = 25 * 1024 * 1024


def archives_for(version):
    if version not in RELEASES:
        raise ValueError("unsupported release version")
    return {f"runkite_{version}_{system}_{arch}.tar.gz"
            for system in ("Darwin", "Linux") for arch in ("arm64", "x86_64")}


def names_for(version):
    return archives_for(version) | {"checksums.txt", "openapi.json", "openapi-admin.json", "openapi-internal.json"}


# Preserve the original single-version Python calls. CLI fetches cover all releases.
ARCHIVES = archives_for(VERSION)
NAMES = names_for(VERSION)


def destination_for(site_root, version=VERSION):
    archives_for(version)
    site = Path(site_root).resolve()
    destination = site / "downloads" / ("v" + version)
    for path in (site / "downloads", destination, destination / "manifest.json"):
        if path.is_symlink():
            raise ValueError("release paths must not be symbolic links: " + str(path))
    return destination


def load_manifest(site_root, version=VERSION):
    destination = destination_for(site_root, version)
    manifest = json.loads((destination / "manifest.json").read_text())
    if not isinstance(manifest, dict):
        raise ValueError("release manifest must be an object")
    if (manifest.get("version") != version
            or manifest.get("source_commit") != RELEASES[version]
            or manifest.get("original_release") != "https://github.com/getrunkite/runkite/releases/tag/v" + version):
        raise ValueError("unexpected release identity")
    entries = manifest.get("files")
    if "release_id" in manifest and (type(manifest["release_id"]) is not int or manifest["release_id"] <= 0):
        raise ValueError("invalid original release ID")
    if not isinstance(entries, list) or len(entries) != len(names_for(version)):
        raise ValueError("expected the eight original release assets")
    seen, asset_ids = set(), set()
    for entry in entries:
        if not isinstance(entry, dict):
            raise ValueError("release entry must be an object")
        name = entry.get("name")
        if not isinstance(name, str) or name not in names_for(version) or name in seen:
            raise ValueError("unexpected or duplicate release filename")
        seen.add(name)
        asset_id = entry.get("asset_id")
        if type(asset_id) is not int or asset_id <= 0 or asset_id in asset_ids:
            raise ValueError("invalid or duplicate original asset ID")
        asset_ids.add(asset_id)
        size = entry.get("size")
        if type(size) is not int or not 0 < size <= MAX_SIZE:
            raise ValueError("invalid release asset size: " + name)
        if not isinstance(entry.get("digest"), str) or not re.fullmatch(r"sha256:[0-9a-f]{64}", entry["digest"]):
            raise ValueError("invalid release digest: " + name)
    return manifest


def verify(data, entry):
    if len(data) != entry["size"] or "sha256:" + hashlib.sha256(data).hexdigest() != entry["digest"]:
        raise ValueError("release asset differs from published manifest: " + entry["name"])
    return data


def read_asset(path, entry):
    if path.is_symlink() or not path.is_file():
        raise ValueError("release asset must be a regular file: " + str(path))
    with path.open("rb") as stream:
        return verify(stream.read(entry["size"] + 1), entry)


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        raise ValueError("release mirror redirects are not accepted")


def fetch_asset(entry, version=VERSION):
    archives_for(version)
    base_url = "https://getrunkite.com/downloads/v" + version + "/"
    request = urllib.request.Request(base_url + entry["name"], headers={
        "User-Agent": "Runkite-release-mirror/1.0 (+https://getrunkite.com/)",
        "Accept-Encoding": "identity",
    })
    # Fixed HTTPS destination with certificate verification. A redirect is an
    # error, including a redirect to a different delivery path or protocol.
    with urllib.request.build_opener(NoRedirect()).open(request, timeout=30) as response:
        if response.status != 200 or response.headers.get("Content-Encoding", "identity") != "identity":
            raise ValueError("unexpected release response: " + entry["name"])
        return verify(response.read(entry["size"] + 1), entry)


GITHUB_REPOSITORY = "getrunkite/runkite"
GITHUB_API = "https://api.github.com/repos/" + GITHUB_REPOSITORY
GITHUB_DOWNLOAD = "https://github.com/" + GITHUB_REPOSITORY + "/releases/download/"
MAX_METADATA = 1024 * 1024


class StopGitHubRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, request, response, code, message, headers, target):
        return None


def github_read(url, limit, *, metadata=False):
    """Bounded fixed-origin reads. Never forward API credentials to downloads."""
    try:
        initial_path = urllib.parse.urlsplit(url).path
    except ValueError:
        raise ValueError("GitHub destination rejected") from None
    opener = urllib.request.build_opener(StopGitHubRedirect())
    for _ in range(5):
        try:
            try:
                parsed = urllib.parse.urlsplit(url)
                port = parsed.port
            except ValueError:
                raise ValueError("GitHub destination rejected") from None
            allowed = (url.isascii() and len(url) <= 16384
                       and all(32 < ord(char) < 127 for char in url)
                       and parsed.scheme == "https" and port in (None, 443)
                       and parsed.username is None and parsed.password is None and not parsed.fragment)
            if metadata:
                allowed = (allowed and parsed.hostname == "api.github.com"
                           and parsed.path.startswith("/repos/" + GITHUB_REPOSITORY + "/")
                           and not parsed.query)
            else:
                allowed = (allowed and parsed.hostname in {"github.com", "release-assets.githubusercontent.com"}
                           and (parsed.hostname != "github.com"
                                or (parsed.path == initial_path and not parsed.query)))
            if not allowed:
                raise ValueError("GitHub destination rejected")
            headers = {"Accept": "application/vnd.github+json" if metadata else "application/octet-stream",
                       "Accept-Encoding": "identity", "User-Agent": "Runkite-original-release/1.0"}
            token = os.environ.get("GH_TOKEN") if metadata else None
            if token:
                if len(token) > 8192 or not all(32 < ord(char) < 127 for char in token):
                    raise ValueError("GitHub API credential format rejected")
                headers["Authorization"] = "Bearer " + token
            request = urllib.request.Request(url, headers=headers)
            try:
                response = opener.open(request, timeout=30)
            except urllib.error.HTTPError as error:
                response = error
            with response:
                status = response.status
                if status in (301, 302, 303, 307, 308):
                    if metadata:
                        raise ValueError("GitHub metadata redirect rejected")
                    location = response.headers.get("Location")
                    if not location:
                        raise ValueError("GitHub download redirect rejected")
                    url = urllib.parse.urljoin(url, location)
                    continue
                if status != 200:
                    raise ValueError("GitHub returned HTTP " + str(status))
                if response.headers.get("Content-Encoding", "identity") != "identity":
                    raise ValueError("GitHub response encoding rejected")
                data = response.read(limit + 1)
                if len(data) > limit:
                    raise ValueError("GitHub response exceeds size bound")
                return data
        except (OSError, urllib.error.URLError, http.client.HTTPException):
            raise ValueError("GitHub release request failed") from None
    raise ValueError("GitHub redirect limit exceeded")


def github_json(path):
    try:
        def unique(pairs):
            result = {}
            for key, value in pairs:
                if key in result:
                    raise ValueError("duplicate field")
                result[key] = value
            return result
        result = json.loads(github_read(GITHUB_API + path, MAX_METADATA, metadata=True),
                            object_pairs_hook=unique)
        if not isinstance(result, dict):
            raise ValueError("object required")
        return result
    except (ValueError, UnicodeError):
        raise ValueError("GitHub release metadata rejected") from None


def verify_github_release(manifest, version):
    """Bind the original public asset set and peel its tag to the pinned source."""
    reference = github_json("/git/ref/tags/v" + version)
    if reference.get("ref") != "refs/tags/v" + version:
        raise ValueError("GitHub tag reference differs")
    target = reference.get("object")
    for depth in range(5):
        if (not isinstance(target, dict) or not isinstance(target.get("sha"), str)
                or not re.fullmatch(r"[0-9a-f]{40}", target["sha"])):
            raise ValueError("GitHub tag target rejected")
        if target.get("type") == "commit":
            if target["sha"] != RELEASES[version]:
                raise ValueError("GitHub source commit differs")
            break
        if target.get("type") != "tag" or depth == 4:
            raise ValueError("GitHub annotated tag depth rejected")
        tag = github_json("/git/tags/" + target["sha"])
        if tag.get("sha") != target["sha"]:
            raise ValueError("GitHub annotated tag differs")
        target = tag.get("object")
    release = github_json("/releases/tags/v" + version)
    if (release.get("tag_name") != "v" + version or release.get("draft") is not False
            or release.get("prerelease") is not False
            or release.get("html_url") != manifest["original_release"]
            or type(release.get("id")) is not int or release["id"] <= 0
            or not isinstance(release.get("published_at"), str) or not release["published_at"]
            or ("release_id" in manifest and
                (type(manifest["release_id"]) is not int or manifest["release_id"] != release["id"]))):
        raise ValueError("GitHub release identity differs")
    assets = release.get("assets")
    if not isinstance(assets, list) or len(assets) != len(names_for(version)):
        raise ValueError("GitHub asset set differs")
    by_name, ids = {}, set()
    for asset in assets:
        if (not isinstance(asset, dict) or not isinstance(asset.get("name"), str)
                or asset["name"] in by_name or type(asset.get("id")) is not int
                or asset["id"] in ids):
            raise ValueError("GitHub duplicate or invalid asset")
        by_name[asset["name"]] = asset
        ids.add(asset["id"])
    if set(by_name) != names_for(version):
        raise ValueError("GitHub asset names differ")
    for entry in manifest["files"]:
        asset = by_name[entry["name"]]
        if (asset["id"] != entry["asset_id"] or type(asset.get("size")) is not int
                or asset["size"] != entry["size"] or asset.get("digest") != entry["digest"]
                or asset.get("state") != "uploaded"
                or asset.get("url") != GITHUB_API + "/releases/assets/" + str(entry["asset_id"])
                or asset.get("browser_download_url") != GITHUB_DOWNLOAD + "v" + version + "/" + entry["name"]):
            raise ValueError("GitHub original asset differs from tracked manifest")


def fetch_github_asset(entry, version):
    archives_for(version)
    if entry.get("name") not in names_for(version) or type(entry.get("size")) is not int or not 0 < entry["size"] <= MAX_SIZE:
        raise ValueError("GitHub asset input rejected")
    return verify(github_read(GITHUB_DOWNLOAD + "v" + version + "/" + entry["name"], entry["size"]), entry)


def check_original_checksums(checked, version=VERSION):
    expected = {name: hashlib.sha256(checked[name]).hexdigest() for name in archives_for(version)}
    actual = {}
    for line in checked["checksums.txt"].decode("ascii").splitlines():
        parts = line.split()
        if len(parts) != 2 or parts[1] in actual:
            raise ValueError("invalid original checksum file")
        actual[parts[1]] = parts[0]
    if actual != expected:
        raise ValueError("archive digests do not match the original checksum file")


def publish(path, data, entry):
    if path.is_symlink():
        raise ValueError("release destination must not be a symbolic link")
    if path.exists():
        read_asset(path, entry)
        return
    # Expose verified bytes atomically without replacing an immutable file.
    # Never reopen a source file after validation to copy potentially new bytes.
    fd, temporary = tempfile.mkstemp(prefix=".release-", dir=path.parent)
    try:
        with os.fdopen(fd, "wb") as stream:
            stream.write(data)
            stream.flush()
            os.fsync(stream.fileno())
            os.fchmod(stream.fileno(), 0o644)
        try:
            os.link(temporary, path)
        except FileExistsError:
            read_asset(path, entry)
    finally:
        os.unlink(temporary)


def validate_release(site_root, assets_dir=None, version=VERSION, *, fetch_github=False):
    destination = destination_for(site_root, version)
    manifest = load_manifest(site_root, version)
    if fetch_github and assets_dir is None:
        missing = False
        for entry in manifest["files"]:
            target = destination / entry["name"]
            if target.is_symlink() or target.exists():
                read_asset(target, entry)
            else:
                missing = True
        if missing:
            verify_github_release(manifest, version)
    checked = {}
    for entry in manifest["files"]:
        target = destination / entry["name"]
        # Refuse a damaged immutable file before writing. Fetch mode reuses
        # valid local files without contacting the network.
        if target.is_symlink() or target.exists():
            read_asset(target, entry)
        if assets_dir is not None:
            data = read_asset(Path(assets_dir).resolve() / entry["name"], entry)
        elif target.exists():
            data = read_asset(target, entry)
        else:
            data = fetch_github_asset(entry, version) if fetch_github else fetch_asset(entry, version)
        checked[entry["name"]] = data
    check_original_checksums(checked, version)
    return destination, manifest, checked


def prepare_versions(site_root, versions, assets_dirs=None, check_only=False, *, fetch_github=False):
    versions = tuple(versions)
    if not versions or len(set(versions)) != len(versions) or not set(versions).issubset(RELEASES):
        raise ValueError("select distinct supported release versions")
    assets_dirs = {} if assets_dirs is None else assets_dirs
    if not set(assets_dirs).issubset(versions):
        raise ValueError("asset input supplied for an unselected release")
    if fetch_github and any(path is not None for path in assets_dirs.values()):
        raise ValueError("GitHub fetch cannot be combined with offline asset directories")
    # Validate every selected release before publishing any file. The explicit
    # release set and 25 MiB per asset bound retained input bytes.
    validated = [(version, *validate_release(site_root, assets_dirs.get(version), version,
                                            fetch_github=fetch_github))
                 for version in versions]
    if not check_only:
        for _, destination, manifest, checked in validated:
            for entry in manifest["files"]:
                publish(destination / entry["name"], checked[entry["name"]], entry)
    return [{"version": version, "verified_files": len(checked),
             "check_only": check_only, "destination": str(destination)}
            for version, destination, _, checked in validated]


def prepare(site_root, assets_dir=None, check_only=False, version=VERSION):
    return prepare_versions(site_root, [version], {version: assets_dir}, check_only)[0]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--assets-dir", type=Path, help="original published files, verified before copying")
    source.add_argument("--fetch", action="store_true", help="fetch missing files from the fixed HTTPS mirror")
    source.add_argument("--fetch-github", action="store_true",
                        help="fetch missing original files independently from the fixed GitHub repository")
    parser.add_argument("--version", choices=tuple(RELEASES), help="one version; required with a flat --assets-dir")
    parser.add_argument("--site-root", type=Path, default=Path(__file__).resolve().parents[1] / "site")
    parser.add_argument("--check-only", action="store_true")
    args = parser.parse_args()
    if args.assets_dir is not None and args.version is None:
        parser.error("--assets-dir requires --version to distinguish versioned checksums and OpenAPI files")
    try:
        versions = [args.version] if args.version else RELEASES
        sources = {args.version: args.assets_dir} if args.assets_dir is not None else None
        print(json.dumps(prepare_versions(args.site_root, versions, sources, args.check_only,
                                          fetch_github=args.fetch_github)))
    except (ValueError, OSError) as error:
        print("release mirror preparation failed: " + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
