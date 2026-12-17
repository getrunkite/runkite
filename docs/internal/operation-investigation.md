# Investigate one operation without inventing execution

[Operator timeline](operator-timeline.md) adds a chronological view of
the existing record timestamps in source builds after v0.11.1. The API
and evidence limits below still apply.

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-07 source work under
[RFE #138](https://github.com/getrunkite/runkite/issues/138), based on
[PR #137](https://github.com/getrunkite/runkite/pull/137), merged as `4a952fd5`
after all 18 checks passed on `9e99326`. This first read-only slice is implemented
and bounded local qualification passed. [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending. Published v0.10.0 does not include the investigation view.
The [hardening plan](control-plane-hardening-plan.md#cph-07-explain-an-operation-using-the-records-already-present)
remains the acceptance baseline. Runtime release is deferred until the agreed
work and release qualification are complete.

## The problem is a join of different facts

An operator can already inspect an approval, a managed connector attempt and a
run. Those records answer different questions. A human vote records authority;
the caller still has to invoke its saved operation. A dispatch intent records
the protected send boundary, not delivery. An observed response can contain a
tool or RPC error. A cancelled or crashed run cannot undo an external effect.
Moving these facts onto one screen must not turn correlation into execution.

CPH-07 adds a read-only metadata projection over existing records. Its anchor is
an exact pending-action ID or connector-action ID. It does not create another
operation, backfill authority, consume approval, discover tools, query a provider
or decide that an uncertain effect is safe to repeat. The existing approval,
execution and recovery paths keep their own server-side checks.

## Separate approval from each execution attempt

An action UUID identifies one managed request attempt. A pending approval ID
identifies a separate one-shot capability. An attempt recorded as
`approval_required` can remain historical after a later attempt consumes its
linked approval. The investigation therefore keeps the approval's recorded
state and effective observation separate from every retained attempt's state.
It never relabels an older attempt as executed because somebody approved it.
For app-owned rows, elapsed expiry can make a still-pending row effectively
expired. An already-approved row is not silently revoked merely because its
recorded deadline elapsed. This view does not replace the app's execution
deadline or the current poll's authorization checks.

A matching retry has a new action UUID. Neither UUID supplies a business
idempotency key. `dispatch_intent` means intent was committed before the protected
call. `response_observed` means Runkite obtained a complete correlated response,
including errors. `outcome_unknown` means the effect might have happened.
Independent target-side evidence is needed to resolve business success.
The derived `awaiting_review` label applies only to an effectively pending
approval, and `approved_awaiting_caller` only to approved. A historical attempt
with a closed, expired or unavailable approval does not invent a current wait.

The app-owned `/governance/decide` path has another owner. Its `run_id` is a
correlation ID, not a managed run. It creates no run or connector action history.
An app-owned approval has its own expiry and polling contract; the app retains
the exact proposal, continuation, credentials, execution deadline and effect
idempotency. The investigation must not call `GetRun` merely because that
correlation string happens to match a managed public run ID.

## Original identity is a safety boundary

Managed evidence belongs to the original tenant, agent, connector, tool,
argument identity, run incarnation and generation. Candidate attempts must carry
the exact pending ID and matching binding tuple before the projection joins
them. A same public RunID, timestamp, similar tool name or digest alone is not
enough. Missing or inconsistent historical bindings remain unsupported evidence.

Run status and crash recovery are exposed only after an exact original-run
match. A deleted and recreated public RunID cannot lend its status, result or
recovery marker to old evidence. A CPH-05 reconciliation marker must also match
the exact generation and its strict reserved schema. Missing, malformed or
unrelated markers do not establish a known outcome. This is a read of an
existing disposition, not a new recovery transition.

## An observation does not renew authority

The view can compare recorded policy/quorum and configured target digests with
local observations. Its positive binding label is `recorded_bindings_match`.
That is deliberately narrower than current authorization. The responding
replica can be stale, configuration can change after the read, and a recorded
approval does not attest a remote tool's implementation or credential value.

The current tool schema remains `not_checked`. Reusing the normal approval
validator would perform live discovery, so this read does not call that
validator. It performs no PDP decision, provider check, credential resolution,
connector invocation or automatic approval expiry/maintenance write. A caller
must use the ordinary execution path and its current checks before an effect.

## Bounded, nontransactional completeness

Related-attempt discovery is limited to an existing tenant/run/agent/connector
candidate scan of 100 rows plus one lookahead. Exact matching happens after
that scan. The result retains at most 20 attempts, including a connector-action
anchor when used. Unrelated candidates can fill the scan before every matching
attempt is found. A cap is therefore a visible limit, not proof that only the
displayed attempts ever existed.

Each source reports its own availability, support and boundedness. A failed or
unsupported secondary source must not erase successfully read anchor evidence
or turn an absent row into a confirmed negative. Missing and foreign-tenant
anchors remain unavailable to that caller. Unsupported stores do not acquire
SQL investigation support through a UI link.

Coverage distinguishes `complete`, `partial`, `not_found`, `unavailable`,
`unsupported`, `not_applicable` and `not_checked` as applicable to each source.
The summary supplies record timestamps. Action detail is the separate
bounded reader for individual events. Generations and record versions use exact decimal strings,
so large values do not round through JavaScript numbers.

The assembled response is a sampled, nontransactional metadata snapshot. Approval,
attempts, run and local binding observations can change between reads. Manual
Refresh obtains another observation, not a consistent database transaction,
watch subscription or execution receipt. A partial or capped result cannot
establish a complete history or the absence of an external effect. Evidence
export is a separate [CPH-08 contract](scoped-evidence-export.md).

## Authorization and redaction

The four GET routes are:

```text
/admin-api/operation-investigations/pending-actions/{id}
/admin-api/operation-investigations/connector-actions/{id}
/review-api/operation-investigations/pending-actions/{id}
/review-api/operation-investigations/connector-actions/{id}
```

Admin requires a verified explicit Admin identity and one mandatory `tenant_id`
query value, including on deployments permitting older default-open Admin reads.
Review remains explicitly authenticated, verified and tenant-scoped with governance read authority;
approval authority includes read authority. A filter or URL is never a substitute
for those checks. A foreign Review ID must not leak an anchor or its joined
metadata.

Only GET and HEAD are accepted. Only the tenant query is accepted; Review derives
its tenant from authenticated authority and needs no query, but accepts an
exactly matching optional selection. A wrong selected tenant is refused without
returning another tenant's anchor. IDs are opaque strings, not UUID-only input.
They are at most 256 UTF-8 bytes and exclude slash, backslash, controls, `.` and
`..`.
Reads have a five-second deadline, use fixed generic errors and return
`Cache-Control: no-store`. These endpoints do not change the authorization of
older detail reads or approval mutations.

Both views use a typed metadata allowlist. Even Admin's investigation response
omits raw arguments, free-form reason, requester identity, conversations and
global credential leases. It does not reuse a raw pending/action JSON object as
an investigation DTO. Existing separately authorized detail pages keep their
own contracts. Identifiers, target/policy digests, timestamps and outcome
metadata can still be sensitive. Read access is not permission to publish them.

## The next-step owner is advice

The view identifies whether the application, managed caller or operator owns
the next investigation or continuation step; `none` and `unknown` remain
possible rather than inventing an owner. This is a fixed advisory derived
from the visible facts. It does not transfer authority, launch a callback or
promise a framework can resume. In particular:

- Approved but uninvoked work waits for its owning caller. Approval is not a
  dispatch record.
- An app-owned caller follows its saved-operation polling and idempotency
  contract. It never obtains a manufactured managed run.
- An uncertain dispatch or crash recovery disposition requires downstream effect
  investigation. Do not retry to fill an evidence gap.
- Unsupported or partial records require source/availability investigation;
  they do not become safe through a generic Resume button.

The [operator walkthrough](../../site/support/operation-investigation.html)
connects these observations to the existing approval, action and recovery pages.

## Design choices and rejected shortcuts

Joining records by public RunID alone was rejected because deletion and reuse
could attach an old approval to a new run. Joining every action in a run was
rejected because a run contains unrelated effects and multiple attempts.
Inferring execution from approval was rejected because neither managed retry nor
app continuation is performed by the approval mutation.

Running current approval validation on GET was rejected because its live tool
discovery would turn a metadata read into external work. Returning raw model
objects was rejected because old fields and future extensions could expose
arguments, requester data or free-form text through Review. Silently dropping a
failed source was rejected because absence would look like a complete negative.
An unbounded audit/history scan was rejected because an operator detail read
must have predictable resource bounds and honest completeness labels.

### Review findings: honest advice needs the same care as authority

The initial projection's generation check validated a crash marker against the
stored completion, but did not bind it to the attempt being investigated. A
later generation's valid marker could therefore describe an older attempt. The
corrected join requires marker, completion, current run and investigated attempt
generations to match exactly, alongside the original incarnation. A truthful
marker can still become false evidence when joined to the wrong identity.

The initial derived label also treated an old approval-required attempt as
awaiting review after its linked approval had closed. Preserving the raw
recorded state was necessary but insufficient: the derived wording needed to
respect effective pending versus approved versus closed/unavailable states.
Historical evidence must not masquerade as an action somebody can perform now.

Finally, a secondary attempts-read failure could leave a matching approved
pending row with advice for the managed caller to reinvoke. That missing source
could hide a dispatch intent or unknown outcome. The corrected projection
suppresses managed-caller continuation advice on incomplete managed-attempt
coverage, both in the summary and per attempt. App-owned continuation retains
its separate contract. Any row carrying the app namespace's expiry field also
refuses managed-run observations, even when other legacy fields are malformed.

These are projection and human-intent safeguards, not new execution tokens.
Server execution checks remain mandatory. Regression and consuming qualification
results are recorded separately below; source correction alone is not a passed
runtime claim.

Contract review also caught a signed-decimal regex error: an ungrouped negative
alternative admitted smaller negatives and the explicit MinInt64 case but
rejected other valid 19-digit negative RPC codes. Adding negative MaxInt64 and
19-digit boundary cases made the contract check fail; grouping the alternatives
restored the complete signed range. Testing only zero, a common value and the
special minimum would have missed it. The wire schema and UI must preserve the
same exact values as Go even when JavaScript cannot represent them as numbers.

## Source and regression map

- [Typed DTOs](../../internal/investigation/types.go),
  [pure projection](../../internal/investigation/build.go) and
  [identity, recovery and advisory rules](../../internal/investigation/evidence.go)
  keep source reads separate from interpretation.
- [Projection regressions](../../internal/investigation/build_test.go) and
  [strict recovery regressions](../../internal/investigation/recovery_test.go)
  cover joins, boundedness, independent approval state and exact generations.
- [HTTP reader](../../internal/api/operation_investigation.go) and
  [API tests](../../internal/api/operation_investigation_test.go) bind tenant,
  verified authority, pure local snapshots and bounded secondary reads.
- [UI parser](../../admin-ui/src/lib/operationInvestigation.ts),
  [request reader](../../admin-ui/src/api/investigation-reader.ts) and
  [page](../../admin-ui/src/pages/OperationInvestigation.tsx) correlate the
  selected subject, reject unsupported wire shapes and render fixed guidance.
- [OpenAPI generator](../../scripts/openapi/build.py),
  [drift checker](../../scripts/openapi/check.py) and
  [negative contract tests](../../scripts/openapi/test_contract.py) preserve
  strict DTO fields, nullability, exact decimal values, bounded coverage,
  workspace authentication and the metadata allowlist.

## Qualification and remaining gates

Bounded local qualification passed on 5 December 2026. Completed checks are:

- Native Go: the final API/auth/investigation suites passed on Go 1.26.11,
  Darwin arm64 with CGO disabled. Their JSON events recorded 1,530 passes and
  27 skips, including nested subtests; the core projection contains 21 top-level
  test functions. Scoped golangci-lint reported zero issues. Skipped opt-in tests
  do not qualify their unavailable environments.
- UI: 265 tests passed; lint had zero errors and 16 inherited warnings.
  TypeScript checking and the Vite build passed.
- API contract: all 100 OpenAPI tests passed, including 20 new negative
  investigation contracts. The route check covered all 182 registered Go routes.
  The specifications described 71 public, 88 Admin/Review and 25 internal operations.
- Static documentation: all 52 site tests and 19 Pages artifact tests passed;
  76 HTML pages and 4,394 local references had zero broken links, with 73 pages
  reachable from the catalogs.
- Actual built browser: authenticated Admin and a separate verified tenant
  Review session were exercised at 1280 by 720 on a fresh loopback server with
  real SQLite synthetic records and the embedded built assets, using Go 1.26.11
  on Darwin arm64 with CGO disabled. Unknown action outcome and consumed approval
  rendered separately; manual Refresh preserved unknown and changed the
  evaluation timestamp. An app correlation ID colliding with a managed run
  showed no managed-run observation or link. Source-detail/investigation links
  worked in both workspaces. Review supplied no conversation link, and sign-out
  cleared loaded metadata.

The browser visual record and screenshot hashes are in
`outputs/runkite-cph07-20261205/browser/browser-visual.json`. Its separate
`browser-result.json` has `pass: true`, unchanged records and zero investigation
mutations. HTTP observations alone are not rendering proof; the actual visual
exercise supplies that separate evidence. Mobile visual layout, production
services and external business effects were not checked.

The full Linux arm64 Go 1.26.11 race suites, with CGO enabled, passed with 1,530
pass events and 27 skips; the API package took 311.684 seconds. That full run
compiled before the final authentication `no-store` header and opt-in browser
fixture guard changes. It is not described as a full final-source rerun. A
subsequent focused Linux race run on the final source passed 44 test events with
one optional browser-fixture skip, covering the eight new API top-level tests,
Review route allowlist and a core recovery regression. The unchanged core had
already passed the full Linux run. The exact current source also passed the full
native suites described above. Final scoped lint reported zero issues.

An initial Linux invocation encountered a `noexec` temporary-directory
configuration before executing any test. It remains environment setup evidence,
not a failed product assertion or a passing race run. The successful runs used
the corrected `GOTMPDIR`. Ordinary test runs skip the opt-in interactive browser
fixture; its actual browser pass is the separate observation above.

The maintainer evidence root is `outputs/runkite-cph07-20261205`:
`qualification.json` records pass/skip events and sequence limits;
`go-qualified.jsonl`, `linux-race-final.jsonl` and `linux-qualified.jsonl` preserve
the individual runs. `qualified-source.json` records 900 Go/embedded inputs with
aggregate SHA-256
`51e3ebf43a0156db0f4eba397c89e258554b8d07c52fda8d08aac553cad26e52`.
The checks cover joins, caps, partial sources, approval without invocation, app
correlation, exact-incarnation reuse, strict recovery, direct authorization,
redaction and refusal of live schema discovery. They do not transform earlier
CPH results into new qualification.

[PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending.

[PR #139](https://github.com/getrunkite/runkite/pull/139) was merged on
5 December 2026 at 16:30:03 UTC as
`d2a7ad93bfc32a3b6ef20cef0a42e473109ea058`, by personal account
`sharanharsoor`, after all 19 hosted checks succeeded on
`efed686487d01caac746afa6f3caca5332b35f75`. Hosted CI run `47537963966`
includes full-test job `145729563971` and real-Vault job `145729563963`.
This qualifies that PR head within those workflows; it does not release a new
runtime or qualify the later CPH-08 source.

This slice adds no provider or live IdP qualification, execution retry guarantee,
cross-replica consistent snapshot, fleet acknowledgement, complete audit export,
external business reconciliation or released runtime artifact.

## Recall when revisiting this work

Ask which record supplied a fact and which exact identity justified its join.
Then ask whether the field describes historical approval, local applicability,
dispatch, observed protocol outcome or business outcome. These are distinct
claims. A useful system-design exercise is to delete and recreate a public run,
approve without invoking, fail one secondary store read and fill the candidate
scan with unrelated attempts. The view should become narrower or explicitly
incomplete in each case, never more authoritative.

## Follow-up: carry evidence offline deliberately

The [CPH-08 export](scoped-evidence-export.md), tracked under
[RFE #140](https://github.com/getrunkite/runkite/issues/140), adds an Admin-only download from
this same anchored scope. Its source work uses bounded typed event records and
a mandatory terminal completeness record. A file can remain partial even when
all delivered bytes validate, and `history_complete` remains false. The existing
Review metadata API does not acquire an export endpoint. Neither download nor
byte digest grants execution authority, independent attestation or business-effect
verification. See the [operator export guide](../../site/support/evidence-export.html).
