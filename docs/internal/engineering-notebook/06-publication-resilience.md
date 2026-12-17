# 6. Public availability needs its own recovery boundary

[Notebook home](README.md) · Previous: [proving and shipping](05-proving-and-shipping-the-system.md)

The December 10/14 sections below retain their original recovery scope. The
[December 15 rollout](#independent-pages-and-cloudflare-rollout-december-15)
records the later two-host delivery boundary.

Recorded on December 10, 2026. This is an operational recovery record, not a
new Runkite runtime release or a diagnosis of GitHub's moderation decision.

## The failure and the dependency

The `getrunkite` organization was visibly flagged on December 6. Anonymous
requests to the repository and `getrunkite.com` returned HTTP 404. Authenticated
repository access and the retained local source remained available. The website
was a static `site/` directory, but GitHub Pages hosting, GitHub Release download
links, checkout instructions and GHCR links shared the same provider boundary.
An independently served homepage would repair only part of that chain.

GitHub support ticket #5106788 remains the moderation review channel. The
restriction's cause has not been established. Keeping the appeal active and
restoring an independently hosted website are separate operations. No new GitHub
organization, repository transfer or alternate account is part of this recovery.

## Source revision and release identity are different

Use merged website source `639ea67bb8caeb00ff3ee7109d1d68de44b97173`, the
locally retained and freshly confirmed `main` revision. The website can describe
work merged after the last release; that does not make it available in the
v0.10.0 binary. Retain the existing availability labels and explicit unreleased
qualifications. Exclude the six support-page changes belonging to PR #147.

Serve only the already published v0.10.0 Linux/macOS arm64/amd64 archives, the
original checksum file and the three OpenAPI JSON files. Their current bytes and
sizes were compared with both retained publication evidence and freshly fetched
GitHub release 449944227 metadata. Each archive also matches `checksums.txt`.
The checksum file itself matches GitHub's recorded digest. The archive members
were checked for unsafe paths and unexpected members, and the binaries retain
the expected v0.10.0 source identity. No fresh signature or attestation review is
claimed. The binaries have not been executed again as part of this recovery.

Matching a locally copied checksum would only show consistency between two
files. The independent publication receipt and fresh asset digests bind that
consistency to the previously published release. A fresh build from the same
source would still be a different artifact and must not silently replace it.

## Deployment choice and tradeoffs

Use Cloudflare's personal account for static website delivery. The four native
archives are each below the 25 MiB static-asset limit, so this recovery does not
require a new paid object-storage subscription. Versioned download paths keep
immutable release bytes separate from mutable HTML. Future assets larger than
the hosting limit require a deliberate storage choice, such as an R2 download
bucket, with its own access and cost review.

Initial direct upload avoids depending on GitHub Actions during the restriction.
It does not create automatic Git synchronization. A later Git-connected build
can deploy website changes after repository access is verified. A product code
merge still needs normal release qualification and artifact publication before
the download version changes. Do not edit a deployed versioned archive in place.

Static hosting provides public pages and file downloads. It does not run the Go
control plane, Postgres, Redis or an authenticated Admin service. Preserve the
existing demo-unavailable page and leave the independent `demo` DNS record alone.
GHCR, source checkout and Go module paths remain separate dependencies.

## Evidence gates and rollback

Before changing DNS:

1. Save exact source revision, release asset digests, deployment configuration
   and original Cloudflare DNS records outside the public asset directory.
2. Check all internal documentation references and fragments locally.
3. Deploy to a Cloudflare staging hostname, without attaching the production
   domain or changing its DNS.
4. Fetch every deployed static file and compare it with the bundle. Fully fetch
   all four archives and match their original SHA256 values. Check download
   filenames, MIME types and negative paths, including missing archives and
   backend health routes. A 200 response containing HTML is a failed download.
5. Inspect the site and download flow in the browser. A deployment success
   badge does not prove public routes, file bytes or browser saving work.

After those gates pass, attach the domain and verify both apex and `www` over
HTTPS, navigation, release files and negative routes again. Preserve a staging
hostname and previous deployment for investigation. Rollback means restoring
the recorded DNS values and removing only the new domain association; do not
alter unrelated records. Restoring the old GitHub targets is an infrastructure
rollback, not proof that those currently unavailable targets will serve users.

The evidence directory is
`outputs/runkite-cloudflare-recovery-20261210/`. Actual deployment URLs, observed
test results and any cutover are recorded there as they occur. Preparation alone
does not mark the website restored. PR #147 stays in draft, and v0.11.0 stays
unpublished, until the restriction and remaining qualification gates are cleared.

## Observed recovery outcome

The first Cloudflare static deployment was version prefix `d8f5e365`, observed
at `2026-12-10T07:34:13Z`. It passed 176 staging HTTP checks with zero failures,
including full original hashes for all four archives. Chrome saved the macOS
arm64 archive; the saved file's size and SHA256 matched the published asset.
Desktop and 400x850 responsive views and documentation navigation were checked.

The Custom Domain flow refused the existing DNS records and proposed deleting
them first. It was cancelled. The deployed solution preserves all six DNS
values, proxies only the four apex A records and the `www` CNAME, and uses two
exact Worker routes with fail-closed behavior. The demo record stays DNS only.
This changes the rollback procedure above: toggle those five records back to
DNS only and remove the two routes. No record deletion is required.

After cutover, all 176 HTTP checks passed independently on each production
hostname. A complete default-curl Linux x86_64 download also matched its
published digest. The default Python urllib client received error 1010; a
descriptive application user agent passed. That is a client-specific delivery
limit, not evidence of corrupted files. Security settings were not disabled.

The staging hostname now shares the production Worker. A later upload to that
Worker changes both hostnames. Future pre-publication tests must use a separate
staging Worker or a version preview before promoting the same tested version.
Automatic GitHub synchronization has not been configured. The
[deployment runbook](../../../deployment/README.md) records these boundaries.

## Reproducing the recovery source

The follow-up source change adds the manifest and website without committing
the release archives or generated schema copies. A clean checkout must prepare
those eight files before its link gate. Both CI and the manual Pages path run
that preparation; `make test-site` does the same locally. An existing verified
set supports offline checks. Fetch mode uses the fixed HTTPS mirror and fails
on missing, oversized, redirected or digest-mismatched responses.

Preparation validates every input, including the original archive checksum
list, before publishing files. It writes verified byte buffers through atomic
creation and refuses to overwrite different immutable bytes. This avoids a
second source read introducing unverified bytes after hashing. Source and
destination symbolic links and malformed manifest identities are rejected.
Acceptance validation uses explicit errors, so `python -O` cannot remove it.

Regression tests exercise corrupted inputs, unsafe manifests, symlinks,
concurrent destination creation, source mutation after validation, offline
reuse, bounded fetching and optimized-mode rejection. These validate the
preparation boundary, not the behavior of the downloaded binaries.

The legacy Pages workflow becomes manual-only. No Cloudflare deployment
credential or automatic synchronization is introduced. Committing this source
does not change the live Worker or clear the GitHub restriction. The separate
release candidate in #147 remains draft.

## Source follow-up validation on December 10

A fresh checkout fetched all eight mirror files and verified their original
sizes, manifest digests and archive checksum list. Local site validation
passed: 79 HTML pages, 4,520 references, zero broken links, 52 UI tests,
19 Pages artifact-gate tests and 12 release-integrity tests. Both workflow
files passed YAML syntax parsing. Optimized Python mode retained the release
validation checks. These are local checks, not hosted CI qualification.

A fresh apex delivery comparison passed 175 of 176 requests, including all
four complete archive hashes. The single difference was the raw website
README: its deployed digest matched the earlier recovery bundle, while the
source now describes Cloudflare correctly. That Markdown change has not
been uploaded in this source-only follow-up. This is direct evidence that
source updates and deployment are separate, not a claim of a fully matching
new deployment. No production upload or DNS change was made for this PR.

## Recovery source requalification on December 14

Public repository access and Actions execution were available again when
checked on December 14. Support ticket #5106788 was still open without a staff
reply confirming clearance. Operational recovery does not establish the cause
of the flag or replace the outstanding appeal. PR #147 remains draft.

The first fresh PR #148 run failed the current dependency gate. Its previously
qualified source was now affected by newly published Go advisories. The
[Go security record](../go-security-refresh-20261214.md), tracked under
[RFE #146](https://github.com/getrunkite/runkite/issues/146), records the compiler,
module and build-image refresh and a separate promptfoo dependency audit repair.
PR #149 passed all 21 checks and merged as `4b21358a`.

Subsequent main verification exposed deadline fixtures that assumed receipt
storage would finish before a short timer, and repeated API package timeouts.
The [deadline record](../promptfoo-deadline-qualification-20261214.md) and
[API fixture record](../api-fixture-qualification-20261214.md) explain the
controlled phase barriers, isolated migrated database copies, retained cold
coverage and explicit MCP client ownership. These repairs preserve production
behavior, race checks and the 600-second package limit. PR #150 passed all 20
checks on `6d2e7272`; its hosted API race package passed in 417.574 seconds.
It merged as `a9cbcd16c0bb6a6cc7c08d264b8a2f5205d795ac`, whose source tree
matches the tested head. All ten automatic main workflows then passed, including
[CI run 49327330568](https://github.com/getrunkite/runkite/actions/runs/49327330568).

This recovery branch integrates that qualified main before its own fresh
acceptance run. Local requalification verified all eight mirror files and
passed `make test-site`: 79 HTML pages, 4,520 local references, zero broken
links, 19 Pages tests, 12 release-integrity tests and 52 UI contract tests.
The December 10 delivery measurements above remain historical;
neither a source merge nor these CI results upload a new Cloudflare bundle.
The eight original v0.10.0 mirror assets retain their existing manifest and
immutable bytes. New compiler inputs apply to future builds and do not repair
or replace historical downloads. Fresh v0.11.0 archive and image qualification,
publication and formal GitHub clearance remain separate gates. Only one MR's
qualification is advanced at a time, including its automatic main verification.

## Independent Pages and Cloudflare rollout, December 15

The [portability decision](../website-portability.md) extends the original recovery:
a custom-domain incident must not force the separate Pages copy to fetch its
navigation, recorded previews or original downloads through that domain. One
content source generates two hosting bundles. The adapter handles mount-specific
metadata and deep-404 recovery before upload, including the no-JavaScript path;
common navigation stays relative. Keeping two source copies or repairing every
link only at runtime would introduce drift or leave script-disabled recovery
dependent on the failed domain. These are reconstructed design consequences,
not a claim about undocumented original planning discussions.

The retained completion receipt binds PR #157 source `f9b82a3`, merge
`1d965266` and tree `d506ab635111449b44939ab3b2da95e5c649cded`.
All 13 PR checks and the matching main CI/Review HA runs passed.
Pages run `49590429950`, attempt 2, published
`https://getrunkite.github.io/runkite/` with no Pages custom-domain binding.
The first attempt stopped on inconsistent artifact-list metadata before deployment;
one unchanged failed-job rerun passed without a code or gate change. That result
does not qualify a later polling enhancement.

The preview, Pages, apex and `www` HTTP reports each record 186 checks and all
eight complete archives across v0.10.0 and v0.11.0, with no failures. Pages
required zero canonical-domain reference remaps. The Pages and preview browser
checks covered desktop width 1280 and a 400x850 viewport, nested support navigation,
static Admin availability, deep-404 recovery, the recorded walkthrough and an
actual browser file-link save. Live Pages used scripts enabled. Script-disabled
404 recovery was checked separately in a local CSP fixture with identical
generated HTML; it was not a live no-JavaScript browser observation.

The verified Cloudflare preview was promoted as full version
`e93d93c0-ea34-4e40-8c5b-a2010ef4c132`, deployment
`3a6801c1-3a60-44d3-8001-e101d75343dd`. Production browser checks separately
covered apex/`www` navigation and a saved 16,144,950-byte v0.11.0 archive whose
SHA256 matched the original. The evidence root
`runkite-release-v0110-20261215/pages-qualification` retains `completion.json`
and the individual report hashes.

Runtime versions, immutable download bytes, Cloudflare DNS/routes and the demo
backend were unchanged by this rollout. GitHub availability and organization
standing remain Pages dependencies; external fonts, registries and self-hosted
backends remain separate services. Cloudflare promotion remains manual. Use the
[current hosting procedure](../../site-hosting.md), not the historical
December 10 cutover steps, for the next website change.

## v0.11.1: distinguish upload, observation and recovery

The [December 17 publication record](../release-verification-v0111.md) records
why three separate conclusions were necessary. The runner's original OIDC
upload succeeded and its fallback was skipped. A later download lookup returned
HTTP 404, so the job correctly stayed red. Later actual public bytes matched
the original retained distribution, and the existing-version recovery passed.
That recovery skipped uploads; it is not a second OIDC authorization test.

Renewing the expired connection was timed immediately before a genuine planned
release. A fresh Settings observation changed from Pending validation before
publication to Valid after the successful upload. Configuration, lifecycle,
authorization, public availability, signatures and installed behavior are
different evidence. None alone establishes all the others or future success.

Local verification also exposed an offline dependency-cache miss and temporary
public dependency metadata/tarball failures. The cache was populated from exact
tagged locks without lifecycle scripts. A later fresh unrestricted registry
install and signature check passed without an override. No runtime payload,
immutable release or security gate was changed to obtain that result. The
remote causes of those earlier lookup failures are unconfirmed.

The website rollout adds original v0.11.1 bytes while preserving v0.10.0 and
v0.11.0. Three-release fixtures test no-write failure and preservation of older
file inodes. Pages remains independently mounted; Cloudflare still requires
an exact immutable-preview promotion and separate live acceptance.

## A later advisory can block the next source gate

Main CI for #175 failed its Admin audit while its full suite and Review HA
passed. Preserve those distinct results in the
[publication record](../release-verification-v0111.md#later-source-gate-admin-build-dependency).
A functional pass does not override a failed required dependency gate.

The focused repair moves Vite 8.2.4 to available 8.2.6 and its Rolldown closure
to 1.2.19. Both qualified Node profiles pass 292 tests and produce identical
rebuilt UI bytes; the consuming Go-served browser fixture and unchanged audit
policy also pass. The original published release stays immutable. The older
tagged checkout still contains its original development tooling.

The maintainer approved a direct fast-forward main push for this specific
repair to avoid duplicate full CI. That exception does not weaken the main,
Pages or promotion gates or authorize other dependency batches. Qualification
and delivery remain different conclusions. Record actual main acceptance and
live host delivery before closing the rollout issue.

## Named-client coverage can miss download compatibility

The December 17 v0.11.1 reports passed 197 checks using a descriptive
application user agent. Default Python later returned production 403/1010,
while curl and the named client passed and default Python reached independent
Pages. The earlier hash evidence remains valid for its recorded client.

The [compatibility record](../python-download-compatibility.md) records a
per-path BIC exception for public download GET/HEAD only. Edge rejection occurs
before Worker execution, so asset JavaScript cannot repair it. Keep actual
default-client production qualification separate from named-client preview
content checks, without identity fallback on failure.

The maintainer reported deploying the supplied rule. Actual default Python
3.14.8 subsequently passed 198 checks on each production host, including twelve
complete original archives. Independent Pages passed its download checks;
one unrelated stylesheet 503 and a later exact-byte successful retry remain
separate receipts. New loopback regressions preserve default identity even
after redirects and keep real 403 failures failed without another identity.

Personal OAuth still cannot read Config Rules. The template's narrow scope and
the user's deployment report do not independently prove deployed rule order
or global-setting preservation. Application responses outside the download
namespace likewise cannot establish which edge rules matched. A HEAD response
need not contain Content-Length. Record those limits instead of inventing an
expected security rejection or weakening the complete GET/hash acceptance.

## Questions to revisit

- Which failures can interrupt development, documentation and installation at
  the same time? Which copies remain usable without the failed service?
- Is an artifact mirror preserving original release identity or introducing an
  unqualified rebuild? What independently anchors the expected checksum?
- Does automatic deployment validate website delivery only, or has anyone
  accidentally used it as evidence that the software release is available?
- Are rollback records executable and bounded to the changed domain, rather
  than a vague instruction to restore the previous provider?
