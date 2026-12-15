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

## Alternatives and consequences

The following is reconstructed reasoning from the implemented boundaries, not
a claim that every alternative appeared in an original planning discussion.
Absolute custom-domain links would preserve the dependency this copy must avoid;
root-relative links would escape the project mount. JavaScript-only link repair
would fail for disabled scripts and deep-404 recovery. Keeping two source copies
would instead invite content and download drift.

Relative common navigation plus a small generated adapter keeps one source and
preserves the Cloudflare bundle. The cost is preparing and accepting two hosting
outputs. Independent hydration also has a bounded meaning: GitHub originals remove
the custom-domain dependency, but Pages and its build still depend on GitHub.
Manual Cloudflare promotion retains a separate publication boundary; a Pages
success cannot silently replace its exact-version preview and production checks.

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
file-save/hash comparison remain separate acceptance steps. The dated rollout
below records their bounded observations rather than treating local tests as
live delivery proof.

For content rollback, revert the website through reviewed current `main` and
fresh qualification. Do not run an old workflow to bypass the source guard.
Cloudflare rollback promotes a previously verified full version ID. Restoring
a Pages custom-domain binding is a separate configuration rollback and removes
the intended independent project URL.

## Observed rollout, December 15

Maintainer evidence `runkite-release-v0110-20261215/pages-qualification/completion.json`
records verification at 16:52 UTC. It binds PR #157 source `f9b82a3`, merge
`1d965266` and tree `d506ab635111449b44939ab3b2da95e5c649cded`.
All 13 PR checks passed, followed by main CI `49583438136` and Review HA
`49583438197`. Pages run `49590429950`, attempt 2, passed with the Pages
custom-domain binding absent. The first attempt stopped before deployment on
inconsistent artifact-list metadata; an unchanged failed-job rerun passed.
No code or gate change was part of that retry. A subsequent polling enhancement
requires its own qualification and was not deployed by this observed pass.

Preview, Pages, apex and `www` each passed 186 HTTP checks, including all eight
complete archives across both releases. Pages remapped zero canonical-domain
references. Desktop/mobile browser checks covered the Pages mount, nested support,
Admin availability, deep-404 recovery, recorded previews and an actual file-link
save. The saved v0.11.0 archive had 16,144,950 bytes and SHA256
`94b4bb8e2bffeaa87aec0564463f7ed69bf4db323ba106aeba3126bab52b21de`.
Live Pages checks used scripts enabled; no-JavaScript 404 recovery was a separate
local CSP fixture using identical generated HTML. External fonts/registries and
self-hosted backends were outside these static delivery checks.

Cloudflare version `e93d93c0-ea34-4e40-8c5b-a2010ef4c132` was previewed and
promoted as deployment `3a6801c1-3a60-44d3-8001-e101d75343dd`. The previous
version was `f773a9bb-1963-499f-b84f-b3697d30f5a7`. The completion receipt binds
the individual HTTP and browser report hashes. This work changed no runtime
version, immutable download bytes, Cloudflare DNS/routes or demo backend.
GitHub standing/availability, runner npm OIDC and independent assessment retain
their separate boundaries.

See the [hosting runbook](../site-hosting.md) for commands and the
[maintenance tracker](maintenance-tracker.md) for the current acceptance state.
