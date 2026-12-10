# Public website and demo hosting

The product website and the Go control plane are separate deployments.
`site/` contains static HTML, CSS, JavaScript and recorded illustrations.
As of December 10, 2026, Cloudflare Workers Static Assets serves
`https://getrunkite.com/` and `https://www.getrunkite.com/`.
Publication is manual. A source push or merged PR does not update Cloudflare.
The manually dispatched `.github/workflows/pages.yml` remains a separate
Pages publication path; it does not deploy Cloudflare or change DNS.
See the [Cloudflare recovery runbook](../deployment/README.md).

The public demo Admin is currently offline. Keep
[the Admin URL](https://getrunkite.com/admin/) and existing navigation links.
Its static availability page directs visitors to local setup. Recorded Admin
images and animations are sample-data captures, not live backend activity.

## Publish the website

1. Prepare the eight original v0.10.0 downloads against the tracked manifest.
   Run `make test-site`; it prepares missing assets from the fixed HTTPS
   mirror before the link and UI checks. For offline preparation, use the
   runbook's `--assets-dir` command first. CI and manual Pages use the same
   integrity gate. Generated release files stay out of Git.
2. Inspect changed pages at desktop and mobile sizes, including downloads,
   support, Engineering and the `/admin/` availability route.
3. Test the prepared upload on a separate staging Worker or version preview.
   The existing workers.dev hostname shares production assets and is not
   isolated staging. Uploading to the production Worker publishes immediately.
4. Promote the exact tested bundle. Only `site/` belongs in the public upload.
   Do not upload engineering receipts, repository files or credentials.
5. Run `scripts/check-cloudflare-deployment.py` against both production
   hostnames and check affected routes in a browser. The checker verifies
   static delivery; it does not execute binaries or qualify registry installs.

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

### Manual Pages publication, artifact visibility and retries

The Pages workflow runs only through `workflow_dispatch`. Dispatch it
deliberately for a separate Pages publication or a reviewed recovery plan.
It does not update the current Cloudflare production deployment.

Every workflow attempt uploads and deploys one shared name,
`github-pages-<run_id>-<run_attempt>`. Re-running a job keeps its run ID but
increments its attempt, so retained uploads from earlier attempts cannot make
the deployment action find duplicate names. Earlier artifacts are not deleted.

Before deployment, `scripts/wait_pages_artifact.py` waits up to 60 seconds for
the completed upload's exact ID and name to appear in the run's REST artifact
list. The workflow grants `actions: read` for these metadata requests. Missing
metadata and temporary read failures are retried; ambiguous identity,
authorization failures and invalid metadata stop deployment. The step itself
has a two-minute limit. The artifact-gate unit tests run without network access;
`make test-site` also fetches any missing website downloads.

This wait reduces the upload visibility race; it cannot guarantee visibility
in the separate artifact service used by the pinned deployment action. A
remaining deployment failure stays visible and must be inspected. The workflow
does not blindly retry deployment creation, which could duplicate an already
accepted deployment. Its existing deployment concurrency remains serialized.

A rerun of an older commit uses that commit's workflow, including its original
artifact naming. After a workflow fix reaches `main`, dispatch the current
Pages workflow if a Pages deployment is intended. Static-site fixes do not
require a binary or package release, but still require a separate Cloudflare
publication to update the current website.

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
