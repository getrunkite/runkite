# Independent website delivery

December 15, 2026. Tracked by [#155](https://github.com/getrunkite/runkite/issues/155).

## Decision and boundary

Keep Cloudflare on the custom domain and publish a separate static copy at
`https://getrunkite.github.io/runkite/`. A domain renewal or Cloudflare incident
must not make ordinary Pages navigation, recorded previews or the mirrored
downloads depend on that domain. GitHub Pages still depends on GitHub. Neither
host executes agents or supplies the self-hosted plane, database or runners.

One website source produces two bundles. Cloudflare uses the prepared `site/`.
The Pages adapter copies that directory, changes search/social metadata and
deep-404 recovery paths for `/runkite/`, and omits root hosting-control files.
It preserves release manifests, original payloads and Cloudflare header rules.
Common navigation uses relative links. The support sidebar captures its script
URL before DOM readiness so generated Admin links retain the correct mount.

## Publication authority

Pages checks the exact current `main` after CI or Review HA completes. Both
workflows must pass for that source. Manual dispatch uses the same guard, and
the selected source is checked again immediately before deployment. Fork PR
events, stale revisions and unrelated workflows cannot authorize publication.
Keep artifact identity and deployment concurrency protections in place.

Completion order can differ from execution order. Requiring only the last
updated run allowed an older late success to hide a newer failed execution.
The guard therefore requires both the most recently started/queued execution
and the most recently updated execution to pass. A regression covers that
overlap and a later rerun of an older run ID. This is a bounded metadata check;
a new workflow result can still arrive after the final check.

CI and Pages hydrate missing original downloads through fixed GitHub release
endpoints. Check the pinned tag/source, asset identity, sizes, hashes and the
original checksum list. API credentials are optional and never forwarded to
asset/CDN requests. A valid complete local cache works offline. The old
`--fetch` mode retains its separate fixed Cloudflare mirror policy.

Cloudflare promotion remains deliberate and manual. A green Pages run or merge
does not update Cloudflare. Upload an immutable Worker preview from the same
website source, qualify it, promote its exact ID, and repeat production checks.
No new GitHub-held Cloudflare credential, DNS change or route change is required.

## Acceptance and rollback

The project Pages custom-domain setting must be empty. A missing `CNAME` in an
Actions artifact does not establish that setting or independent live delivery.
Record the previous binding before changing it. Keep Cloudflare DNS and routes
separate from the Pages binding.

The Pages HTTP profile rejects custom-domain browser dependencies and references
escaping the allowed origin/mount. It retains complete-byte, hash, MIME, gzip,
release-checksum and missing-route checks. Cloudflare additionally requires its
attachment filenames and immutable cache headers. A header profile difference
does not relax original-byte verification.

Local tests cover the source guard, hydration, generated bundle, sidebar timing,
mounted navigation and delivery profiles. The first local server exposed a
directory listing where Pages serves a 404; its fixture was corrected and the
failed attempt retained. Static literal checks do not execute arbitrary script.
Live desktop/mobile navigation, deep missing routes and a real browser
file-save/hash comparison remain separate acceptance steps. Keep the issue open
until those checks and actual production delivery are recorded.

For content rollback, revert the website through reviewed current `main` and
fresh qualification. Do not run an old workflow to bypass the source guard.
Cloudflare rollback promotes a previously verified full version ID. Restoring
a Pages custom-domain binding is a separate configuration rollback and removes
the intended independent project URL.

See the [hosting runbook](../site-hosting.md) for commands and the
[maintenance tracker](maintenance-tracker.md) for the current acceptance state.
