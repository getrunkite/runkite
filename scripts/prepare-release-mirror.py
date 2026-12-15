#!/usr/bin/env python3
"""Prepare original release downloads against their versioned tracked manifests."""

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import tempfile
import urllib.request

VERSION = "0.10.0"
BASE_URL = "https://getrunkite.com/downloads/v0.10.0/"
RELEASES = {
    "0.10.0": "33cf561355e3b7284e1964de4b7f763d2925233b",
    "0.11.0": "836f9b51a55a4858e38728fa5fc6388eeec073a8",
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


def validate_release(site_root, assets_dir=None, version=VERSION):
    destination = destination_for(site_root, version)
    manifest = load_manifest(site_root, version)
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
            data = fetch_asset(entry, version)
        checked[entry["name"]] = data
    check_original_checksums(checked, version)
    return destination, manifest, checked


def prepare_versions(site_root, versions, assets_dirs=None, check_only=False):
    versions = tuple(versions)
    if not versions or len(set(versions)) != len(versions) or not set(versions).issubset(RELEASES):
        raise ValueError("select distinct supported release versions")
    assets_dirs = {} if assets_dirs is None else assets_dirs
    if not set(assets_dirs).issubset(versions):
        raise ValueError("asset input supplied for an unselected release")
    # Validate every selected release before publishing any file. The explicit
    # release set and 25 MiB per asset bound retained input bytes.
    validated = [(version, *validate_release(site_root, assets_dirs.get(version), version))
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
    parser.add_argument("--version", choices=tuple(RELEASES), help="one version; required with a flat --assets-dir")
    parser.add_argument("--site-root", type=Path, default=Path(__file__).resolve().parents[1] / "site")
    parser.add_argument("--check-only", action="store_true")
    args = parser.parse_args()
    if args.assets_dir is not None and args.version is None:
        parser.error("--assets-dir requires --version to distinguish versioned checksums and OpenAPI files")
    try:
        versions = [args.version] if args.version else RELEASES
        sources = {args.version: args.assets_dir} if args.assets_dir is not None else None
        print(json.dumps(prepare_versions(args.site_root, versions, sources, args.check_only)))
    except (ValueError, OSError) as error:
        print("release mirror preparation failed: " + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
