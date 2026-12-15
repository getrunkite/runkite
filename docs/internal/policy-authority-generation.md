# A repeated policy body must not revive a prior SQL approval

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-04B3 implementation record, 5 December 2026.
Tracking: [RFE #123](https://github.com/getrunkite/runkite/issues/123) in the
[hardening plan](control-plane-hardening-plan.md#cph-04-preview-and-publish-policy-changes-safely).
Bounded local qualification passed. [PR #124](https://github.com/getrunkite/runkite/pull/124)
merged as `ad78e032` after all 18 checks passed; runtime release remains pending.
Published v0.10.0 artifacts do not include this change.
The preceding SQL head/history slice merged through
[PR #122](https://github.com/getrunkite/runkite/pull/122) as `7a7f8f6b` after all
18 checks passed. Its storage qualification does not qualify runtime binding.

## What a content fingerprint could not distinguish

Configured policy already contributes to approval identity, decision-cache keys,
recorded action bindings and late connector dispatch checks. B1 also retained
the exact decision revision for app-owned reviews. B2 then added transactional
SQL generation/history shared by all immediate overlay writers. Those contracts
still left a gap: effective content A, then B, then restored A could reproduce
the original content-derived policy hash and make an old review appear current.
Clearing a cache once is insufficient because an in-flight old decision can
repopulate its former namespace.

B3 includes the applied durable SQL authority tuple in the existing revision
hash. The tuple binds database lineage, exact generation, publication record ID,
canonical content digest and timestamp-bearing rows fingerprint. Commit time is
reported provenance, not an additional hashed clock. An A-to-B-to-A SQL sequence
has a new committed identity even when its effective rules return to A.
After the newer tuple is applied on a process, old approval/cache/action/dispatch
identities no longer match that process's current policy hash.

The wire format stays `policy-v1-` plus 64 lowercase hex characters. Existing SQL
columns, client revision validators and opaque hash transport keep their format.
The prefix does not establish generation support; structured metadata explains
whether a captured engine is content-only or SQL-publication-bound.

## Apply content and its authority as one snapshot

The engine freezes the supplied overlay pair and head before installation. A
bound head needs supported identities, positive generation, nonzero commit time,
matching rows fingerprint and matching canonical content digest. Nil row entries,
head/content drift and malformed authority are refused rather than approximated.
A trusted SQL loader supplies this metadata; the engine performs no database or
provider call while applying it.

Before any real ledger mutation, the SQL head can legitimately be absent. That
snapshot remains explicit `content_only` compatibility mode; a read does not
bootstrap the ledger or invent generation zero. After a valid SQL publication is
bound, an unversioned snapshot, lower generation, conflicting equal generation,
changed lineage or inconsistent newer identity cannot replace it. Legacy layer
replacement helpers cannot silently detach a bound head. Check returned errors
when embedding the Go engine instead of treating an ignored call as application.

Application failure leaves the last successfully installed content and authority
in place. Fixed loader reasons include `overlay_authority_conflict`,
`overlay_authority_required` and `overlay_snapshot_invalid`. The posture report
can truthfully show an active local engine and an older applied tuple while SQL
synchronization is failed or stale. This is not a new deny-all-on-read-failure
mode or instantaneous revocation on every replica.

## The last observer can cross a policy change too

Each decision captures a complete engine snapshot and revision. Cache namespace,
held approval, action identity and final dispatch remain bound to that captured
revision. The decision path also checks for a changed revision after blocking
auditor/exporter callbacks, so an observer that spans a publication cannot return
an old allow or pending result as current authority. The final result is a deny
with `policy_revision_changed`; it does not re-evaluate the proposal in a loop.

An audit/export callback may already have recorded the captured evaluation
before that late veto. That record is historical evaluation evidence, not proof
that the returned result allowed the operation or that a downstream effect ran.
There is no synthetic second audit write to rewrite the earlier observation.
An app-owned response already handed to an application cannot be recalled;
continuation, effect idempotency and execution deadlines remain app-owned.

Consumers also retain the captured engine identity. Replacing an engine with one
that hashes to the same revision does not let the retired engine authorize the
last handoff. App-owned pending creation checks again after storage work; any
already-created pending record remains history, without returning stale authority.
Recorded MCP dispatch checks after queue/SQL preparation and preserves a committed
intent as unknown evidence if a late veto occurs. It does not falsely claim the
operation was never prepared. Unrecorded tools also guard disabled-to-enabled
transitions during preparation. The disabled-policy dispatch-only guard preserves
legacy response forwarding rather than introducing evidence classification.

## What the Admin report can actually say

Current enabled servers expose optional `policy.overlay_authority` in Security
posture, `overlay_authority` in preview source and
`baseline_overlay_authority` in preview results. The object has explicit `mode`
and `head`: `content_only` requires null head; `sql_publication` carries the
applied tuple with exact decimal generation, content digest/fingerprint and
recorded commit time. Missing metadata on an older server means **Not reported**,
not content-only, false or protected.

Posture projects authority and effective policy revision under the same engine
lock. It reads cached process-local state, not the latest SQL head. Keep reported
source, process identity, last successful SQL check start/completion, last apply,
commit time and sample time distinct. A recently received response can describe
a stale database check and an older active authority. A valid binding is not a
fleet health indicator or a reason to paint the whole deployment green.

Preview captures the same baseline tuple in its frozen source identity. A result
must match the loaded source authority exactly; current-server reports declare
`candidate_revision_scope: "hypothetical_from_baseline"`. Candidate content is
evaluated hypothetically against that captured baseline and mints no future
publication ID. Both metadata fields absent remains compatible with the older
preview contract; one-sided or malformed reported authority is not silently
accepted. Preview still performs no policy write or execution authorization.

Recorded policy history remains a different projection. Its existing
`runtime_authority_bound: false` and `authorizes_execution: false` flags describe
that storage observation, not the responding engine. Historical records alone
do not establish which generation any process applied. The page links to
Security posture rather than joining separately sampled SQL/process reads into
a fabricated atomic view. Tenant Review gains no global endpoint or fetch.

## Rollout and the limits of the SQL guarantee

There is no new configuration switch, SQL migration or Runner Protocol parameter
beyond the B2 ledger prerequisite. Upgrade every HTTP replica and custom engine/
store integration before relying on binding. Old binaries can still use their
earlier content-only checks; the shared `policy-v1` prefix cannot identify them.
Use strict permissions and fresh review for operations invalidated by the
applied revision. Do not backfill a guessed authority into historical approvals.

This protection is local to an applied, valid SQL publication. A replica that
has not synchronized can retain its previous enforcement and authority. A durable
commit therefore does not prove every gateway revoked older approvals. All-writer
cooperative history, freshness observations and observed local application remain
separate from a future membership/acknowledgement protocol.

Config-file baseline changes or operator-declared PDP labels that go A-to-B-to-A
without advancing SQL authority remain outside this SQL-generation guarantee.
Actual remote rules are not attested. Full database backup restore followed by
process restart can also restore old lineage/history and lose in-memory high-water
knowledge. Stop traffic/writers and use a reviewed lineage/review invalidation
procedure for restore; do not call it safe live rollback. No public Publish,
Restore, fleet acknowledgement or backup-restore automation is added here.

## Bounded local qualification, 5 December 2026

The baseline is merged main `7a7f8f6b`. No version, release tag, public
publication endpoint or production deployment was changed for this slice.
Receipts and full logs are kept in the local task evidence directory
`outputs/runkite-cph04b3-20261205`; that directory is not a published artifact.

Deterministic before/fix comparisons reproduced three failures: the B2 loader
skipped a new generation when the rows were identical; an unrecorded MCP call
crossed a same-revision engine replacement; and a call that started with policy
disabled crossed policy enablement during credential preparation. Both JSON and
Streamable HTTP fixtures sent a tool request before the dispatch fixes. The
corrected regressions require zero tool calls. A separate legacy JSON regression
confirms that the disabled-policy guard does not add response classification.

The completed checks are scoped as follows:

- Native Go 1.26.11 on macOS arm64, `CGO_ENABLED=0`:
  `go test ./internal/... ./cmd/... -count=1`, including actual localhost HTTP
  fixtures, startup, metadata, callback and pending/action consumers. Live
  service-dependent tests skip here unless separately configured below.
- Linux Go 1.26.11 with `CGO_ENABLED=1`, race detector: API, policy, connector,
  models and command packages. This is the named package set, not all repository
  packages under the race detector.
- PostgreSQL 17.12, MySQL 8.4.13 and SQLite: native and Linux race authority/
  ledger tests. Real initialized head-and-row pairs passed checked engine apply,
  generation-only commits with identical empty rows/content, missed-intermediate
  A-to-B-to-A writes, lower/headless snapshot refusal and stable restart identity.
  Migration retry and ledger rollback regressions passed too. MySQL used a
  database-scoped fixture user with binary logging enabled and
  `log_bin_trust_function_creators=0`, without server-wide SUPER.
- `golangci-lint` 2.12.2: zero issues. `govulncheck ./...`: zero called or imported
  package findings; one required-module advisory remains outside imported/called
  packages. This is not a claim that every transitive dependency has no advisory.
- Admin UI: 179 tests passed, lint passed with 16 inherited warnings, and
  TypeScript/Vite rebuilt the embedded assets. The existing main-chunk size
  warning remains. No fresh dependency installation was performed; the isolated
  worktree reused an exact-lockfile-matched dependency tree.
- OpenAPI: all 175 extracted Go routes covered, 54 contract tests passed.
  The applied-authority schema keeps positive int64 generations as decimal
  strings, distinguishes nullable head by mode and keeps history non-authorizing.
- Static site: 52 tests passed; Pages artifact helper: 19 tests passed.
  Local HTML links: 72 pages, 4,064 references, zero broken links.

The actual embedded UI and Go API were exercised together on a loopback SQLite
fixture. The browser showed content-only startup, applied SQL generations 1 and
2, baseline-bound hypothetical preview, explicit conflict/cleared source after a
new publication, stale SQL-check metadata with retained authority, historical
report labeling after HTTP 503 and global-report clearing after HTTP 403. Tenant
Review issued no Admin API requests after entering its separate surface.
The final UI asset was `index-D6sKtoqK.js`, SHA-256
`1d8265958236fa27208f6241d7dd48108bbecdf4ed43e1486a75cfea400a53e9`.
UI source and embedded-asset tree hashes are captured in the task receipt.
The browser exercised the final UI/metadata source before the separate
late-enable dispatch-only guard was finished; final Go and race checks cover
that later connector/API change.

Independent bounded source reviews covered the authority engine, its consumers,
startup/loader, UI projections and OpenAPI. No additional blocker remained in
those reviews. Local success does not qualify a production fleet, remote PDP,
live provider, database outage, full backup restore or extended soak. Hosted PR qualification subsequently passed all 18 checks and PR #124 merged
as `ad78e032`. Post-merge deployment observations and runtime release remain
separate gates; these results do not qualify later B4 changes.

## Questions for later recall

- Why must equal content after a SQL restore still produce different authority?
- Why does retaining a hash prefix preserve wire compatibility without proving support?
- Why do failed refresh, active local enforcement and latest durable intent differ?
- Why can a historical audit allow coexist with a returned late policy-change deny?
- Which config, remote-policy, fleet and backup-restore cases remain outside this guarantee?

## Subsequent mutation boundary

The separate [CPH-04B4 record](policy-publication-and-rollback.md) connects preview,
SQL CAS and exact operation reconciliation to a verified Admin mutation surface.
It restores historical content only as a fresh generation. B3's authority binding
is the prerequisite, not evidence that B4 is qualified or that every replica has
applied a publication.
