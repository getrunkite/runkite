#!/usr/bin/env python3
"""Verify a public static deployment and every supported release download.

Only the supplied origin and mount are contacted. Cloudflare staging remaps
canonical website links. Pages rejects those dependencies instead. External
URLs are reported, never fetched. Browser navigation and file saves need their
own checks; static literal inspection does not execute arbitrary JavaScript.
"""

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from email.message import Message
from html.parser import HTMLParser
import hashlib
import importlib.util
import json
from pathlib import Path
import platform
import re
import sys
import threading
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote, unquote, urldefrag, urljoin, urlsplit
from urllib.request import HTTPRedirectHandler, OpenerDirector, Request, build_opener


CONTROL_FILES = {"_headers", "_redirects", "_worker.js", "CNAME", ".deploy-stamp"}
CANONICAL_HOSTS = {"getrunkite.com", "www.getrunkite.com"}

NAMED_USER_AGENT = "Runkite-Cloudflare-acceptance/1.0"
DEFAULT_USER_AGENT = next(value for name, value in OpenerDirector().addheaders
                          if name.lower() == "user-agent")


def request_client(url, mount="/", preview_content_only=False):
    """Select once per logical request, before following any redirects."""
    root = mount.rstrip("/") + "/downloads"
    path = urlsplit(url).path
    if preview_content_only:
        return "runkite-acceptance"
    return "python-urllib-default" if path == root or path.startswith(root + "/") else "runkite-acceptance"


def digest(data):
    return hashlib.sha256(data).hexdigest()


def origin(url):
    parsed = urlsplit(url)
    return parsed.scheme.lower(), parsed.hostname, parsed.port


def deployment_base(url, profile, preview_content_only=False):
    parsed = urlsplit(url)
    if (parsed.scheme not in {"http", "https"} or not parsed.hostname
            or parsed.username is not None or parsed.password is not None or parsed.query or parsed.fragment):
        raise ValueError("base URL must be an HTTP(S) URL without credentials, query or fragment")
    path = parsed.path or "/"
    if (unquote(path) != path or "\\" in path or "//" in path
            or any(part in {".", ".."} for part in path.split("/"))):
        raise ValueError("base URL has an unsafe mount path")
    if profile == "cloudflare" and path != "/":
        raise ValueError("Cloudflare base URL must be a single origin")
    if profile == "pages" and parsed.hostname in CANONICAL_HOSTS:
        raise ValueError("Pages base URL must be independent of the custom domain")
    if profile not in {"cloudflare", "pages"}:
        raise ValueError("unsupported hosting profile")
    if preview_content_only and (profile != "cloudflare" or parsed.scheme != "https"
                                 or not parsed.hostname.endswith(".workers.dev")):
        raise ValueError("preview-content-only requires an HTTPS workers.dev Cloudflare preview")
    mount = path.rstrip("/") + "/"
    return url.rstrip("/"), mount


def confined(url, allowed_origin, mount="/"):
    parsed = urlsplit(url)
    path = unquote(parsed.path or "/")
    if (origin(url) != allowed_origin or parsed.username is not None or parsed.password is not None
            or "\\" in path or unquote(path) != path
            or any(part in {".", ".."} for part in path.split("/"))):
        return False
    return mount == "/" or path == mount.rstrip("/") or path.startswith(mount)


def site_url(base, relative=""):
    return base + "/" + quote(relative, safe="/")


def css_references(text):
    text = re.sub(r"/\*.*?\*/", "", text, flags=re.S)
    refs = [m.group(2) for m in re.finditer(r"url\(\s*(['\"]?)(.*?)\1\s*\)", text)]
    refs.extend(m.group(2) for m in re.finditer(r"@import\s+(['\"])(.*?)\1", text))
    return refs


def script_references(text):
    # Literal inspection does not execute JavaScript or prove constructed URLs.
    refs = re.findall(r"https?://(?:www\.)?getrunkite\.com(?:[/:?#][^\s'\"\x60<>)]*)?", text, flags=re.I)
    patterns = (
        r"(?:location(?:\.href)?\s*=|location\.(?:assign|replace)\s*\(|fetch\s*\(|importScripts\s*\()\s*(['\"\x60])([^'\"\x60\s]+)\1",
        r"setAttribute\s*\(\s*['\"](?:href|src|poster|data)['\"]\s*,\s*(['\"\x60])([^'\"\x60\s]+)\1",
    )
    for pattern in patterns:
        refs.extend(match.group(2) for match in re.finditer(pattern, text))
    return refs


def srcset_references(value):
    offset = 0
    while offset < len(value):
        while offset < len(value) and (value[offset].isspace() or value[offset] == ","):
            offset += 1
        start = offset
        while offset < len(value) and not value[offset].isspace():
            offset += 1
        raw = value[start:offset]
        if raw:
            yield raw.rstrip(",")
        if raw.endswith(","):
            continue
        while offset < len(value) and value[offset] != ",":
            offset += 1


class PagesReferences(HTMLParser):
    """Inspect browser navigation and runtime assets without remapping domains."""

    def __init__(self, text):
        super().__init__()
        self.refs, self.metadata, self.active = [], [], None
        self.feed(text)

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        relations = set(attrs.get("rel", "").lower().split())
        if tag in {"script", "style"}:
            self.active = tag
        if tag == "base" and attrs.get("href"):
            self.refs.append((attrs["href"], "base"))
        elif tag == "link" and relations and relations <= {"canonical", "alternate"}:
            if attrs.get("href"):
                self.metadata.append(attrs["href"])
        elif attrs.get("href"):
            self.refs.append((attrs["href"], "navigation" if tag in {"a", "area"} else "asset"))
            if attrs["href"].lower().startswith("javascript:"):
                self.refs.extend((raw, "script") for raw in script_references(attrs["href"]))
        for key in ("src", "poster", "data", "action"):
            if attrs.get(key):
                self.refs.append((attrs[key], "asset" if key != "action" else "navigation"))
        if attrs.get("srcset"):
            self.refs.extend((raw, "asset") for raw in srcset_references(attrs["srcset"]))
        if tag == "meta":
            if attrs.get("http-equiv", "").lower() == "refresh":
                match = re.search(r"url\s*=\s*['\"]?(.*?)['\"]?\s*$", attrs.get("content", ""), re.I)
                if match:
                    self.refs.append((match.group(1), "refresh"))
            elif attrs.get("content") and (attrs.get("property", "") or attrs.get("name", "")).lower().startswith(("og:", "twitter:")):
                self.metadata.append(attrs["content"])
        if attrs.get("style"):
            self.refs.extend((raw, "asset") for raw in css_references(attrs["style"]))
        for key, value in attributes:
            if value and key.lower().startswith("on"):
                self.refs.extend((raw, "script") for raw in script_references(value))

    def handle_endtag(self, tag):
        if tag == self.active:
            self.active = None

    def handle_data(self, data):
        if self.active == "script":
            self.refs.extend((raw, "script") for raw in script_references(data))
        elif self.active == "style":
            self.refs.extend((raw, "asset") for raw in css_references(data))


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
    profile, mount = task.get("profile", "cloudflare"), task.get("mount", "/")
    client = request_client(current, mount, task.get("preview_content_only", False))
    headers = {"Accept-Encoding": "identity"}
    if client == "runkite-acceptance":
        headers["User-Agent"] = NAMED_USER_AGENT
    # Omitting User-Agent exercises urllib's actual default on download URLs.
    # Keep that identity across redirects; a 403 never selects another client.
    result.update(client_profile=client, python_version=platform.python_version(),
                  user_agent=DEFAULT_USER_AGENT if client == "python-urllib-default" else NAMED_USER_AGENT,
                  request_hops=[])
    max_bytes = expected.stat().st_size + 1 if expected else 2 * 1024 * 1024
    try:
        for _ in range(6):
            if not confined(current, allowed_origin, mount):
                raise ValueError("request would leave the allowed origin or mount")
            limiter.wait()
            request = Request(current, headers=headers)
            try:
                response = opener.open(request, timeout=30)
            except HTTPError as exc:
                response = exc
            with response:
                status = response.code
                result["request_hops"].append({"path": urlsplit(current).path, "status": status,
                                               "client_profile": client})
                if status in (301, 302, 303, 307, 308):
                    location = response.headers.get("Location")
                    if not location:
                        raise ValueError("redirect has no Location")
                    target = urldefrag(urljoin(current, location))[0]
                    if not confined(target, allowed_origin, mount):
                        raise ValueError("redirect would leave allowed origin or mount")
                    redirects.append(urlsplit(target).path)
                    current = target
                    continue
                result.update(status=status, content_type=response.headers.get_content_type())
                expected_status = 404 if task["kind"] == "negative" else 200
                if status != expected_status:
                    result["errors"].append("expected HTTP %s, got %s" % (expected_status, status))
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
                if expected:
                    if total != expected.stat().st_size or result["sha256"] != task["sha256"]:
                        result["errors"].append("response bytes differ from verified local file")
                    types = {".html": {"text/html"}, ".css": {"text/css"}, ".js": {"text/javascript", "application/javascript"}, ".json": {"application/json"}, ".svg": {"image/svg+xml"}, ".png": {"image/png"}, ".jpg": {"image/jpeg"}, ".gif": {"image/gif"}, ".mp4": {"video/mp4"}, ".vtt": {"text/vtt"}}
                    if expected.suffix in types and result["content_type"] not in types[expected.suffix]:
                        result["errors"].append("unexpected Content-Type")
                    if task["kind"] == "archive":
                        if result["content_type"] not in {"application/gzip", "application/x-gzip", "application/octet-stream"} or not prefix.startswith(b"\x1f\x8b"):
                            result["errors"].append("response is not a gzip download")
                        message = Message()
                        message["Content-Disposition"] = response.headers.get("Content-Disposition", "")
                        result["content_disposition"] = str(message["Content-Disposition"])
                        if (profile == "cloudflare" or result["content_disposition"]) and (message.get_content_disposition() != "attachment" or message.get_filename() != expected.name):
                            result["errors"].append("attachment filename missing or incorrect")
                    if profile == "cloudflare" and task["kind"] in {"archive", "release"} and "immutable" not in response.headers.get("Cache-Control", ""):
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
    parser.add_argument("--profile", choices=("cloudflare", "pages"), default="cloudflare")
    parser.add_argument("--site-root", required=True, type=Path)
    parser.add_argument("--report", required=True, type=Path)
    parser.add_argument("--preview-content-only", action="store_true",
                        help="Check named-client content on an HTTPS workers.dev preview; does not qualify default Python downloads")
    args = parser.parse_args()
    try:
        base, mount = deployment_base(args.base_url, args.profile, args.preview_content_only)
    except ValueError as exc:
        parser.error(str(exc))
    site = args.site_root.resolve()
    spec = importlib.util.spec_from_file_location("doc_links", Path(__file__).with_name("check-doc-links.py"))
    doc_links = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(doc_links)
    local = doc_links.check(site, mount_prefix=mount) if args.profile == "pages" else doc_links.check(site)
    report = {"checked_at": datetime.now(timezone.utc).isoformat(), "base_url": base, "scope": "Static HTTP delivery, exact bytes, documentation links and fragments, complete archive downloads across all mirrored releases, and negative routes. Browser and external dependencies are separate checks.", "local_check": local, "errors": list(local["errors"]), "remapped_canonical_references": 0, "external_dependencies": {}}
    report.update(profile=args.profile, mount=mount, metadata_references=0,
                  content_only_preview=args.preview_content_only,
                  request_clients={"python-urllib-default": {"user_agent": DEFAULT_USER_AGENT,
                                   "python_version": platform.python_version(), "explicit_user_agent": False},
                                   "runkite-acceptance": {"user_agent": NAMED_USER_AGENT,
                                   "explicit_user_agent": True}},
                  independence_limits="Static HTML/CSS and literal JavaScript inspection; generated navigation and file-save behavior require browser checks.")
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
        url = site_url(base, relative)
        tasks[url] = {"url": url, "file": file, "sha256": hashes[file], "kind": "asset"}
        if file.suffix == ".html":
            if args.profile == "pages":
                page = PagesReferences(data.decode("utf-8"))
                references.extend((file, raw, kind) for raw, kind in page.refs)
                report["metadata_references"] += len(page.metadata)
            else:
                references.extend((file, raw, "reference") for _, raw, _ in doc_links.Page(data.decode("utf-8")).refs)
        elif file.suffix == ".css":
            references.extend((file, raw, "asset") for raw in css_references(data.decode("utf-8")))
        elif file.suffix == ".js" and args.profile == "pages":
            references.extend((file, raw, "script") for raw in script_references(data.decode("utf-8")))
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
    for source, raw, kind in references:
        source_name = source.relative_to(site).as_posix()
        if args.profile == "pages" and kind == "base":
            report["errors"].append(source_name + ": base href prevents reliable mount validation")
            continue
        link = urlsplit(urljoin(site_url(base, source_name), raw))
        if link.scheme not in {"http", "https"}:
            continue
        if origin(link.geturl()) != origin(base):
            if link.hostname in CANONICAL_HOSTS:
                if args.profile == "pages":
                    report["errors"].append(source_name + ": canonical-domain " + kind + " dependency")
                    continue
                report["remapped_canonical_references"] += 1
            else:
                report["external_dependencies"][link.hostname] = report["external_dependencies"].get(link.hostname, 0) + 1
                continue
        if args.profile == "pages" and not confined(link.geturl(), origin(base), mount):
            report["errors"].append(source_name + ": reference leaves the allowed origin or mount")
            continue
        path = unquote(link.path)
        relative = path.lstrip("/") if mount == "/" else path[len(mount):] if path.startswith(mount) else ""
        target = (site / relative).resolve()
        if not target.is_relative_to(site):
            if args.profile == "pages":
                report["errors"].append(source_name + ": reference escapes local site")
            continue
        if target.is_dir():
            target /= "index.html"
        if target not in hashes:
            if args.profile == "pages":
                report["errors"].append(source_name + ": missing mounted " + kind + " target")
            continue
        if args.profile == "pages" and source_name == "404.html" and not urlsplit(raw).netloc and not raw.startswith(("/", "#")):
            report["errors"].append("404.html: relative recovery navigation is unsafe at arbitrary request depths")
            continue
        url = link._replace(fragment="").geturl() if origin(link.geturl()) == origin(base) else base + (link.path or "/") + ("?" + link.query if link.query else "")
        tasks.setdefault(url, {"url": url, "file": target, "sha256": hashes[target], "kind": "reference"})
    catalog = site / "downloads/index.html"
    if catalog in hashes:
        tasks.setdefault(base + "/downloads", {"url": base + "/downloads", "file": catalog,
                         "sha256": hashes[catalog], "kind": "reference"})
    negative_paths = ["/__runkite_acceptance_missing_6c36a726", "/archive/", "/healthz",
                      "/downloads/v0.99.0/runkite_0.99.0_Linux_x86_64.tar.gz"]
    for version in release.RELEASES:
        directory = f"/downloads/v{version}/"
        if version != "0.10.0":
            negative_paths.append(directory)
        negative_paths.append(directory + "missing-file.tar.gz")
    for path in negative_paths:
        tasks[base + path] = {"url": base + path, "kind": "negative"}
    for task in tasks.values():
        task.update(profile=args.profile, mount=mount, preview_content_only=args.preview_content_only)
    if len(tasks) > 3000:
        raise ValueError("HTTP check budget exceeded")
    limiter = RateLimit()
    if args.profile == "pages" and report["errors"]:
        checks = []
    else:
        with ThreadPoolExecutor(max_workers=6) as pool:
            checks = list(pool.map(lambda task: fetch(task, origin(base), limiter), tasks.values()))
    report["checks"] = checks
    report["summary"] = {"http_checks": len(checks), "failed_http_checks": sum(not c["passed"] for c in checks), "local_errors": len(report["errors"]), "complete_archives": sum(c["kind"] == "archive" and c["passed"] for c in checks), "complete_archives_by_version": {version: sum(c["kind"] == "archive" and c.get("version") == version and c["passed"] for c in checks) for version in release.RELEASES}, "canonical_references_remapped": report["remapped_canonical_references"], "external_hosts_not_tested": sorted(report["external_dependencies"])}
    required_downloads = sum(request_client(task["url"], mount) == "python-urllib-default"
                             for task in tasks.values())
    download_checks = [check for check in checks
                       if check.get("client_profile") == "python-urllib-default"]
    report["default_python_downloads_verified"] = (
        not args.preview_content_only and bool(required_downloads)
        and len(download_checks) == required_downloads
        and all(check["passed"] for check in download_checks))
    report["summary"]["default_python_download_checks"] = len(download_checks)
    report["passed"] = (not report["errors"] and all(c["passed"] for c in checks)
                        and (args.preview_content_only or report["default_python_downloads_verified"]))
    args.report.parent.mkdir(parents=True, exist_ok=True)
    args.report.write_text(json.dumps(report, indent=2) + "\n")
    print(json.dumps({"passed": report["passed"], "report": str(args.report), **report["summary"]}, indent=2))
    return 0 if report["passed"] else 1


if __name__ == "__main__":
    sys.exit(main())
