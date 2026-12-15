# Record durable policy changes without claiming runtime publication

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-04B2 implementation record, 5 December 2026.
Tracking: [RFE #121](https://github.com/getrunkite/runkite/issues/121) in the [hardening plan](control-plane-hardening-plan.md#cph-04-preview-and-publish-policy-changes-safely).
Local qualification passed on the scope below. [PR #122](https://github.com/getrunkite/runkite/pull/122)
merged as `7a7f8f6b` after all 18 checks passed. Runtime release remains separate. Published v0.10.0 artifacts do not contain this ledger
or Admin page. The preceding app-owned review correction merged through
[PR #120](https://github.com/getrunkite/runkite/pull/120) as `e80a2809`, after all
18 checks passed. A rerun resolved its artifact-finalization failure; no mTLS
source fix was made. That earlier merge does not qualify this new slice.

## Why conditional storage comes before a Publish button

Grants and mandatory HITL already load as one consistent SQL snapshot, but their
Admin forms save separate rows immediately. A safe bulk writer needs one shared
head and complete history that every existing writer respects. Adding a compare-
and-swap endpoint alongside untracked CRUD would let those writes invalidate a
candidate without advancing its expected head.

B2 adds an internal SQL conditional-replacement/reconciliation contract and
routes all four grant/HITL upsert/delete paths through the same head-first
transaction discipline. It adds Admin-only GETs and **Recorded policy changes**,
not a public Publish or Restore mutation. Existing forms remain immediate edits.
The engine still uses content-derived `policy-v1` authority. B2 storage generation
is not yet included in approvals, decision caches, recorded actions or dispatch
fences. Content A-to-B-to-A can therefore still reuse runtime authority.

## The identities have separate jobs

A durable head carries database `lineage_id`, monotonic signed-64-bit generation,
a fresh UUID `publication_id`, canonical `policy-content-v1-` content digest,
rows fingerprint and commit timestamp. HTTP exposes generation as an exact
decimal string, including values beyond JavaScript's safe integer range.

The canonical content digest identifies the editable overlay pair. It is not
the existing `g:...|m:...` polling fingerprint, which includes row update times.
Neither is the effective configured-policy hash or `preview-source-v1` digest,
which binds private local baselines/predicates and raw layer boundaries. A record
ID describes a SQL commit, not active policy or evidence that a tool executed.

Snapshot readers return head and both row collections from one transaction.
Read-only head/history/state operations never initialize the ledger, repair
rows, reload an engine, resolve credentials or call a provider. An uninitialized
ledger cannot be interpreted as an empty policy or proof that no prior changes
occurred. Before the first real participating mutation, its transaction captures
a bootstrap baseline. Bootstrap before-content is unknown, not an empty pair;
its actor does not identify who originally created those existing rows.

## One transaction owns the rows and history

The shared SQL path locks the singleton head before reading or changing policy
rows. Conditional replacement compares the expected lineage/generation/record
and rows fingerprint, replaces both collections, increments generation and
writes history/head together. The candidate is a bounded full pair, not a patch.
The internal contract uses explicit operation IDs and reasons. Trusted actor
context is separate from the body; an unknown direct/internal caller must not
acquire an invented authenticated identity.

The new internal candidate accepts at most 256 rows per collection, 128 tool
names per filter and a 1-MiB encoded request. SQL IDs and scope strings use a
portable 255-UTF-8-byte bound; JSON tool names retain a separate 256-byte bound.
These new-candidate constraints do not apply to importing or editing existing
legacy rows. Preview's candidate contract is separate and must be reconciled
before a future public publication flow connects the two.

Initialized heads must match their referenced immutable record, including
lineage, generation, content, row fingerprint and commit instant. A well-formed
UUID alone is insufficient: otherwise a dangling head could accept a new commit
with a nonexistent parent. Exact reconciliation of an earlier committed request
still returns its original receipt, even if later head metadata is damaged.

A stable operation ID plus request digest supports exact replay after a lost
commit acknowledgement. Reusing it for different intent conflicts. A retained
receipt stays the original receipt even after the head advances. Consuming it
must not replay the older contents into a live engine; read a fresh snapshot.
A timeout or commit transport error can leave the outcome unknown rather than
prove rollback. This slice exposes no browser publication request to retry.

A history entry records operation kind, parent ID, actor provenance, reason and
operation ID, plus bounded before/after snapshots when recorded. A reconcile
actor acknowledges observed content; that does not establish its original
creator or cause. Blank/control-containing legacy scopes are not repaired or
normalized for display. Archives exceeding the combined 1-MiB recording limit
retain metadata and an explicit metadata-only reason. Missing content is never
silently substituted with `[]`.

Do not use SQL sorting of complete legacy JSON payloads as a hidden size limit.
The real MySQL test exposed error 1038 with an otherwise valid large tool filter:
the server attempted a filesort larger than its normal sort buffer. Shared
transaction reads and the MySQL snapshot loader now sort already materialized
rows in Go by exact tenant/ID bytes. The test keeps the oversized row active
while loading a snapshot. No server buffer was increased, row truncated or
metadata-only case removed to obtain a pass.

The ledger is application-managed history, not tamper-proof evidence against a
database administrator. Old running binaries and out-of-band SQL writers do not
participate in its cooperative locking protocol. Comparing current rows with
the recorded head can reveal drift at observation time; it does not create a
distributed write fence or reconstruct every intervening write.

## Operator-facing reads are observations, not controls

`GET /admin-api/policy-history?limit=25&cursor=...` reports schema 1, source
`durable_sql_overlay_history`, server sample, state `uninitialized`, `recorded`
or `drift`, optional head and a bounded page. `runtime_authority_bound: false`
and `authorizes_execution: false` are explicit. The first page fixes an upper
generation; its opaque cursor preserves that boundary even if the latest head
advances. Head and page metadata are one read observation. The cursor is not
an authorization token or publication precondition.

`GET /admin-api/policy-history/{publication_id}` reads one historical entry.
It does not label that entry current or applied. Its before/after projection
contains recorded grant/HITL data, not private configured baselines, predicates,
PDP URL/signing secrets, credentials or tool results. Metadata-only archives
return both content fields null. An available bootstrap can have null before;
reconciliation may also lack a prior snapshot. Null means not recorded.

The page performs only explicit GETs. Load history resets to the first page;
Previous/Next uses opaque anchored cursors and detail loads on demand. Reads
are no-store, redirect-refusing, cancellable, bounded to ten seconds and 2 MiB.
The UI validates schema, fixed authority flags, identities, exact decimal range,
lineage/order/page bounds and selected immutable record identity. It preserves
legacy strings in escaped JSON instead of imposing preview's new-candidate caps.
A future/unsupported response clears old data. Access denial clears global head,
list and detail. A transient failure can retain only a clearly stale list; it
never silently promotes it to a fresh observation. No browser storage is used.

Admin routing remains separate from tenant Review. There is no Review history
route or global history fetch. A support link to Security posture opens a
separate current-process observation; matching content alone cannot prove that
process applied the durable head. No Publish/Restore action, green Active badge
or fleet application claim is added.

## Upgrade and operational boundary

Current source adds `policy_overlay_ledger` migration 24 on Postgres/SQLite and
25 on MySQL. Verify these source versions and the qualification record before
operating a deployed binary. Stop writers, take a verified backup and apply the
matching upgrade before enabling upgraded SQL writers. Downgrade/backup restore
needs a reviewed maintenance procedure; editing schema stamps or restoring an
older lineage/generation is not a safe live rollback.

Upgrade every control-plane writer before relying on recorded coverage. A
successful new instance or Admin GET cannot prove all old writers are gone.
Use strict permissions. Global head/history access requires trusted system
context; Postgres global tables need the protected RLS boundary after broad
application-role grants. The Admin API stamps authenticated identity with the
generic verified-principal provenance rather than inferring JWT/API-key mode
from caller-controlled headers. Unsupported stores report unsupported history.

Read drift as an investigation signal. All four upgraded CRUD writers and
internal conditional replacement refuse observed drift until explicit internal
reconciliation acknowledges it. The ordinary snapshot loader still reads actual
rows and attaches recorded head metadata; drift is not a new runtime deny gate
in B2. Determine the actual durable rows and
writer versions, preserve evidence, and use the separately controlled internal
reconciliation procedure only after reviewing what is being acknowledged.
The browser performs no repair and offers no restore workaround. A saved row,
commit receipt and local policy application remain different observations.

## Separate post-merge CI dependency repair

Main CI after PR #120 failed in the pre-existing Python custom-app HTTP smoke.
The server bound successfully, but FastAPI 0.165.1's native telemetry called a
pre-1.46 experimental Logs API signature against OpenTelemetry 1.46.0, causing
HTTP 500. This is separate from ledger/runtime authority logic. Exact failing
ASGI/real-HTTP reproduction and the same FastAPI with compatible OpenTelemetry
family 1.45.2 establish the dependency boundary; full Python follow-up is tracked
in the [compatibility record](python-custom-app-telemetry-compatibility.md).

The custom-routes example now declares FastAPI and coherent OTel family bounds
in its own requirements file, consumed by CI with `pip check`. Framework
telemetry and the real HTTP assertion remain enabled. The runner's optional
runtime dependency range is unchanged. This does not turn the earlier post-
merge main run green or establish hosted qualification of the follow-up.

**Subsequent B3 source work:** [RFE #123](https://github.com/getrunkite/runkite/issues/123)
now implements applied SQL authority binding, with qualification pending in its
[own record](policy-authority-generation.md). The B2 scope/results here remain
historical: storage generation was not runtime authority in this slice. History
GET flags remain storage-scoped. Public Publish/Restore and fleet acknowledgement
are still future work.

## What must precede public publication and restore

B3 must carry fresh durable generation through snapshots, active engine,
preview bundle, policy revisions/validators, approval capabilities, action
bindings, cache keys and late dispatch checks. Reject regressing generation or
equal generation paired with different content. A content restore must mint
new authority even when an old effective content hash reappears. Cache purge
alone cannot fence an old in-flight evaluation.

Only after every consumer and rollout gate is qualified should a public API/UI
accept explicit durable-head preconditions, frozen local source identity,
request ID and bounded reason. A local preview source is not a SQL CAS head;
checking both does not make process configuration, SQL and all replicas one
transaction. **Restore content as a new commit** must preserve lineage/history,
create fresh authority and never revive historical approvals. Fleet application
remains unknown until replica membership and acknowledgements are designed.

## Local qualification and remaining gates

Qualified on macOS 26.7.1 arm64 with Go 1.26.11, native CGO disabled. The final
`go test ./internal/... ./cmd/... -count=1` passed all 39 tested packages, with
seven packages containing no tests. Separate disposable PostgreSQL 17.12 and
MySQL 8.4.13 instances ran their full adapter suites, including migration retry,
RLS, transaction faults, concurrency and ordinary conformance. The final MySQL
suite passed in 314.239 seconds after the filesort correction. No existing
application database or unrelated container was used or stopped.

The shared conformance exercises first-write bootstrap, all four immediate CRUD
writers, missing-delete no-op, exact full-pair preconditions, competing CAS and
CRUD/CAS writers, actual database-induced history insertion failure with row/head
rollback, drift refusal/reconciliation, restart and metadata-only archives.
Separate real-SQL tests cover lost commit acknowledgement followed by later
writes and exact retry, dangling-head corruption, portable 255-byte identities,
long accepted authenticated principals and exact decoded ordering.
Independent review reproduced the dangling-head and identity-bound defects
before correction and reran untouched probes afterward. API review also caught
internal/public kind mismatch, malformed query reset and nil-lineage handling;
actual authenticated CRUD tests verify observed identity rather than body claims.

Linux arm64 Go 1.26.11 with CGO enabled passed `go test -race` for API, models,
shared SQL completion, SQLite and policy. Focused race regressions for the final
reviewed history/model/SQL changes passed afterward. These runs cover the named
packages, not every service or a multi-replica deployment. Scoped Go lint
reported zero issues. The final `govulncheck ./...` reported no affected or
imported vulnerabilities and one uncalled vulnerability in a required module.

Admin qualification passed 175 tests, lint and the production TypeScript/Vite
build. Sixteen inherited lint warnings and the existing bundle-size warning
remain. The generated embed was checked in a real 1280-by-720 desktop browser
against the actual Go server, SQLite and Admin/Review cookie middleware. Reads
showed uninitialized history without bootstrap, recorded entries and escaped
legacy JSON. Injected 503 retained only a visibly stale list and cleared detail;
403 cleared all global history. Request evidence recorded only GET history
calls and zero global history requests during the scoped Review session.
There was no Publish/Restore action. Mobile UI and live providers were not tested.

OpenAPI qualification passed 45 regression tests with all 175 extracted Go
routes covered. Site/Pages checks passed 52 and 19 tests. The final local-link
check covered 72 HTML pages and 4,056 references with no broken links. The
separate [Python compatibility repair](python-custom-app-telemetry-compatibility.md)
reproduced the post-merge HTTP 500 and passed all 44 actual CI unit commands,
real HTTP/ASGI requests and dependency consistency with its qualified profile.

Retained local evidence is under `outputs/runkite-cph04b2-20261205` in the
workspace, including command logs, source/asset hashes, browser request evidence,
review red/green probes and receipts. The failed MySQL attempt is retained.
One combined native command mistakenly supplied the stock PostgreSQL fixture
DSN to API vector tests; those tests correctly reported its absent pgvector
extension. The adapter suite and API suite were then run in their intended
separate environments. That fixture error does not qualify live vector support.
The initial Admin TypeScript error and later successful build are also retained.

Fresh hosted Ubuntu CI remains required for this candidate. Pages success on
the preceding merge does not deploy these unmerged changes. This slice does
not qualify mixed-version writers, backup-restore lineage safety, live provider
access, fresh runtime authority, public conditional publication, safe restore
or fleet convergence. No version, release tag or published artifact was changed.

## Hosted CI correction: test faults must fit the database account

The first [PR #122](https://github.com/getrunkite/runkite/pull/122) full-suite run
failed only `TestPolicyLedgerMySQLLive`. MySQL error 1419 reported that creating
its fault-injection trigger needed server-wide `SUPER` with binary logging
enabled. CI uses a database-scoped account; the earlier local full MySQL run used
root. Passing under that broader account did not qualify the fixture's privilege
requirements in CI. This was a test setup gap, not evidence of a runtime ledger
transaction failure or permission to grant broader CI access.

The MySQL fault fixture now installs a temporary named CHECK constraint capped
at the current maximum recorded generation. Existing history remains valid;
the next conditional commit still replaces candidate rows and then fails on a
real history INSERT. The existing before/after snapshot comparison continues to
require rollback of both overlay collections and the durable head. Install/drop
occurs outside the transaction being tested. Cleanup checks the exact current
schema/table/name/type and uses a fresh bounded context after test cancellation.
No trigger, `SUPER` grant, binary-log trust change, runtime change or test skip
is needed.

Local old-red/new-green qualification used a fresh MySQL 8.4.13 instance with
`log_bin=1`, `log_bin_trust_function_creators=0`, and a user granted privileges
only on its disposable test database. The exact previous trigger test reproduced
1419. The corrected ledger, migration-retry and strict-snapshot tests passed
three native repetitions with that same account. Scoped lint reported zero
issues. Three further repetitions passed under Linux arm64 Go 1.26.11 with
CGO and the race detector (8.027 seconds); the scoped account and binary-log
settings stayed the same. No fault constraint remained afterward. Fresh hosted
qualification is still required; earlier full-suite results do not turn this
new test revision green automatically.
Evidence is retained in the workspace's `pr122-mysql-scoped-*` logs.

## Questions for later recall

- Why does a durable commit ID not yet invalidate runtime approval authority?
- Why must legacy CRUD join the same transaction before CAS can protect a draft?
- How do content digest, timestamp-bearing fingerprint and raw-layer preview
  source identity differ?
- Why does bootstrap or reconciliation provenance not establish original authorship?
- How should a caller distinguish commit failure from an unconfirmed outcome?
- What can an anchored history page say when newer commits already exist?

## Subsequent conditional publication boundary

The separate [CPH-04B4 record](policy-publication-and-rollback.md) under
[RFE #125](https://github.com/getrunkite/runkite/issues/125) adds a verified Admin
source/CAS workflow and recorded After-content rollback as a fresh generation.
It reconciles identical operations before freshness checks, separates durable
receipts from local application and keeps unknown responses recoverable by exact
retry. That later implementation and qualification are separate from this slice.
Preview/history alone still grant no mutation or execution authority.
