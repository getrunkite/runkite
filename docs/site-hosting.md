# Public website and demo hosting

The product website and the Go control plane are separate deployments.
`site/` contains static HTML, CSS, JavaScript and recorded illustrations.
As of December 10, 2026, Cloudflare Workers Static Assets serves
`https://getrunkite.com/` and `https://www.getrunkite.com/`.
Publication is manual. A source push or merged PR does not update Cloudflare.
GitHub Pages has a separate target at `https://getrunkite.github.io/runkite/`.
Its automatic publication requires qualified current `main`; manual dispatch
uses the same guard. Pages does not deploy Cloudflare or change DNS.
See the [Cloudflare recovery runbook](../deployment/README.md).

The public demo Admin is currently offline. Keep
[the Admin URL](https://getrunkite.com/admin/) and existing navigation links.
Its static availability page directs visitors to local setup. Recorded Admin
images and animations are sample-data captures, not live backend activity.

## Publish the website

1. Prepare the eight original files for each supported version, v0.10.0,
   v0.11.0, v0.11.1, v0.12.0, v0.12.1 and v0.12.2, against their tracked manifests.
   Run `make test-site`; it prepares missing verified GitHub originals with
   `--fetch-github` before the link and UI checks. For offline preparation, use
   the runbook's `--assets-dir` command with an explicit `--version` first.
   CI and automatic/manual Pages use the same integrity gate. Generated release files stay out of Git.
2. Inspect changed pages at desktop and mobile sizes, including downloads,
   support, Engineering and the `/admin/` availability route.
3. Test the prepared upload on a separate staging Worker or version preview.
   The existing workers.dev hostname shares production assets and is not
   isolated staging. Ordinary `wrangler deploy` and direct dashboard production
   uploads publish immediately. `wrangler versions upload` stages a version
   without promoting it.
4. Promote the exact tested bundle. Only `site/` belongs in the public upload.
   Do not upload engineering receipts, repository files or credentials.
5. Run `scripts/check-cloudflare-deployment.py` against both production
   hostnames and check affected routes in a browser. The checker verifies
   static delivery; it does not execute binaries or qualify registry installs.

### Version preview and promotion

Use the existing Worker and account in `wrangler.jsonc`. Record the current
deployment and its full version ID before uploading. Authenticate through the
official client with account/profile read and Workers-script write permission;
never place credentials in this repository or the static upload.

```bash
wrangler versions upload --config wrangler.jsonc --name runkite-website \
  --preview-alias v0122 --tag v0.12.2 --keep-vars --strict \
  --message "Verified v0.12.2 website and original downloads"

python3 scripts/check-cloudflare-deployment.py \
  --base-url https://RETURNED-VERSION-HOSTNAME \
  --preview-content-only \
  --site-root site --report /path/outside/site/preview-report.json

wrangler versions deploy FULL_TESTED_VERSION_ID@100% \
  --config wrangler.jsonc --name runkite-website --yes \
  --message "Promote verified website version"
```

Keep `preview_urls: true` on the existing static Worker. Version metadata's
`has_preview` is not proof of an HTTP-routable preview. In the December 15
bootstrap, preview routing was disabled and the version URL returned 404.
The official trigger command enabled that setting, then failed an unnecessary
identical route update with 403. The setting change persisted; actual preview
and production HTTP checks established the resulting behavior. Do not repeat
route updates or request broader permissions just to hide a partial command
result. Manage any future trigger changes separately after reviewing their diff.

Use the actual returned version URL and full version ID. These placeholders
are not executable deployment values. Check desktop/mobile presentation and
save a real browser download with a matching hash before promotion. The HTTP
checker validates all six manifests, all 48 original files, all 24 full
archive responses and negative routes. Repeat it on apex and `www` after
promotion. Keep the prior version ID for a version rollback without changing
DNS. Versions commands do not replace the deliberate route-management process.

When introducing a new version, pin and verify its original source and files
before adding it to either bundle. Current CI and Pages hydrate independently
from GitHub. Legacy `--fetch` consumers still require the canonical Cloudflare
paths to exist first. Keep that mode's fixed HTTPS destination and redirect
rejection. Preserve the previous version's files and manifest.
Each static file must remain within Cloudflare's 25 MiB limit.

### Production routing and rollback

The exact routes `getrunkite.com/*` and `www.getrunkite.com/*` target
`runkite-website` with fail-closed behavior. There is no wildcard-subdomain
route. The four original apex A records and original `www` CNAME remain,
with proxying enabled. The separate `demo` record remains DNS only and
unchanged. The recovery did not delete DNS records.

For an infrastructure rollback, remove those two routes and return the five
website records to DNS only. Leave `demo` untouched and use the recorded DNS
receipt for values. The original GitHub targets returned 404 during the
restriction, so this rollback does not guarantee an available website.

Neither static host runs the Go binary, Postgres, Redis or runners, or provides
their SSE, WebSocket or gRPC backend services. Keep the existing
[self-hosted deployment instructions](deployment.md) for those processes.

### Public Python downloads

The December 17 default-urllib check exposed a client boundary: production
returned 403/1010 while curl and the named acceptance client returned 200.
Earlier named-client reports did not qualify default Python delivery. The
[engineering record](internal/python-download-compatibility.md) retains that
observation, remediation and live evidence.

The reviewed [Configuration Rule](../deployment/cloudflare-public-downloads-rule.json)
changes only Browser Integrity Check for apex/`www` GET/HEAD requests to
`/downloads` and `/downloads/...`. It requires Zone > Config Rules > Edit.
The maintainer reported deploying it. Default Python 3.14.8 subsequently passed
198 checks on each production host, including twelve complete original archives.
This session could not independently read back its settings or rule order.
Preserve existing rules, global settings, Worker routes and original release bytes.

Normal production and Pages acceptance uses default Python for downloads,
including allowed redirects, manifests, checksums, OpenAPI and complete
archives. Other website paths retain the named content client. Failures remain
failed without switching identities. Managed `workers.dev` previews require
explicit `--preview-content-only`; this verifies their content but leaves
default Python delivery unqualified. Run normal mode on apex and `www` after
applying the rule, with separate HEAD and missing-download checks.

### Independent Pages publication, acceptance and recovery

Completion of CI or Review HA on `main` triggers the source check. Both must
have succeeded for the exact current revision before publication proceeds.
The source guard requires both the latest-started and latest-updated execution
to pass, covering overlapping completions and reruns of older run IDs. Manual
dispatch on `main` uses the same guard. The selected source is checked again
immediately before deployment. Deployments remain serialized.

`scripts/prepare-release-mirror.py --fetch-github` obtains missing original
files without the custom domain. It checks pinned tag/source identity, release
metadata, asset IDs, sizes, digests and the original checksum list. A complete
valid local cache is reused without network access. API credentials are never
forwarded to download hosts.

`scripts/prepare-pages-bundle.py` copies the prepared site into a new separate
output directory, generating Pages metadata and prefix-safe 404 recovery links.
It omits root `CNAME` and deployment-stamp files while preserving manifests,
payloads and `_headers` bytes. Cloudflare uses the original prepared `site/`.

The repository Pages custom-domain setting must be empty for independent
project-hostname delivery. Omitting `CNAME` from an Actions artifact does not
verify that setting. Save the old binding before changing it. Keep Cloudflare
DNS records, Worker routes and the separate demo record unchanged.

After deploying the intended source, prepare and check the Pages copy:

```sh
PAGES_CHECK_ROOT="$(mktemp -d)"
python3 -B scripts/prepare-release-mirror.py --fetch-github
python3 -B scripts/prepare-pages-bundle.py \
  --site-root site --output-dir "$PAGES_CHECK_ROOT/site"
python3 -B scripts/check-doc-links.py \
  --site-root "$PAGES_CHECK_ROOT/site" --mount-prefix /runkite/
python3 -B scripts/check-cloudflare-deployment.py \
  --profile pages --base-url https://getrunkite.github.io/runkite \
  --site-root "$PAGES_CHECK_ROOT/site" --report "$PAGES_CHECK_ROOT/pages-http.json"
```

A successful workflow does not establish delivery acceptance. Check desktop
and mobile navigation, nested support pages, recorded previews, downloads and
deep missing/Admin URLs with JavaScript enabled and disabled. Check browser
requests for custom-domain dependencies. Save a real download and compare its
original size and SHA256. Admin remains a static availability page.

The Pages profile retains complete-byte, hash, MIME, gzip, mount-confinement
and negative-route checks. Cloudflare additionally requires attachment names
and immutable caching. Neither profile qualifies a registry installation or
backend. See the [engineering decision](internal/website-portability.md).

For a Pages content rollback, use a reviewed revert on current `main` with
fresh CI and Review HA qualification. Do not bypass the guard by running an
old workflow. Cloudflare rollback separately promotes a previously verified
full Worker version ID and repeats production acceptance. The historical DNS
rollback is an infrastructure recovery path and does not guarantee availability.

Every workflow attempt uploads and deploys one shared name,
`github-pages-<run_id>-<run_attempt>`. Re-running a job keeps its run ID but
increments its attempt, so retained uploads from earlier attempts cannot make
the deployment action find duplicate names. Earlier artifacts are not deleted.

Before deployment, `scripts/wait_pages_artifact.py` waits up to 60 seconds for
the completed upload's exact ID and name to appear in the run's REST artifact
list. The workflow grants `actions: read` for these metadata requests. Missing
metadata, temporary read failures and a temporarily inconsistent zero/one count
and list are polled within that same deadline. An incomplete response never
permits deployment. Any returned record must already match the exact upload,
non-expiry and size schema before another read is allowed. Duplicate records,
ambiguous identity, authorization failures and invalid metadata stop deployment. The step itself
has a two-minute limit. The artifact-gate unit tests run without network access;
`make test-site` also fetches any missing website downloads.

This wait reduces the upload visibility race; it cannot guarantee visibility
in the separate artifact service used by the pinned deployment action. A
remaining deployment failure stays visible and must be inspected. The workflow
does not blindly retry deployment creation, which could duplicate an already
accepted deployment. Its existing deployment concurrency remains serialized.

A rerun of an older commit uses that commit's workflow, including its original
artifact naming. After a workflow fix reaches qualified `main`, automatic publication or a
manual dispatch uses the current guarded workflow. Static-site fixes do not
require a binary or package release, but still require a separate Cloudflare
publication to update the current website.

The December 15 [first automatic attempt](https://github.com/getrunkite/runkite/actions/runs/49590429950/attempts/1)
stopped before deployment because the artifact count and list disagreed. Its
raw response was not logged, so the mismatch direction and GitHub's underlying
cause are unknown. One unchanged failed-job rerun passed and deployed. That
rerun established delivery, not a code fix. The bounded polling follow-up is
tracked by [#158](https://github.com/getrunkite/runkite/issues/158), with offline
regressions for both visibility orders, persistent inconsistency and invalid
partial identities. It does not retry deployment creation or change authority.

## Restore the public backend later

The retained `/admin/` URL is the stable entry point. Restore the backend on
infrastructure that can run the plane and its dependencies, then choose either:

- Replace the availability page with a link or static redirect to the future
  backend's Admin hostname. Existing links to `getrunkite.com/admin/` keep
  reaching that entry point.
- Put a path-aware reverse proxy in front of the public hostname. Route Admin
  and its `/admin-api/` requests to the control plane and website paths to the
  static site. Route any intentionally exposed client APIs and streaming paths
  explicitly; provide gRPC through its own supported listener.

DNS chooses a hostname's destination, not a URL path. Changing DNS alone cannot
send `/admin/` to one server while the same hostname's other paths stay on the
static website.
Keep availability copy and tooltip text accurate when the backend returns.
