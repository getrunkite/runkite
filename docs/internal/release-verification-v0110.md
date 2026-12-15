# v0.11.0 publication verification

Status on December 15, 2026: the actual v0.11.0 runtime artifacts passed
verification. Eight GitHub release files, all four executable archives, four
registry projects with six distribution files, four installed-consumer
contracts and six container platform variants passed their recorded gates.
The original release run failed its npm verification. A separate package-only
recovery passed after personal publication of the exact retained runner tarball.
This does not establish that runner npm OIDC publishing is repaired.

Cloudflare download bootstrap version
`77edb5d3-bfd6-4bb3-813b-04dafa1e9f76` was promoted at 100% after preview and
browser-save checks. Apex and `www` each passed 186 HTTP checks, including all
eight complete archives across v0.10.0 and v0.11.0. The bootstrap deliberately
preserved existing production page bytes. Updated release pages follow their
own exact-version preview, source CI and production-promotion checks. The
[deployment record](../../deployment/README.md) and its linked follow-up PR
keep those website observations separate from runtime publication.

## Source and the release boundary

The annotated `v0.11.0` tag identifies commit
`836f9b51a55a4858e38728fa5fc6388eeec073a8`, tree
`7dbc1b92144c2a8770b3d2ab178a2757a3e43e8e`. The tag object is
`9f995499cc73740c1722162f59a2dfe0aa8a1b63`. Its tagger is Sharan Harsoor;
the GitHub actor is personal account `sharanharsoor`.

[PR #147](https://github.com/getrunkite/runkite/pull/147) merged after all
27 checks passed. [PR #148](https://github.com/getrunkite/runkite/pull/148)
contained the separately tested Cloudflare recovery source.
[PR #151](https://github.com/getrunkite/runkite/pull/151) corrected the upgrade
warning bundled in release archives. Its final merge passed all 13 main checks,
including [full CI](https://github.com/getrunkite/runkite/actions/runs/49378146448)
and [Review HA](https://github.com/getrunkite/runkite/actions/runs/49378146920).
Later website/documentation commits do not change the release tag or payloads.

The maintainer authorized proceeding without waiting for formal Support
clearance. Public access and successful Actions runs do not establish that
GitHub Support explicitly cleared the organization, confirmed appeal routing
or explained its flag. The appeal remains separate. The normal tag push
succeeded after the managed scanner reported a tooling fault and allowed the
push without scanning. No scanner override was used; that push is not a
successful secret-scan result.

## Why qualification was repeated

The retained December 6 candidate artifacts used Go 1.26.11. Subsequent
compiler/dependency changes required fresh evidence rather than relabeling an
older pass. Four fresh local archives and six local image variants passed
bounded runtime and unchanged vulnerability gates. The archived binaries and
actual plane-image binaries identify Go 1.26.12 and
`golang.org/x/net v0.64.0`. Fresh Admin output matched the tracked embedded
assets. Publication rebuilds artifacts, so the actual public files and image
digests were checked separately afterward.

macOS arm64 ran natively; macOS x86_64 used installed Rosetta. Linux arm64 ran
on the local matching Docker VM; Linux x86_64 used userspace emulation on that
arm64 VM. These are not native Linux AMD64 results, production HA qualification
or an independent security assessment. Deployment posture and actual provider
or database access retain their documented Unknown/unsupported boundaries.

## Actual publication and recovery

The original tag-push [Release run](https://github.com/getrunkite/runkite/actions/runs/49385840049)
is the publication controller. Its Go, Docker and both PyPI jobs succeeded;
both npm jobs failed final public verification. A continued OIDC step's green
conclusion is not evidence of a successful authentication exchange.

[GitHub release 482260586](https://github.com/getrunkite/runkite/releases/tag/v0.11.0)
contains four archives, the original checksum file and three OpenAPI documents.
All eight actual public files passed size/digest checks. Legal files, README,
all three schemas and the 19 embedded Admin assets match the immutable source.
All four binaries have expected compiler, module, version and source metadata,
and all four passed version execution in the environments described above.

All four registry projects report version 0.11.0 with matching latest pointers.
Both PyPI wheels and source distributions, and both npm tarballs, match the
original retained CI files byte for byte, including regular members, modes,
source, legal files and README. The two generated governance files were also
independently derived with locked TypeScript 7.0.2. Installed checks passed for:

- Python runner wheel and source distribution, with actual CLI/import checks.
- Python governance wheel and source distribution with optional Microsoft
  function middleware.
- npm governance with its native AI SDK fixture.
- npm runner with the actual public native control-plane binary over strict
  mTLS, including its installed-consumer contract.

These bounded contracts do not certify every optional framework or application.
Three earlier installed results were reused only after all five public input
files were explicitly compared with the final four-project verification.
The npm runner's first installed attempt lacked a required public packument in
its offline cache. The corrected attempt warmed exact anonymous registry inputs
without lifecycle scripts, then passed offline. The earlier failed result was
preserved instead of silently overwritten.

PyPI runner publication exercised its project token; PyPI governance exercised
OIDC. Governance npm's OIDC upload succeeded, but its immediate public read
returned HTTP 404. A later original-manifest check returned `already_matching`.
Runner npm OIDC returned `ENEEDAUTH`; its configured fallback returned `E404`.
Personal account `sharanharsoor` then published the retained runner tarball with
npm's interactive verification, with publication lifecycle scripts disabled.
Its SHA256 is
`b31673dee2ab2285224d60df74752462baa3d71641523b6606d2efd635a4471a`.
All 63 regular members match the tagged package source and retained archive.

The intended [package-only recovery](https://github.com/getrunkite/runkite/actions/runs/49467965074)
passed, bound to original run `49385840049` and final source `836f9b51`.
Both npm projects and both PyPI projects took matching-existing verification
paths. The npm jobs rebuilt verification tarballs from the validated original
source and confirmed matching public bytes; both upload paths were skipped.
PyPI verified original retained files without rebuilding. Go/image jobs were
skipped, and no public artifact was republished. Keep the original failed run as history. Because no new runner
OIDC upload occurred, its automated publishing authority remains unverified
and should be repaired/qualified before a future unattended release.

The three public image indexes match the successful original Docker job's
push-log digests, and their latest pointers match those versioned indexes.
All six exact platform manifests were pulled and passed runtime identity,
UID/legal checks and applicable native LangGraph/AI SDK probes. Both actual
plane-image binaries passed compiler/module extraction. Fresh Trivy database
scans passed the unchanged HIGH/CRITICAL, ignore-unfixed gate. No advisory
exception was renewed and no scan threshold was reduced.

The Runner Protocol mirror's root tree matches the tagged `runner-protocol`
subtree, `c7c8b77e3a21f4fef2da9d38bc39981a38e85b29`. No mirror push was
needed. This comparison does not exercise its saved publishing credential.

## Operational failures and reusable lessons

The Docker API initially stopped responding; a later automated engine start
reached Linux but failed AMD64 translation. A normal OrbStack start by the
maintainer restored runtime probes. Preserve those failed attempts as local
engine failures, not artifact failures or passing results. Test the actual
architecture path after recovery, rather than treating a running app as proof
that translated containers work.

Docker 29's containerd image store reported the exact platform manifest as its
local image ID. The private checker originally assumed a config digest and
rejected this valid representation. Its correction accepts only the expected
config digest or the expected platform digest with a matching descriptor;
repository digest, platform and source checks remain required. Five regression
cases accept both valid representations and reject three tampered identities.
Owned-container cleanup was verified after the final run.

Saved credentials, configured publishers, a successful upload and actual public
consumption are distinct observations. Recovery should verify immutable bytes
from the original source/run before retrying publication. A green verify-only
recovery does not repair the authentication path that failed earlier.

The maintainer evidence set `runkite-release-v0110-20261215` retains failed
attempts, public manifests, runtime outputs and a passing aggregate receipt.
The aggregate binds source/tree, counts and individual receipt hashes;
credentials are excluded. CI workflow links above provide public controller
history. The receipt records its collection environment rather than attesting
to a later production deployment.

## Website and immutable download publication

Cloudflare is a separate deployment. Tags, package uploads, source merges and
GitHub Pages runs do not automatically update it. The download manifest was
derived from actual release metadata, not rebuilt archives. All v0.10.0 URLs,
payloads, headers and its original manifest are preserved.

The preparation helper validates every selected version before any file is
created. It rejects immutable-file changes, symlinks, redirects, size/digest
errors, invalid asset identities and checksum disagreement. Flat offline input
requires an explicit version because checksum/schema names overlap. Default
canonical fetching hydrates both versions. The acceptance checker validates
both local sets before HTTP and checks all sixteen public files, all eight full
archives, MIME/attachment/immutable delivery, references and negative paths.

New canonical download paths had to exist before clean source CI could fetch
them. A seed bundle preserved existing production HTML bytes and added only
verified v0.11.0 downloads. Preview and both production origins passed 186
checks each. Real browser saves of macOS arm64 archives matched all 15,536,966
v0.10.0 bytes and 16,144,950 v0.11.0 bytes to their recorded SHA256 values.

Cloudflare version metadata initially said a preview existed, but the Worker
had preview URL routing disabled. The first version URL returned 404. Enabling
preview URLs made the exact version reachable. The official trigger command
applied that setting, then exited unsuccessfully when an unnecessary identical
routes update lacked permission. It was not reported as a fully successful
command. Actual version HTTP checks, production routes and complete downloads
were verified afterward. No DNS change or broader route permission was needed.

Use the [hosting runbook](../site-hosting.md#version-preview-and-promotion) for
updated website versions. Keep `d8f5e365-3c6b-40ab-b469-180b8cec20ad` as the
original recovery rollback point and the seed version above as the next safe
rollback point. Final updated-page preview/promotion receipts belong to the
website follow-up PR. Do not treat the production workers.dev host as staging.
The separate demo backend and DNS records remain outside this static release.

## Upgrade requirements and remaining boundary

Stop policy/database and queue writers, retain restorable backups, apply
Postgres/SQLite migration 24 or MySQL migration 25 and use matching enforcing
planes, runners and custom integrations. Review each agent's crash-recovery
policy and reconcile uncertain external effects. Follow the tagged
[upgrade sequence](https://github.com/getrunkite/runkite/blob/v0.11.0/docs/internal/release-candidate-v0110.md#upgrade-sequence).
Binary replacement alone is insufficient; automatic SQL downgrade is refused.

All runtime artifact publication gates recorded here passed. Future work
includes qualifying runner npm automated publishing authority. Independent
assessment, deployment-specific access, HA/soak and experimental integration
limits remain separate from this release's bounded evidence.
