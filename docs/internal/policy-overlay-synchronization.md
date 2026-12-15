# Apply policy overlays before acknowledging them

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-01 implementation record, 4 December 2026.
Tracking: [RFE #111](https://github.com/getrunkite/runkite/issues/111) in the
[control plane hardening plan](control-plane-hardening-plan.md#cph-01-apply-policy-snapshots-reliably).
The local qualification below passed, and
[PR #112](https://github.com/getrunkite/runkite/pull/112) merged as `69b374e1` on
4 December 2026 after all 18 hosted checks passed on `2abbf81`. Fresh
merged-main policy/API/command/SQLite smoke tests also passed. Published v0.10.0
artifacts do not contain this correction; runtime release remains pending.

## The failure is an acknowledgement without application

SQL grants and mandatory-HITL rules are durable overlays on deployment defaults.
Each HTTP replica keeps its own policy engine. The writer requests a local
refresh after Admin CRUD, and siblings poll on a 15-second cadence.

The previous poll path in
[`cmd/policy_overlay_poll.go`](../../cmd/policy_overlay_poll.go) read both tables
to compute a change fingerprint, then called two reload methods that read them
again. Those methods logged a read failure and returned without an error to the
poller. The poller could acknowledge the new fingerprint even though the engine
still enforced old rows. If SQL then stayed unchanged, later successful polls
could skip that unapplied restriction indefinitely. Increasing the poll rate
would not repair that state.

The startup seed had a related problem: it could record the current fingerprint
without applying the exact rows it had read. Separate engine updates for grants
and mandatory review also allowed an intermediate combination, even if both
collections had been committed together in SQL. These are source-derived races;
this record does not attribute a production incident to them.

## One snapshot crosses one application boundary

Read grants and mandatory-HITL rows from one consistent SQL snapshot. Build and
validate the merged result from those exact rows, including deployment defaults.
Install the pair together in the existing engine, invalidate its decision cache
and compute its effective revision under the same application boundary. Only
then may synchronization acknowledge the fingerprint of those applied rows.

The fingerprint is a change detector, not execution authority or an independent
security attestation. It must describe what was applied. A fresh hash of a
separate read cannot prove that the engine uses that read.

The complete read-and-apply operation is serialized per API server, including
Admin refreshes and polling. Its skip decision consults the fingerprint actually
installed on that server, not a poller's private remembered value. Otherwise a
slow refresh of A could replace B after a poll remembered B; the next unchanged
SQL read of B could then be skipped indefinitely. An explicitly installed older
snapshot updates the applied identity too, so a later successful refresh can
repair it. This is local ordering and recovery, not a global policy revision.

Invariants:

- A failed snapshot load changes neither the active engine state nor the
  acknowledged fingerprint.
- A complete replacement installs grants and mandatory-HITL overlays together.
  A decision must not observe a half-applied pair.
- Recovery after a transient read failure requires another successful poll,
  not another Admin write.
- Initialization uses the same load-and-apply path. An enabled SQL policy
  must not begin serving from a fingerprint that has never been applied.
- Existing exact identities, conservative restrictive matching, baseline
  precedence, approval revision checks and cache invalidation remain in force.

`state.PolicyOverlayStore.LoadPolicyOverlaySnapshot` supplies the coherent pair.
Enabled SQL policy loads it before engine construction; a load error or nil
snapshot refuses startup. A custom Go store advertising legacy grant or HITL
list methods without that snapshot contract is refused rather than silently
falling back. Config-only stores advertising neither SQL overlay surface keep
their existing path.

Snapshot loading also refuses malformed JSON and incompatible tools shapes
instead of silently publishing an incomplete policy. Grant tools must decode as
the existing object shape with string arrays; mandatory-HITL tools must decode
as a string array. A load error returns no usable snapshot. Schema-valid SQL
`NULL`, JSON `null` and empty tool filters preserve their existing all-tools
semantics. In particular, nullable MySQL tools columns are not treated as
corruption. This does not introduce unknown-field validation or redefine what
an empty allow list means.

The poller also attempts immediate application before its ordinary tick loop;
there is no fingerprint-only startup seed. The implementation uses the current
SQL stores, API server and policy engine. It adds no second evaluator, policy
history service or publication UI. Inspect
[`internal/api/admin_policy.go`](../../internal/api/admin_policy.go),
[`internal/api/admin_mandatory_hitl.go`](../../internal/api/admin_mandatory_hitl.go)
and [the engine](../../internal/policy/policy.go) with the poller when reviewing
the final patch.

## Local consistency is not fleet-wide revocation

The 15 seconds describe a polling cadence, not a maximum convergence time.
A slow or failed database read can delay a replica indefinitely. After an
applied snapshot, a polling failure leaves that last applied snapshot active.
It does not install an empty overlay or acknowledge rows that were not applied.
That also means a newly committed restriction may not yet be enforced there.
There is no new per-request freshness check or fleet acknowledgement in CPH-01.

An Admin mutation and the writer's local refresh are separate operations.
Once its SQL transaction commits, a later refresh failure does not roll it back.
The successful CRUD response keeps its normal `201`, `200` or `204` status and
sets `X-Runkite-Policy-Reload` to `applied`, `pending` or `disabled`. A pending
refresh logs a warning; it is not a failed SQL mutation. Applied means a complete
snapshot was installed locally, not that it is acknowledged across the fleet.
Inspect the stored row and synchronization logs before submitting a replacement
write. The poller must recover a committed-but-unapplied change after SQL reads
recover. A saved row alone is not proof of active enforcement on every replica.

One consistent read and one engine swap also do not combine separate Admin
requests into a policy transaction. An operator changing a grant and a HITL
rule in two requests can still publish an intentional intermediate SQL state.
CPH-04 separately proposes expected-revision publication. It is not implemented
by this correction.

## Qualification and remaining release gates

Local checks completed on 4 December 2026 against the candidate working tree.
The original acknowledgement regression failed before the fix: the engine
returned allow while the restriction's marker advanced after a synthetic read
failure. The atomic engine regression separately reproduced mixed snapshot
decisions and caller-owned mutable inputs; a review-only initial overlay also
exposed an engine-enablement error. These are deterministic local failures, not
claims of an observed production incident.
The recorded command-level red proof used source `36226f9` before the local
correction; later green checks exercised the candidate changes.

Regression sources now cover failure and unchanged-row recovery, startup load
failure, startup's exact applied rows, initial review-only policy, paired
concurrent transitions, immutable inputs, cache invalidation, an old in-flight
decision, late older application and replacement-engine identity:

- [`cmd/policy_overlay_sync_regression_test.go`](../../cmd/policy_overlay_sync_regression_test.go)
- [`internal/policy/overlay_snapshot_test.go`](../../internal/policy/overlay_snapshot_test.go)
- [`internal/api/policy_overlay_test.go`](../../internal/api/policy_overlay_test.go)

Observed qualification:

- `CGO_ENABLED=0 go test ./...` and `go vet` passed with Go 1.26.11 on macOS
  arm64. No external-backend or provider environment was supplied to that full
  suite; packages with optional external prerequisites can skip those paths.
  The final `golangci-lint` run reported zero issues.
- The full `./internal/policy` suite passed under `-race` with Go 1.26.11 on
  Linux arm64. Targeted API, command and SQL-store race tests also passed,
  including the live strict-snapshot tests. This is not a claim that the entire
  repository ran under the race detector.
- Live snapshot tests passed against Postgres 17.12, MySQL 8.4.13 and SQLite. They
  exercise incompatible JSON shapes and recovery after repair, while preserving
  valid empty/NULL semantics. The MySQL check uses the migrated table types,
  including their nullable tools columns. See the backend
  [Postgres](../../internal/state/postgres/policy_overlay_test.go),
  [MySQL](../../internal/state/mysql/policy_overlay_test.go) and
  [SQLite](../../internal/state/sqlite/policy_overlay_test.go) regressions.
  All three backend checks passed again after the final transaction-cleanup
  changes.
- [`TestPolicySnapshotSQLReplicaRecovery`](../../internal/api/policy_overlay_sql_test.go)
  passed with Postgres, Postgres RLS and MySQL. Two independent HTTP engines
  share a real SQL store; one replica receives an injected snapshot-read
  failure, retains its previous policy and recovers after the fault is removed
  without another row change. This is bounded fault injection, not a killed
  database, provider-dispatched agent or full-fleet soak test.
- Admin tests passed 133/133. Lint had no errors and retained 13 existing Fast
  Refresh warnings. The production build passed with its existing chunk-size
  warning. The checked dependency audit reported zero vulnerabilities and its
  policy check exited successfully without an exception. The client/feedback
  regressions exercise pending, applied, disabled and missing/unknown headers,
  bodyless deletion, existing data-only callers and rejected-write/no-retry
  behavior.
- Python 3.12 OpenAPI checks passed 26 tests and covered all 170 Go routes.
  Static-site checks passed 52/52 with no broken local links in the 72-page,
  4,033-reference scan.
- `govulncheck` exited successfully with zero reachable vulnerabilities and zero
  imported-package vulnerabilities. It reported one vulnerability in a required
  module that the program does not call. That result does not establish that
  the complete dependency universe is vulnerability-free.

The local run logs were retained in the workspace evidence directory
`outputs/runkite-policy-sync-20261204`, including the original red proofs and
the final Go, Linux race, SQL snapshot, HTTP-replica, Admin, audit and OpenAPI
results. These checks qualify the exercised candidate and environments; they
do not prove future CI or production behavior. PR #112 subsequently passed all
18 hosted checks on `2abbf81` and merged as `69b374e1`; its merged-main smoke
checks passed too. This qualifies that revision and those exercised paths.
Later CPH-02 changes require their own qualification. New artifact builds and
release verification remain required.

Mongo has no durable grant or mandatory-HITL overlay tables. FinOps has a
separate poller and does not acquire this paired-overlay application contract
merely because its polling cadence is similar. Live-provider behavior,
production rollout and an extended multi-replica soak were not exercised.

## Why no new management page

The correction repairs an existing synchronization invariant. Admin already
edits the durable rows. New policy publication/history and effective-posture
indicators belong to CPH-04 and CPH-03. This slice changes misleading immediate
refresh copy and operator guidance without presenting a saved row as measured
fleet enforcement. Existing Grants and Mandatory HITL mutation flows also read
the local-refresh header. Pending and disabled produce warning feedback after
successful SQL mutation; a missing or unsupported header produces an
informational unknown-status message. A local applied response describes only
the responding replica. No path automatically retries a committed write to
chase a refresh result.

Use [configuration](../configuration.md#sql-policy-overlay-synchronization),
[the trust boundary](../trust-governance.md#sql-policy-overlay-synchronization)
and [the runbook](../ops-runbook.md#policy-overlay-synchronization) for the
operator contract.
