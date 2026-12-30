# Website recovery on Cloudflare

## v0.12.2 website delivery

Use the [publication record](../docs/internal/release-verification-v0122.md)
to check the new files and starter images. Retain all five older mirrors.
Follow the [deployment procedure](../docs/site-hosting.md) and check the
24 complete archives on each host. Record preview, promotion and live
acceptance separately.

## December 19 v0.12.0 delivery

The [artifact verification record](../docs/internal/release-verification-v0120.md)
identifies the four archives and the image digests used by the setup builder.
The [deployment procedure](../docs/site-hosting.md) covered four releases
at that time. Use the older sections for incident history and rollback
context. An earlier host check only applies to the files it tested.

## December 17 Python download compatibility

The [v0.11.1 delivery record](https://github.com/getrunkite/runkite/issues/48#issuecomment-7795024315)
retains its descriptive-client scope. Default Python urllib initially returned
403/1010 for the production catalog, manifest, checksums and archive, while the
same independent Pages requests succeeded. The reviewed
[download rule](cloudflare-public-downloads-rule.json) changes only BIC for
public download GET/HEAD requests. The maintainer reported deploying it.
Actual Python 3.14.8 then passed 198 checks on each production host, including
36 default-Python download checks and twelve complete original archives.
The inspected OAuth scopes do not permit independent Config Rules read-back;
HTTP results do not prove surrounding security-setting preservation.

The [application and rollback record](../docs/internal/python-download-compatibility.md)
contains exact fields, live evidence and limits. Keep Worker/DNS, existing rules
and immutable files unchanged. Production acceptance must exercise actual
default Python. Explicit `--preview-content-only` on managed Workers previews
verifies named-client content and leaves Python compatibility unverified.

## December 17 v0.11.1 publication

The published v0.11.1 artifacts passed their recorded public-file, runtime,
installed-consumer, image and provenance checks. The
[publication record](../docs/internal/release-verification-v0111.md) preserves
original Release failure and package-only recovery separately. The new website
bundle includes all three immutable release sets. Preview, exact-version
promotion and each live host still need their own acceptance; this source
update alone does not establish deployment. Retain the prior Worker version
as rollback evidence. The final undeployed version
`45242150-6bdd-494a-a460-2f2e1fe15784`, from source `94f10a90`, passed 197 HTTP
checks, all twelve complete archives and the personal Chrome file-save/hash
check. Production promotion and independent Pages acceptance remain separate;
the final live results are linked from the publication record and #48.


## December 15 multi-version publication

The actual v0.11.0 release artifacts passed their public/runtime gates. See the
[publication record](../docs/internal/release-verification-v0110.md), including
the original failed npm jobs and successful package-only recovery.

Download bootstrap version `77edb5d3-bfd6-4bb3-813b-04dafa1e9f76` was promoted
at 100% after preview and browser-save qualification. Apex and `www` each passed
186 HTTP checks with all eight complete archives across both releases. The seed
preserved prior production page bytes. Keep it as a rollback point alongside
original version `d8f5e365-3c6b-40ab-b469-180b8cec20ad`.

The release-page follow-up was subsequently promoted as Worker version
`f773a9bb-1963-499f-b84f-b3697d30f5a7`, deployment
`c1393bf7-d075-426b-9eb8-8a28a0e3b682`, at 100%. Its preview, apex and `www`
passed 186 HTTP checks each, including all eight complete archives, with
separate desktop/mobile and actual browser-save verification. The source is
[PR #152](https://github.com/getrunkite/runkite/pull/152), merged as `fc63c2fb`.
These IDs record that promotion; inspect current production before a later one.

The independent Pages follow-up [#155](https://github.com/getrunkite/runkite/issues/155)
completed on December 15. [PR #157](https://github.com/getrunkite/runkite/pull/157)
merged as `1d965266`; its source tree matches qualified head `f9b82a3`.
[Pages run 49590429950, attempt 2](https://github.com/getrunkite/runkite/actions/runs/49590429950/attempts/2)
published [the independent project URL](https://getrunkite.github.io/runkite/)
after the actual Pages custom-domain binding was cleared. Attempt 1 stopped
on inconsistent artifact metadata before deployment. No check was bypassed;
the reliability follow-up is [#158](https://github.com/getrunkite/runkite/issues/158).

The companion Cloudflare version `e93d93c0-ea34-4e40-8c5b-a2010ef4c132`,
deployment `3a6801c1-3a60-44d3-8001-e101d75343dd`, was promoted at 100% after
its immutable preview passed. Pages, the preview, apex and `www` each passed
186 HTTP checks including all eight complete archives. Separate desktop/mobile,
nested navigation and actual browser-download size/hash checks passed. The
[dated completion record](https://github.com/getrunkite/runkite/issues/155#issuecomment-7742811479)
retains the measured scope. `f773a9bb-1963-499f-b84f-b3697d30f5a7` remains a
verified content rollback point. These are dated observations, not a claim
that a later merge or upload has reached either host.

Current CI and Pages
hydrate files for v0.10.0, v0.11.0, v0.11.1, v0.12.0, v0.12.1 and v0.12.2
from GitHub through `--fetch-github`.
Pages publishes only qualified current `main` at its separate `/runkite/`
target. Cloudflare promotion remains manual. The
[hosting runbook](../docs/site-hosting.md#independent-pages-publication-acceptance-and-recovery)
and [decision record](../docs/internal/website-portability.md) describe source
guards, binding changes and acceptance. A generated bundle is not live proof.

The old `--fetch` mode retains the fixed Cloudflare mirror policy. A flat
offline input still requires `--version`. Preserve original manifests,
payloads and delivery headers. Never replace bytes at a versioned URL.

Use the [version-preview and exact-promotion procedure](../docs/site-hosting.md#version-preview-and-promotion).
The production workers.dev URL is not staging. Upload an undeployed version,
test the returned version URL, then promote its exact full ID and repeat apex,
`www` and browser-save verification. No DNS change is needed for that upgrade.

The following December 10 recovery record retains its original deployment
scope. Offline examples include the explicit version required by the current
helper.

## December 10 recovery record

December 10, 2026. Account: `sharanharsoor@gmail.com`. Worker: `runkite-website`.

The website is served by Cloudflare Workers Static Assets. It does not run a
Runkite control plane or an authenticated Admin backend. No paid upgrade, R2
bucket, new credential or GitHub integration was created for this recovery.

## December 10 source and released downloads

The recovery bundle starts with merged website source
`639ea67bb8caeb00ff3ee7109d1d68de44b97173`. It adds a download catalog, an
availability guide and delivery headers. It excludes PR #147's unpublished
v0.11.0 candidate changes. The published version at that checkpoint was v0.10.0.

The eight original v0.10.0 release assets were matched against the retained
publication receipt and freshly fetched GitHub release 449944227 digests and
sizes. The public manifest is `site/downloads/v0.10.0/manifest.json`. Keep the
original archive and checksum bytes. Do not rebuild or change a file at a
versioned download URL.

Prepare a clean checkout from the fixed HTTPS recovery mirror, then test:

```sh
python3 -B scripts/prepare-release-mirror.py --fetch
make test-site
```

For offline preparation, use an existing set of original release assets:

```sh
python3 -B scripts/prepare-release-mirror.py --version 0.10.0 --assets-dir /absolute/path/to/released-assets --check-only
python3 -B scripts/prepare-release-mirror.py --version 0.10.0 --assets-dir /absolute/path/to/released-assets
python3 -B scripts/check-doc-links.py
```

The script first validates every input and refuses to replace different bytes
at an existing immutable path. Artifact provenance comes from the separately
verified manifest and publication receipt, not from the copying operation.
Keep large archives in the deployment bundle or release storage, rather than
adding them to source history. The eight exact generated paths are ignored;
the manifest remains tracked.

CI and the manually dispatched Pages workflow run manifest verification and
prepare generated downloads before the existing documentation link gate. A
missing or mismatched asset fails preparation. No release binary is rebuilt.
All inputs are validated before publication. Copying uses verified bytes and
atomic creation without replacing an existing immutable file. Symbolic links,
unrecognized or duplicate names, oversized files and redirects are rejected.
Fetch mode uses only the fixed HTTPS origin with a descriptive user agent.
A valid local set needs no network; unavailable mirror delivery fails closed.

## Current delivery and rollback

The two exact routes are `getrunkite.com/*` and `www.getrunkite.com/*`, both
targeting this Worker with fail-closed behavior. No wildcard-subdomain route
was added. The four original apex A values and original `www` CNAME are kept;
their proxy status is now on. The separate `demo.getrunkite.com` A record and
its DNS-only status are unchanged. No DNS records were deleted.

Cloudflare's Custom Domain flow required deleting the existing records. That
flow was cancelled. Worker routes allow a reversible cutover with the records
preserved. The static-only Worker serves matching website assets and local
404 responses without fetching the old GitHub origin.

To roll infrastructure back, set the four apex A records and `www` CNAME back
to DNS only and remove the two exact Worker routes. Restore only from the
recorded DNS receipt if an unrelated later change requires it. The old GitHub
targets were returning 404 during the restriction, so this rollback does not
guarantee website availability. Leave the `demo` record untouched.

## Deployment and validation

`wrangler.jsonc` records the account, asset directory, route scope and routing
behavior. The first deployment used the personal Cloudflare dashboard's static
folder upload, version prefix `d8f5e365`, observed at `2026-12-10T07:34:13Z`.
The `site/` folder is the complete public upload. The engineering notes,
private evidence, scripts and configuration remain outside that folder.

Before attaching production traffic, the original staging hostname passed
176 HTTP checks, all four complete archive hashes, required download headers,
negative routes and a real Chrome file-save/hash comparison. Desktop and
400x850 responsive views and documentation navigation were inspected.
After cutover, the same 176 HTTP checks passed on each production hostname.
Default curl also downloaded and matched the Linux x86_64 archive.

```sh
python3 -B scripts/check-cloudflare-deployment.py --base-url https://getrunkite.com --site-root site --report /absolute/path/to/apex-report.json
python3 -B scripts/check-cloudflare-deployment.py --base-url https://www.getrunkite.com --site-root site --report /absolute/path/to/www-report.json
```

The checker verifies exact static response bytes, original archive hashes,
MIME types, attachment names, internal links/fragments and missing routes. It
reports external dependencies separately. It does not execute the software or
verify an npm/PyPI installation, GHCR pull, source checkout or Go module fetch.

The `workers.dev` hostname and production routes now share the same deployment.
It is no longer an isolated staging environment. For a future change, use a
separate staging Worker or a version-preview workflow, verify it, then promote
the exact tested version. Uploading directly to the existing production Worker
publishes immediately. Validate relevant behavior again after promotion.

## Automation and client behavior

Automatic GitHub-to-Cloudflare synchronization is not enabled. There is no
new GitHub App permission or deployment credential. Source can later be linked
through Cloudflare Builds, after access and publication gates are reviewed.
If GitHub Actions is selected instead, its ability to run remains a dependency.
A website deployment never replaces normal software release qualification.

[GitHub Pages](../.github/workflows/pages.yml) publishes the current
`main` commit after CI and Review HA both pass. Manual dispatch uses the same
checks. Cloudflare has a separate [preview and promotion procedure](../docs/site-hosting.md#version-preview-and-promotion).
Verify both production hostnames after promoting the tested Worker version.

One actual client limit was observed: the default Python `urllib` user agent
received Cloudflare HTTP 403 with error 1010. Chrome, default curl and the
descriptive `Runkite-Cloudflare-acceptance/1.0` client passed. Cloudflare documents
using a descriptive application user agent for this case. Security settings
were not weakened. See [Cloudflare error 1010](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1010/).

## Evidence and source control

Private receipts under `outputs/runkite-cloudflare-recovery-20261210/` retain
source/release identity, DNS observations, staging and production HTTP checks,
browser file-save evidence and the appeal comment link. These describe the
December 10 recovery, when the public repository still returned 404 and the
GitHub appeal remained active. Recheck before claiming the restriction cleared.

Keep private receipts, deployment archives, downloaded release artifacts and
credential state out of source history. Track website source, the public
manifest, validation helpers, configuration and engineering notes together.

This recovery change is independent of PR #147's release candidate. Keep #147
in draft until GitHub clears the restriction. The website serves the already
published v0.10.0 release; it does not publish v0.11.0. Clearance also does not
replace the remaining release qualification and artifact verification.
