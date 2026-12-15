# Per-agent crash recovery policy (unreleased)

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Tracks [RFE #127](https://github.com/getrunkite/runkite/issues/127), CPH-05 in the
[control-plane hardening plan](control-plane-hardening-plan.md). This is a
source contract and learning record. Bounded local runtime, real packaged-worker,
SQL/race and Admin/browser qualification passed as recorded below. All 20 hosted
checks passed on `91c696c`; [PR #128](https://github.com/getrunkite/runkite/pull/128)
merged as `0d930c0b` using the personal account. Runtime release remains pending. Released
v0.10.0 artifacts retain their original recovery behavior. The predecessor
[PR #126](https://github.com/getrunkite/runkite/pull/126) merged as `64fccb15`
after all 18 checks passed; that does not qualify this separate change.

## Investigation follow-up (unreleased)

[CPH-07 / RFE #138](https://github.com/getrunkite/runkite/issues/138) connects a
read-only approval/action summary to existing crash recovery evidence. A marker
is shown only for the exact original run incarnation and generation, with the
strict reserved shape validated. A replacement row reusing the public RunID
cannot supply its status or recovery marker to old evidence. An app-owned
correlation ID never triggers a managed run lookup. Unknown or missing evidence
is not a safe-retry signal, and this adds no manual resume or replay control.
See the [investigation record](operation-investigation.md) and
[operator guide](../../site/support/operation-investigation.html).
Bounded local qualification of that follow-up passed;
[PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending.

## The failure window this addresses

A worker can write to a downstream system and die before saving its native turn
receipt or delivering a terminal result. Generation fencing prevents that
worker from committing a stale control-plane result. It cannot undo a payment,
email or repository change already accepted elsewhere. Automatically invoking
the agent again can repeat the external action.

The earlier [recovery notebook](engineering-notebook/02-recovery-and-original-identity.md)
separates this window from a lost acknowledgement after a committed native
receipt. Both matter. A native receipt also differs from a terminal outcome
already delivered to the control plane. These are three different observations,
not interchangeable evidence of success.

## Trusted selection, frozen at admission

Operators configure graph IDs in the existing configuration file:

```json
{
  "graphs": { "invoice": "./agent.py:agent", "search": "./search.py:agent" },
  "crash_recovery": { "invoice": "reconcile", "search": "reclaim" }
}
```

Bootstrap records the selected mode in trusted agent metadata. Admission
normalizes an absent mode to `reclaim` and freezes the result as
`metadata.run_manifest.crash_recovery`. A missing field on a legacy manifest
retains existing reclaim behavior. Caller-supplied run metadata cannot weaken
the agent policy or forge the reserved recovery disposition. Changing agent
configuration or restoring an agent definition changes future admissions, not
the frozen intent of existing runs. An unavailable agent lookup is not proof
that a weaker default is appropriate.

File bootstrap registers default-tenant agent rows only. Named-tenant deployments
must set trusted recovery metadata through their existing provisioning process
on the exact tenant/agent row. No new HTTP editor/API or automatic all-tenant
propagation is supplied. Verify the actual admitted manifest for the target
tenant. The E2E Go seed is qualification machinery, not a public setup command.

Only `reclaim` and `reconcile` are valid. Configuration loading rejects an invalid
value, including a malformed discovered bootstrap file, rather than silently
leaving an older recovery policy active. Configure the exact graph ID. The
choice is independent of connector grants, tool allowlists and the global
reclaim age/ceiling.

## State transition and precedence

`reclaim` preserves compatible bounded automatic recovery. A reclaimed native
adapter may recover its matching committed receipt or execute again according
to its existing rules. This mode does not assert idempotency or exactly-once
effects. The existing `reclaim.max_retries` limit remains a separate ceiling.

`reconcile` first allows the plane to recover an eligible terminal outcome
already delivered for the exact original record and attempt. Without that
authoritative outcome, recorded dispatch/attempt evidence is enough to regard
the work as possibly executed. The store guards both a newer generation and a
duplicate of the same generation transactionally before another executable
assignment can be admitted. Uncertain delivery is not treated as proof that the
worker never started.

The trusted completion path then commits `error` with an explicit unknown
outcome, without promoting uncertain business values into thread state:

```json
{
  "_runkite_crash_recovery": {
    "schema_version": 1,
    "mode": "reconcile",
    "disposition": "reconciliation_required",
    "outcome": "unknown",
    "attempt_generation": "1",
    "observed_at": "2026-12-05T10:00:00Z",
    "reason": "prior_dispatch_may_have_executed"
  }
}
```

This reserved object is in run metadata. The generation is an exact decimal
string so a browser cannot round a large attempt token. The timestamp records
the observation, not the moment an external action occurred. Known stored usage
remains available for settlement. The error does not mean no external effect
occurred, and it does not mean an observed effect necessarily occurred.

Completion, fencing and settlement remain tied to the original record. Storage,
broker or finalization failure must retain recovery work instead of acknowledging
an uncommitted result. A delivered terminal can win its existing durable race;
the disposition does not override a terminal that is already authoritative.
Run-ID reuse must not transfer recovery evidence to a replacement record.

## Deliberate conservative boundary

The new mode does not start a replacement adapter merely to inspect its native
receipt. An adapter-local committed receipt that was not delivered as a
terminal result is therefore insufficient for automatic success under
`reconcile`. This knowingly sacrifices some recoverable completed turns for a
smaller execution boundary. Under `reclaim`, existing committed-receipt replay
continues to work. The isolated adapter's stricter uncertain-launch-intent
refusal remains in force under both modes.

There is no manual resume or override endpoint in this feature. Operators
investigate the downstream operation, record evidence and deliberately create a
new run only when appropriate. Deleting rows, rewriting manifests or deleting
receipts to force retry destroys the evidence this policy is intended to retain.

## Alternatives and consequences

- A global no-retry switch would penalize repeatable read-only agents and would
  not preserve per-run intent across later configuration changes.
- A caller-provided `retry_safe` flag would turn an untrusted request into
  recovery authority. Even an operator assertion cannot prove downstream
  idempotency, so these mode names make no such promise.
- Checking only whether a generation increased misses duplicate delivery of the
  same generation. The authoritative store must guard both paths.
- Trusting an attempted dispatch to prove actual execution is also wrong. The
  conservative policy uses it only as evidence of uncertainty.
- Replaying a native receipt may avoid duplicate work, but invoking arbitrary
  adapter code to discover that receipt weakens this conservative boundary.
  Future receipt-only recovery would need a separate, verifiable contract.

This policy is valuable for non-repeatable operations. It can also leave work
for investigation when a worker died before executing anything. That false
positive is the intentional availability tradeoff of `reconcile`.

## Implementation map

- [Configuration decoder](../../internal/config/crash_recovery.go) and
  [bootstrap](../../cmd/serve.go): validate operator declarations and register
  trusted default-tenant metadata before accepting work.
- [Admission manifest](../../internal/api/run_manifest.go) and
  [run creation](../../internal/api/runs.go): normalize once, refuse unavailable
  policy and replace caller-supplied reserved evidence.
- [Recovery helpers](../../internal/state/crash_recovery.go) and
  [SQL attempt/completion transaction](../../internal/state/sqlcompletion/completion.go):
  fence duplicate handoff, retain uncertainty and avoid business-value promotion.
- [API recovery](../../internal/api/completion.go): distinguish delivered terminal
  proof from a failed or uncertain dispatch and preserve finalization.
- [Run Detail interpretation](../../admin-ui/src/lib/crashRecovery.ts): render
  current configuration, frozen policy and actual disposition as different facts.
- [Installed Python fixture](../../python/adapters/agent_framework_adapter/test_e2e.py)
  and [native counter](../../python/adapters/agent_framework_adapter/e2e_agent.py),
  plus [packed TypeScript fixture](../../typescript/runkite-runner/src/aiSdk.e2e.test.ts):
  observe consuming workers rather than infer execution behavior from a schema.

## Findings caught before publication

### A validator must be on the consuming configuration path

The first strict recovery validator was attached to the connector YAML loader
rather than the graph JSON loader that consumes `crash_recovery`. The helper
could be correct while actual startup still accepted an unsafe declaration.
Review and a failing [configuration regression](../../internal/config/crash_recovery_test.go)
exposed that mismatch. The validator now runs in `LoadLangGraphJSON`, including
files discovered during bootstrap. The
[startup regression](../../cmd/crash_recovery_test.go) also exercises the consuming
bootstrap path rather than only calling the helper.

The lesson is to trace the user input all the way to its consumer. Testing a
parser in isolation does not prove that a service actually uses it, and logging
then skipping a bad file could silently preserve an older policy.

### A lost conditional-write race still needs finalization

A competing terminal completion can win after recovery's first read. A false
attempt or completion CAS is not evidence that this caller may acknowledge the
queue lease. Even a reread showing a terminal must finish that original record's
remaining bookkeeping before disposal is safe. Usage settlement, holds, broker
closure and terminal hooks have different durable progress from the run status.

A failing [terminal-race regression](../../internal/api/crash_recovery_terminal_race_test.go)
forced the interleaving where another result commits and finalization then fails.
The corrected path preserves the lease until the winner is durably finalized.
It never converts a failed CAS into a claim that recovery itself committed.
This repeats a useful control-plane principle: terminal data and completed
cleanup are related facts, not the same fact.

### A fallback must keep its tenant and authority boundary

The file bootstrap's context is the default tenant. A correct graph ID in that
file does not configure a named tenant's same-named agent. The fixture must
explicitly provision the exact tenant row, and the operator must inspect that
row and its admitted manifest. Qualification's Go seed helper is not a product
configuration command. Similarly, a failed registered-agent lookup is not a
successful legacy lookup with a missing optional field. Admission now refuses
the failed read instead of selecting a weaker recovery default.

### Exact output requires exact storage decoding

Adding a decimal string to the recovery response would not by itself preserve
the attempt token. The SQL metadata reader previously decoded JSON numbers
through `float64`; `9007199254740993` then became `9007199254740992` before the
string was created. This could both misidentify the uncertain attempt and break
its completion fence.

The [reserved metadata decoder](../../internal/state/run_metadata.go) now reads
only the two generation controls as exact integers while retaining the existing
ordinary-metadata decoding behavior. It rejects malformed or duplicate control
fields and preserves valid legacy integer-string representation.
[Decoder regressions](../../internal/state/run_metadata_test.go) and the
[SQL conformance case](../../internal/state/conformance/crash_recovery.go)
exercise values above JavaScript's exact-integer boundary through MaxInt64,
including completion and replay. The lesson is to follow precision through
storage, internal comparisons and presentation, not only the final JSON field.

### Observe the executing generation and isolate qualification data

The first live packaged TypeScript run exposed a fixture assumption: it expected
generation 1, while the actual first native execution had generation 2. A queue
claim can expire before any durable dispatch intent is recorded. The contract
allows that never-delivered work to execute later. This was not a repeated tool
effect or a reason to weaken the policy.

The fixtures now capture the executing generation from the stored attempt plus
native tool context, or from the exact committed checkpoint request header.
They compare the final disposition and unchanged attempt/completion fences to
that observed token. Factory/model/tool counts remain strict. Replacing the
assertion with a loose lower bound would miss the invariant being tested.

A separate rerun reused the fixture database and inherited usage from an earlier
run. That invalidated an absolute accounting expectation without demonstrating a
product accounting defect. Consuming qualification uses fresh owned databases
and separate Redis namespaces for each profile. Preserve failed logs and their
cause, then run the complete fixture again against the intended fresh state.

## Local qualification (5 December 2026)

Hosted qualification found two Python test callbacks capturing loop variables.
Bind each replay collector directly to its own list and capture each notification
event when defining the callback. Passing runtime assertions alone does not
qualify Python lint or formatting. The follow-up reruns both repository-wide
checks with the hosted Ruff 0.17.6 version and the fifteen isolated adapter tests.

The final production Go implementation and built Admin asset were exercised
locally. Receipts, hashes, failed attempts and final logs are retained under
`outputs/runkite-cph05-20261205` in the maintainer workspace. These results qualify
the named source/artifacts and operations, not every combination or later build.
The local packages retain version 0.10.0; they are fresh builds of unreleased
source, not evidence that the published 0.10.0 registry packages contain this work.

The consuming-worker matrix passed:

- Python 3.12.15 with native Microsoft Agent Framework 1.23.0, installed from the
  freshly built runner wheel into a clean consumer environment. SQLite/in-process
  passed all three applicable tests in 36.677 seconds; Postgres/Redis passed all
  three in 64.957 seconds. The two new external-effect and adapter-only-receipt
  cases executed in both profiles. One separate optional native chat-bridge test
  was skipped in each profile, explicitly outside these consuming results.
- TypeScript AI SDK 7.0.155, using `npm pack` and a fresh installed consumer outside
  the checkout. All 59 packed runtime files matched the built distribution,
  package version 0.10.0, with tarball SHA-256
  `6d70357d477a170553f177f013ad2213e91ccbe23e98de87b656931982a6a5a4`.
  Final SQLite/in-process passed 50/50 tests with no skips in 28.38 seconds.
  Final Postgres/Redis passed 50/50 with no skips in 55.13 seconds. The exact
  executed generation was captured, rather than assumed to be 1.

Both languages used scripted local models and externally observed file effects.
After the effect and before receipt commit, the actual worker was killed with
SIGKILL and replaced. Conservative recovery retained the unknown disposition
without a second factory/model/tool execution. Separate committed-native-receipt
crashes preserved compatible replay under `reclaim` and deliberately required
reconciliation under `reconcile`. These process-crash counters do not qualify
filesystem power loss or real provider behavior.

Additional local evidence passed:

- Native Go 1.26.11, CGO disabled, complete `./internal/... ./cmd/...` tests in
  `native-runtime-final.log`. Linux arm64 Go 1.26.11 with CGO enabled passed the
  broad race run across API, bridge, configuration, models, state and commands in
  `linux-race-final.log`.
- Real PostgreSQL 17.12 and MySQL 8.4.13 completion/conformance tests, natively and
  under the Linux race detector, in `live-sql-completion.log` and
  `live-sql-race.log`. This includes exact 9007199254740993 and MaxInt64 recovery,
  duplicate/reclaimed dispatch, concurrent first dispatch, terminal precedence,
  known usage, finalization and original-record replacement cases.
- Fifteen existing isolated synthetic-runtime tests. This retains the stricter
  launch-intent boundary, but is not a real OpenShell qualification.
- Admin lint/build and all 219 UI tests. Lint retains 16 existing warnings;
  the build retains its existing bundle-size warning. Browser checks used the actual
  embedded `index-D1elasm4.js` against a real Go/SQLite fixture: unknown outcome,
  success, legacy/malformed data, current agent versus frozen prior run and
  Review separation. Review made zero Admin API requests, and browser inspection
  made no non-authentication application writes. Mobile/responsive layout was
  not checked in this browser pass.
- `govulncheck` reported zero called or imported-package findings. One advisory
  remained in a required module outside the imported packages. This does not
  establish that every transitive dependency or uncalled path is vulnerability-free.

Final Go lint reported zero issues in `golangci-lint-final.log`. Focused native
and Linux race checks passed again after two test-only lint fixes; production Go
code remained unchanged from the full runtime checks and built binary. Actual
dev startup checks rejected a missing explicit configuration file and an invalid
recovery mode with the expected policy errors (`startup-qualification.json`).
Schema and static checks passed: 72 OpenAPI contract tests covering all 177 Go
routes (71 public, 83 Admin, 25 internal), 52 site tests and 19 Pages helper tests.
The handbook check found 73 HTML pages and 4192 local references with no broken
links. Owned-file hashes and Markdown target checks are recorded separately in
`docs-openapi-qualification.json`.

The additional [Go API acceptance fixture](../../internal/api/crash_recovery_redis_test.go)
passed against actual Redis 7.4.11 natively and under the Linux race detector.
Eight concurrent reapers produced one atomic replacement. Under `reconcile`,
the external counter stayed at one, the original attempt became explicitly
unknown and no executable replacement was delivered. Under `reclaim`, the
counter reached two at generation 2 with a ceiling of 2. Same-generation Nack
under `reconcile` also produced no second effect. All three cases passed in
`redis-concurrent-reapers.log` and `redis-concurrent-reapers-race.log`; final
lint for the new test reported zero issues. This synthetic Go API fixture is
separate from the four actual packaged-worker profiles above.

Retained failures are classified separately from final product results. The
first child Python attempt could not bind loopback ports in that execution
sandbox, so no consuming assertion ran; its permission request was aborted
without a grant or denial. The parent ran both profiles through its already
working local test environment. Initial Node setup lacked the example's
`node_modules`. Later runs exposed the hardcoded-generation and reused-database
fixture assumptions described above. Final runs used the corrected strict
assertions and fresh owned state. No security or product gate was disabled.

The predecessor [PR #126](https://github.com/getrunkite/runkite/pull/126) merged as
`64fccb15` after all 18 checks passed. All nine observed post-merge workflows
succeeded, including [CI](https://github.com/getrunkite/runkite/actions/runs/47490685034)
and [Pages](https://github.com/getrunkite/runkite/actions/runs/47490685095). Those
hosted results qualify the predecessor, not this new source.

Hosted CPH-05 CI passed all 20 checks, including the full test suite and race
regressions, on `91c696c`. PR #128 merged as `0d930c0b`; runtime release remains
pending. No live
provider, credential/IdP, production fleet, real OpenShell, extended outage,
backup restoration, other transport/backend or multi-replica soak is established
by these checks. Neither process termination nor exactly-once external effects
is claimed. The mode still depends on cooperating upgraded planes/runners and
cannot undo effects or stop an earlier in-flight downstream request.

## Recall this when revisiting the design

Ask what is authoritative at each point: a configured mode, a frozen manifest,
a recorded attempt, a native receipt or a delivered terminal. Then ask which
transaction prevents a second executable handoff, and which system can prove
whether the external action happened. The control plane can retain uncertainty
honestly even when it cannot answer that last question.

For a design interview, explain the counterexample first: an external payment
succeeds, the worker dies before receipt commit, and the queue redelivers.
Fencing solves competing result writers. This policy controls whether another
writer may execute at all. Downstream idempotency and reconciliation still
solve a different problem.
