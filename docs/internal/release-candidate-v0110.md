# v0.11.0 candidate qualification

Current publication update, December 15: v0.11.0 is published and actual
public-artifact verification is complete for final source
`836f9b51a55a4858e38728fa5fc6388eeec073a8`. Follow the
[publication record](release-verification-v0110.md) for the original failed npm
jobs, exact-tarball personal recovery, successful package-only verification and
separate Cloudflare deployment evidence. The dated preparation snapshots below
retain their original status and are not current publication claims.

Status at the December 15 preparation snapshot: release qualification is in
progress after PR #147 merged. The historical
December 6 local pass below binds its named source and retained artifacts;
it does not qualify the newly updated compiler, modules or artifact bytes.
Source acceptance, fresh affected-artifact qualification and actual publication
remain separate requirements
under [RFE #146](https://github.com/getrunkite/runkite/issues/146).
No v0.11.0 tag, registry upload or published-image verification is established
by this record. The currently verified release remains v0.10.0. Candidate
version metadata and a source merge are separate from release availability.

The branch started at `37db47755cdd1193e7e2124665d806b1ee7cca1e`. Its first
clean candidate and repaired candidate have separate source identities and
results below. Later documentation commits do not change the recorded artifact
origin. Compare the relevant inputs explicitly before carrying a result forward.

## December 15 release preparation snapshot

Following renewed authorization to proceed with the source merge and release,
[PR #147](https://github.com/getrunkite/runkite/pull/147) merged as
[`eafe3c240e9493b798007e8ecf6135352c3aa72a`](https://github.com/getrunkite/runkite/commit/eafe3c240e9493b798007e8ecf6135352c3aa72a)
after all 27 checks passed on head
`0566e2aa7c5abd37a7bccebc247be261be713be0`. This authorization superseded the
earlier instruction to keep the PR draft pending formal GitHub clearance. A
formal Support clearance decision has not been verified; authorization to
proceed is not evidence of such a decision. The draft wording and unchecked
hosted gate in the December 14 pre-push snapshot below retain their historical
scope.

Those passing checks qualify the named source head. They do not qualify this
later preparation edit or freshly rebuilt release artifacts. The README is
included in release archives, so its corrected v0.11.0 upgrade warning is part
of the inputs that must be frozen and checked before publication.

Remaining preparation gates at this snapshot:

- [ ] Confirm post-merge main verification and freeze the final release source.
- [ ] Build and qualify fresh Go 1.26.12 archives and affected images. Verify
  the complete four-archive and six-image-platform release set, with explicit
  input comparisons before reusing other retained consumer or UI evidence.
- [ ] Verify each publishing destination's current authority before publishing.
- [ ] Verify the actual public archives, packages and image variants after
  publication.
- [ ] Publish and verify the tested Cloudflare website bundle separately.

The currently verified release remains v0.10.0. This preparation snapshot does
not establish a v0.11.0 tag, registry upload, published image or website
deployment. Preserve the original December 6 artifacts and December 14 source
evidence; do not relabel them as the new release payloads.

## December 14 source refresh and evidence validity

At the December 14 pre-push snapshot, PR #147 remained draft pending confirmed
GitHub clearance. Public repository
access and working Actions jobs establish operational recovery, not the cause
of the restriction or a staff response to support ticket #5106788.

The unchanged December 14 rerun of head
`969695eb4146e26ce93225936b43449db0cfdfa2` failed against new Go advisories. The
[security refresh](go-security-refresh-20261214.md), under RFE #146, moved the
compiler and paired build images to Go 1.26.12 and the module graph to
`golang.org/x/net` v0.64.0. It also repaired the strict promptfoo dependency
audit. The [deadline](promptfoo-deadline-qualification-20261214.md) and
[API fixture](api-fixture-qualification-20261214.md) records preserve subsequent
timing failures, measured setup costs and an independently reproduced MCP
test-client race. Production behavior, race flags and the 600-second package
limit were retained by those fixture repairs.

Integrate qualified main `8401e4dc1f280c611e42ef463d9a66efff7d8f13`, including
PRs #149, #150 and #148. Both automatic main push workflows passed:
[CI 49344347205](https://github.com/getrunkite/runkite/actions/runs/49344347205)
and [Review HA 49344347493](https://github.com/getrunkite/runkite/actions/runs/49344347493).
Preserve the coordinated 0.11.0 metadata, initial-wait repair, strict runtime
audit workflow and unpublished availability labels. Resolve the changelog and
Security-page additions by retaining both the candidate and security notices.

Refresh gates at this pre-push snapshot, separate from the historical checklist
below. The pushed head's hosted result belongs to its exact
[PR #147 checks](https://github.com/getrunkite/runkite/pull/147/checks), not its
predecessor main revision:

- [x] Integrate the qualified main source and retain the candidate contracts.
- [x] Pass local coordinated-version checks, a source build and the hydrated
  website gate on these integrated inputs.
- [ ] Pass fresh current-head hosted acceptance while keeping this PR draft.
- [ ] Rebuild and qualify the four Go release archives and affected image
  variants with the new compiler/module inputs. Explicitly compare relevant
  inputs before reusing any other consumer, UI or artifact evidence. Ordinary
  PR CI does not produce the complete four-archive/six-image-variant release set.
- [ ] Confirm GitHub clearance and each publisher's current authority before
  any later promotion. No tag, upload, image publication or Cloudflare deployment
  is part of this source refresh.

Local source checks passed on Go 1.26.12 darwin/arm64 with CGO disabled and
Python 3.12.15: coordinated metadata, seven release-version regressions, all
three initial-waiter regressions and a source compilation/version probe.
The smoke binary deliberately reports `uncommitted-integration`; it is not a
version-stamped release archive or a new retained-candidate artifact. The first
version-check attempt used an older default Python without `tomllib`; rerunning
with the supported 3.12 interpreter passed. The hydrated site gate checked
79 HTML pages and 4,534 local references with zero broken links, plus 19 Pages,
12 release-integrity and 52 UI contract tests. All eight original mirror files
were verified before use. No local race or external-provider claim follows
from these scoped checks.

The December 6 Go 1.26.11 archive/image receipts below remain actual historical
passes. They must not be relabeled as current Go 1.26.12 artifacts or repaired
in place. The original eight v0.10.0 mirror files and their tracked manifest
also remain unchanged. This record does not qualify those binaries against
the newer advisories or make v0.11.0 publicly available.

## What this candidate brings together

The eight [control plane hardening slices](control-plane-hardening-plan.md)
connect the same operator path: apply a coherent policy snapshot, constrain
connector destinations, inspect effective process observations, preview and
conditionally publish policy, control uncertain recovery, inspect credential
evidence, investigate an original operation and preserve a bounded evidence file.
The [dependency refresh](dependency-security-refresh-dec2026.md) also requires
new plane/Admin artifacts. Static website publication updates none of those
installed runtime bytes.

These features retain their narrower boundaries. Process posture is not fleet
attestation. Policy preview does not authorize an effect. A publication receipt
is not proof that every HTTP replica applied it. Credential metadata or a Vault
management-token probe is not a database login. An unknown operation is not
business success, failure or permission to retry. A checked evidence collection
does not establish complete history or independent attestation.

## Prior evidence, not version-stamped candidate proof

The [installed-consumer milestone](control-plane-milestone-qualification.md),
RFE #142, passed its recorded local and uploaded hosted three-consumer/five-case
contract. The hosted receipt binds head `6edcd6d`, its captured source inputs,
Go 1.26.11 linux/amd64, Python 3.12.16, Node 26.13.1, PostgreSQL 17.12 and Redis
7.4.12. Its source-built packages still reported 0.10.0. PR #143 merged as
`20cb7949` after all 19 checks passed. Those are actual historical results;
they do not qualify new 0.11.0 package bytes automatically.

The [native Chrome Save qualification](browser-evidence-save-qualification.md),
RFE #144, separately observed Chrome 158.0.8127.37 arm64 on macOS 26.7.1 saving
the real 5,456-byte fixture file. Strict independent verification matched its
bytes and persisted evidence. The runtime/UI inputs tested at `e31a13ba` matched
the 1,015 captured inputs after merge `20cb7949`. Preserve that exact scope and
the historical in-app browser nonpasses. A changed candidate input snapshot
needs its own comparison and affected checks; a version label cannot extend
the earlier browser proof.

Individual CPH records retain their own source, SQL/race, provider and browser
results. Real Vault qualification uses a disposable provider, not production
credentials or database access. Independent security assessment under RFE #52,
sustained production soak and comparative security rankings remain outside this
maintainer qualification.

## First candidate observations and blocking failure

The initial clean candidate was `e32c0b8e247bcdc395b64538b2982ee554bd7c81`, tree
`462c9f8e746a156a94b67133c5b6719f6fb856dc`, version 0.11.0. Its component
results below are genuine passes at that source, not a qualified-candidate claim
or proof for a later repair build:

- All four local snapshot archives passed static inspection and actual binary
  version execution. macOS arm64 was native, macOS amd64 used installed Rosetta,
  and Linux probes used owned Docker execution bases with amd64 emulation on the
  arm64 engine. A version probe does not establish application or HA behavior.
- All three local candidate images on Linux arm64 and amd64 built and passed
  their offline identity, legal-content and runtime contracts. Those are local
  images, not published indexes or managed-dispatch/provider qualification.
- Trivy 0.72.0 scanned all six actual local image archives using its database
  updated `2026-12-06T01:12:45Z`. The normal fixable HIGH/CRITICAL policy with
  `--ignore-unfixed` passed. This is not an all-severity or zero-vulnerability
  claim.
- Fresh package builds and their archive/installed contracts passed: four Python
  runner artifact tests, three Python governance artifact tests, twenty native
  AI SDK governance tests and the Node 22 runner mTLS contract. Exact artifacts,
  versions and package-input hashes remain in the retained receipts.
- The six runtime/example npm lockfile audits passed without exceptions after
  the TypeScript echo example's Zod floor/resolution repair. Registry availability
  is required for these audits. The expired historical Admin exception is not
  active or reused. Fresh source vulnerability checking also passed within its
  recorded scope.

Receipts are under `outputs/runkite-release-v0110-20261206/`: `go-artifacts`,
`images-{arm64,amd64}/{build,runtime,scan}`, `packages` and `source-audit`.
Earlier archive-audit attempts remain separate from the final passing static
audit. No publishing credentials were used by the package build/audit checks.

The first full candidate milestone did not pass. Its native Langflow initial MCP
call could remain waiting after SQL committed a terminal unknown outcome but
the producer context cancelled during finalization before broker close. Server
cleanup then waited on that call. The prior source-slice successes did not expose
this timing boundary. That failed first candidate is retained as history; the
repaired source has separate local results below. It was not relabeled as a pass.

The narrow repair adds an original-record-fenced durable fallback to the initial
waiter shared by MCP, blocking wait and A2A. It polls at 250 ms while retaining
the immediate broker fast path, and owns/cancels its subscription context on
return. Existing reference-retry polling stays at 25 ms. This adds up to roughly
four periodic reads per second per active initial waiter, plus normal reads;
no load benchmark or unchanged-query-cost claim is made. It does not retry
finalization, acknowledge retained work, repeat an effect or turn unknown into
success. The initial checkpoint awaited deterministic, race and native-consuming
proof. The final local results now qualify the narrower scopes below.

## Repaired local candidate qualification

The clean repaired source was `7f1aa74042f832ce162bbd5ec7b8a69987a4e747`, tree
`0d986936f0e9057552dc9bd2803eb7051309071f`, version 0.11.0. Evidence is retained
under `outputs/runkite-release-v0110-final-20261206/`. Later documentation commits
must not silently relabel these built artifacts as a different source.

- Four fresh snapshot archives passed static/member/legal/embedded-asset audits
  and actual version execution from this source. The native macOS arm64,
  Rosetta macOS amd64 and local Docker Linux arm64/amd64-emulation boundaries
  remain explicit. These are private candidate archives, not tagged downloads.
- All six local image variants were rebuilt, passed offline runtime/identity and
  legal checks, and passed Trivy 0.72.0's normal fixable HIGH/CRITICAL policy with
  `--ignore-unfixed`. The database was updated `2026-12-06T01:12:45Z`. Local image
  and scan receipts do not establish a published index or all-severity safety.
- Sixteen targeted Go 1.26.11 Linux arm64 race tests passed with CGO enabled, using
  real SQLite and the in-process broker, with owned container cleanup confirmed.
  This covers the three new waiter guards and thirteen neighboring MCP/retry
  tests, with 9.113 seconds of test execution and 63.79 seconds including compile/run.
  The earlier native Darwin focused ten-test run is a separate non-race result.
  It is not a full API race run, Redis teardown test or hosted amd64 result.
- The fresh installed-consumer milestone passed all fifteen cases: five each
  through Python, TypeScript and native LFX. The main test took 18.79 seconds
  (Go package 19.997 seconds): Python 7.03, TypeScript 2.94 and LFX 8.82 seconds.
  Each retained four effects, one assignment, six original-attempt actions and
  unknown recovery. No replacement dispatch or repeated effect was observed;
  the supervisor confirmed owned backend cleanup.
- That milestone used Go 1.26.11 darwin/arm64 with CGO disabled, Python 3.12.15/
  LangGraph 1.2.25, Node 26.11.0/AI SDK 7.0.155, LFX 1.13.2/MCP 1.30.0 and
  owned PostgreSQL 17.12/Redis 7.4.11. Its 1,196-input source digest was
  `3de792e9021b09a22cbec3ea58fa47e5a1481c3c06affd8f36ec1923000736d3`;
  the receipt digest was
  `1d152b9fcf261950fbd5cb58094445b2cb0aa4707e89927a1d90d8ae549aca35`.
  This remains the loopback fixture profile, not production TLS/database
  authentication, a multi-replica soak or autonomous lease-reaper timing.
- The normal Go source-symbol vulnerability gate exited zero using govulncheck
  1.10.0 and Go 1.26.11, with `vuln.go.dev` database last modified
  `2026-12-04T21:12:45Z`. It reported one module-only advisory, `GO-2026-5932`
  in `golang.org/x/crypto` v0.58.0, without a package/function trace. Separate
  `go list -deps ./cmd/` checks for all four Darwin/Linux arm64/amd64 release
  targets found no affected OpenPGP packages. Their dependency lists/hashes and
  the official advisory reference are retained in `source-audit/receipt.json`.
  This is not a zero-findings, custom-build or all-dependencies-safe claim. No exemption or gate change
  was used. The six npm audits, Zod repair and no-active-exception policy retain
  their exact input evidence from the initial clean candidate.

The four retained package projects have unchanged inputs between `e32c0b8e` and
the repaired source. `retained-package-input-equivalence.json` records the shared
input digest `6845e0da70ff0caa0fa05c01d12c4526cd11bd448b7694cc74a6007698b8bccd`.
Their existing archive, three Python governance and twenty native AI SDK
governance contracts therefore remain tied to those unchanged package inputs.
No publishing credential was used by those builds.

The retained npm runner tarball exactly matched the fresh installed milestone
tarball, SHA-256
`376d0b7cc3c3ead282e32173f5fd20f4c3dc53069d8838f3e70f37c347b051e4`.
Direct mTLS tests consumed that retained tarball with the repaired plane on
Node 22.19.0 and 26.11.0. The retained Python wheel's container SHA-256,
`bb202d6008ad2be1488a06af01cde3afb87b2fa8222b673fdba364162c582ae0`,
differed from the fresh consumed wheel's
`db70a788ff5f3d82b2de166ff227a1e81d456e66b45f19c306b91b136f47501e`.
All sixty members, including metadata and legal bytes, matched independently.
This is member-content equivalence, not an identical wheel-container claim.

Subscription cleanup is deliberately narrower than backend-wide removal. The
waiter cancels its owned subscription context on return. Redis honors that
context; the current in-process broker retains its subscription until broker
close. The tests do not prove every backend resource was independently removed.
The 250 ms fallback adds reads; no load benchmark, unchanged-cost claim or hard
end-to-end response SLA has been established.

[PR #147](https://github.com/getrunkite/runkite/pull/147) tracks final hosted
acceptance of this candidate. PR #145's earlier API-package aggregate ten-minute
budget failure had no observed earlier assertion failure; its unchanged rerun
must be assessed through the [live checks](https://github.com/getrunkite/runkite/pull/145/checks),
not a stale documentation snapshot. Local results do not establish final hosted
approval. Required current-head checks, review and each destination's publishing
authority remain live promotion gates. No tag or publication is authorized or
established by this record.

The final machine summary,
`outputs/runkite-release-v0110-final-20261206/qualification-summary.json`,
validates the source-bound receipt hashes and counts. It records
`local_gates_passed_pending_hosted_and_publishing`, not a published release.
Any later documentation-only commit needs an explicit comparison of the
relevant runtime/artifact inputs before carrying these results forward.

## Upgrade sequence

This is the coordinated v0.11.0 upgrade plan from v0.10.0. Use matching
verified v0.11.0 artifacts. Do not use an older binary to apply new release
configuration. Operators upgrading from an earlier release must also retain
their starting version's [assignment identity and accounting prerequisites](release-candidate-v0100.md#upgrade-sequence).

1. Plan a maintenance window. Pause submissions, cron dispatch, affected MCP
   callers and app-owned continuations. Drain assignments and stop every
   database/queue writer, including HTTP replicas, background jobs and custom
   integrations. Retain restorable database, queue and native-receipt backups.
   Preserve uncertain effects and their target-side correlations for review.
2. With writers stopped, run `runkite db upgrade` using the matching verified
   v0.11.0 plane. The policy history ledger requires Postgres/SQLite migration
   24 or MySQL migration 25. Earlier identity/accounting migrations remain
   prerequisites. Keep writers stopped if upgrade fails. Do not repair it by
   editing migration stamps or guessing history lineage/actors.
3. Replace all cooperating policy writers and HTTP replicas with the same
   qualified source/artifacts. Deploy matching plane and runner versions and
   update custom engine/store/transport integrations as required by their
   contracts. New cooperative SQL fences cannot constrain an old writer or
   direct SQL. One successful GET or schema upgrade does not prove rollout.
4. Enable strict permissions and use explicit verified Admin authority for global
   policy, provider inspection and evidence export. Keep tenant Review scoped.
   Preserve historical approvals; obtain a fresh decision/review when the active
   policy identity no longer matches. App-owned code keeps its deadlines,
   continuation and idempotency. Publication does not revoke work already
   executed or automatically undo an uncertain operation.
5. Inspect each serving process's applied policy identity and check/apply times.
   A committed SQL publication and its local application are separate facts.
   Investigate stale/failed synchronization without replacing last-good policy
   or treating missing data as a passing control. Missing deployment/worker
   qualification remains Unknown.
6. Review connector destination profiles before enabling their opt-in guards.
   Use trusted configuration, explicitly allowed private destinations where
   intended, normal TLS validation and the tested credential binding. Review
   registered lease metadata separately from provider inspection and actual
   service access. A synthetic fixture secret is not proof of a production one.
7. Choose `reclaim` or `reconcile` deliberately for each managed agent. New runs
   capture that intent at admission. Inspect unknown outcomes against downstream
   evidence before an intentional retry; changing current configuration does
   not rewrite an existing run's frozen recovery intent.
8. Resume traffic only after the upgraded deployment, original-record authority
   and required reconciliation have been checked. Pin both plane and runner
   image tags or digests explicitly. The chart defaults use mutable `latest`;
   that tag is not the candidate or a proof of matching versions.

Policy content rollback and release rollback solve different problems. The Admin
rollback flow conditionally publishes historical After-content as a new SQL
generation; it does not downgrade schema, restore every prior effect or remove
the new binary requirements. A software/schema rollback needs stopped writers,
a reviewed backup restore and reconciliation. Never restore old authority merely
to make an earlier approval usable again. See the
[operator upgrade chapter](../ops-runbook.md#v0110-policy-authority-upgrade).

## Qualification gates

This is the historical December 6 checklist. Checked items below refer only to
the named local candidate and retained package
input equivalence above. Unchecked broader runtime/UI, hosted and publishing
conditions remain open. An earlier green PR, a built image or saved configuration
is not a substitute for a gate's actual result.

- [x] Recorded local candidate source: record the clean commit/tree, actual version metadata and
  executable/embedded-asset hashes. Pass the coordinated version/tag checks,
  release-helper regressions and actual GoReleaser configuration validation.
- [ ] Runtime and schema: run the required Go/API/command and race suites,
  affected SQL backend/migration tests, policy authority/publication regressions
  and recovery/evidence checks on the final inputs. Record exact versions,
  authentication, topology, platforms, skips and duration limits.
- [x] Installed consumers: build fresh 0.11.0 Python and npm distributions,
  verify their installed bytes outside the checkout and exercise the relevant
  native worker/helper contracts. Record which SDK profiles and backend pairs
  actually ran. Preserve the Langflow/app-owned execution boundary.
- [ ] Admin and documentation: pass UI tests/lint/build and confirm the actual
  embedded assets. Check the affected operator views, static handbook and local
  links. Keep actual-browser evidence separate from parser/unit tests, source
  comparisons and platform compatibility claims.
- [x] Versioned archives: build all four Darwin/Linux arm64/amd64 archives from
  the candidate source. Inspect regular members, architecture, licenses/notices,
  checksums, exact README/OpenAPI bytes and embedded Admin membership. Execute
  each archive's version probe with native versus emulated execution explicit.
- [x] Versioned packages/images: validate both npm packages, both Python
  wheel/sdist pairs and all three image repositories on Linux arm64/amd64.
  Verify versions, runtime/CLI contracts, legal content and immutable digests.
  Keep build success, runtime smoke checks and vulnerability scans separate.
- [x] Local security gates: run current package/image/source checks under their normal
  policies. Do not renew the expired v0.10.0 Admin advisory exception or weaken
  a gate to obtain a candidate pass. Record residual findings and scan scope.
- [ ] Hosted qualification: pass required CI and relevant qualification workflows
  on the final pushed/merged source. Retain actual receipts and logs. Explain
  any source or harness difference from earlier passing evidence.
- [ ] Publishing readiness: inspect each destination's ownership and authority
  through the personal maintainer account without exposing credentials. Saved
  Trusted Publisher configuration is not a fresh upload test. Preserve the
  v0.10.0 npm runner OIDC failure as history until the new release context supplies
  its own observed result.

Maintainer evidence will be retained under
`outputs/runkite-release-v0110-20261206/`. The local source/tree, component and installed-consumer receipts and their
exact limits are recorded above. Broader hosted and publishing-readiness results
remain open. Attach actual observations before changing another checkbox; do
not infer them from this checklist.

## Publication remains separate

Qualification does not create or push a release tag. After explicit release
authorization, publication still needs its own immutable tag/source and evidence:
four actual GitHub archive downloads plus checksums and OpenAPI assets; the
actual npm/PyPI distributions; all six published image platform variants; and
the actual authentication path used by every publisher. Verify the downloaded
bytes and runtime identity, not only an upload acknowledgement or a green job.

Only then promote the shipped changelog, README/homepage release links, pinned
quickstart, installation guides and current availability labels together. Keep
integration applications and qualification scripts checkout-only where that is
their actual packaging boundary. Public static-site/Cloudflare deployment,
protocol mirroring and the shared Admin demo are separate services; no runtime
or registry availability follows from a successful site deployment.
