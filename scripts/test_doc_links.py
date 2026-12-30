#!/usr/bin/env python3
"""Exercise the boundary between embedded Admin help and the static handbook."""

import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('doc_links', Path(__file__).with_name('check-doc-links.py'))
links = importlib.util.module_from_spec(spec)
spec.loader.exec_module(links)


class MediaTests(unittest.TestCase):
    def test_video_references_include_the_poster_and_captions(self):
        page = links.Page('<video src="./tour.mp4" poster="./cover.jpg">'
                          '<track src="./tour.vtt"></video>')
        self.assertCountEqual([ref for _, ref, _ in page.refs],
                              ['./tour.mp4', './cover.jpg', './tour.vtt'])


class NavigationTests(unittest.TestCase):
    def errors(self, html):
        with tempfile.TemporaryDirectory() as temp:
            site = Path(temp)
            (site / 'index.html').write_text(html)
            return links.check(site)['errors']

    def test_product_links_stay_in_the_tab_on_both_hosts(self):
        self.assertEqual(self.errors(
            '<a href="#ecosystem" id="ecosystem">Integrations</a>'
            '<a href="https://getrunkite.com/">Home</a>'
            '<a href="https://getrunkite.github.io/runkite/">Pages</a>'), [])
        self.assertIn('product link', self.errors('<a href="./" target="_blank">Home</a>')[0])

    def test_only_external_web_links_need_a_safe_new_tab(self):
        self.assertEqual(self.errors(
            '<a href="//github.com/getrunkite/runkite" target="_blank" rel="noreferrer noopener">GitHub</a>'
            '<a href="mailto:demo@example.org">Contact</a>'
            '<img src="https://example.org/img.png">'), [])
        for tag in ('<a href="https://github.com/">GitHub</a>',
                    '<a href="https://getrunkite.github.io/other/" target="_blank">Other</a>',
                    '<a href="http://localhost/" target="_blank" rel="noreferrer">Local</a>'):
            with self.subTest(tag=tag):
                self.assertIn('external link', self.errors(tag)[0])


class AdminHelpTests(unittest.TestCase):
    def setUp(self):
        self.directory = tempfile.TemporaryDirectory()
        self.addCleanup(self.directory.cleanup)
        self.root = Path(self.directory.name)
        self.site = self.root / 'site'
        self.support = self.site / 'support'
        self.support.mkdir(parents=True)
        self.source = self.root / 'admin'
        self.source.mkdir()
        (self.support / 'index.html').write_text('<h1 id="overview">Docs</h1>')
        (self.support / 'policy.html').write_text('<h2 id="policy-publication">Publication</h2>')

    def check(self, source):
        (self.source / 'Help.tsx').write_text(source)
        return links.check_admin_support(self.site, self.source)

    def test_literal_targets_and_fragments_are_checked(self):
        result = self.check('supportPage("policy.html#policy-publication"); supportPage(\'./#overview\')')
        self.assertEqual(result, {'errors': [], 'references': 2})

    def test_missing_fragment_and_missing_page_are_reported(self):
        result = self.check('supportPage("policy.html#conditional-publication");\nsupportPage("missing.html")')
        self.assertEqual(result['references'], 2)
        self.assertEqual(len(result['errors']), 2)
        self.assertIn('Help.tsx:1:', result['errors'][0])
        self.assertIn('missing Admin help fragment', result['errors'][0])
        self.assertIn('Help.tsx:2:', result['errors'][1])
        self.assertIn('missing Admin help target', result['errors'][1])

    def test_encoded_fragments_and_backward_compatible_aliases(self):
        with (self.support / 'policy.html').open('a') as file:
            file.write('<a id="conditional-publication"></a>')
        result = self.check('supportPage("policy.html#conditional%2Dpublication")')
        self.assertEqual(result['errors'], [])

    def test_external_and_traversing_paths_are_rejected(self):
        for target in ('https://example.org/help', '//example.org/help', '../index.html', '%2e%2e/index.html'):
            with self.subTest(target=target):
                result = self.check(f'supportPage("{target}")')
                self.assertEqual(len(result['errors']), 1)
                self.assertIn('escapes the support directory', result['errors'][0])

    def test_dynamic_expressions_are_outside_literal_check(self):
        result = self.check('supportPage(path); supportPage(`policy.html#${section}`)')
        self.assertEqual(result, {'errors': [], 'references': 0})

    def test_opposite_quotes_in_literals_do_not_hide_missing_targets(self):
        result = self.check('''supportPage("missing.html#isn't-present"); supportPage('missing.html#has"quote')''')
        self.assertEqual(result['references'], 2)
        self.assertEqual(len(result['errors']), 2)

    def test_static_template_is_checked_and_interpolation_is_excluded(self):
        result = self.check('supportPage(`policy.html#policy-publication`); supportPage(`missing.html`); supportPage(`policy.html#${section}`)')
        self.assertEqual(result['references'], 2)
        self.assertEqual(len(result['errors']), 1)

    def test_unsupported_escapes_fail_instead_of_disappearing(self):
        result = self.check(r'supportPage("policy.html#\u0070olicy-publication")')
        self.assertEqual(result['references'], 1)
        self.assertEqual(len(result['errors']), 1)
        self.assertIn('unsupported escaped', result['errors'][0])

    def test_missing_admin_source_is_not_a_silent_zero_reference_pass(self):
        with self.assertRaisesRegex(ValueError, 'existing directory'):
            links.check_admin_support(self.site, self.root / 'missing')


if __name__ == '__main__':
    unittest.main()
