# A posture report is a dated observation, not a green shield

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: merged through [PR #116](https://github.com/getrunkite/runkite/pull/116)
as `557657ef` after all 18 hosted checks passed, 4 December 2026.
Fresh merged-main smoke checks passed. A runtime release remains pending;
published v0.10.0 does not include CPH-03.
Tracking: [RFE #115](https://github.com/getrunkite/runkite/issues/115) in the
[hardening plan](control-plane-hardening-plan.md#cph-03-show-what-is-actually-enforced).
The bounded local results below qualify the exercised candidate and environments;
the subsequent hosted CI and merge are recorded above. Runtime release remains
pending. Published v0.10.0 artifacts do not expose this report. The preceding destination-policy slice merged through
[PR #114](https://github.com/getrunkite/runkite/pull/114) as `0b8ae600`; a runtime
release remains separate.

## Subsequent applied SQL identity (unreleased, 5 December 2026)

[RFE #123](https://github.com/getrunkite/runkite/issues/123) adds optional process-
scoped overlay authority captured under the same engine lock as policy revision.
It distinguishes content-only/unreported metadata from a valid applied SQL tuple,
without turning a stale check into a fresh one or an active local engine into
fleet health. See the [B3 record](policy-authority-generation.md). Its separate
qualification does not alter the dated CPH-03 evidence below.

## The question that a saved setting cannot answer

An operator can save a restrictive grant while a serving replica still uses its
previous snapshot. A successful database ping cannot establish which revision
that replica installed. A configured audit store cannot establish that a write
succeeded. An agent's configured framework description cannot establish that
a worker is present or has loaded that code.

The report therefore separates configured intent, active local state and dated
observations. It adds no permission, policy publication transaction, external
probe, worker protocol field, fleet membership or deployment attestation.
`GET /admin-api/security-posture` reads cached process-local observations and
interface support. It does not reload policy, write an audit event or contact a
database, Vault, model provider or tool to manufacture a favorable observation.

## The responding process is the unit of evidence

The versioned response uses `schema_version: 1` and `scope: http_process`, with
an opaque `instance_id`, `instance_started_at` and server `sampled_at`. Restarting
the process starts a new observation history. Behind a load balancer, successive
requests can legitimately describe different processes. A reader must replace
the complete report instead of joining favorable rows from different instances.

The policy section records configuration, local engine state, source, reason and
active revision. SQL synchronization has a different state: `recent`, `stale`,
`unavailable`, `unknown`, `disabled` or `unsupported`. The last active revision
can remain installed during a failed refresh. Neither `stale` nor a read failure
means that the engine stopped enforcing that previous revision.

This preserves CPH-01's order: load one coherent snapshot, install it, then
publish the installed identity. CPH-03 observes that order without turning
observation into authorization or weakening the prior restrictive state.

## Last check and last apply answer different questions

If unchanged SQL is successfully checked every 15 seconds, an old
`last_applied_at` is correct. Treating it as a heartbeat would mark an unchanged,
correctly synchronized process stale forever. The report separately records:

- Last attempt start, completion and outcome, including `checking`, `applied`,
  `unchanged`, `failed` and `manual_applied`.
- Last successful database check start and completion. A direct manual apply
  does not establish that the current database contents were checked.
- Last apply time, applied overlay fingerprint and policy revision.

The server uses a 60-second observation window and dates freshness from the
successful check's **start**, not its completion. Otherwise a stalled read could
complete with old data and make it appear freshly checked. A failed check,
unobserved revision or clock anomaly remains explicit. A newly sampled HTTP
response can contain a stale SQL observation.

The browser also ages its retained report using elapsed monotonic receipt time
and the server-reported window. It labels that separately from server-side SQL
freshness. Clock text is shown in UTC with server sample, process start and
browser receipt labels; these times are not interchangeable.

## Audit evidence must come from a real write

`required`, `auditor_attached` and `enforcement` describe configuration/wiring.
The audit's `last_write` describes an actual local write attempt, with its
start, completion (`observed_at`), policy revision, result and prior success and
failure times. Reading posture does not create a write. Missing auditor wiring
does not manufacture a failed-write observation.

The write's revision can differ from the current policy revision because it
belongs to that write's evaluation. Preserve that provenance instead of
attaching a later revision to an earlier result. A clock anomaly makes the
result unknown; a previous success is historical evidence, not a prediction of
the next write or a continuous persistence probe.

Action evidence separately reports configuration, protected-store interface
support and `configured`, `disabled` or `unavailable` wiring. Backend booleans
also describe implemented interfaces, not connectivity. Neither proves that an
action was captured, delivered or accepted by a receiver.

## Admin access is still a server boundary

The endpoint uses the deployment-wide Admin boundary. Review gains no route or
global report. Caller fields distinguish authenticated explicit Admin,
legacy unrestricted permissions and open mode, with strict-permission and
governance-management flags. The UI never derives rights from its login screen
or a capability badge. Open local mode remains visibly different from an
authenticated administrator; this feature does not silently change auth policy.

The response is an explicit projection with no credentials, raw policy rows,
tenant conversations, destination allowlists or raw persistence/provider errors.
It sends `Cache-Control: no-store`. UI display is escaped text with fixed local
support links, not links supplied by response metadata.

## A failed refresh must not preserve a false current state

The dedicated reader performs a fixed GET, includes the Admin cookie, refuses
redirects and disables caching. The complete request/body read is bounded to
five seconds and 64 KiB. Automatic reads are serialized every 15 seconds after
completion; manual refresh does not overlap an active read. Unmount aborts the
request, and ignored/late completions cannot publish into another request.

A 401/403 clears the global report. A 404/501, future schema or invalid envelope
also clears it and reports no supported posture, stopping automatic polling
until explicit retry. A transient failure may retain the previous whole report,
but an error banner and historical labels identify it as stale. Nothing is
persisted in browser storage. This is a dedicated reader because the existing
general-purpose `useApi` intentionally retains previous data and exposes only
an error string, which is insufficient for these access-revocation semantics.

The page has no global score, success-colored security shield, policy editor or
automatic repair action. Existing Connectors and Agents remain the places to
inspect configured routing and advisory framework profiles. Worker observations
and deployment qualification stay unknown because no fresh observation feed is
available; a required assignment identity version is a plane contract.

<a id="qualification-to-complete-on-the-candidate"></a>

## Qualification and remaining gates

The following checks completed on 4 December 2026 for the working candidate on
`feat/effective-security-posture`, based on merged `0b8ae600`. This is not a
claim that these local checks establish deployment or availability in published
v0.10.0. The later merge is recorded above. Earlier
CPH-01/02 results do not qualify this observation path.

- The full `./internal/...` and `./cmd/...` Go suites passed with Go 1.26.11 and
  `CGO_ENABLED=0` on Darwin arm64. Full-module vet passed; golangci-lint reported
  zero issues. External-service/provider paths without configured prerequisites
  were skipped, rather than qualified by package-level success.
- Full package suites for policy, API, auth and command passed under `-race`
  with Go 1.26.11 on Linux arm64, in 1.734, 276.904, 3.288 and 24.814 seconds
  respectively. This is the named package scope, not a claim that every package
  in the repository ran under the race detector.
- The root-module `govulncheck` completed with zero reachable vulnerabilities,
  zero imported-package vulnerabilities and one required-module advisory with
  no apparent call path in this scan. This does not establish that every
  dependency is vulnerability-free.
- Admin passed 151 tests, lint with the same 13 pre-existing Fast Refresh export
  warnings, and production typecheck/build. The large-bundle warning remains.
  The embedded output and every index asset reference were refreshed/checked.
  Shared dependencies matched the exact lockfile; no fresh local install was
  performed. Regressions cover provenance/calendar validation, request bounds,
  late-response suppression, access-denial clearing and whole-report replacement.
  Final display guards require complete positive overlay/audit provenance, bound
  event/history times by server sample (including nanosecond ordering), and keep
  missing, mismatched or future observations unknown.
- Python 3.12 OpenAPI checks passed 33 tests and covered 171 Go routes. Static
  site tests passed 52 tests. The local-link scan checked 72 HTML pages and
  4,037 references with zero broken links.
- A desktop browser fixture ran the actual built embedded Admin/Review,
  Go API, in-memory SQLite, real overlay refresh and an actual policy-decision
  audit write, with strict middleware and synthetic Admin/Review cookies.
  Admin displayed active policy, a recent unchanged check with an older apply
  time, and the actual successful audit observation. Controlled local wrapper
  responses exercised 503 stale retention and 403 clearing; the previous process
  UUID was no longer visible after denial. These are client-failure tests, not
  a production outage or external identity-provider revocation test.
- The same browser signed in to Review as a synthetic tenant reader. Its scoped
  evidence view was visible and global posture absent. After Review navigation,
  the request log recorded three scoped evidence reads and zero global posture
  fetches. The fixture does not expand Review authority or qualify a real IdP.

The broad Go and desktop browser checks preceded the final frontend-only
provenance guards. Those last guards passed fresh positive/negative unit tests
and the production typecheck/build, which refreshed the embedded bundle. Browser
flow/layout evidence was not rerun after that display-only hardening and must
not be described as a fresh browser qualification of the final bundle.
Post-build Go embed/API/auth smoke checks then passed against the refreshed
assets (API 1.555 seconds, auth 0.628 seconds).

Workspace evidence is retained in `outputs/runkite-cph03-20261204`, including
`go-full.log`, `go-linux-race.log`, `go-vet.log`, `golangci.log`, `govulncheck.log`,
`postbuild-smoke.log`, `ui-docs-qualification.json` and `browser-qualification.json`. The browser
receipt hashes `admin-posture.jpg`, `admin-posture-stale.jpg`,
`admin-posture-denied.jpg` and `review-isolation.jpg`, and records the scoped
network evidence. The UI receipt lists exact commands, tool versions, asset/
source hashes and the two repaired initial typecheck failures. Their overwritten
initial raw logs are not claimed as retained red evidence.

Subsequently, CPH-03 merged through PR #116 as `557657ef` after all 18 hosted
checks passed. Fresh merged-main smoke checks passed. Artifact builds and runtime
release verification remain separate and pending. No production deployment, real external IdP/model provider, live
provider credential combination, remote SQL-service outage, fleet soak or
performance benchmark was qualified. Browser evidence is desktop-only;
narrow/mobile layouts have no executed visual qualification in this record.

The regression contract includes:

1. Omitted policy, enabled empty policy and unsupported overlay backend remain
   distinct. Reading the report performs no SQL read, write or live probe.
2. Unchanged checks advance observation freshness without inventing an apply.
   Failed/stalled checks and clock anomalies cannot fabricate a recent state.
3. Real audit writes supply their own start, completion and revision. Missing
   audit wiring remains distinct from an observed failed write.
4. Ordinary read/write keys, runners and scoped Review cannot obtain the global
   report. Direct requests remain denied even when the UI hides navigation.
5. Missing/future/malformed responses stay unknown; 401/403 and unsupported
   responses erase the prior snapshot. A late response cannot overwrite a newer
   process report or publish after unmount.
6. Transient failure retains at most one explicitly stale snapshot. Old apply
   time plus a recent unchanged check is not falsely interpreted as stale SQL.
7. Admin and Review browser checks exercise reload, partial failure and network
   isolation. No Review navigation mounts the posture reader. Record the tested
   viewport separately rather than generalize desktop evidence to every layout.

See [Admin operation](../admin.md#security-posture-unreleased), the
[API contract](../api.md#security-posture-unreleased) and
[investigation steps](../ops-runbook.md#security-posture-unreleased).

## Questions to retain for future design reviews

- Which source supports each statement, and which process and time does it cover?
- Why can an old apply time coexist with a recent successful check?
- Why must freshness use check start rather than completion after a stalled read?
- What would be needed to report actual worker observations or a fleet revision
  barrier without borrowing confidence from a configured descriptor?
- Why does observing an audit failure not require or authorize another write?
- What old data may remain visible after a transient failure, and what must be
  erased immediately when access is denied?
