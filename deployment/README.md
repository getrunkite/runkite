# Website recovery on Cloudflare

## December 15 multi-version publication

The actual v0.11.0 release artifacts passed their public/runtime gates. See the
[publication record](../docs/internal/release-verification-v0110.md), including
the original failed npm jobs and successful package-only recovery.

Download bootstrap version `77edb5d3-bfd6-4bb3-813b-04dafa1e9f76` was promoted
at 100% after preview and browser-save qualification. Apex and `www` each passed
186 HTTP checks with all eight complete archives across both releases. The seed
preserved prior production page bytes. Keep it as a rollback point alongside
original version `d8f5e365-3c6b-40ab-b469-180b8cec20ad`.

The updated release-page source needs its own immutable version upload, preview,
source CI and exact-version production promotion. Record the returned version,
deployment IDs, desktop/mobile and real file-save checks in the website follow-up
PR. A merged PR or version upload alone does not establish production success.

The current helper supports v0.10.0 and v0.11.0. `--fetch` hydrates both
versioned manifests; a flat offline input requires `--version`. Preserve the
original v0.10.0 manifest, payloads and delivery headers. New canonical paths
must be bootstrapped from verified original files before clean CI can fetch
them. Keep redirect rejection and the fixed HTTPS destination intact.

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

## Source and released downloads

The recovery bundle starts with merged website source
`639ea67bb8caeb00ff3ee7109d1d68de44b97173`. It adds a download catalog, an
availability guide and delivery headers. It excludes PR #147's unpublished
v0.11.0 candidate changes. The published version remains v0.10.0.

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

The retained Pages workflow is `workflow_dispatch` only. It publishes to
Pages, not to Cloudflare. A successful check, source push or Pages deployment
does not establish that Cloudflare contains the new source.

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
