# Compare an exact proposal without applying it

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies actual public
artifacts and final checks. Source/fixture observations below retain their named
versions, dates and limits; they do not attest to your deployment. The later
[conditional publication workflow](policy-publication-and-rollback.md) is a
separate mutation boundary. Preview grants no execution or publication authority.

## Historical source qualification, December 4, 2026

Status at that milestone: unreleased CPH-04A implementation record.
Tracking: [RFE #117](https://github.com/getrunkite/runkite/issues/117) in the
[hardening plan](control-plane-hardening-plan.md#cph-04-preview-and-publish-policy-changes-safely).
Bounded local candidate qualification passed. [PR #118](https://github.com/getrunkite/runkite/pull/118)
merged as `78ee6c4a` after all 18 checks passed. Runtime release remains pending. Published v0.10.0 artifacts do not contain
this API/page. CPH-03 merged through [PR #116](https://github.com/getrunkite/runkite/pull/116)
as `557657ef` after all 18 checks passed; that does not qualify this new slice.

## Subsequent baseline authority metadata (unreleased, 5 December 2026)

[RFE #123](https://github.com/getrunkite/runkite/issues/123) adds optional captured
`overlay_authority` and matching `baseline_overlay_authority`, plus current-server
`candidate_revision_scope: "hypothetical_from_baseline"`. The candidate mints no
future publication identity. Both authority fields absent supports older servers;
one-sided/malformed metadata does not silently establish a binding. The policy
hash format remains unchanged. See the [B3 record](policy-authority-generation.md);
this later work is qualified separately from the original preview below.

## Preview first, publication later

An operator should be able to compare proposed grants and mandatory review
against declared cases before changing active authority. The existing Admin
editors save immediately, and `runkite sim` creates real runs that can call real
connectors. Neither is a safe substitute for a nonexecuting comparison.

CPH-04A adds Admin-only source capture and preview. It does not publish policy,
create history, roll back an edit, issue approval, dispatch a tool or gate the
existing editors. Transactional publication/rollback remains a later phase of
CPH-04. A preview result is never an authorization capability or execution
receipt, even when every declared case has a determinate allow.

## One source identity must bind the hidden layers too

GET `/admin-api/policy-preview` captures the responding process's active engine.
It never reads the latest SQL rows. The exported editing surface is only the
currently applied `{grants, mandatory_hitl}` overlay pair. Configuration
baselines, predicates and the declared remote contract remain private in a
frozen source bundle and cannot be edited through the candidate.

Three identities answer different questions:

- `policy_revision` is the effective `policy-v1-` authority fingerprint.
- `overlay_digest` is `preview-overlays-v1-` over the public replacement pair.
- `source_digest` is `preview-source-v1-` over the separate frozen source layers
  and evaluator semantics. It is not merely another name for the effective hash.

Suppose an overlay hides a configuration grant. Two different hidden baselines
can then produce the same effective authority. Removing the overlay exposes
different behavior, so comparing only the effective revision could accept a
proposal against the wrong baseline. Binding the raw layers closes that
ambiguity without exporting those private layers to the browser.

The editing projection and private evaluator bundle are independent copies.
Changing exported overlay slices cannot change frozen authority. Existing
unsupported, oversized or ambiguous configurations are refused for preview
rather than approximated; their live evaluator is not modified. An omitted
policy engine cannot be silently converted into enabled default-deny `{}`.

The HTTP response adds schema/source, opaque process ID and sample time. Source
is `active_http_process_policy`, not current database or fleet state. The request
binds `expected_source_digest` and `expected_policy_revision`; the handler also
rechecks the engine identity and current source before returning. A concurrent
change yields a conflict and requires manual source reload. This is optimistic
read consistency, not a transaction, write lock or future publication authority.

## The proposal replaces overlays, not configuration

POST accepts both explicit candidate arrays and 1 through 256 declared cases.
An empty candidate array removes that overlay layer in the detached comparison;
it does not remove a configuration baseline. Candidate overlay rows need unique,
nonempty IDs. Grants retain exact scope bytes; mandatory-HITL duplicate scopes
follow the evaluator's existing restrictive trim compatibility.

Diffs report added, removed and changed row IDs separately for grants and HITL.
They compare exact bounded content, not exhaustive security impact. A changed
row can leave a supplied case's effect unchanged; unprovided cases remain
untested. Private predicates/defaults are held constant, not exported as a new
editable deployment-policy format.

The parser rejects unknown, duplicate, case-variant and null schema fields before
evaluation. It limits the request to one 1-MiB JSON document, depth 32, 256 cases,
256 rows per overlay list, 64-KiB arguments and 128 unique tool entries per list.
Scope and metadata bounds are 256 UTF-8 bytes. Arguments retain exact JSON
numbers and business-key spelling. `${ENV}` or credential-locator-looking text
in arguments is literal fixture data, never a resolution request.

## Remote policy uncertainty remains a result

Both detached engines use the existing active-policy evaluator. They retain
remote-policy presence because it affects local no-grant/default behavior, but
no HTTP client or live I/O provider is used. If a case reaches the PDP without
an explicit fixture, its outcome is `indeterminate`, not a fabricated deny,
allow or passing expectation. An earlier local short-circuit denial can still
be determinate without reaching the PDP.

Each case can declare independent `baseline_remote` and `candidate_remote`
assumptions: `contract_revision`, `effect`, optional reason code and rule ID.
The contract revision must exactly match the captured declaration, including
an explicit empty revision for an unversioned legacy contract. A fixture supplied
when no remote contract exists is invalid. `remote_fixture` says whether that
assumption was actually used. It is not evidence of a real PDP response,
availability, credentials or remote implementation identity.

Results bind source, baseline/candidate policy revisions and overlay digests.
They declare `preview_only: true`, `applied: false`,
`authorizes_execution: false`, `evaluation_scope: active_policy_evaluator` and
the omitted gates: admission, audit persistence, credentials, tool execution
and fleet rollout. These omissions matter even for a determinate logical result.
No run, pending approval, capability, action record or audit write is created.

## The browser must not rewrite the experiment

The separate **Platform → Policy preview** page performs no automatic source
fetch or evaluation. Load source explicitly replaces its editors. The loaded
pair contains only string/list policy fields, so formatting that projection
introduces no numeric conversion. User candidate/case JSON is then kept as raw
text. Syntax inspection may parse a temporary copy, but the request envelope
splices the original text without a parse/stringify round trip. This preserves
large business numbers, exact padded identities and duplicate keys for the
server's strict diagnostics.

Editing either input aborts evaluation and invalidates its result. A generation
guard prevents late replies from displaying against a newer draft. 409 clears
the source binding and result and requires manual reload, without auto-retrying
the proposal against a different baseline. Draft text is kept only for reference;
Load source resets it. 401/403 clears source, drafts and results. Unsupported
contracts also clear the old state. Nothing is stored in browser storage.

Requests use normal Admin cookie/CSRF, no-store, redirect refusal, a ten-second
whole-read deadline and a two-MiB response cap; request size is checked in UTF-8
bytes before POST. There is no polling, automatic retry, publication control or
live-simulation action. The UI validates known source/result identities and
case correspondence before showing a result. Unknown effects/statuses or
authority flags cannot become a positive preview. Indeterminate cases have no
pass/allow counter. Results omit raw case arguments and free-form remote errors.

## Local qualification, 4 December 2026

This preview slice was checked on branch `feat/policy-change-preview`, based on
merged main `557657ef1df06066bc3b01cfbac7f51a327a7838`. The final UI and embedded
assets were frozen before the desktop browser checks. Later edits only recorded
these qualification facts and corrected documentation status. Earlier
CPH-01/02/03 checks are separate evidence, not qualification of this slice.

- Go 1.26.11 on macOS 26.7.1 arm64, `CGO_ENABLED=0`:
  `go test ./internal/... ./cmd/... -count=1 -timeout=15m` passed across 39 tested
  packages. External-backend tests retain their environment-dependent skips;
  this command does not establish live-provider or database-fleet health.
- Linux arm64 `golang:1.26.11`, CGO enabled:
  `go test -race ./internal/policy ./internal/api ./internal/auth ./cmd -count=1 -timeout=15m`
  passed. The API package took 278.743 seconds. The disposable test container
  was removed normally.
- The actual-route preview API suite passed ten repetitions. Independent frozen
  core/API and frontend reviews found no remaining blockers. Review found a
  contract-checker gap, now covered: a CSRF header alone is not authentication.
- Policy `go vet`, golangci-lint 2.12.2 for policy/API, and current `govulncheck
  ./...` passed. The vulnerability scan found zero reachable/imported-package
  findings and one finding in an uncalled required module. That result is dated,
  not a promise about later advisories.
- Node 26.11.0: 162 Admin tests passed, including raw transport and late-response
  invalidation. Production typecheck/build passed and rebuilt the embedded
  assets. Lint exited zero with existing Fast Refresh/control-regex warnings and
  intentional preview control-regex/numeric-precision fixture warnings. The
  production build retains its bundle-size warning; these are not zero-warning
  claims. No dependency manifest or lockfile changed.
- OpenAPI build/check covered all 173 extracted Go routes, and 40 contract tests
  passed. The public/internal specs did not change. Static checks passed 52 site
  tests, 19 Pages-artifact tests and 4,042 local references in 72 HTML pages with
  zero broken links.

The local browser fixture used the actual Go server, final embedded UI, real
Admin/Review session middleware, in-memory SQLite and synthetic identities at
1280 by 720. Observed source loading and a draft that changed a delete from
logical deny to mandatory-review pending while read stayed allow. The row diff
showed the changed grant and added HITL rule. Editing cases removed the result.
A changed source rejected evaluation and required manual reload. An unfixtured
reached remote contract displayed indeterminate on both sides. A simulated 403
cleared source, both drafts and result. Separate scoped Review sign-in and a
Review preview URL made zero Admin-preview requests and returned to Review
evidence. The fixture exited successfully after the checks.

This was a desktop loopback check, not production, mobile, a live IdP/PDP/Vault,
model/tool execution, extended load or multi-replica soak qualification. The
remote URL was a tripwire, not a successfully authenticated policy service.
SQL publication, history and rollback are unimplemented. Subsequently PR #118
merged as `78ee6c4a` after all 18 checks passed. Runtime release and published
artifact/site verification remain separate; these local results do not qualify
new artifacts.
Local receipts are retained under `outputs/runkite-cph04-preview-20261204` and
`outputs/runkite-cph04a-20261204` in the authoring workspace, including the
browser screenshot and source/asset hashes.

The exercised acceptance contract includes:

1. Snapshot and proposal identities cover separate raw layers, including a
   hidden-baseline change beneath the same effective policy. Public mutation
   cannot modify the frozen bundle; concurrent source changes conflict.
2. The actual existing evaluator supplies local deny/pending/allow semantics.
   Reached unfixtured PDP paths remain indeterminate; declared fixtures are
   independent per side and never call a live webhook.
3. Preview changes no live engine revision, overlay rows, audit observation,
   approval, action or queue. Network tripwires cover model, Vault, PDP, tool
   and tracing/export paths. This is bounded code-path evidence, not a sandbox
   for arbitrary extensions added in the future.
4. Parser bounds, exact padded strings, large numbers and replacing duplicate
   scopes remain explicit. Unsupported legacy source fails preview only.
5. Direct API calls require Admin and normal cookie CSRF. Review has no preview
   route, global source fetch or proposed-authority control.
6. UI tests cover raw transport, conflicts, unsupported/denied state clearing,
   source/draft generation races, bounded reads and indeterminate outcomes.
   Browser qualification occurs after final review/source freeze and records
   its viewport and backend/provider limits.

See [Admin operation](../admin.md#policy-preview-unreleased), the
[API contract](../api.md#policy-preview-unreleased) and the
[runbook](../ops-runbook.md#policy-preview-unreleased).

## Questions for later recall

- Why can the effective policy hash miss a baseline change hidden by an overlay?
- Which inputs are frozen, exported, editable and deliberately omitted?
- Why is an unfixtured reached PDP indeterminate rather than a logical denial?
- Why does a determinate preview allow still establish no runtime authority?
- Why must editing a draft invalidate a late response even without SQL writes?
- What transaction, publication identity and approval/cache rules are still
  required before adding real publication or rollback?

## Subsequent conditional publication boundary

The separate [CPH-04B4 record](policy-publication-and-rollback.md) under
[RFE #125](https://github.com/getrunkite/runkite/issues/125) adds a verified Admin
source/CAS workflow and recorded After-content rollback as a fresh generation.
It reconciles identical operations before freshness checks, separates durable
receipts from local application and keeps unknown responses recoverable by exact
retry. That later implementation and qualification are separate from this slice.
Preview/history alone still grant no mutation or execution authority.
