# A policy commit needs both a condition and a recoverable identity

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-04B4 implementation with bounded local qualification, 5 December 2026.
Tracking: [RFE #125](https://github.com/getrunkite/runkite/issues/125) in the
[control plane hardening plan](control-plane-hardening-plan.md#cph-04-preview-and-publish-policy-changes-safely).
Bounded local qualification passed. [PR #126](https://github.com/getrunkite/runkite/pull/126)
merged as `64fccb15` after all 18 checks passed. All nine observed post-merge
workflows succeeded, including [CI](https://github.com/getrunkite/runkite/actions/runs/47490685034)
and [Pages](https://github.com/getrunkite/runkite/actions/runs/47490685095).
Runtime release remains pending. This is not a claim about published v0.10.0 artifacts or a deployed fleet.

The prerequisite applied-generation work merged through
[PR #124](https://github.com/getrunkite/runkite/pull/124) as `ad78e032`, after all
18 checks passed. Its post-merge CI, Pages and related workflows also passed.
It follows the [preview](policy-change-preview.md),
[app-owned approval binding](embedded-approval-policy-binding.md),
[SQL head/history foundation](policy-history-foundation.md) and
[applied SQL authority](policy-authority-generation.md) records. Their checks
qualify those slices, not this new mutation surface.

## Why preview and history were insufficient

A preview answers what the captured evaluator would decide for declared cases.
It does not reserve a SQL head or make the candidate active. Recorded history
answers what a cooperating writer committed, not what every replica applied.
B3 made applied generation participate in approvals, caches and dispatch so old
content cannot restore old authority after a newer SQL generation applies.
B4 connects those contracts without merging their meanings.

The editing sequence is observe, compare, conditionally commit and separately
observe local application. Two operators can read the same source. SQL must
allow only one new mutation against that expected head and row fingerprint.
A process can lose its response after SQL commits. The operator must then be
able to ask whether that same operation committed without accidentally creating
another generation or requiring the old source to still be current.

## Read a publication source without changing it

`GET /admin-api/policy-publication` is a new, explicit SQL-reading source route.
The existing preview GET remains process-local and performs no SQL read.
Publication source contains the active process preview source and exact durable
preconditions: nullable head plus timestamp-bearing rows fingerprint. Null head
is supported only for an uninitialized ledger. A GET never bootstraps history,
reloads the engine, repairs drift or writes policy.

The process source and coherent SQL head/pair must agree. An applied engine that
has not synchronized to SQL is not a valid fresh publication baseline. Drift,
unsupported or oversized content and unavailable sources are surfaced rather
than approximated. The response remains an observation: another writer can
change SQL immediately afterward, so the eventual transaction must still test
its conditions. A recent source response is not a reservation or fleet status.

Private configured baselines, predicates and the declared PDP contract remain
bound by the preview source digest and unchanged by the SQL candidate. The new
full-set candidate must satisfy the intersection of preview and SQL publication
limits. In particular, publication row identities are at most 255 bytes;
preview's broader bounded input support does not authorize truncating a legacy
SQL identity to make it publishable.

Publication also requires the candidate's canonical SQL representation: rows
sorted by exact UTF-8 tenant ID and then row ID, with an empty grant tool filter
omitted. Identity and tool bytes are never trimmed or rewritten. General preview
keeps its earlier raw semantics, but a fresh publication rejects a noncanonical
candidate instead of silently publishing a representation different from the
one reviewed. The publication UI can explicitly **Normalize draft**; doing so
clears the old result/operation and requires a new evaluation. This matters even
when overall effects look equivalent, since overlapping restrictions can change
which rule ID the evaluator reports after a row reorder.

## Bind one complete mutation to one operation

`POST /admin-api/policy-publication` carries a schema version, canonical operation
UUID, reason, exact expected head/rows, complete detached preview request and a
required nullable `restore_from_publication_id`. Candidate grants and mandatory
HITL are full non-null arrays. Declared fixture inputs retain their exact strings
and JSON numbers. The entire request is limited to one MiB, with strict schema
keys and duplicate-key rejection. An actor is never accepted from the body.

The server derives the actor from verified authentication and includes the
complete public intent in an internal binding digest. That binding also records
the captured source/revision and optional restore origin. SQL commit identity
includes the binding, candidate, preconditions, operation, reason and actor.
Reusing an operation for changed input or a different actor conflicts.
Optional binding fields preserve the earlier internal commit/replay format when
absent; public requests always use a checked binding.

A fresh request re-evaluates the detached preview with the captured source. It
calls no model, tool, credential resolver, live PDP, decision auditor or exporter
as part of the comparison. Indeterminate remote outcomes remain assumptions,
not successful tests. A fixture result does not grant authority to execute a
business operation. The UI requires explicit review and confirmation; the API
cannot prove that a human inspected every outcome.

The server serializes its cooperative process refresh/replacement path through
the local publication check and SQL commit. The transaction remains the final
gate against other cooperating writers. It tests the expected durable lineage,
generation, publication ID and actual row fingerprint, rejects untracked drift,
and updates both overlay collections, head and history atomically. Separate
Grants/HITL CRUD requests still save immediately and independently. B4 does not
turn them into an implicit staged workflow or cover direct SQL/old binaries.

## The UI must preserve reviewed intent, not merely accept a plausible response

Pre-publication source review found two UI gaps that the mutation endpoint's
access checks alone could not fix. These are implementation findings and fixes. The corrected source, final UI
bundle and bounded checks are identified in the qualification section below.

First, an operation UUID alone is insufficient to label a response committed and
clear recovery. A malformed or stale response can repeat that UUID while naming
the wrong lineage, an unexpected generation, the old publication ID or different
candidate content. The client must correlate the receipt with the frozen
submitted intent: initialized expected lineage, exact next generation, exclusion
of the prior publication ID and canonical candidate content digest. An initial
null head requires generation one but does not let the browser invent a future
lineage. Generations stay decimal strings/BigInt rather than rounded JavaScript
numbers. Restore origin must remain bound to the same operation too.

The API independently validates the returned storage receipt against its checked
commit request before reporting success. A structurally plausible head is not
enough there either. These checks do not turn a browser receipt into execution
authority or replace trusted SQL request/actor matching. They prevent an honest
operator from seeing a false success or losing the exact recovery request after
an unrelated-looking response. An uncorrelated result stays unconfirmed.

Second, retaining a source in the authenticated provider across navigation is
useful for recovery, but can leave an older reviewed source beside a newly
requested restore URL. Without an explicit selection check, the page could look
like a restore of one history record while evaluating or publishing a different
loaded proposal. Fresh evaluation and publication are therefore gated on the
current valid URL selection matching the loaded reviewed source, including normal
versus restore mode and the exact restore ID. Navigation itself does not load,
re-evaluate or mutate policy. A malformed selection cannot silently become an
ordinary publication.

An already unresolved operation is different from a new selection. Its frozen
same-body retry and recovery copy must survive route changes independently,
without becoming a new operation for the current URL. The UI can require a fresh
source for a new proposal while still reconciling the original request. Server
checks retain authority; these client gates preserve the human's intended action
and the truthfulness of recovery and success labels.

## Why replay lookup must happen before current-source validation

The unsafe order is check old source, then call commit. The operation's own
successful commit changes the source that produced it. If the HTTP response is
lost, that order rejects the exact retry as stale and hides the durable outcome.

The other unsafe shortcut is call the normal commit method just to discover a
receipt before validating the source. On an operation miss that method can write,
allowing a new mutation to skip the process-source check.

B4 uses a read-only replay lookup with the same validation, actor and canonical
request-digest construction as commit. A matching existing operation returns its
original receipt before current-source/archive checks. An absent operation does
not bootstrap, inspect or change current rows; it continues to the fresh source
and CAS path. A reused operation with different intent or actor conflicts.

If another identical operation commits after the first replay lookup misses,
a final immutable replay recheck on source/CAS conflict can return its receipt.
That recheck still performs no new write. A conflict response is not proof that
an earlier concurrent attempt rolled back; retain the original intent while
investigating its outcome.

A later successful publication does not erase the earlier operation's result.
The returned replay receipt still identifies the original commit. It is not an
instruction to reapply that historical head or a claim that it is currently
active. This distinction lets an exact retry reconcile a lost acknowledgement
even after the system has moved forward.

## Roll back content by moving authority forward

The UI can propose the complete recorded **After** snapshot from a selected
history record. Its ID is carried as `restore_from_publication_id`, and the same
complete candidate is sent with the detached preview and expected current head.
For a fresh restore the server verifies the source record's lineage, recorded
snapshot availability, current candidate bounds and canonical content match.
The normal conditional replacement then creates a new publication and higher
generation. Structured history records the restore origin separately from the
operator's free-text reason.

No historical generation, publication identity, approval or cached authorization
is restored. After the new tuple applies locally, an older approval still fails
its revision binding even when its former grant text returns. The process can
miss intermediate SQL content and still distinguish the final generation.

A record is not necessarily restorable. The B2 combined before/after archive cap
is one MiB, so a valid large write can leave both content snapshots metadata-only.
Legacy content may also exceed current full-set validation. Null, unavailable or
unsupported content is never an empty replacement and is never silently trimmed.
Restore is not public drift reconciliation and does not acknowledge unknown-origin
current rows. It must fail on the same current drift/CAS conditions as publication.

This is SQL overlay content rollback, not a full database backup restore. Restoring
a database and restarting processes can restore old lineage/history and remove
in-memory high-water knowledge. That separate recovery requires a reviewed
lineage/review invalidation procedure and remains outside this endpoint.

## Durable receipt and local application are different observations

HTTP 200 returns a committed or replayed durable receipt and separately sampled
`local_application`. All source/receipt envelopes retain
`authorizes_execution: false`. The receipt always identifies the original
operation's SQL commit. Application status describes only the responding process:

- `receipt_applied`: its captured applied tuple matches that receipt.
- `newer_applied`: it reports a later generation in the same lineage.
- `pending`: it does not report that receipt or a later matching-lineage tuple.
- `unavailable`: no supported local policy observation is available.

A post-commit reload can fail while the SQL change remains committed. It can also
observe a later writer. Neither success of the HTTP request nor success of a
reload proves that the original receipt is the active head. No fleet
acknowledgement or synchronization deadline is introduced. Previously returned
application decisions and already dispatched external effects cannot be recalled.

## Operator recovery and access boundaries

Both new routes require a verified explicit Admin identity, even when an older
Admin read surface permits open/legacy access. Session writes retain normal CSRF
requirements. Tenant Review gains no global source, write or history API. Enable
strict permissions for the deployment as a whole; a stricter new route does not
harden every historical endpoint automatically.

After a timeout, interrupted response or `publication_commit_unknown`, retain the
exact operation ID and entire request. Retry only that same body under the same
verified actor to reconcile. Do not make a new operation, reinterpret the timeout
as a rollback or automatically repeat an external effect. A conflict is an
explicit boundary, not permission to replace its preconditions automatically.

The UI retains an unresolved request in the authenticated application context
across route changes for explicit same-body retry, preventing accidental draft
replacement while its outcome is unresolved. It does not write policy into
browser storage. **Save exact recovery request** downloads the original body;
leaving/reloading the application or losing authorization can otherwise clear it.
A before-unload warning is advisory, not persistence. A 401/403 clears global
source/request contents. The operation ID alone may help locate history, but it
cannot reconstruct the exact body or authorize a replay. After sign-in, compare
retained request and original history rather than guessing new data for an old
UUID. **Finish manual reconciliation** is an operator acknowledgement that only
clears browser recovery after independent investigation; it does not verify,
cancel or undo a SQL operation.

Upgrade every enforcing HTTP replica and custom integration before relying on
this protocol. B2's all-writer history and B3's applied authority are prerequisites.
If the current normal-source pair exceeds publication bounds, repair it through
the existing reviewed CRUD workflow before using this surface. An unsupported
historical archive is a restore validation failure, never a synthesized empty
candidate. The source JSON is bounded to two MiB; publication input is one MiB.

Old writers/direct SQL remain outside cooperative fencing; a stale process may
still enforce its previous tuple. Configuration baseline, actual remote PDP
rules, FinOps overlays, admission and business-effect idempotency retain their
separate ownership boundaries. No new release/version or general policy language
is added here.

## Bounded local qualification, 5 December 2026

The baseline is merged main `ad78e032`. No version, release tag or production
rollout was changed for B4. Local evidence is retained in
`outputs/runkite-cph04b4-20261205`; this task directory is not a published release
artifact. Results below qualify only the named source, operations and fixtures.

The completed checks include:

- Native Go 1.26.11 on macOS arm64 with `CGO_ENABLED=0`:
  `go test ./internal/... ./cmd/... -count=1` passed on the final receipt-bound
  source (`runtime-receipt-bound-final.log`). Service-dependent cases skip when
  not separately configured; real SQL checks are listed below.
- Linux Go 1.26.11 with `CGO_ENABLED=1`, race detector: API, policy, models,
  shared SQL completion and command packages passed
  (`linux-receipt-bound-final-race.log`). This is the named set, not every
  repository package under the race detector.
- Selected policy ledger, applied-authority and publication replay checks passed
  with PostgreSQL 17.12, MySQL 8.4.13 and SQLite, in native and Linux race modes.
  They cover the existing ledger/authority invariants alongside the new immutable
  replay lookup, caller/complete-intent mismatch and no-write-on-lookup-miss path.
- Real SQL-backed API handler fixtures passed with PostgreSQL and MySQL, native
  and Linux race. Each consumed source/publication routes through publication
  generations one and two, restored earlier content as generation three and
  reconciled the original operation after a newer generation applied. These are
  actual SQL-consuming handler checks, not proof from matching configuration or
  a storage-only receipt.
- Eighteen new top-level API regressions cover source reads, bootstrap only on
  mutation, stale source and competing publishers, committed receipt with failed
  reload, unknown acknowledgement/exact replay, restore constraints, explicit
  verified Admin/CSRF/Review boundaries, strict input/canonical limits, exact
  argument numbers, peer commit between lookup and source, and receipt intent.
- `golangci-lint` 2.12.2 reported zero issues. `govulncheck ./...` found zero
  called or imported-package findings, with one required-module advisory outside
  imported/called packages. This is not a claim that all transitive dependencies
  are advisory-free.
- Admin UI: 203 tests passed; lint and TypeScript/Vite embedded build passed.
  Sixteen inherited lint warnings and the existing large-main-chunk warning
  remain. An exact-lockfile-matched installed dependency tree was reused through
  an ignored symlink; this was not a new install or dependency audit.
- OpenAPI: 177 extracted Go routes covered, 67 contract tests passed; the three
  documents contain 71 public, 83 Admin and 25 internal operations. Static site:
  52 tests passed. Pages artifact helper: 19 tests passed. HTML links: 72 pages,
  4,083 local references, zero broken. Twenty-nine newly added local Markdown
  targets also existed.

The actual built Admin UI and Go API were exercised together on a loopback
SQLite fixture using final `index-CmGm-cqm.js`, SHA-256
`72fe5dd692305abf2adf2ec75ca951e196698214e7b80030a7a5dc3e8f017c98`.
The UI-source tree hash was
`5e5d84de8feb9fb3f7ae8d09f2f62501aa1a490bc7f0fffd132b894acee6e0c3`;
the embedded-asset tree hash was
`001aa3e63b2fdb673310253d94675fd660825243613361ea302c676ee8fd9c66`.
The UI receipt records individual source, asset and log hashes. Browser results
are retained separately in `browser-qualification.json` and screenshots.

The browser verified explicit UTF-8 normalization and fresh evaluation before
publication, then a matching generation-one receipt. A recorded bootstrap After
snapshot was restored as a new generation two. Changing the requested restore URL
blocked the prior reviewed proposal. A post-commit 503 retained the exact request;
the saved recovery copy matched it, survived navigation and an explicit identical
retry recovered original generation three without another durable publication.
A deliberately altered response naming a wrong generation was rejected as
unconfirmed. Recorded history then established actual generation four before
explicit manual reconciliation cleared browser recovery. A 403 cleared global
source/draft/request contents while retaining only the caller's operation UUID
advisory. Tenant Review made zero Admin API requests after entering its separate
surface. Six publication POST responses were `[200, 200, 503, 200, 200, 403]`, with
four durable publications. Those counts distinguish a replay and denied request
from new SQL commits rather than counting every HTTP success as a publication.

The pre-fix UI correlation probe intentionally demonstrated acceptance of an
unrelated-generation response with a matching operation ID. That failed boundary
is retained as RED evidence, distinct from the final parser/controller, API and
browser passes. Independent bounded source review covered root API parsing and
handlers, SQL binding/replay, UI intent/recovery and contract projection. It did
not identify a remaining blocker in that reviewed scope.

These results are process-local and depend on cooperating upgraded writers.
They do not establish fleet acknowledgement or instantaneous revocation, mutate
configuration or actual PDP rules, qualify live providers/credentials or a real
IdP, or cover extended outages, full database backup restoration and production
soak. Previously returned application allows and already dispatched effects keep
their separate boundaries. B4 merged through PR #126 after all 18 checks passed,
with all nine observed post-merge workflows successful. Runtime release remains
pending. Earlier B3 results do not qualify B4, and these B4 local/hosted passes do
not qualify later source or assets.

## Questions for later recall

- Why do a source digest and SQL compare-and-swap protect different races?
- Why must operation reconciliation precede freshness checks but never perform a new write?
- Which parts of a public request and actor must remain identical after an unknown outcome?
- Why can a successful restore return a receipt while local application is pending or newer?
- Why does recovering content as a fresh generation avoid reviving historical approvals?
- Why is a matching operation UUID insufficient to clear recovery without checking the frozen receipt intent?
- Why must a new restore URL match the reviewed source while unresolved recovery remains independent of navigation?
- When can a valid history record be impossible to restore, and why is null not an empty policy?
