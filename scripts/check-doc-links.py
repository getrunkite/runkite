#!/usr/bin/env python3
"""Check the static handbook without network access or third-party packages.

This checks HTML links, asset references, fragment IDs, CSS url() references and
quoted-string and static-template Admin supportPage() destinations. Dynamic Admin expressions, external
sites, Markdown heading slugs and backend routes are outside this check.
Unreachable HTML pages are reported for review, not treated as broken links.
"""

import argparse
from collections import deque
from html.parser import HTMLParser
from pathlib import Path
import re
import sys
from urllib.parse import unquote, urlsplit

BACKEND_ROUTES = {'admin', 'admin-api', 'threads', 'runs', 'agents', 'assistants',
                  'store', 'vectors', 'internal', 'governance', 'mcp', 'healthz',
                  'readyz', 'metrics'}


class Page(HTMLParser):
    def __init__(self, text):
        super().__init__()
        self.ids, self.refs = set(), []
        self.feed(text)

    def handle_starttag(self, tag, attributes):
        attrs = dict(attributes)
        for key in ('id', 'name') if tag == 'a' else ('id',):
            if attrs.get(key):
                self.ids.add(attrs[key])
        for key in ('href', 'src', 'poster'):
            if attrs.get(key):
                anchor = attrs if tag == 'a' and key == 'href' else None
                self.refs.append((self.getpos()[0], attrs[key], anchor))


def check_admin_support(site, admin_source):
    """Validate literal in-app help targets against the website being shipped."""
    if not admin_source.is_dir():
        raise ValueError('Admin source root must be an existing directory')
    support = (site / 'support').resolve()
    errors, checked = [], 0
    for source in sorted(admin_source.rglob('*.tsx')):
        text = source.read_text(encoding='utf-8')
        for match in re.finditer(r'''\bsupportPage\(\s*(["'`])((?:(?!\1)[^\\\n]|\\.)*)\1\s*\)''', text):
            raw = match.group(2)
            if match.group(1) == '`' and '${' in raw:
                continue
            # Do not silently omit escaped literals or evaluate JavaScript.
            raw = re.sub(r'''\\(["'`\\])''', r'\1', raw)
            if '\\' in raw:
                line = text.count('\n', 0, match.start()) + 1
                errors.append(f'admin-ui/src/{source.relative_to(admin_source)}:{line}: unsupported escaped Admin help literal')
                checked += 1
                continue
            url = urlsplit(raw)
            target = (support / unquote(url.path).lstrip('/')).resolve()
            if target.is_dir():
                target /= 'index.html'
            checked += 1
            error = None
            if url.scheme or url.netloc or not target.is_relative_to(support):
                error = 'Admin help target escapes the support directory'
            elif not target.is_file():
                error = 'missing Admin help target'
            elif url.fragment and unquote(url.fragment) not in Page(target.read_text(encoding='utf-8')).ids:
                error = 'missing Admin help fragment: #' + unquote(url.fragment)
            if error:
                line = text.count('\n', 0, match.start()) + 1
                errors.append(f'admin-ui/src/{source.relative_to(admin_source)}:{line}: {raw}: {error}')
    return {'errors': errors, 'references': checked}


def check(site, mount_prefix=None):
    if mount_prefix is not None and (
            not re.fullmatch(r"/(?:[A-Za-z0-9._~-]+/)*", mount_prefix)
            or any(part in (".", "..") for part in mount_prefix.split("/"))):
        raise ValueError("mount prefix must be a canonical absolute path ending in /")
    site = site.resolve()
    pages = {p: Page(p.read_text(encoding='utf-8')) for p in sorted(site.rglob('*.html'))}
    errors, edges, checked = [], {p: set() for p in pages}, 0
    sources = [(p, page.refs) for p, page in pages.items()]
    for css in sorted(site.rglob('*.css')):
        text = re.sub(r'/\*.*?\*/', '', css.read_text(encoding='utf-8'), flags=re.S)
        refs = [(text.count('\n', 0, m.start()) + 1, m.group(2), None)
                for m in re.finditer(r'''url\(\s*(['"]?)(.*?)\1\s*\)''', text)]
        sources.append((css, refs))
    for source, refs in sources:
        for line, raw, anchor in refs:
            url = urlsplit(raw)
            if url.scheme and url.scheme not in ('http', 'https'):
                continue
            path = unquote(url.path)
            if url.netloc:
                if url.netloc in ('getrunkite.com', 'www.getrunkite.com'):
                    base = site
                    path = path.lstrip('/')
                elif url.netloc == 'getrunkite.github.io' and (path == '/runkite' or path.startswith('/runkite/')):
                    base, path = site, path[len('/runkite'):].lstrip('/')
                else:
                    if anchor:
                        rel = (anchor.get('rel') or '').lower().split()
                        if anchor.get('target') != '_blank' or not {'noopener', 'noreferrer'}.issubset(rel):
                            errors.append(f'{source.relative_to(site)}:{line}: {raw}: external link needs '
                                          'target="_blank" and rel="noopener noreferrer"')
                    continue
            else:
                base = source.parent
            if anchor and anchor.get('target') not in (None, '', '_self'):
                errors.append(f'{source.relative_to(site)}:{line}: {raw}: product link should stay in this tab')
            mounted_root = False
            if mount_prefix is not None and not url.netloc and path.startswith('/'):
                if not url.path.startswith(mount_prefix):
                    checked += 1
                    errors.append(f'{source.relative_to(site)}:{line}: {raw}: root-relative target is outside the published mount')
                    continue
                base, path = site, path[len(mount_prefix):]
                mounted_root = True
            first = path.lstrip('/').split('/', 1)[0]
            if not mounted_root and (url.netloc or path.startswith('/')) and first in BACKEND_ROUTES:
                # Pages serves the public demo's availability page. Deeper
                # Admin paths and API routes still belong to a real backend.
                static_admin = path.strip('/') in ('admin', 'admin/index.html') and (site / 'admin/index.html').is_file()
                if not static_admin:
                    continue
            error = None
            if not url.netloc and path.startswith('/'):
                error = 'root-relative static URL breaks GitHub Pages; use a relative URL'
                base, path = site, path.lstrip('/')
            target = (base / path).resolve() if path or url.netloc or mounted_root else source
            if target.is_dir():
                target /= 'index.html'
            if not target.is_relative_to(site):
                error = 'target escapes the published site directory'
            elif not target.is_file():
                error = 'missing target: ' + str(target.relative_to(site))
            elif url.fragment and target in pages:
                fragment = unquote(url.fragment)
                if not fragment.startswith(':~:text=') and fragment not in pages[target].ids:
                    error = 'missing fragment: #' + fragment
            checked += 1
            if error:
                errors.append(f'{source.relative_to(site)}:{line}: {raw}: {error}')
            elif anchor and source in edges and target in pages:
                edges[source].add(target)
    seeds = [site / p for p in ('index.html', 'support/index.html', 'design/index.html')]
    pending, reachable = deque(p for p in seeds if p in pages), set()
    while pending:
        page = pending.popleft()
        if page not in reachable:
            reachable.add(page)
            pending.extend(edges[page] - reachable)
    return {'errors': errors, 'html_pages': len(pages), 'references': checked,
            'reachable_pages': len(reachable),
            'unreachable_pages': [str(p.relative_to(site)) for p in pages if p not in reachable]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--site-root', type=Path, default=Path(__file__).resolve().parents[1] / 'site')
    parser.add_argument('--admin-source-root', type=Path, default=Path(__file__).resolve().parents[1] / 'admin-ui/src')
    parser.add_argument('--mount-prefix', help='permit root-relative targets only below this published mount, for example /runkite/')
    args = parser.parse_args()
    if not (args.site_root / 'index.html').is_file():
        parser.error('--site-root must contain index.html')
    try:
        result = check(args.site_root, args.mount_prefix)
        admin = check_admin_support(args.site_root, args.admin_source_root)
    except ValueError as error:
        parser.error(str(error))
    for error in result['errors']:
        print(error, file=sys.stderr)
    for error in admin['errors']:
        print(error, file=sys.stderr)
    print(f"Checked {result['html_pages']} HTML pages and {result['references']} local references; "
          f"{len(result['errors'])} broken links; {result['reachable_pages']} pages reachable from the catalogs.")
    print(f"Checked {admin['references']} literal Admin help references; {len(admin['errors'])} broken targets.")
    if result['unreachable_pages']:
        print('Review unlinked pages (including intentional redirects): ' + ', '.join(result['unreachable_pages']))
    return bool(result['errors'] or admin['errors'])


if __name__ == '__main__':
    sys.exit(main())
