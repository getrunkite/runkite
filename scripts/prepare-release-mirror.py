#!/usr/bin/env python3
"""Prepare the eight original v0.10.0 downloads against the tracked manifest."""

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
ARCHIVES = {f"runkite_{VERSION}_{system}_{arch}.tar.gz"
            for system in ("Darwin", "Linux") for arch in ("arm64", "x86_64")}
NAMES = ARCHIVES | {"checksums.txt", "openapi.json", "openapi-admin.json", "openapi-internal.json"}
MAX_SIZE = 25 * 1024 * 1024


def destination_for(site_root):
    site = Path(site_root).resolve()
    destination = site / "downloads" / ("v" + VERSION)
    for path in (site / "downloads", destination, destination / "manifest.json"):
        if path.is_symlink():
            raise ValueError("release paths must not be symbolic links: " + str(path))
    return destination


def load_manifest(site_root):
    destination = destination_for(site_root)
    manifest = json.loads((destination / "manifest.json").read_text())
    if not isinstance(manifest, dict):
        raise ValueError("release manifest must be an object")
    if (manifest.get("version") != VERSION
            or manifest.get("source_commit") != "33cf561355e3b7284e1964de4b7f763d2925233b"
            or manifest.get("original_release") != "https://github.com/getrunkite/runkite/releases/tag/v0.10.0"):
        raise ValueError("unexpected release identity")
    entries = manifest.get("files")
    if not isinstance(entries, list) or len(entries) != len(NAMES):
        raise ValueError("expected the eight original release assets")
    seen = set()
    for entry in entries:
        if not isinstance(entry, dict):
            raise ValueError("release entry must be an object")
        name = entry.get("name")
        if not isinstance(name, str) or name not in NAMES or name in seen:
            raise ValueError("unexpected or duplicate release filename")
        seen.add(name)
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


def fetch_asset(entry):
    request = urllib.request.Request(BASE_URL + entry["name"], headers={
        "User-Agent": "Runkite-release-mirror/1.0 (+https://getrunkite.com/)",
        "Accept-Encoding": "identity",
    })
    # Fixed HTTPS destination with certificate verification. A redirect is an
    # error, including a redirect to a different delivery path or protocol.
    with urllib.request.build_opener(NoRedirect()).open(request, timeout=30) as response:
        if response.status != 200 or response.headers.get("Content-Encoding", "identity") != "identity":
            raise ValueError("unexpected release response: " + entry["name"])
        return verify(response.read(entry["size"] + 1), entry)


def check_original_checksums(checked):
    expected = {name: hashlib.sha256(checked[name]).hexdigest() for name in ARCHIVES}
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


def prepare(site_root, assets_dir=None, check_only=False):
    destination = destination_for(site_root)
    manifest = load_manifest(site_root)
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
            data = fetch_asset(entry)
        checked[entry["name"]] = data
    check_original_checksums(checked)
    # Validate all inputs before publishing any file. Eight entries of at most
    # 25 MiB bound memory use independently of remote response length.
    if not check_only:
        for entry in manifest["files"]:
            publish(destination / entry["name"], checked[entry["name"]], entry)
    return {"version": VERSION, "verified_files": len(checked),
            "check_only": check_only, "destination": str(destination)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--assets-dir", type=Path, help="original published files, verified before copying")
    source.add_argument("--fetch", action="store_true", help="fetch missing files from the fixed HTTPS mirror")
    parser.add_argument("--site-root", type=Path, default=Path(__file__).resolve().parents[1] / "site")
    parser.add_argument("--check-only", action="store_true")
    args = parser.parse_args()
    try:
        print(json.dumps(prepare(args.site_root, args.assets_dir, args.check_only)))
    except (ValueError, OSError) as error:
        print("release mirror preparation failed: " + str(error), file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
