# Export investigation evidence without claiming complete history

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: CPH-08 source work under
[RFE #140](https://github.com/getrunkite/runkite/issues/140), based on
[PR #139](https://github.com/getrunkite/runkite/pull/139),
merged as `d2a7ad93` after all 19 hosted checks succeeded. This first slice is
implemented and bounded local qualification passed.
[PR #141](https://github.com/getrunkite/runkite/pull/141) merged as `5c56189d` after
all 19 hosted checks passed on `cad61bf`. Runtime release remains pending. Published v0.10.0 does not
include this download or the CPH-07 investigation view. Release remains a
separate milestone.

## The next boundary is the downloaded file

[Operation investigation](operation-investigation.md) brings bounded approval,
managed-attempt and original-run observations into one authenticated view.
Copying that view into a file creates another trust boundary. A file outlives its
session, can be forwarded and can be read without the server's tenant checks.
An HTTP success can also precede a broken download. Neither a plausible first
record nor a clean-looking screen proves that every intended record arrived.

This slice prepares one bounded, metadata-only NDJSON collection for one exact
tenant and investigation. It includes typed source observations and retained
connector events, preserves independent approval, decision, dispatch and
observation meanings, and ends with a machine-readable terminal completeness
record. It does not create an execution receipt, a universal audit archive or
permission to run an operation.

## Start from the same original identity

The export is anchored by an exact pending-action or connector-action ID and an
explicit tenant. It reuses the investigation's original-incarnation and binding
tuple rules. A reused public run ID cannot lend its new status to old evidence.
An app-owned `run_id` remains correlation only and creates no managed history.
The scan remains capped at 100 candidates and 20 retained attempts. A download
cannot promote that bounded selection into every attempt that ever existed.

Each action's event source is checked against the retained action's tenant,
identity and version observations before and after reading. Changed, unavailable,
pruned or mismatched source records make collection incomplete; they do not
supply a replacement action's events. A row can change while collection is
under way, so source versions and status are evidence about the read sequence,
not a database transaction spanning all sources.

The export keeps a private parent fingerprint captured when the investigation
reads each action. Event collection compares against that original value before
reading events and again afterward. The public display tuple deliberately omits
coordinates such as thread identity and original run creation time; reducing
what is shown must not reduce the internal identity proof. Copying the private
coordinates by value also prevents a store returning a shared mutable object
from rewriting the supposedly earlier observation. These private fingerprints
are not added to the exported field allowlist.

## A terminal record separates collection from history

The first record identifies the format, selected tenant and subject, source
window, ordering and fixed limits. The investigation record contains the
existing metadata projection. Source and event records follow. Exactly one
terminal record must appear last. It states counts, source limitations,
collection completeness, the byte digest and the continued absence of a full
history claim.

`collection_complete` means that the selected bounded collection completed under
its declared source contract. It does not mean that every historical operation
or business effect is present. `history_complete` is always false. Caps, missing
sequences, failed reads and source changes remain explicit. If the terminal is
missing, malformed, duplicated, followed by another record, inconsistent with
counts or mismatched to the preceding bytes, a consumer must treat the file as
unvalidated. HTTP 200, a manifest or a valid JSON prefix cannot override that.

The SHA-256 value covers the exact emitted prefix bytes, including each newline,
before the terminal line. It detects changed or missing prefix bytes when the
consumer already has the expected terminal. The terminal is part of the same
unsigned file. A party able to rewrite the file can recompute its digest.
Therefore the digest is an integrity check, not independent attestation,
signature, provenance proof or proof of downstream business success.

The [approval evidence exercise](approval-evidence.md) compares a virtual
reviewer's assertion with a separate signed checkpoint over synthetic
data. It cannot verify an exported file. The NDJSON format and scope
remain unchanged.

## The time window is not a snapshot

`window_start` is null because this first slice accepts no user-selected lower
window. The server captures `window_end` for the bounded request. That upper
time is not a transaction timestamp or database-wide watermark. An older event
can commit after a source was read, and retention can remove a resolved action
and its events between reads. Neither stable timestamps nor a second download
proves that the earlier one contained all history.

Attempts retain the investigation's order. Events are ordered by their durable
sequence within one action; equal observed timestamps do not reorder them.
Sequences belonging to different actions are not a global timeline. Late
commits, unrecorded paths and independently retained audit/outbox records remain
outside any full-history claim.

## Bounded work before publication

The server builds the entire small NDJSON response before writing its body. The
fixed deadline is five seconds. The decoded NDJSON file is capped at 1 MiB,
1,000 retained event
records, 200 retained events per action and 20 action sources, in addition to the existing
100-candidate investigation scan. Limits and truncation are represented in the
file. An oversized or unavailable collection cannot return a misleading complete
file just because a response header has already gone out.

The 1,000-event limit applies to records retained in the file, not to every row
returned during collection. Each of up to 20 action sources can return at most
201 rows including one lookahead, so at most 4,020 source event rows can be
returned under this read profile. Discarded changed/pruned sources can consume
read work without consuming the retained-event budget. `source.rows_read`
reports known returned rows, including lookahead, not how many rows a database
internally scanned or locked. The five-second deadline and source count still
bound this collection contract; they do not promise fixed database cost.

One GET produces one batch. This slice accepts no cursor, offset, source override,
client time window or byte/row-limit override. Every such query is rejected.
This avoids pretending the existing generic time cursor binds authorization or
filters. There is no resumable multi-batch collection in this contract. A future
cursor design must bind exact tenant, investigation, filters and original source
identity, reauthorize every batch, and retain the late-commit and pruning limits.

Buffering does not guarantee that transport completed. A browser can disconnect
partway through sending already-collected bytes. The consumer still requires the
last terminal record and verifies its prefix digest and counts. Cancellation
must stop further source work where the store honors its request context. The
server does not retry a failed download, continue into another tenant or send
bytes to a collector.

## Narrow authority and deliberate redaction

Only verified explicit Admin authority can use the two export paths, including
in legacy/default-open deployments. Exactly one nonempty `tenant_id` query is
mandatory. The raw query is capped at 1,024 bytes. It selects records, never supplies authority. Request bodies and all
other queries, including cursors, are rejected. Review has no export endpoint or
button in this first slice. Having permission to inspect Review metadata does
not silently grant an offline sharing capability.

The two routes are:

```text
GET /admin-api/operation-investigations/pending-actions/{id}/export?tenant_id={tenant}
GET /admin-api/operation-investigations/connector-actions/{id}/export?tenant_id={tenant}
```

GET and HEAD share the authorized collection; HEAD sends no body.
The response uses `application/x-ndjson`, a fixed attachment filename,
`Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. It offers no CSV
representation. Therefore there is no spreadsheet formula interpretation in
this format; a later CSV feature would need its own escaping contract and
regressions. Querying `format=csv` does not negotiate another output.

All records use explicit typed allowlists. Raw arguments, results, free-form
reasons, requester/reviewer identities, conversations, credentials, cleanup or
claim tokens, endpoint URLs and upstream diagnostics are omitted. New storage
fields do not automatically enter exported JSON. Metadata such as tenant,
original identities, digests, times and outcomes can still be sensitive. The
operator must choose an appropriate recipient and storage location. Removing
server access or expiring the session does not erase an already saved copy.

## The UI verifies before Save

Admin investigation adds an explicit prepare-and-validate step. The browser
collects the bounded response, validates its shape, subject and tenant, requires
one terminal record in the correct position, and verifies counts and prefix
bytes. It displays the collection's completeness and limitations before offering
Save. Partial collections are labeled as partial; they must not acquire a green
complete-history label. Changing scope, losing authorization or preparing again
clears the previously prepared result so it cannot be saved under a new anchor.

Browser SHA-256 verification needs a secure browser context, such as HTTPS or
loopback localhost. Outside that context the UI cannot prepare a saveable file;
a successful server response alone does not bypass client verification.

A failed, cancelled, truncated or unsupported response cannot enable Save.
Preparing and saving evidence perform no provider check, approval, connector
invocation, outbox retry or execution. The operator's download is a local copy,
not a new hosted evidence-retention service.

## Preserve existing outbox and retention contracts

The [durable action outbox](action-delivery-outbox.md) remains a separate push
mechanism. Action/event insertion and delivery-row insertion commit together.
Workers claim, retry and acknowledge at least once with stable delivery IDs;
receivers deduplicate, and deliveries can arrive out of order. This pull export
does not claim or acknowledge deliveries, enqueue another one, retry a collector,
replay a tool or change its retained payload.

Action history survives ordinary run/thread deletion. Optional action retention
prunes only old resolved blocked, not-dispatched and response-observed records,
with their events. Pending/ready/received attempts, unresolved dispatch intents
and unknown outcomes remain. Outbox retention is independent and may retain a
delivery after its action was pruned. A pull file is not a statement that all
those independent sources were queried or preserved. Capacity planning,
backups, downstream reconciliation and existing retention remain operator work.

## Rejected shortcuts and learning prompts

A bare JSON array was rejected because an interrupted prefix has no mandatory
terminal completeness contract. A raw model dump was rejected because fields
safe for internal storage or a separately authorized detail page are not
necessarily safe to carry offline. Automatically downloading every source was
rejected because it makes work, authorization and privacy unbounded. Reusing a
generic time cursor was rejected because its position does not bind the tenant
or investigation contract. Treating the upper time as a snapshot was rejected
because transaction visibility and wall-clock time are different facts.

When revisiting the design, ask which exact row and version supplied each
record, whether its original identity was rechecked, what a missing source means
and which bytes the terminal authenticates. Then inject a disconnection after a
valid manifest, equal event timestamps, a late commit, pruning between reads,
changed action ownership, an expired session and a cross-tenant cursor attempt.
The collection must become unavailable, incomplete or rejected. It must never
become more authoritative merely because it was placed in a file.

### Review finding: a second reader still shares page authority

An initial UI implementation kept preparation errors inside the export card.
A 401 or 403 cleared that card's prepared bytes, but the surrounding investigation
could still display metadata loaded before access was lost. The new download
reader did not create another source of permission, so it could not safely treat
known denial as unrelated to the parent page. The correction propagates explicit
preparation authentication/authorization loss to clear the parent investigation
as well as prepared bytes. It does not erase a file intentionally saved earlier
or claim continuous authorization after capture. The regression distinguishes
known 401/403 loss from a transient collection failure, and does not log out a
valid user merely because a server or source read is temporarily unavailable.

### Review finding: byte length needs a representation

A browser can receive an HTTP-compressed response and expose decoded NDJSON
through Fetch while the `Content-Length` header still describes the encoded
representation. Comparing that header unconditionally with decoded file bytes
would reject a valid file behind an otherwise ordinary compressing proxy. The
[Fetch network algorithm](https://fetch.spec.whatwg.org/#http-network-fetch)
distinguishes encoded and decoded sizes and applies content decoding before
providing body bytes. These are different byte counts, not a weak terminal.

The consumer keeps its decoded 1 MiB stream cap and mandatory terminal
scope/count/digest checks. Header-length preflight and exact equality apply when the
representation is identity/unencoded. Coded responses use the decoded stream cap
and terminal checks instead; encoded HTTP transfer bytes are not the file-size
limit. The prefix digest describes NDJSON
file bytes, not gzip framing or TLS records. Transport compatibility qualification
for this correction is recorded separately from the initial UI checkpoint.

## Source and regression map

- [Typed export records](../../internal/evidenceexport/types.go),
  [pure bounded builder](../../internal/evidenceexport/build.go) and
  [projection regressions](../../internal/evidenceexport/build_test.go) keep
  byte accounting and terminal construction separate from source reads.
- [Admin HTTP collector](../../internal/api/evidence_export.go) reuses the
  [investigation loader](../../internal/api/operation_investigation.go), then
  verifies original action parents around event reads. The
  [HTTP regressions](../../internal/api/evidence_export_test.go) exercise direct
  authority, existing SQLite records, changed parents, unavailable sources,
  scope and bounded request handling. The separately enabled
  [actual browser fixture](../../internal/api/evidence_export_browser_test.go)
  keeps synthetic source records and downloaded bytes available for consuming
  UI checks; its source is not itself a claim of a completed visual exercise.
- [Browser transport reader](../../admin-ui/src/api/evidence-export.ts),
  [strict byte/record parser](../../admin-ui/src/lib/evidenceExport.ts),
  [duplicate-aware JSON reader](../../admin-ui/src/lib/evidenceExportJSON.ts) and
  [prepare/save component](../../admin-ui/src/components/evidence-export.tsx)
  keep the downloaded bytes scoped and unsaveable until validation succeeds.
  [Transport/controller regressions](../../admin-ui/src/api/evidence-export.test.ts),
  [record/digest regressions](../../admin-ui/src/lib/evidenceExport.test.ts) and
  [JSON duplicate-key regressions](../../admin-ui/src/lib/evidenceExportJSON.test.ts)
  distinguish file validation, obsolete responses and known access loss.
- [OpenAPI generator](../../scripts/openapi/build.py),
  [source/contract drift checks](../../scripts/openapi/check.py) and
  [negative contract regressions](../../scripts/openapi/test_contract.py) preserve
  exact fields, nullability, NDJSON ordering, safe metadata, bounds and authority.

## Qualification and remaining gates

Bounded local qualification passed for the implemented first slice.

The final source snapshot contains 906 Go/module/embedded inputs with aggregate
SHA-256 `00bb892f98a923d98cf9553b1d59842d815c7669d5c96aca7c2516d7b1b7cdf8`.
The current inputs were independently matched against
`outputs/runkite-cph08-20261205/final-source.json`. Source equality identifies
what was checked; it is not execution or publication proof by itself.

Native qualification in `go-final.jsonl` passed all four affected packages:
export builder, investigation, authentication and API. The event log contains
1,598 passing tests/subtests and 28 skips, with no failed package or test event.
Skipped optional fixtures do not qualify their environments. The final full
Linux race run in `linux-final.jsonl` passed the same four packages on the exact
906-input snapshot: 1,598 passing test/subtest events, 28 skips and zero failures.
The API package took 330.191 seconds. Final scoped lint reported zero issues in
`lint-final.log`. These are bounded maintainer checks, not a production or
independent security assessment.

The final frozen UI checkpoint passed 283 tests, including 18 new tests. Lint
had no errors and 16 inherited warnings; TypeScript and Vite passed. Go-produced
complete and partial NDJSON examples were accepted by the consuming TypeScript
parser. The known-401/403 parent-clearing regression, obsolete-response guard,
byte caps, duplicate keys, terminal validation and private Save-byte checks are
covered. Content-coding unit regressions use already-decoded Fetch response
surfaces for gzip, Brotli and deflate, identity length mismatch and cancellation
on decoded overflow. They are not a live-network qualification for every codec.

Actual browser qualification in `browser-qualified/browser-visual.json` passed
at 1280 by 720 using embedded UI, authenticated production handlers, disposable
SQLite and a loopback real-HTTP gzip intermediary. Preparation accepted a
5,452-byte decoded collection with one action source and four event records.
The displayed checked collection retained unknown execution outcome separately
from consumed approval. Its terminal prefix SHA-256
`fbe283561e7785ce1b92b98155d3fd91059c71321d0f1e96cb0d85f10cc91a6b`
and byte/count metadata were independently rechecked against the server-produced
NDJSON. Its `collection_complete` is true and `history_complete` is false.
The gzip response length and decoded file length were distinct, exercising the
content-encoding correction through the actual browser Fetch path.

The Save control was enabled and clicked, but filesystem completion was not
observed. The in-app download-event control stalled, so there is no claim of an
actual saved local file. Blob/private-byte Save behavior is separately covered
by UI tests. Navigation and manual Refresh cleared preparation. An app-owned
correlation matching an existing managed RunID produced zero action sources and
zero events. Separate tenant Review had no Prepare/Save controls, and sign-out
cleared its metadata. `browser-result.json` passed with action/events, pending,
run and app-owned records unchanged, one original synthetic effect and zero
investigation mutations. HTTP counters alone do not prove rendering; the visual
record and screenshots supply the separate UI observation.

An earlier browser preparation checkpoint displayed four events and 5,456 bytes,
before the content-coding correction. It is not substituted for the final gzip
run. Two in-app download-event observation attempts did not complete, and the
first interactive fixture exceeded the default ten-minute Go harness timeout.
The final fixture used a twenty-minute harness allowance and passed in 161.538
seconds. These are
retained tool/harness observations; neither a failed application operation nor
a successful filesystem save is inferred from them.

All 121 OpenAPI contract tests passed, including 20 new negative export
contracts; all 184 registered Go routes are covered. The specifications describe
71 public, 90 Admin/Review and 25 internal operations. The 52 site and 19 Pages
tests passed. The HTML check found no broken link among 77 pages and 4,462 local
references, with 74 catalog-reachable pages. Authored source/docs whitespace and
new-text checks passed. These static/schema results do not replace runtime or
publication evidence.

The maintainer evidence root is `outputs/runkite-cph08-20261205`, with UI proof in
`outputs/runkite-evidence-export-ui-20261205` and documentation/schema proof in
`outputs/runkite-cph08-docs-20261205`. CPH-08 merged through PR #141 as `5c56189d` after all 19 hosted checks passed.
[Cross-feature milestone qualification](control-plane-milestone-qualification.md)
passed its bounded local artifact-fresh run under RFE #142, and its uploaded
hosted receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949` after
all 19 checks passed. Runtime release remains separate. A later [native Chrome follow-up](browser-evidence-save-qualification.md)
under RFE #144 independently verified the actual saved file against server bytes.
Mobile visual layout, other browsers, production deployment/providers,
signed attestation, complete audit history, multi-batch cursors and tenant
Review export are not qualified here.

## Native Chrome filesystem follow-up, RFE #144

The later [browser Save qualification](browser-evidence-save-qualification.md)
closes the earlier missing filesystem observation for one exact environment:
Chrome 158.0.8127.37 arm64 on macOS 26.7.1, build 25G241. Native controls showed
the checked 5,456-byte collection and Chrome's completed download. A separate
checker read the actual new file, matched it byte for byte to the authenticated
server capture, verified all eight records/four events and checked the final
fixture's unchanged records, one effect and zero investigation mutations.

That collection had `collection_complete: true` and `history_complete: false`.
Its full-file SHA-256 was
`3a70082775b5c578abbd7b2c00a041d092e4b7e83d48b96b8a4c594ca204739b`.
The follow-up records its separate source/asset snapshot, prefix digest, native
observations, ownership and limits. Admin logout was not observed; Review logout
and final fixture disposal were observed separately. This pass does not rewrite
the earlier in-app attempts as successful or qualify other browsers. Runtime
release remains pending.
