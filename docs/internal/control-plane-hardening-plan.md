# Control plane hardening plan

## Current status on December 15, 2026

The eight planned slices and their bounded milestone/browser qualification are
merged and included in the verified v0.11.0 runtime artifacts. The
[publication record](release-verification-v0110.md) supersedes the dated
release-pending observations below. The README follow-up merged through
[PR #154](https://github.com/getrunkite/runkite/pull/154) after all 13 PR checks
passed. It does not change the published runtime artifacts.

Use the [ordered maintenance tracker](maintenance-tracker.md) for remaining
publication automation, independent GitHub Pages delivery, older issue
acceptance and external review. Completion of the eight slices does not imply
completion of every older RFE, production soak or independent assessment.

## Historical implementation status on December 6, 2026

Status: CPH-01 merged in PR #112. CPH-02 merged in PR #114 as `0b8ae600`.
CPH-03 merged in PR #116 as `557657ef`, after all 18 hosted checks passed.
CPH-04A merged through PR #118 as `78ee6c4a`, after all 18 checks passed:
detached preview only. CPH-04B1 merged through PR #120 as `e80a2809` after all
18 checks passed. CPH-04B2 merged through PR #122 as `7a7f8f6b` after all
18 checks passed. CPH-04B3 merged through PR #124 as `ad78e032` after all
18 checks passed, under [RFE #123](https://github.com/getrunkite/runkite/issues/123).
CPH-04B4 implements conditional publication and content rollback under
[RFE #125](https://github.com/getrunkite/runkite/issues/125), with bounded local
qualification passed. It merged through [PR #126](https://github.com/getrunkite/runkite/pull/126)
as `64fccb15` after all 18 checks passed; all nine observed post-merge workflows,
including CI and Pages, succeeded. CPH-05 has bounded local runtime, SQL/race,
four consuming-worker profiles and Admin/browser qualification under
[RFE #127](https://github.com/getrunkite/runkite/issues/127), merged through
[PR #128](https://github.com/getrunkite/runkite/pull/128) as `0d930c0b` after all
20 checks passed on `91c696c`. CPH-06A adds metadata-only credential evidence
under [RFE #129](https://github.com/getrunkite/runkite/issues/129), with bounded
local qualification passed. PR #130 merged as `9797051d` after all 18 hosted
checks passed. CPH-06B implements opt-in Vault management-token inspection under
[RFE #131](https://github.com/getrunkite/runkite/issues/131), with separate
bounded local qualification passed. [PR #132](https://github.com/getrunkite/runkite/pull/132)
merged as `e15f604a` after all 18 hosted checks passed. The separate
[real Vault qualification](vault-live-qualification.md) under
[RFE #133](https://github.com/getrunkite/runkite/issues/133) has bounded local
14-case race and actual Admin/Review browser qualification on frozen Linux arm64
source. The first blocking hosted amd64 job on PR #137 (`8134e71`) failed at
private evidence-file ownership/report consumption. Its corrected cold-cache
local race run passed all 14 cases while preserving private readable evidence,
and corrected actual Admin/Review browser qualification passed against the same
source. The corrected hosted Ubuntu amd64 race job then passed all 14 cases on
`9e99326`; all 18 checks succeeded and [PR #137](https://github.com/getrunkite/runkite/pull/137)
merged as `4a952fd5`. See the [hosted qualification evidence](vault-live-qualification.md#hosted-amd64-qualification-and-merge)
and [recorded failure boundary](vault-live-qualification.md#hosted-correction-private-evidence-must-reach-its-consumer).
CPH-07's first read-only investigation slice is implemented under
[RFE #138](https://github.com/getrunkite/runkite/issues/138), with bounded local
Go/race, UI/browser and schema/static qualification passed. [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending. CPH-08 scoped evidence merged through
[PR #141](https://github.com/getrunkite/runkite/pull/141) as `5c56189d`, after all
19 hosted checks passed on `cad61bf`, under
[RFE #140](https://github.com/getrunkite/runkite/issues/140). Cross-feature
[installed-consumer milestone qualification](control-plane-milestone-qualification.md)
passed its bounded local artifact-fresh run under
[RFE #142](https://github.com/getrunkite/runkite/issues/142). Its uploaded hosted
receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all
19 checks passed; runtime release remains pending. Other provider checks retain their separate contracts.
Runtime release remains deferred.
Updated 6 December 2026.

Strengthen Runkite's shared authority and operations boundary across existing
frameworks. Start by making policy synchronization reliable, then make
enforcement, policy changes, recovery and investigation easier to verify.
Langflow provides useful implementation patterns; its workflow editor, runtime,
identity integrations and component catalog should remain separate products.

## Source and evidence

The Runkite baseline is public main
[`8087ace`](https://github.com/getrunkite/runkite/commit/8087ace52aa752dfd21c75ab06919752b552daff),
version 0.10.0. Its tree was compared locally with the inspected `6777806`
checkout and is identical. Langflow references pin the `release-1.14.0`
candidate at
[`a9ddf9a`](https://github.com/langflow-ai/langflow/commit/a9ddf9ab6770c510d2913f4e0653d0002275ca7d).
The cited candidate code is not proof of availability in every stable Langflow
installation. The later candidate changes were inspected without changing our
outstanding upstream PR branch.

This is a bounded source review of policy, identity, connections, outbound
transport, worker recovery, human continuation, audit and operator surfaces.
The original review proposed the failure scenarios and acceptance tests below.
CPH-01 now has deterministic red/green and bounded SQL-replica evidence in its
[implementation record](policy-overlay-synchronization.md#qualification-and-remaining-release-gates).
CPH-02 and CPH-03 have their own bounded qualification and merged source.
CPH-04A is a preview-only implementation with bounded local qualification.
The merged CPH-04B2 foundation adds internal conditional storage and recorded history;
CPH-04B3 applied authority merged through PR #124. CPH-04B4 conditional
publication/rollback merged through PR #126 after all 18 checks passed, with
post-merge workflows successful. CPH-05 has separate bounded local runtime,
SQL/race, four actual consuming-worker profiles and Admin/browser qualification;
hosted CPH-05 CI passed all 20 checks and PR #128 merged as `0d930c0b`.
CPH-06A metadata-only credential evidence has separate local qualification;
PR #130 merged as `9797051d` after all 18 checks passed. CPH-06B adds a
separate explicit Vault token snapshot check with bounded local qualification,
merged through PR #132 as `e15f604a` after all 18 checks passed. Real Vault
qualification under RFE #133 passed locally on Linux arm64 with actual Vault
2.2.2. Its blocking hosted amd64 job passed all 14 race cases, and PR #137
merged as `4a952fd5` after all 18 checks passed. CPH-07's first read-only slice
under RFE #138 has bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending. CPH-08 is implemented as an Admin-only bounded first-slice evidence export,
with bounded local qualification passed. PR #141 merged as `5c56189d` after all
19 hosted checks passed. The cross-feature milestone passed its bounded local
artifact-fresh run, and its uploaded hosted receipt passed on head `6edcd6d`.
PR #143 merged as `20cb7949` after all 19 checks passed; runtime release remains
pending.
Runtime release remains deferred. Earlier results do not qualify
the later slices. No production access, live credential
checks or comparative security benchmark was performed.

## Existing capabilities to retain

Runkite already has external identity integration, authenticated workloads,
run incarnation and generation fencing, scoped specialist callers, connector
grants, argument predicates, bound approvals and review quorum, optional
required audit, action evidence and its delivery outbox, Vault database leases,
constrained token exchange, offline policy fixtures and an experimental external
execution bridge. These are existing foundations, not new roadmap features.

Langflow also implements substantial runtime and governance functionality.
Relevant patterns include an immutable policy bundle with conditional
publication, explicit worker-loss replay policy, connection lifecycle and
health separation, caller-specific capabilities, and a filtered audit feed.
Its OSS authorization extension point requires an enforcement plugin; its
catalog restrictions are a separate enforced mechanism. Neither a capability
flag nor a hidden button establishes a security boundary.

Runkite's differentiation should be a verifiable contract that works across
supported native framework runners and explicitly integrated application loops.
Direct runner network calls and tools that skip the gate remain outside that
contract. Model content scanning, universal provider egress control and arbitrary
code sandboxing do not follow from these proposals.

## Tracking and implementation order

CPH-01 through CPH-08 are local proposal identifiers, not GitHub issue numbers.
The existing identity and distribution RFEs are #45 through #52; #53 separately
tracks dependency maintenance. CPH-01 is tracked by
[RFE #111](https://github.com/getrunkite/runkite/issues/111), closed by
[PR #112](https://github.com/getrunkite/runkite/pull/112). CPH-02 is tracked by
[RFE #113](https://github.com/getrunkite/runkite/issues/113), merged by
[PR #114](https://github.com/getrunkite/runkite/pull/114). CPH-03 is tracked by
[RFE #115](https://github.com/getrunkite/runkite/issues/115), merged by
[PR #116](https://github.com/getrunkite/runkite/pull/116). CPH-04A is tracked by
[RFE #117](https://github.com/getrunkite/runkite/issues/117). Create and link an
actual RFE at the start of each further approved implementation slice. Keep related qualification under
[RFE #47](https://github.com/getrunkite/runkite/issues/47) and independent review
under [RFE #52](https://github.com/getrunkite/runkite/issues/52), without treating
these new features as completion of either RFE.

1. **CPH-01: apply one complete policy snapshot before acknowledging it.**
   Merged by [PR #112](https://github.com/getrunkite/runkite/pull/112) after all
   18 hosted checks passed on `2abbf81`; release remains pending.
2. **CPH-02: enforce explicit connector destination policy at the network dial.**
   Merged through [PR #114](https://github.com/getrunkite/runkite/pull/114) under
   [#113](https://github.com/getrunkite/runkite/issues/113);
   candidate qualification is tracked in the [design record](connector-destination-policy.md).
3. **CPH-03: report effective enforcement and its freshness.**
   Merged through [PR #116](https://github.com/getrunkite/runkite/pull/116) as
   `557657ef` after all 18 checks passed; see the
   [implementation record](effective-security-posture.md). Runtime release pending.
4. **CPH-04: preview and publish versioned policy changes.** CPH-04A implements
   preview only under [#117](https://github.com/getrunkite/runkite/issues/117),
   merged through [PR #118](https://github.com/getrunkite/runkite/pull/118) as
   `78ee6c4a` after all 18 checks passed; see its [record](policy-change-preview.md).
   CPH-04B1 merged through [PR #120](https://github.com/getrunkite/runkite/pull/120)
   as `e80a2809`, with all 18 checks passed. CPH-04B2 implements the internal
   conditional SQL head/history foundation and read-only Admin history under
   [RFE #121](https://github.com/getrunkite/runkite/issues/121), merged through
   [PR #122](https://github.com/getrunkite/runkite/pull/122) as `7a7f8f6b`, all 18
   checks passed. CPH-04B3 applied SQL authority binding is under
   [RFE #123](https://github.com/getrunkite/runkite/issues/123), merged through
   [PR #124](https://github.com/getrunkite/runkite/pull/124) as `ad78e032` after all
   18 checks passed. CPH-04B4 conditional publication/content rollback is under
   [RFE #125](https://github.com/getrunkite/runkite/issues/125), with bounded local
   qualification passed in its [record](policy-publication-and-rollback.md), merged
   through PR #126 as `64fccb15` after all 18 checks passed. All nine observed
   post-merge workflows succeeded. Runtime release remains pending.
5. **CPH-05: make automatic execution after worker loss an agent policy.** Trusted
   frozen reclaim/reconcile modes and explicit unknown outcomes have bounded
   local runtime, SQL/race, four actual consuming-worker profiles and Admin/browser
   qualification under [RFE #127](https://github.com/getrunkite/runkite/issues/127).
   PR #128 merged as `0d930c0b` after all 20 hosted checks passed; runtime
   release remains pending. See the [record](crash-recovery-policy.md).
6. **CPH-06: distinguish credential configuration, lifecycle and verified health.**
   CPH-06A metadata-only evidence is under [RFE #129](https://github.com/getrunkite/runkite/issues/129),
   with [bounded local qualification](credential-health-evidence.md#qualification-and-remaining-gates)
   passed. PR #130 merged as `9797051d` after all 18 checks passed. CPH-06B
   implements explicit Vault token inspection separately under RFE #131, merged
   through PR #132 as `e15f604a` after all 18 checks passed. RFE #133 tracks its
   [isolated real-provider qualification](vault-live-qualification.md), passed
   locally with 14 race cases and actual Admin/Review browser evidence. Hosted
   amd64 qualification also passed all 14 race cases; PR #137 merged as
   `4a952fd5` after all 18 checks passed.
7. **CPH-07: join existing records into an operation investigation view.**
   Implemented first slice under [RFE #138](https://github.com/getrunkite/runkite/issues/138)
   adds exact-identity, bounded metadata projections. Bounded local Go/race,
   actual Admin/Review browser, UI and schema/static qualification passed;
   [PR #139](https://github.com/getrunkite/runkite/pull/139) merged as `d2a7ad93`
   after all 19 hosted checks succeeded. Runtime release remains pending. See the [record](operation-investigation.md).
8. **CPH-08: provide bounded, scoped evidence downloads.**
   First slice is source work under [RFE #140](https://github.com/getrunkite/runkite/issues/140):
   Admin-only, one tenant/investigation, one bounded NDJSON batch with a mandatory
   terminal completeness record. See the [engineering record](scoped-evidence-export.md).
   Bounded local qualification passed. PR #141 merged as `5c56189d` after all
   19 hosted checks passed. Cross-feature milestone local qualification passed
   under RFE #142. Native Chrome filesystem-save verification passed separately
   under [RFE #144](browser-evidence-save-qualification.md). The uploaded hosted
   milestone receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949`
   after all 19 checks passed; runtime release remains pending.

CPH-01 is the first correctness patch and does not depend on the feature work.
CPH-02 precedes any network-based credential check. CPH-03 supplies status for
CPH-04 and CPH-06. CPH-04 reuses the atomic application path from CPH-01.
CPH-07 can use the recovery disposition from CPH-05, and CPH-08 reuses its
authorized investigation queries. Each item can have several small PRs; one
large change mixing all eight would obscure the security contracts.

## CPH-01 Apply policy snapshots reliably

Priority: first. Scope: focused policy synchronization correctness.

**Current status:** merged as `69b374e1` through
[PR #112](https://github.com/getrunkite/runkite/pull/112), after all 18 hosted
checks passed on `2abbf81`. [RFE #111](https://github.com/getrunkite/runkite/issues/111)
and the [engineering record](policy-overlay-synchronization.md) capture the
reproduced failure, design, regressions and tested limits. Fresh merged-main
policy/API/command/SQLite smoke checks passed. Published v0.10.0 artifacts keep
the earlier path; a runtime release remains pending. The following finding
describes the review baseline.

**Source finding.** The [poller][rk-poll] reads grants and mandatory-HITL rows
to compute a fingerprint, then calls two reload methods that independently read
the rows again. [Grant reload][rk-reload] and [HITL reload][rk-hitl] log and
return on read errors. The poller still advances its fingerprint. A later poll
with unchanged rows can therefore skip the unapplied restriction indefinitely.
The startup seed also records a fingerprint without applying those rows.
Separate [engine swaps][rk-engine] permit an intermediate combination of new
grants and old approval requirements. These are source-level failure scenarios,
not a reproduced production incident.

Load one coherent SQL snapshot and apply its exact rows together under one
engine lock or immutable snapshot swap. Acknowledge its fingerprint and report
success only after application. Initialize through that same path. Preserve
baseline merge semantics, exact tenant identity, revision-bound approvals and
decision-cache invalidation. Keep this patch smaller than CPH-04.
Use a backend-appropriate consistent read or validated single-version snapshot;
two queries inside a default read-committed transaction are insufficient.
This makes application of a database snapshot atomic; it does not combine
separate Admin CRUD requests into one business-policy transaction. CPH-04 adds
that publication contract.

**Acceptance:** fault-inject read failures, a startup write race and concurrent
grant/HITL changes. The next successful poll must recover without another Admin
write. For a coupled change committed as one database transaction, decisions
must observe the old restrictive state or the new restrictive state, never an
intermediate allow introduced by the loader. Failed loads must change neither the active
snapshot nor its acknowledged marker. Qualify the two-replica Postgres path in
addition to deterministic SQLite tests.

**Observed result:** deterministic failures were reproduced before the fix and
the corrected checks passed. Snapshot loading rejects incompatible JSON while
retaining valid NULL/empty tool semantics, including MySQL's nullable columns.
Per-server serialization covers the complete read/application path, and skip
decisions use the actual installed fingerprint so a late older application
cannot leave unchanged SQL permanently skipped. Live snapshot tests passed on
Postgres 17.12, MySQL 8.4.13 and SQLite. Independent HTTP engines passed injected
one-replica read failure and unchanged-row recovery on Postgres, Postgres RLS
and MySQL. Full local Go/vet, scoped Linux race, Admin, OpenAPI and static-site
checks passed within the [recorded qualification](policy-overlay-synchronization.md#qualification-and-remaining-release-gates).
This was not a real database outage, live-provider run or extended fleet soak.

**Rollout and docs:** upgrade every HTTP replica. State the observed convergence
contract rather than immediate fleet-wide revocation. Update
`docs/trust-governance.md`, policy configuration, the operations runbook and the
authority notebook. This first change needs no new management page or runtime
version promise in the landing site.

## CPH-02 Restrict connector destinations at the actual dial

Priority: next security boundary. Scope: connector transport, not a process sandbox.

**Current status:** merged as `0b8ae600` through
[PR #114](https://github.com/getrunkite/runkite/pull/114), under
[RFE #113](https://github.com/getrunkite/runkite/issues/113). The
[engineering record](connector-destination-policy.md) captures the opt-in
profile, direct socket boundary, configured-status UI and acceptance tests.
Full local Go, broad Linux race, final targeted parser/connector/model race,
API approval/metadata, Admin, OpenAPI and static-site checks passed within that
record's stated limits. A runtime release remains pending.
TLS/HTTP fixtures use `net.Pipe`, not a real VPC/provider or fleet soak. Global Vault clients and
arbitrary worker networking keep their separate boundaries.

Langflow's [pinned-address transport][lf-dial] connects to validated addresses
while retaining hostname checks. Runkite already [refuses redirects][rk-http],
uses TLS defaults and deadlines, withholds managed MCP credentials and binds
approvals to configured targets. The incremental gap is an operator-owned
destination policy at connection time. Destinations are currently configured by
operators; this review does not establish an unauthenticated public SSRF exploit.

Add a hardened connector profile for schemes, hosts, ports and address ranges.
Resolve and validate addresses, then dial the validated address while preserving
the original TLS hostname. Share that contract across JSON MCP, Streamable HTTP
and the relevant token acquisition paths. Define proxy behavior explicitly.
Allow explicitly configured private services, which are central to self-hosting.
Retain redirect refusal, response bounds and sanitized errors.
Include the configured destination-profile revision in the appropriate target
or policy binding so a configuration change cannot silently reuse old authority.

**Acceptance:** exercise loopback, link-local and metadata addresses, IPv6 and
mapped addresses, mixed DNS answers, rebinding and proxy paths. A forbidden
destination must receive no credential-bearing request. An authorized private
MCP service with a valid certificate must still work. Require parity across both
MCP transports and token endpoints. Test approval behavior after a destination
profile changes, without treating ordinary permitted DNS rotation as attestation
of the remote implementation.

**Rollout and docs:** introduce an explicit hardened profile with migration
guidance. Do not silently break existing private connectors. Document the
profile in connector configuration, the security assessment and Admin connector
details. Direct `fetch` or `httpx` calls from an SDK worker remain outside it.

## CPH-03 Show what is actually enforced

Priority: operator clarity before broader policy publication.

**Current status:** merged through [PR #116](https://github.com/getrunkite/runkite/pull/116)
as `557657ef`, after all 18 hosted checks passed, under
[RFE #115](https://github.com/getrunkite/runkite/issues/115). The
[engineering record](effective-security-posture.md) describes the cached
Admin-only process report, separate configured/active/observation states,
check-start freshness, actual audit-write provenance and unknown worker/
qualification boundary. Native Go, named Linux race suites, Admin unit/build,
OpenAPI/static-site and actual desktop Admin/Review fixture checks passed within
that record's stated scope and sequence. Final frontend provenance guards passed
new unit/build checks after the browser exercise. Merged-main smoke checks
passed; a runtime release remains pending. The following proposal remains the acceptance baseline, not a
shipped-feature claim.

Langflow's [caller capabilities endpoint][lf-caps] separates discoverable
features from UI assumptions. Runkite already has separate Admin and scoped
Review surfaces, agent capability descriptors and documented backend limits.
Add an authorized, read-only effective-posture response and an Admin view that
distinguish configured, active, unavailable, stale and unverified controls.

Report policy enabled state, supported backend, active policy revision, last
successful check and apply times, required-audit mode, action evidence mode,
and the management rights of the authenticated caller. Worker protocol/profile
observations remain unknown in this slice because no fresh worker feed exists;
the required assignment identity version is a control-plane requirement.
Separate declared agent capabilities from fresh worker observations and recorded
qualification. Missing or stale information must stay unknown. UI visibility
must never supply server authorization or expose global status to tenant Review.

**Acceptance:** test policy omitted versus enabled, unsupported backend, stale
replica, unavailable worker, audit persistence failure and missing capability
data. Test an old client against an unknown capability response. Hidden controls
must remain denied through direct API calls. Browser-check both Admin and tenant
Review for information leaks, reload and partial failures.

**Rollout and docs:** add response fields before the UI; older deployments display
unknown. Link each indicator to its enforcement boundary and remedy in support
docs. A green process-health endpoint must not imply effective policy or a
verified sandbox. Reuse the existing capabilities and security guides.

## CPH-04 Preview and publish policy changes safely

Priority: after CPH-01 and the applied-state model in CPH-03.

**Current first phase:** CPH-04A implements detached Admin preview under
[RFE #117](https://github.com/getrunkite/runkite/issues/117). It exports only the
active local overlay pair, binds hidden fixed layers through a separate source
digest, compares exact candidate identities and declared cases, and keeps
unfixtured remote outcomes indeterminate. Bounded local qualification passed in the
[engineering record](policy-change-preview.md). No publication transaction,
history, rollback, new approval authority or fleet acknowledgement is included.
The following larger proposal remains the later acceptance baseline.

**Prerequisite CPH-04B1** ([RFE #119](https://github.com/getrunkite/runkite/issues/119)): bind app-owned expiring approvals to the configured
policy revision that produced pending, including persistence, deduplication,
review and active polling. Bounded local qualification passed in the
[implementation and ledger design](embedded-approval-policy-binding.md).
This closes a current-revision consumer gap before adding a new writer. It does
not solve content-derived A-to-B-to-A reuse. The subsequent B2 foundation adds
atomic durable head/CAS, all-writer history and lost-acknowledgement reconciliation.
B3 implements fresh generation across approval/cache/action/dispatch
consumers before any public Publish/Restore control. Old replicas and untracked SQL writes cannot be
silently treated as protocol participants. Keep legacy defaults until activation
and coordinated rollout are designed and qualified.

**Current CPH-04B2 foundation** ([RFE #121](https://github.com/getrunkite/runkite/issues/121)):
internal conditional SQL replacement, bootstrap/head/operation replay/history,
all four immediate CRUD writers joining the same transaction discipline, and
Admin-only read history. Local qualification passed on the scope in the
[engineering record](policy-history-foundation.md). Drift blocks participating
writes until explicit internal acknowledgement, not live runtime decisions.
Old binaries/direct SQL remain outside cooperative fencing. The UI exposes no
Publish/Restore mutation. B2 storage records alone do not establish runtime
authority; the following B3 slice adds a separate applied-process binding.

**Current CPH-04B3** ([RFE #123](https://github.com/getrunkite/runkite/issues/123)):
apply SQL content and durable authority together; bind the tuple into existing
`policy-v1` hashes used by approvals, caches, actions and dispatch; refuse
regression/conflict/drift without discarding last-good local enforcement; and
veto stale authority after observer callbacks. The
[record](policy-authority-generation.md) captures bounded local qualification and the
config/PDP/partial-fleet/full-restore limitations. Posture/preview report only the
captured applied tuple, while history remains a storage observation. No new
public Publish/Restore control is included.

**Current CPH-04B4** ([RFE #125](https://github.com/getrunkite/runkite/issues/125)):
observe coherent SQL preconditions and matching local preview; require verified
explicit Admin access; reconcile exact same-intent operations before freshness
checks without writing on a miss; and CAS-publish the complete canonical pair.
Restore verifies an available recorded After snapshot and advances generation,
with structured source-record provenance. Receipt and current local application
remain separate. Unknown outcomes retain exact operation/body for explicit retry;
drift and unavailable archives are never silently repaired. Engineering/support,
API and Admin UI changes are tracked in the
[implementation record](policy-publication-and-rollback.md), with bounded local
Go/race, real SQL-consuming API, Admin/browser and schema/site checks passed.
[PR #126](https://github.com/getrunkite/runkite/pull/126) merged as `64fccb15` after
all 18 checks passed; all nine observed post-merge workflows succeeded. This adds
no fleet acknowledgement,
config/PDP publication or release.

Adapt Langflow's [expected-revision publication and rollback][lf-bundle] around
Runkite's existing [policy revision][rk-revision] and [offline fixtures][rk-policy-test].
Begin with a side-effect-free diff and fixture preview for the exact baseline
and candidate revision. It must not call a model, Vault, a tool, a remote policy
webhook or the live `runkite sim` path. Remote-policy-dependent results remain
indeterminate unless represented by an explicit fixture.

Then add one SQL transaction to publish a coherent overlay set with an expected
revision, actor, reason and history. Start with supported SQL grants and
mandatory-HITL overlays. Config-only predicates and external PDP behavior must
remain explicitly outside that publication scope until their ownership and
revision contract is designed. Rollback publishes old content as a new revision;
it must not resurrect historical approvals or cached authorization.
Include a fresh publication identity in approval and cache authority, not just
the existing content-derived hash, which can repeat when old content is restored.

**Acceptance:** concurrent publishers cannot both win the same expected revision.
A failed transaction leaves policy and history unchanged. A crash after commit
is recovered by snapshot synchronization. A partitioned replica reports its old
applied revision. Preview results bind to the evaluated revision and cannot
authorize execution. Old approvals remain invalid after incompatible policy
change and rollback.

**Rollout and docs:** split preview from publication. Define replica membership
before claiming fleet-wide acknowledgement; show only observed replicas and the
observation time. A later strict-freshness mode needs an explicit availability
tradeoff. Update Admin, policy API contracts, support/manual pages and the
authority notebook together. Do not add a second policy evaluator or copy
Langflow's component/model catalog into Runkite.

## CPH-05 Choose crash recovery according to the agent

**Implementation:** [RFE #127](https://github.com/getrunkite/runkite/issues/127)
adds trusted per-graph `crash_recovery` with `reclaim` and `reconcile`, frozen in
newly admitted manifests. The compatible default and legacy missing field keep
reclaim behavior. Invalid values fail configuration loading; run callers cannot
weaken the selected policy. The predecessor, [PR #126](https://github.com/getrunkite/runkite/pull/126),
merged as `64fccb15` after all 18 checks passed. This feature's qualification is
separate. Bounded local Go/SQL/race, all four actual installed/packed worker
profiles and Admin/browser checks passed in the
[engineering record](crash-recovery-policy.md#local-qualification-5-december-2026).
PR #128 merged as `0d930c0b` after all 20 hosted checks passed on `91c696c`.
Runtime release remains pending.

Langflow's [worker-loss handling][lf-recovery] supplied the design comparison,
not copied code. Generation fencing protects stored results, not an ordinary SDK
tool's external effect before receipt commit. `reconcile` first recovers matching
delivered terminals; otherwise recorded dispatch uncertainty prevents another
executable handoff and produces a durable `reconciliation_required` disposition
with `outcome: unknown`. Same-generation duplicates and newer-generation reclaim
need the same atomic guard. Stored usage is retained; uncertain business values
are not promoted. Adapter-only receipts are deliberately not inspected under this
conservative mode. Stricter isolated uncertain-launch rules remain under both modes.

**Acceptance:** use real installed Python and npm-packed TypeScript workers,
scripted models and an external counter. Kill after the effect and before receipt
commit; reconcile must not increment again. Qualify SQLite/in-process and
Postgres/Redis separately. Preserve compatible committed-receipt replay, delivered
terminal precedence, concurrent reapers, cancel, bounded attempts, failures,
finalization and run-ID reuse. Record exact consuming artifacts, not only unit
results. The final bounded local receipts and remaining limits are in the
[engineering record](crash-recovery-policy.md).

**Rollout and docs:** deploy matching planes and runners together. Existing
admitted intent remains frozen; future config changes do not reinterpret it.
Run Detail, configuration, Python/TypeScript manuals, support pages and the
recovery notebook explain the unknown outcome and explicit investigation/new-run
procedure. No force-resume endpoint, automatic external compensation, exactly-once
effect, process-kill or fleet acknowledgement is added. Other backends/transports,
real providers, extended outages and backup restore remain separately qualified.

## CPH-06 Separate credential lifecycle from verified health

**First slice, CPH-06A:** [RFE #129](https://github.com/getrunkite/runkite/issues/129)
adds an additive metadata-only interpretation of registered database lease rows:
serving-replica registration, recorded TTL, exact revocation evidence and access
that remains uniformly unverified. Row update/CAS clocks are not provider-check
or secret-generation clocks. Admin and own-tenant Review GETs must make no
provider call, owner check, secret-file read, decryption or lifecycle write.
The [engineering record](credential-health-evidence.md) tracks design tradeoffs,
regressions and bounded local qualification. PR #130 merged as `9797051d`
after all 18 checks passed. CPH-06B under [RFE #131](https://github.com/getrunkite/runkite/issues/131)
adds an [explicit Vault token snapshot check](vault-provider-verification.md),
with required audit, opt-in unlimited-use token contract and pinned HTTPS
destinations. Its receipt keeps database access unverified. Other scoped probes
and the wider acceptance proposal below are not implemented by that check.
PR #132 merged as `e15f604a` after all 18 hosted checks passed. The next bounded
qualification uses a real, disposable Vault server under
[RFE #133](https://github.com/getrunkite/runkite/issues/133). Its
[test boundary and qualification record](vault-live-qualification.md) keep management
token inspection separate from issued database credentials and deployment health.
Its first local Linux arm64 run executed all 13 cases, with two revoked/expired
audit-evidence assertions red. The fixture correction preserves exact
valid-token identity correlation while distinguishing rejected-token request
windows. A corrected preliminary native run passed all 14 cases, including the
new untrusted-CA control, with no cleanup failures. Final 14-case race and actual
Admin/Review browser runs then passed against the same frozen source digest on
Linux arm64, actual Go 1.26.11 and Vault 2.2.2, with no skips or cleanup failures.
The Ubuntu amd64 real-TLS job blocks the existing required `test` aggregate.
Its corrected run on `9e99326` passed all 14 race cases with matching executable
hashes; PR #137 merged as `4a952fd5` after all 18 checks passed. See the
[hosted evidence](vault-live-qualification.md#hosted-amd64-qualification-and-merge).
Runtime release remains deferred. CPH-07 merged through PR #139 as `d2a7ad93`
after all 19 checks passed. CPH-08 source work under RFE #140 adds a separate
Admin-only bounded export; bounded local qualification passed. PR #141 merged
as `5c56189d` after all 19 hosted checks passed. Release remains pending.

Priority: operator safety, after CPH-02 and CPH-03.

Langflow's [connection health checks][lf-connection] separate reusable handles,
authorization lifecycle and health observations. Its [generation check][lf-health]
prevents stale rejection from overwriting a reauthorized connection. Runkite
already has credential withholding, constrained
delegation, Vault lease registration/reconciliation and lifecycle states. Extend
their operator view rather than introducing a vault or an OAuth provider catalog.

Show the configured provider reference, lifecycle, last relevant observation and
whether the exact target/credential version and required permissions have been
verified. Configuration alone is unverified. Old observations must not overwrite
health after rotation. Distinguish local removal, attempted provider revocation,
confirmed provider revocation and an unknown result.

An explicit authorized verification action must document its scoped operation
against the exact endpoint, identity, grant and scopes, including any token-use
effects. Even token self lookup can consume a limited use when the unlimited-use
operator assertion is wrong. Keep secrets out of
responses, logs and exports. A Vault database `GET /creds` issues credentials;
never call it on page load or describe it as a read-only health probe. If no safe
probe exists, show unverified. Bind any verification to the tested target,
credential generation and timestamp, with bounded expiry.

**Acceptance:** prove a page read issues no lease and makes no provider call.
Test rotation during a slow probe, expired lease, insufficient scopes, changed
target, unavailable provider and partial revocation. Check tenant visibility,
output redaction, destination policy, timeouts and rate limits. Test each provider
separately rather than inheriting one provider's success.

**Rollout and docs:** metadata-only display comes first; provider-specific probes
follow separately. Update Admin, credential lifecycle and support guides. Do not
replace the existing IdP, add secrets to exported configuration, or claim that a
stored credential works without an actual scoped check.

## CPH-07 Explain an operation using the records already present

**Current first slice:** [RFE #138](https://github.com/getrunkite/runkite/issues/138)
adds read-only Admin/Review investigation anchored by an exact pending/action ID.
The [engineering record](operation-investigation.md) separates approval from
attempt evidence, app-owned correlation from managed identity, local binding
observations from authority, and partial/capped sources from complete history.
Bounded local native Go, sequenced Linux race, UI, actual built Admin/Review
browser and schema/static qualification passed. The [record](operation-investigation.md#qualification-and-remaining-gates)
separates the earlier full Linux race run from the final-source focused rerun.
[PR #139](https://github.com/getrunkite/runkite/pull/139) merged as `d2a7ad93`
after all 19 hosted checks succeeded. Runtime release is deferred.
No Resume, provider/PDP call or execution mutation is part of the slice.

Priority: investigation and safe continuation, after the authority/status work.

Langflow's [pending human input and continuation records][lf-hitl] make request
ownership explicit. Runkite already has pending detail, approval guidance and a
connector action timeline. Extend them with one read-only investigation summary
joined by tenant, original run incarnation, action identity and binding revision.

Separate awaiting review, approved and awaiting caller, dispatch recorded,
response observed, outcome unknown, original run unavailable and unsupported
continuation. Show whether the app, managed caller or operator owns the next
step. Preserve the distinction between an app-owned decision and a managed run.
Reuse the current durable continuation examples and approval database.

**Acceptance:** approve without another invocation and verify that the UI never
says executed. Poll an app decision without manufacturing a run. Delete and
recreate a public run ID and prove that old evidence cannot join the replacement.
Test stale approvals, changed policy, quorum races, expiry and one failed data
source. Tenant Review must not expose conversations, raw arguments or global
lease records. Unknown outcomes must remain visible after reload.

**Rollout and docs:** ship a read-only view first and browser-test it. Do not add
an arbitrary callback URL, generic Resume button or a universal framework
continuation engine. Update Admin, tenant Review, connector-action support and
the app-owned governance walkthrough.

## CPH-08 Export bounded investigation evidence

**Current first slice:** [RFE #140](https://github.com/getrunkite/runkite/issues/140)
adds an Admin-only export from the exact CPH-07 investigation scope. The
[engineering record](scoped-evidence-export.md) and
[operator guide](../../site/support/evidence-export.html) describe one buffered
NDJSON batch, original-parent source guards, fixed row/byte/time bounds,
allowlisted metadata and a mandatory last completeness record. The UI prepares,
validates and labels the collection before Save. Review export, arbitrary filters,
CSV and resumable cursors are not offered. Any cursor is rejected, including reuse
under another tenant or filter. Every request is one newly authorized batch.
The broader acceptance baseline below remains explicit for later multi-batch
extensions; no full-history or snapshot guarantee is introduced. Bounded local
qualification of the first slice passed. PR #141 merged as `5c56189d` after all
19 hosted checks passed. Its earlier in-app browser pass did not observe actual
filesystem-save completion. The separate [RFE #144 Chrome qualification](browser-evidence-save-qualification.md)
later saved the actual file and independently matched its bytes. Runtime release
is separate.

Priority: after CPH-07's authorized query contract.

Langflow's [combined audit feed][lf-audit] demonstrates typed filters, ordered
cursors and streamed export. Runkite already has durable SQL audit/action
records and a push outbox. Add an operator pull/export path using those records;
retain separate decision, dispatch and observation event kinds.

Export a bounded metadata bundle for one authorized tenant and investigation.
Include source versions, filters, time window, original identities, event
ordering, row/byte limits, truncation and relevant revision metadata. Use an
explicit allowlist of fields. Bind cursors to filters and authorization scope.
An upper timestamp is a time window, not a transactional database snapshot:
late commits and retention can change later batches. Describe that precisely.

**Acceptance:** reject cursor reuse with changed filters or tenant, malformed
pagination, oversized requests and expired authorization. Test equal event
timestamps, late commits, pruning, disconnects and partial streams. Verify
redaction and CSV formula escaping if CSV is offered. A capped detail view must
not be presented as complete history. Reauthorize every batch and retain the
existing outbox's delivery semantics.
Require a machine-readable terminal completeness record. A successful HTTP
status or initial metadata must not make a disconnected, capped or failed
collection appear complete.

**Rollout and docs:** start with Admin-only metadata export; add scoped tenant
reviewer export only after its field-level contract is explicit. Show completeness
limits in the file and UI. Update audit/support manuals and the authority
notebook. A file digest checks bytes; it is not an independent attestation or
proof of downstream business success.

## Qualification and documentation for every slice

Use the current evaluator, runtime and test fixtures. Add regression tests for
new failure modes, not tests that merely reproduce UI text. For authority changes,
test direct API access as well as hidden controls. Test unsupported backends and
mixed versions explicitly. Preserve existing denial, approval, accounting,
cancellation and original-record identity regressions.

For each slice record the RFE, invariant, smallest failure scenario, rejected
alternative, changed boundary, exact tested versions/backend and remaining
qualification. Update engineering notes, support/user manuals, API and generated
types, Admin/Review UI and examples in the same PR where relevant. Add landing
page wording only after the feature is available and its scope is qualified.
Keep planned, source-only, experimental and published labels distinct.

The [cross-feature milestone record](control-plane-milestone-qualification.md)
records a bounded local artifact-fresh pass under RFE #142 across all three
consumers and five cases on Postgres/Redis. Its uploaded hosted receipt also
passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all 19 checks
passed; runtime release remains pending. This result is separate from the individually merged
slices and does not establish a production deployment qualification.
At milestone qualification, exercise one managed Python agent, one managed
TypeScript agent and the Langflow MCP specialist caller against the same policy
contract on the Supported SQL profile. Include a denied connector, changed
policy, stale approval, rotated credential and uncertain worker outcome.
Confirm that the Langflow workflow and any app-owned loop retain their own
execution responsibility. A Langflow specialist call must not be presented as
governance over every surrounding Langflow tool.

Run appropriate local checks before each personal-account commit/push, then
inspect hosted CI and review feedback. Release qualification remains a separate
step. Maintainer tests do not complete independent assessment under RFE #52 or
establish a security ranking. Preserve the existing AAIF application and generic
foundation-neutral project roadmap.

## Next implementation handoff

CPH-01 through CPH-05 are merged through PR #128, with the recorded local and
hosted results above. CPH-06A adds metadata-only lease evidence with separate
local Go/race, UI/browser and API/static qualification under RFE #129.
PR #130 merged as `9797051d`
after all 18 checks passed. Runtime release
remains deferred.

CPH-06B under RFE #131 implements explicit Vault management-token inspection.
Its bounded local qualification passed; PR #132 merged as `e15f604a` after all 18
hosted checks passed. The [real Vault qualification follow-up](vault-live-qualification.md)
under RFE #133 passed its final local race/browser runs on frozen Linux arm64
source. Its matching-head hosted amd64 race gate passed all 14 cases, and PR #137
merged as `4a952fd5` after all 18 checks passed. Runtime release remains deferred.
Actual database and other provider-specific operations need their own explicitly
authorized contracts. CPH-07's first read-only investigation slice under RFE #138
is implemented with bounded local qualification passed. PR #139 merged as
`d2a7ad93` after all 19 hosted checks succeeded. CPH-08 first-slice source work
under [RFE #140](https://github.com/getrunkite/runkite/issues/140) uses the
investigation's authorized query contract for one Admin-only bounded collection;
bounded local qualification passed. PR #141 merged as `5c56189d` after all 19
hosted checks passed. The [installed-consumer milestone](control-plane-milestone-qualification.md)
passed its bounded local artifact-fresh run under RFE #142. Its uploaded hosted
receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all
19 checks passed; runtime release remains pending. Future reviewer/multi-batch
exports require their own explicit contracts. No full-history claim is made. Keep each boundary,
regression evidence, operator/UI guidance and release availability distinct.

## Final release qualification handoff

The eight CPH first-slice features are implemented and merged through PR #141.
Their narrower extensions, such as Review/multi-batch export, remain separate
future contracts. RFE #142's connected installed-consumer milestone passed local
and uploaded hosted qualification and merged through PR #143 after all 19 checks
passed. RFE #144's actual Chrome/filesystem proof retains its own exact source
and browser scope. These facts complete the feature sequence without making a
runtime-publication claim.

The next work is the [unpublished v0.11.0 candidate](release-candidate-v0110.md),
tracked under [RFE #146](https://github.com/getrunkite/runkite/issues/146):
freeze its final source, qualify version-stamped packages/archives/images and
embedded UI, check the coordinated SQL/writer upgrade, pass hosted gates and
inspect publishing readiness. Candidate checkboxes remain pending until their
actual receipts exist. The repaired 0.11.0 source `7f1aa740` passed the bounded
local candidate gates; current-head hosted and publishing-readiness acceptance
remain open. Do not relabel the source-built 0.10.0 milestone artifacts
as 0.11.0 or move historical browser/hosted evidence to a new commit implicitly.
Actual release authorization/publication and the corresponding README/site
availability promotion remain separate steps. See the
[operator upgrade path](../ops-runbook.md#v0110-policy-authority-upgrade).

## Source anchors

[rk-poll]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/cmd/policy_overlay_poll.go#L83
[rk-reload]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/internal/api/admin_policy.go#L34
[rk-hitl]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/internal/api/admin_mandatory_hitl.go#L31
[rk-engine]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/internal/policy/policy.go#L229
[rk-http]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/internal/connector/httpclient.go#L17
[rk-revision]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/internal/policy/revision.go#L36
[rk-policy-test]: https://github.com/getrunkite/runkite/blob/8087ace52aa752dfd21c75ab06919752b552daff/cmd/policy_test_cli.go#L25
[lf-dial]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/lfx/src/lfx/utils/ssrf_transport.py#L34
[lf-caps]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/api/v1/authz_capabilities.py
[lf-bundle]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/services/policy_bundle.py#L289
[lf-recovery]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/services/background_execution/db_backend.py#L154
[lf-hitl]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/api/v2/hitl.py#L50
[lf-audit]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/services/audit/feed.py#L443
[lf-connection]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/services/connection/service.py#L599
[lf-health]: https://github.com/langflow-ai/langflow/blob/a9ddf9ab6770c510d2913f4e0653d0002275ca7d/src/backend/base/langflow/services/connection/health.py#L17
