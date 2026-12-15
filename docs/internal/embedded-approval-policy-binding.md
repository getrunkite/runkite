# App-owned approval must retain the policy that produced it

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-04B1 implementation record, 4 December 2026.
Tracking: [RFE #119](https://github.com/getrunkite/runkite/issues/119) in the [control plane plan](control-plane-hardening-plan.md#cph-04-preview-and-publish-policy-changes-safely).
Bounded local qualification passed. [PR #120](https://github.com/getrunkite/runkite/pull/120)
merged as `e80a2809` after all 18 checks passed. Its artifact-finalization job
passed on rerun; no mTLS source fix was made. Runtime release remains pending.
Published v0.10.0 artifacts retain the earlier behavior.
The preceding preview-only slice merged through
[PR #118](https://github.com/getrunkite/runkite/pull/118) as `78ee6c4a`, after all
18 checks passed. That merge does not qualify this new correction.

## Why this prerequisite comes before publication

An application can keep its own model loop and call `/governance/decide` for one
tool. If held, it stores the returned action ID and original proposal, obtains
human review, then polls before continuing. It creates no managed run. Its
expiring pending row is a logical approval record, not a connector capability
consumed atomically with dispatch.

The earlier path deliberately cleared `PolicyRevision` for expiring rows in the
SQL completion adapter. Its open-pending identity omitted revision, its approval
revision gate skipped those rows, and approved polling checked the review plan
without comparing configured policy authority. An A-policy review could therefore
remain apparently approved after a different B policy became active, even when
its tool, arguments and reviewer count remained identical. Adding a bulk policy
writer before closing this consumer gap would make that boundary harder to see.

This correction binds the app-owned row to the exact policy revision returned by
the decision that produced pending. It never labels an older decision with a
newly read revision. Persistence requires that captured revision still be current.
The API checks that identity before writing, but does not lock process policy and
SQL in one transaction. A change during SQL I/O leaves the row bound to the
earlier decision, not relabeled as current. The SQL deduplication identity includes
it, so a fresh B-policy submission does
not reuse an A-policy row. Existing exact tenant, agent, operation, tool and
argument identities are preserved; no case folding or positive-scope trimming
is introduced.

## The consumer checks and their limits

The existing configured-policy identity is `policy-v1-` plus a SHA-256 digest.
It covers local policy configuration, evaluator semantics, reviewer requirements
and the operator-declared external PDP contract. It does not observe actual
remote rules, credential validity, provider health or fleet agreement.

Admin and tenant Review approval check current configured authority before and
after their existing policy evaluation. Approval also rejects an engine replaced
during evaluation, even if its configured hash is identical: a retired engine
may have different required-audit provider wiring. This is a finite check before
vote persistence, not an atomic SQL/process or fleet fence. A stale or unbound row requires fresh
submission/review rather than being repaired in place. App polling performs no
PDP request, grant re-evaluation, SQL overlay reload, audit probe or tool call.
For active pending/approved app-owned rows, it checks the supported stored
binding against the responding process's current revision and review plan:

- `approval_binding_legacy`: missing/unsupported stored approval binding.
- `policy_unavailable`: no available enabled policy engine.
- `policy_revision_changed`: current configured policy differs from the row.
- `approval_requirements_changed`: the existing separation/quorum gate changed.

These return HTTP 200 with `status: "rejected"`; they do not rewrite historical
votes into a different proposal. Existing denied/consumed history remains
terminal history. `pending_expired` retains the existing pending-expiry contract.
A row still awaiting review expires after 24 hours; that timestamp is not an
execution deadline for an already-approved application operation.

A successful poll is a point-in-time observation, not a dispatch fence around
application code. It does not consume approval. A response already handed to an
application cannot be recalled by this change. The app owns its continuation,
execution deadline and downstream idempotency; it must stop on rejected status or
helper/API errors. Obtain a fresh decision and review for a changed proposal.
Do not automatically repeat a possibly executed external effect.

The row remains app-owned: target revision, tool schema revision and managed run
incarnation stay absent. There is no new SQL column or public Runner Protocol
parameter. Admin displays the stored policy revision without claiming it is the
current revision, and its static missing-binding guard is only presentation.
The server remains the authority, including for direct API calls.

## Rollout preserves history, not stale authorization

Upgrade every HTTP replica used by app-owned Decide, polling and approval before
relying on this fence. Older replicas can still serve the earlier path. Use
strict permissions and scoped reviewer identities. Existing unbound app-owned
pending/approved rows remain investigation records and require a fresh decision
and review; do not backfill a guessed policy revision. Pause/discard affected
saved continuations where appropriate, reconcile effects already attempted, and
resume only through the application's normal safe continuation path.

The Python and JavaScript helpers need no new wire parameter: `action` surfaces
rejected status/reason, `resolve` maps a rejected terminal result to deny, and
HTTP/protocol/deadline errors stop the operation. The helpers do not automatically
resubmit policy changes, execute a held continuation or retry external effects.
Deploying documentation or Pages does not update an installed control plane or
its embedded Admin. A release and matching deployed binaries remain separate.

## What this deliberately does not solve

This closes A-to-B revision mismatch for an app-owned consumer. It does not solve
A-to-B-to-A authority reuse: `policy-v1` is derived from effective content, so
restoring identical content can restore the same hash. It adds no durable policy
head, transaction spanning a grants/HITL replacement, history ledger, publication
API or rollback control. The preview page remains a detached comparison.

**Subsequent work, 5 December 2026:** B2 now implements the internal durable
head/history foundation and all-writer transactions under
[RFE #121](https://github.com/getrunkite/runkite/issues/121). Its
[record](policy-history-foundation.md) owns actual scope and pending qualification.
The design below was written before implementation. B3 fresh runtime authority
and public publication/restore remain future; B1 alone does not solve ABA.

### CPH-04B2: a durable conditional-commit foundation, still future

Use one SQL transaction to lock/compare a shared durable head and write the exact
grants/HITL pair, a fresh opaque commit ID, its parent, versioned content digest,
server timestamp, server-authenticated actor provenance, bounded reason and
operation kind. An optional restore-from ID describes lineage, not reused
authority. Initial capture must identify itself as bootstrap; it cannot invent
who authored pre-existing rows. History is application-managed, not tamper-proof
audit against a database administrator. Preserve bounded before/after pairs and
server-authenticated actor/authentication mode; a body-supplied identity is not
author evidence. A singleton head should carry database lineage, monotonic
generation, canonical content digest and latest commit ID. Generation is not a
timestamp or content hash; expose its exact decimal representation to JavaScript
as a string. Backup restore/lineage handling needs an explicit maintenance
contract so an older database cannot silently recreate historical authority.

Include stable request IDs bound to caller and exact payload, with reconciliation
for lost commit acknowledgements. Exact retries return the original receipt;
reusing an ID for different content conflicts. A retained exact receipt remains
the same after later head changes; returning it must trigger a fresh snapshot
read, never application of its older content. A timeout or cancelled transport
can leave commitment unknown, so neither a browser nor helper may claim rollback
or automatically send a new publication. Head plus both collections must load
in one consistent transaction. Failure between any writes must leave all four
parts unchanged. Test every supported SQL dialect and explicitly refuse
unsupported stores rather than synthesizing success in memory.

Existing per-row CRUD and other store callers must join the same head-first
transaction protocol, or be refused when managed publication is active. Otherwise
conditional replacement and history are incomplete. Old already-running binaries
and direct SQL writers do not observe a cooperative new lock. Coordinated writer
upgrade, or a separately designed database-enforced fence, is required. Preserve
legacy defaults until activation is supported. On Postgres, the new global head/
history tables also need the system-only RLS boundary after broad application-role
grants; table creation alone does not establish access isolation.

The existing SQL polling fingerprint includes row update timestamps. It is not a
canonical overlay content digest, durable commit identity or publication authority.
Keep those meanings separate from the raw-layer preview source digest and the
effective policy content revision. The publisher must reject a stale local
source/SQL-head pairing instead of silently rebasing a draft. This cannot attest
that sibling replicas use identical file configuration. Preserve existing
no-op missing-delete semantics when legacy CRUD joins the head protocol.

### CPH-04B3 and public publication: all authority consumers first

Carry a fresh durable generation through loaded snapshots, active engine state,
preview source, approval and action bindings, decision caches and late dispatch
checks. Reject lower-generation or equal-generation/different-content snapshots.
A content restore needs a new authority generation even when its effective hash
matches old content. Validators, custom stores and consuming replicas must
understand the new authority before a UI can activate it. Cache purge alone does
not prevent an in-flight old evaluation from repopulating an old namespace.

Only then expose conditional publication/history and **Restore content as a new
commit**. Require an explicit expected durable head, reason, stable request ID
and exact candidate. A preview source digest identifies frozen local layers;
it is not the SQL head CAS precondition. Checking both does not create one
transaction over process configuration, SQL and the fleet. Expose durable commit,
local application and dated observations separately. A committed receipt is not
proof of local application; a matching local commit is not fleet convergence.
Without a membership/acknowledgement protocol, fleet status stays unknown.

## Local qualification, 4 December 2026

This slice is based on merged main `78ee6c4ae0aaa949690708ee02f25fd3dcbcd325`.
Runtime/UI source and embedded assets were frozen after independent review and
before browser checks. Later edits only recorded qualification and status.
Earlier preview/managed approval qualification does not qualify this correction.

RED evidence pinned to that baseline reproduced dropped embedded revision,
identical open-action keys across revisions, stale Admin and Review approvals,
stale approved polling, legacy/unsupported bindings, disabled-policy polling,
a policy change during delayed evaluation and attempted persistence of an older
decision.
A separate review regression exercised an actual failing required auditor on a
same-revision replacement engine and proved the retired engine could still issue
a vote before the pointer guard. Corrected regressions passed seven repeated
API runs. Legacy argument/expiry fixtures were given valid policy bindings so
they continue to exercise their original distinct gates; explicit legacy-policy
tests retain unbound rows through raw SQL and verify unchanged history.

- Go 1.26.11, macOS 26.7.1 arm64 with CGO disabled:
  `go test ./internal/... ./cmd/... -count=1 -timeout=15m` passed across 39 tested
  packages. `go vet ./...` and golangci-lint 2.12.2 for API/models/shared SQL/
  backend/conformance packages passed with zero lint issues.
- Actual disposable databases passed the full Postgres 17.12 and MySQL 8.4.13
  backend suites, including the new embedded-policy conformance. Postgres took
  24.081 seconds and MySQL 224.119 seconds. The Postgres suite also exercised
  its RLS approval/history tests. Full SQLite and repeated new conformance
  checks passed. Only these test containers were stopped and removed.
- Linux arm64 `golang:1.26.11`, CGO enabled:
  `go test -race ./internal/policy ./internal/api ./internal/auth ./internal/models ./internal/state/sqlcompletion ./internal/state/sqlite ./cmd -count=1 -timeout=15m`
  passed. API took 285.896 seconds and SQLite 109.392 seconds. The disposable
  race container exited successfully.
- Node 26.11.0: 163 Admin tests passed, plus an independent 26-test approval/
  Review subset. Typecheck/production build passed and embedded assets were
  rebuilt. Lint exited zero with 16 pre-existing warnings; build retains its
  bundle-size warning. No dependency manifest or lockfile changed.
- OpenAPI generation/check covered 173 extracted Go routes and all 40 contract
  regressions passed. Only public contract descriptions changed. Static checks
  passed 52 site tests, 19 Pages-artifact tests and 4,050 local references in 72
  HTML pages with zero broken links.
- Current `govulncheck ./...` found zero reachable/imported-package findings and
  one finding in an uncalled required module. This is dated scan evidence.

The actual built UI ran against the real Go server, SQLite and Admin/Review
cookie/CSRF middleware with synthetic identities at 1280 by 720. Admin showed
an unbound legacy row as requiring fresh submission and disabled approval.
A stale supported-format revision reached the real API, which rejected the
vote and displayed the policy-change error. A current bound app-owned row
recorded one review and showed approved with the continuation guidance. Separate
scoped Review sign-in showed the legacy binding and disabled Approve there too.
The fixture exited successfully. Its initial setup attempted a synthetic row
read in the wrong tenant context; setup was corrected before the browser opened,
and that failure is retained separately from application regression evidence.

This does not qualify production, mobile, a live IdP/PDP/Vault, actual downstream
tool execution, database failover or extended multi-replica soak. The helpers'
existing rejection paths were inspected; this slice changes no Python/JS helper
runtime or wire parameter. Already returned app responses cannot be revoked by
a later check. Content A-to-B-to-A identity reuse remains unresolved. Conditional
publication/history/restore are still unimplemented. Hosted B1 checks, merge,
runtime release and published artifact/site verification remain pending.

Local receipts, source/asset hashes, exact commands, RED/GREEN logs and browser
screenshots are retained under `outputs/runkite-cph04b1-20261204` and
`outputs/runkite-cph04-publication-20261204` in the authoring workspace.

## Questions for later recall

- Why must a pending row carry the decision's revision rather than the latest one?
- Why does polling a current revision still not fence app-owned execution?
- Which exact inputs distinguish an embedded review from a managed capability?
- Why does A-to-B mismatch protection not solve A-to-B-to-A authority reuse?
- Why must legacy CRUD, old replicas and database role grants be considered before
  adding a conditional SQL publisher?

## Subsequent conditional publication boundary

The separate [CPH-04B4 record](policy-publication-and-rollback.md) under
[RFE #125](https://github.com/getrunkite/runkite/issues/125) adds a verified Admin
source/CAS workflow and recorded After-content rollback as a fresh generation.
It reconciles identical operations before freshness checks, separates durable
receipts from local application and keeps unknown responses recoverable by exact
retry. That later implementation and qualification are separate from this slice.
Preview/history alone still grant no mutation or execution authority.
