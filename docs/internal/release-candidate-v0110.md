# v0.11.0 candidate qualification

Status: unpublished candidate preparation and final qualification in progress
under [RFE #146](https://github.com/getrunkite/runkite/issues/146).
No v0.11.0 tag, registry upload or published-image verification is established
by this record. The currently verified release remains v0.10.0. Candidate
version metadata and a source merge are separate from release availability.

The qualification branch starts at `37db47755cdd1193e7e2124665d806b1ee7cca1e`.
That starting identity is not the final candidate commit: coordinated version
metadata, release instructions and this record are being prepared together.
Record the final commit/tree and executable-input hashes before attaching new
artifact results. Do not relabel an older build as that later source.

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
this timing boundary. Whole-candidate qualification remains blocked pending the
repair and new final-source receipts.

The narrow repair adds an original-record-fenced durable fallback to the initial
waiter shared by MCP, blocking wait and A2A. It polls at 250 ms while retaining
the immediate broker fast path, and owns/cancels its subscription context on
return. Existing reference-retry polling stays at 25 ms. This adds up to roughly
four periodic reads per second per active initial waiter, plus normal reads;
no load benchmark or unchanged-query-cost claim is made. It does not retry
finalization, acknowledge retained work, repeat an effect or turn unknown into
success. Deterministic red/green, replacement-row and cancellation guards,
race checks and native consuming qualification are pending at this checkpoint.

## Upgrade sequence

This is the candidate upgrade plan from v0.10.0. Do not install an unpublished
version through a registry command or use an older binary to apply new source
configuration. Operators upgrading from an earlier release must also retain
their starting version's [assignment identity and accounting prerequisites](release-candidate-v0100.md#upgrade-sequence).

1. Plan a maintenance window. Pause submissions, cron dispatch, affected MCP
   callers and app-owned continuations. Drain assignments and stop every
   database/queue writer, including HTTP replicas, background jobs and custom
   integrations. Retain restorable database, queue and native-receipt backups.
   Preserve uncertain effects and their target-side correlations for review.
2. With writers stopped, run `runkite db upgrade` using the matching qualified
   candidate plane. The policy history ledger requires Postgres/SQLite migration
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

The gates below are pending until final-source receipts are attached. An earlier
green PR, a built image or saved configuration is not a substitute for the named
test or its result.

- [ ] Final source: record the clean commit/tree, actual version metadata and
  executable/embedded-asset hashes. Pass the coordinated version/tag checks,
  release-helper regressions and actual GoReleaser configuration validation.
- [ ] Runtime and schema: run the required Go/API/command and race suites,
  affected SQL backend/migration tests, policy authority/publication regressions
  and recovery/evidence checks on the final inputs. Record exact versions,
  authentication, topology, platforms, skips and duration limits.
- [ ] Installed consumers: build fresh 0.11.0 Python and npm distributions,
  verify their installed bytes outside the checkout and exercise the relevant
  native worker/helper contracts. Record which SDK profiles and backend pairs
  actually ran. Preserve the Langflow/app-owned execution boundary.
- [ ] Admin and documentation: pass UI tests/lint/build and confirm the actual
  embedded assets. Check the affected operator views, static handbook and local
  links. Keep actual-browser evidence separate from parser/unit tests, source
  comparisons and platform compatibility claims.
- [ ] Versioned archives: build all four Darwin/Linux arm64/amd64 archives from
  the candidate source. Inspect regular members, architecture, licenses/notices,
  checksums, exact README/OpenAPI bytes and embedded Admin membership. Execute
  each archive's version probe with native versus emulated execution explicit.
- [ ] Versioned packages/images: validate both npm packages, both Python
  wheel/sdist pairs and all three image repositories on Linux arm64/amd64.
  Verify versions, runtime/CLI contracts, legal content and immutable digests.
  Keep build success, runtime smoke checks and vulnerability scans separate.
- [ ] Security gates: run current package/image/source checks under their normal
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
`outputs/runkite-release-v0110-20261206/`. The final commit/tree, source/artifact
hashes, completed gate receipts, exact runtime versions and remaining
qualification limits have not yet been filled in. Attach those observations
before changing a checkbox; do not infer them from this checklist.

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
