#!/usr/bin/env python3
"""Copy a prepared static site into an independent GitHub Pages bundle."""

import argparse
from html import escape
from html.parser import HTMLParser
from pathlib import Path
import json
import re
import shutil
import sys
from urllib.parse import urlsplit, urlunsplit

MOUNT_PREFIX = "/runkite/"
PAGES_ORIGIN = "https://getrunkite.github.io"
CANONICAL_HOSTS = {"getrunkite.com", "www.getrunkite.com"}


def pages_url(value):
    parsed = urlsplit(value)
    if parsed.scheme not in {"http", "https"} or parsed.hostname not in CANONICAL_HOSTS:
        return value
    return urlunsplit(("https", "getrunkite.github.io",
                      MOUNT_PREFIX.rstrip("/") + (parsed.path or "/"),
                      parsed.query, parsed.fragment))


def attribute(tag, name, value):
    pattern = re.compile(r"(\s" + re.escape(name) + r"\s*=\s*)([\"'])(.*?)\2", re.I | re.S)
    replacement = name + '="' + escape(value, quote=True) + '"'
    if pattern.search(tag):
        return pattern.sub(lambda match: " " + replacement, tag, count=1)
    ending = "/>" if tag.endswith("/>") else ">"
    return tag[:-len(ending)] + " " + replacement + ending


class PagesHTML(HTMLParser):
    def __init__(self, source, is_404=False):
        super().__init__(convert_charrefs=False)
        self.source = source
        self.is_404 = is_404
        self.starts = [0] + [match.end() for match in re.finditer("\n", source)]
        self.edits, self.root_seen, self.recovery_links = [], False, 0

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        raw = self.get_starttag_text()
        updated = raw
        if tag == "link" and "canonical" in (attrs.get("rel") or "").lower().split():
            updated = attribute(updated, "href", pages_url(attrs.get("href") or ""))
        if tag == "meta" and (attrs.get("property") or attrs.get("name") or "").lower() in {
                "og:url", "og:image", "twitter:image"}:
            updated = attribute(updated, "content", pages_url(attrs.get("content") or ""))
        if self.is_404 and tag == "html":
            updated = attribute(updated, "data-site-prefix", MOUNT_PREFIX)
            self.root_seen = True
        if self.is_404 and tag == "a" and "data-site-path" in attrs:
            target = attrs["data-site-path"]
            if not isinstance(target, str):
                raise ValueError("404 recovery target must be site-relative")
            parsed = urlsplit(target)
            if parsed.scheme or parsed.netloc or parsed.path.startswith("/") or any(
                    part in (".", "..") for part in parsed.path.split("/")):
                raise ValueError("404 recovery target must be site-relative")
            updated = attribute(updated, "href", MOUNT_PREFIX + target)
            self.recovery_links += 1
        if updated != raw:
            line, column = self.getpos()
            start = self.starts[line - 1] + column
            self.edits.append((start, start + len(raw), updated))

    def result(self):
        self.feed(self.source)
        self.close()
        if self.is_404 and (not self.root_seen or not self.recovery_links):
            raise ValueError("404 page lacks its explicit recovery contract")
        result = self.source
        for start, end, replacement in reversed(self.edits):
            result = result[:start] + replacement + result[end:]
        return result


def prepare(site_root, output_dir):
    source = Path(site_root)
    target = Path(output_dir)
    if source.is_symlink() or target.exists() or target.is_symlink():
        raise ValueError("use a real source directory and a new output directory")
    site, output = source.resolve(strict=True), target.resolve()
    if not (site / "index.html").is_file() or not (site / "404.html").is_file():
        raise ValueError("source must contain the product page and static 404")
    if output.is_relative_to(site) or site.is_relative_to(output):
        raise ValueError("source and output directories must be disjoint")
    for entry in site.rglob("*"):
        if entry.is_symlink() or not (entry.is_file() or entry.is_dir()):
            raise ValueError("static bundle entries must be regular files or directories")
    owned_output = False
    try:
        output.mkdir(mode=0o755)
        owned_output = True
        shutil.copytree(site, output, dirs_exist_ok=True, ignore=lambda directory, names:
                        [name for name in ("CNAME", ".deploy-stamp") if name in names]
                        if Path(directory) == site else [])
        html_files = sorted(output.rglob("*.html"))
        for path in html_files:
            text = path.read_bytes().decode("utf-8")
            path.write_bytes(PagesHTML(text, path == output / "404.html").result().encode("utf-8"))
        for name in ("robots.txt", "sitemap.xml"):
            path = output / name
            if path.is_file():
                text = path.read_bytes().decode("utf-8")
                text = re.sub(r"https?://(?:www\.)?getrunkite\.com/",
                              PAGES_ORIGIN + MOUNT_PREFIX, text)
                path.write_bytes(text.encode("utf-8"))
    except BaseException:
        if owned_output and output.exists():
            shutil.rmtree(output)
        raise
    return {"mount_prefix": MOUNT_PREFIX, "html_files": len(html_files)}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--site-root", type=Path, default=Path(__file__).resolve().parents[1] / "site")
    parser.add_argument("--output-dir", type=Path, required=True)
    args = parser.parse_args()
    try:
        print(json.dumps(prepare(args.site_root, args.output_dir)))
    except (ValueError, OSError) as error:
        parser.exit(1, "Pages bundle preparation failed: " + str(error) + "\n")


if __name__ == "__main__":
    main()
