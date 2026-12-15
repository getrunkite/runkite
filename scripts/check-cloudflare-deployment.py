#!/usr/bin/env python3
"""Verify a public static deployment and every supported release download.

Only the supplied origin is contacted. Canonical website links are remapped
for staging checks. External dependency URLs are reported, never fetched.
"""

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from email.message import Message
import hashlib
import importlib.util
import json
from pathlib import Path
import re
import sys
import threading
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote, unquote, urldefrag, urljoin, urlsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener


CONTROL_FILES = {"_headers", "_redirects", "_worker.js", "CNAME", ".deploy-stamp"}
CANONICAL_HOSTS = {"getrunkite.com", "www.getrunkite.com"}


def digest(data):
    return hashlib.sha256(data).hexdigest()


def origin(url):
    parsed = urlsplit(url)
    return parsed.scheme.lower(), parsed.hostname, parsed.port


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, request, response, code, message, headers, newurl):
        return None


class RateLimit:
    def __init__(self):
        self.lock, self.next_start = threading.Lock(), 0.0

    def wait(self):
        with self.lock:
            delay = max(0.0, self.next_start - time.monotonic())
            if delay:
                time.sleep(delay)
            self.next_start = time.monotonic() + 0.1


def fetch(task, allowed_origin, limiter):
    result = {"path": urlsplit(task["url"]).path, "kind": task["kind"], "errors": []}
    if "version" in task:
        result["version"] = task["version"]
    opener, current, redirects = build_opener(NoRedirect()), task["url"], []
    expected = task.get("file")
    max_bytes = expected.stat().st_size + 1 if expected else 2 * 1024 * 1024
    try:
        for _ in range(6):
            if origin(current) != allowed_origin:
                raise ValueError("request would leave the allowed origin")
            limiter.wait()
            request = Request(current, headers={"User-Agent": "Runkite-Cloudflare-acceptance/1.0", "Accept-Encoding": "identity"})
            try:
                response = opener.open(request, timeout=30)
            except HTTPError as exc:
                response = exc
            with response:
                status = response.code
                if status in (301, 302, 303, 307, 308):
                    location = response.headers.get("Location")
                    if not location:
                        raise ValueError("redirect has no Location")
                    target = urldefrag(urljoin(current, location))[0]
                    if origin(target) != allowed_origin:
                        raise ValueError("redirect would leave allowed origin")
                    redirects.append(urlsplit(target).path)
                    current = target
                    continue
                result.update(status=status, content_type=response.headers.get_content_type())
                total, hasher, prefix = 0, hashlib.sha256(), bytearray()
                while True:
                    chunk = response.read(min(1024 * 1024, max_bytes - total + 1))
                    if not chunk:
                        break
                    total += len(chunk)
                    if total > max_bytes:
                        raise ValueError("response exceeds expected maximum size")
                    hasher.update(chunk)
                    if len(prefix) < 2048:
                        prefix.extend(chunk[:2048 - len(prefix)])
                result.update(bytes=total, sha256=hasher.hexdigest())
                expected_status = 404 if task["kind"] == "negative" else 200
                if status != expected_status:
                    result["errors"].append("expected HTTP %s, got %s" % (expected_status, status))
                if expected:
                    if total != expected.stat().st_size or result["sha256"] != task["sha256"]:
                        result["errors"].append("response bytes differ from verified local file")
                    types = {".html": {"text/html"}, ".css": {"text/css"}, ".js": {"text/javascript", "application/javascript"}, ".json": {"application/json"}, ".svg": {"image/svg+xml"}, ".png": {"image/png"}, ".jpg": {"image/jpeg"}, ".gif": {"image/gif"}}
                    if expected.suffix in types and result["content_type"] not in types[expected.suffix]:
                        result["errors"].append("unexpected Content-Type")
                    if task["kind"] == "archive":
                        if result["content_type"] not in {"application/gzip", "application/x-gzip", "application/octet-stream"} or not prefix.startswith(b"\x1f\x8b"):
                            result["errors"].append("response is not a gzip download")
                        message = Message()
                        message["Content-Disposition"] = response.headers.get("Content-Disposition", "")
                        result["content_disposition"] = str(message["Content-Disposition"])
                        if message.get_content_disposition() != "attachment" or message.get_filename() != expected.name:
                            result["errors"].append("attachment filename missing or incorrect")
                    if task["kind"] in {"archive", "release"} and "immutable" not in response.headers.get("Cache-Control", ""):
                        result["errors"].append("versioned release file lacks immutable cache policy")
                break
        else:
            raise ValueError("too many redirects")
    except (URLError, OSError, ValueError) as exc:
        result["errors"].append(str(exc))
    if redirects:
        result["redirects"] = redirects
    result["passed"] = not result["errors"]
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--base-url", required=True)
    parser.add_argument("--site-root", required=True, type=Path)
    parser.add_argument("--report", required=True, type=Path)
    args = parser.parse_args()
    parsed = urlsplit(args.base_url)
    if parsed.scheme not in {"http", "https"} or not parsed.hostname or parsed.username or parsed.password or parsed.path not in {"", "/"} or parsed.query or parsed.fragment:
        parser.error("base URL must be a single HTTP(S) origin without credentials")
    base, site = args.base_url.rstrip("/"), args.site_root.resolve()
    spec = importlib.util.spec_from_file_location("doc_links", Path(__file__).with_name("check-doc-links.py"))
    doc_links = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(doc_links)
    local = doc_links.check(site)
    report = {"checked_at": datetime.now(timezone.utc).isoformat(), "base_url": base, "scope": "Static HTTP delivery, exact bytes, documentation links and fragments, all eight complete archive downloads across v0.10.0 and v0.11.0, and negative routes. Browser and external dependencies are separate checks.", "local_check": local, "errors": list(local["errors"]), "remapped_canonical_references": 0, "external_dependencies": {}}
    tasks, hashes, references = {}, {}, []
    for file in sorted(site.rglob("*")):
        if not file.is_file() or file.name in CONTROL_FILES or any(p.startswith(".") for p in file.relative_to(site).parts):
            continue
        relative = file.relative_to(site).as_posix()
        if file.is_symlink():
            report["errors"].append("symbolic link: " + relative)
            continue
        data = file.read_bytes()
        hashes[file] = digest(data)
        url = base + "/" + quote(relative, safe="/")
        tasks[url] = {"url": url, "file": file, "sha256": hashes[file], "kind": "asset"}
        if file.suffix == ".html":
            references.extend((file, raw) for _, raw, _ in doc_links.Page(data.decode("utf-8")).refs)
        elif file.suffix == ".css":
            text = re.sub(r"/\*.*?\*/", "", data.decode("utf-8"), flags=re.S)
            references.extend((file, m.group(2)) for m in re.finditer(r"url\(\s*(['\"]?)(.*?)\1\s*\)", text))
        elif file.suffix == ".json":
            json.loads(data)
    release_spec = importlib.util.spec_from_file_location("release_mirror", Path(__file__).with_name("prepare-release-mirror.py"))
    release = importlib.util.module_from_spec(release_spec)
    release_spec.loader.exec_module(release)
    # Explicit checks also run under python -O. Validate before HTTP work.
    release.prepare_versions(site, release.RELEASES,
                             {version: release.destination_for(site, version) for version in release.RELEASES},
                             check_only=True)
    report["release_versions"] = list(release.RELEASES)
    for version in release.RELEASES:
        manifest = release.load_manifest(site, version)
        archives = 0
        for entry in manifest["files"]:
            name = entry["name"]
            file = release.destination_for(site, version) / name
            if entry["digest"] != "sha256:" + hashes[file] or entry["size"] != file.stat().st_size:
                raise ValueError("release file changed during validation: " + name)
            task = tasks[base + "/downloads/v" + version + "/" + name]
            task["version"] = version
            task["kind"] = "archive" if name.endswith(".tar.gz") else "release"
            archives += task["kind"] == "archive"
        if archives != 4:
            raise ValueError("expected four original release archives for " + version)
    for source, raw in references:
        link = urlsplit(urljoin(base + "/" + source.relative_to(site).as_posix(), raw))
        if link.scheme not in {"http", "https"}:
            continue
        if origin(link.geturl()) != origin(base):
            if link.hostname in CANONICAL_HOSTS:
                report["remapped_canonical_references"] += 1
            else:
                report["external_dependencies"][link.hostname] = report["external_dependencies"].get(link.hostname, 0) + 1
                continue
        target = (site / unquote(link.path).lstrip("/")).resolve()
        if not target.is_relative_to(site):
            continue
        if target.is_dir():
            target /= "index.html"
        if target not in hashes:
            continue
        url = base + (link.path or "/") + ("?" + link.query if link.query else "")
        tasks.setdefault(url, {"url": url, "file": target, "sha256": hashes[target], "kind": "reference"})
    for path in ("/__runkite_acceptance_missing_6c36a726", "/archive/", "/healthz", "/downloads/v0.10.0/missing-file.tar.gz", "/downloads/v0.11.0/", "/downloads/v0.11.0/missing-file.tar.gz", "/downloads/v0.99.0/runkite_0.99.0_Linux_x86_64.tar.gz"):
        tasks[base + path] = {"url": base + path, "kind": "negative"}
    if len(tasks) > 3000:
        raise ValueError("HTTP check budget exceeded")
    limiter = RateLimit()
    with ThreadPoolExecutor(max_workers=6) as pool:
        checks = list(pool.map(lambda task: fetch(task, origin(base), limiter), tasks.values()))
    report["checks"] = checks
    report["summary"] = {"http_checks": len(checks), "failed_http_checks": sum(not c["passed"] for c in checks), "local_errors": len(report["errors"]), "complete_archives": sum(c["kind"] == "archive" and c["passed"] for c in checks), "complete_archives_by_version": {version: sum(c["kind"] == "archive" and c.get("version") == version and c["passed"] for c in checks) for version in release.RELEASES}, "canonical_references_remapped": report["remapped_canonical_references"], "external_hosts_not_tested": sorted(report["external_dependencies"])}
    report["passed"] = not report["errors"] and all(c["passed"] for c in checks)
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"passed": report["passed"], "report": str(args.report), **report["summary"]}, indent=2))
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
