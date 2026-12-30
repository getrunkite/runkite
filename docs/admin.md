# Admin UI

> Deep dive moved from the root README. For a 60-second overview see the [root README](../README.md).

![Admin UI walkthrough](assets/admin-walkthrough.gif)

Admin is a React and TypeScript dashboard embedded into the `runkite` binary.
It needs no separate frontend deployment or Node.js runtime for end users. It
shows operational counts, registered agents, schemas and versions, registry
entries, managed threads/runs, connectors, schedules, webhook dead letters and a
Try agent client. SQL backends also provide durable grants, mandatory HITL,
pending decisions, kill/pause, break-glass, audit and estimated spend with live
FinOps overlays.

The walkthrough GIF shows an earlier navigation sequence. Try agent and Spend
are documented below, and Pending now includes app-owned in-process approvals
as well as connector approvals.

## Search and keyboard navigation

Open **Search** in the header, or press **Cmd+K** on macOS and **Ctrl+K**
elsewhere. Type to filter, use the arrow keys to choose a result and press Enter
to activate the highlighted result. Matching is fuzzy, so check the highlight.
Escape, Close and clicking outside dismiss the palette; the shortcut also toggles it.

The v0.11.1 fix for [#163](https://github.com/getrunkite/runkite/issues/163)
returns focus to the control that opened Search. If that control is unavailable,
it uses the visible Search button, then the main content anchor. Navigation,
Docs and sign-out retain their own focus destination. Published v0.11.0 has the
earlier dismissal behavior; updating public documentation alone does not update
an installed binary. The [engineering record](internal/admin-search-focus.md)
retains the decision, regression coverage and browser qualification limits.

```
runkite serve --config langgraph.json
# -> Admin UI: http://localhost:2026/admin/
```

**Scope, stated plainly**: this is the *operational* half of "Admin API + UI" -- it does not include user/API-key management. There's no persisted user table today (`api_key` entries are static `langgraph.json` config, not a DB-backed model); building real user CRUD means building that persistence layer first, which is separate work, not a UI feature bolted onto the existing config.

**Documentation fallback (v0.11.0)**: self-hosted Admin **Docs** links in the
published UI open `https://getrunkite.com/support/`. They do not automatically
switch domains. If that documentation host is unavailable, open the
[GitHub Pages handbook](https://getrunkite.github.io/runkite/support/) directly.
Keep the guide filename and fragment after `/support/`, for example
[Policy publication](https://getrunkite.github.io/runkite/support/policy.html#conditional-publication).
This fallback hosts public documentation, not your Admin session or control-plane
data. A website update does not rewrite links compiled into an installed binary.
See [website availability](../site/support/website-availability.html).

**Auth**: the dashboard's login screen accepts whatever credential the configured `auth` provider expects (an API key or a JWT) and requires the `admin` permission specifically -- `read`/`write` are not enough, even for viewing the dashboard, since every `/admin-api/*` route sees across every tenant. Empty permissions follow the same `strict_permissions` rules as the rest of the API (fail-closed by default for `api_key`/`jwt`/`webhook`). Optional `auth.admin_keys` are also accepted on `/admin-api/*` only (see [Auth](auth.md)) and fail closed even with no primary provider configured. With **neither** `admin_keys` **nor** a primary `auth` provider configured at all (pure local/dev mode), the dashboard skips the login screen entirely -- there's no credential to log in with, and the API is fully open, same as the client-facing surface in that mode.

The static UI shell (`GET /admin/*`) is always public at the HTTP layer, same as any web app's frontend bundle -- it contains no data, and gating it would make the login page itself unreachable before a credential exists. The actual gate is the JSON API it calls once you sign in:

```
GET /admin-api/overview                     Summary counts (agents/threads/runs, by status) across every tenant -- real COUNT/GROUP BY aggregates, not a capped Search* sample
GET /admin-api/agents                       List agents (tenant_id visible; ?limit=&cursor= or ?offset=, default 50, max 200; X-Next-Cursor)
GET /admin-api/agents/{id}                  Agent detail
GET /admin-api/agents/{id}/schemas          Agent input/output/state/config schema
GET /admin-api/agents/{id}/versions         Agent version history (?tenant_id=; omitted merges every tenant's history)
GET /admin-api/registry                     List registry entries (tenant_id visible; ?limit=&cursor= or ?offset=; X-Next-Cursor)
GET /admin-api/registry/{name}              Registry entry detail (?tenant_id= disambiguates a cross-tenant name collision)
PUT /admin-api/registry/{name}              Publish/update an entry (?tenant_id=, default "default"); validates source_type/source_ref; audited
DELETE /admin-api/registry/{name}           Unpublish an entry (?tenant_id=); audited
GET /admin-api/registry/{name}/versions     Registry entry version history (same ?tenant_id=; omitted merges every tenant's history)
GET /admin-api/finops                       Effective FinOps config: file baseline, SQL overlay, and merged effective view
PUT /admin-api/finops                       Patch the FinOps overlay (pricebook/budgets/routing/reservation); validated server-side; requests local refresh (siblings poll every 15s; errors can delay application). 501 on non-SQL stores
DELETE /admin-api/finops                    Clear the overlay; file baseline becomes effective again
POST /admin-api/threads                     Try-agent: create a thread scoped to ?tenant_id= (reuses the client-facing handler under the Admin session)
POST /admin-api/threads/{id}/runs/stream    Try-agent: create + stream a run scoped to ?tenant_id= (same SSE wire format as the client-facing route)
GET /admin-api/threads                      List threads (tenant_id visible; ?status=; ?limit=&cursor= or ?offset=; X-Next-Cursor)
GET /admin-api/threads/{id}                 Thread detail
GET /admin-api/threads/{id}/runs            Runs on a thread (?limit=&cursor= or ?offset=; X-Next-Cursor)
GET /admin-api/runs                         List runs (tenant_id visible; ?status=/?agent_id=/?thread_id=; ?limit=&cursor= or ?offset=; X-Next-Cursor). UI shows a `sim` badge when `metadata.simulation` is set.
GET /admin-api/runs/{id}                    Run detail
GET /admin-api/runs/{id}/stream             Live/replayed SSE event log for a run (same mechanics as the client-facing stream)
GET /admin-api/connector-actions            Managed MCP attempt history (v0.7.0; SQL; ?tenant_id=&run_id=&agent_id=&connector=&state=; ?limit=&cursor= or ?offset=; X-Next-Cursor)
GET /admin-api/connector-actions/{actionID}  Metadata action + ordered events + run_available (optional ?tenant_id=&run_id= selection; SQL)
GET /admin-api/audit-events                 Policy decisions (SQL: Postgres/MySQL/SQLite; ?tenant_id=&decision=&action=&run_id=&agent_id=&connector=&tool=&since=&until= RFC3339; ?limit=&cursor= or ?offset=; X-Next-Cursor). 501 on Mongo.
GET /admin-api/policy-grants                Durable connector grants (SQL; overlays langgraph.json defaults; ?tenant_id=&agent_id=&connector=; ?limit=&cursor= or ?offset=; X-Next-Cursor). 501 on Mongo.
POST /admin-api/policy-grants               Create/upsert a grant; requests local refresh; siblings poll every 15s after successful SQL loads
GET /admin-api/policy-grants/{id}           Get one grant
PUT /admin-api/policy-grants/{id}           Replace a grant; requests local refresh; siblings apply after successful polls
DELETE /admin-api/policy-grants/{id}        Delete a grant; requests local refresh; siblings apply after successful polls
GET /admin-api/mandatory-hitl               Durable mandatory-HITL overlays (SQL; ?tenant_id=&agent_id=&connector=; X-Next-Cursor). 501 on Mongo.
POST /admin-api/mandatory-hitl              Create/upsert a rule; requests local refresh; siblings poll every 15s after successful SQL loads
GET /admin-api/mandatory-hitl/{id}          Get one rule
PUT /admin-api/mandatory-hitl/{id}          Replace a rule; requests local refresh; siblings apply after successful polls
DELETE /admin-api/mandatory-hitl/{id}       Delete a rule; requests local refresh; siblings apply after successful polls
GET /admin-api/pending-actions              Connector and in-process tool approvals (SQL; ?tenant_id=&status=&run_id=&connector=; ?limit=&cursor= or ?offset=; X-Next-Cursor). 501 on Mongo.
GET /admin-api/pending-actions/{id}         Get one pending action
POST /admin-api/pending-actions/{id}/approve  Record approval (refuses hard deny or expired embedded row); caller continues the matching operation
POST /admin-api/pending-actions/{id}/deny   Mark denied
GET /admin-api/kill-switches                Tenant/agent kill or pause flags (SQL; ?tenant_id=&agent_id=; X-Next-Cursor). 501 on Mongo.
POST /admin-api/kill-switches               Upsert kill/pause; unless pause_only, cancel non-terminal runs in scope
GET /admin-api/kill-switches/{id}           Get one kill switch
DELETE /admin-api/kill-switches/{id}        Clear a kill switch (resume enqueue)
GET /admin-api/break-glass                  Time-bounded policy bypass windows (SQL; ?tenant_id=&agent_id=; X-Next-Cursor). 501 on Mongo.
POST /admin-api/break-glass                 Mint window (reason + expires_at required; max 24h; does not bypass kill/authz/limits)
GET /admin-api/break-glass/{id}             Get one window
DELETE /admin-api/break-glass/{id}          Revoke a window (policy Decide applies again)
GET /admin-api/connectors                   Connector status, including circuit breaker state
GET /admin-api/cron                         Cron schedules across every tenant
GET /admin-api/webhooks/dead-letters        Failed webhook deliveries
POST /admin-api/runs/{id}/cancel            Cancel a run (any tenant; reuses client handler under system context)
DELETE /admin-api/threads/{id}              Delete a thread (any tenant)
POST /admin-api/webhooks/dead-letters/{id}/redeliver  Re-POST a dead letter's stored payload (unsigned -- secret isn't persisted)
```

Building the UI from source (only needed if you're changing `admin-ui/` itself -- the built output is committed to `internal/adminui/dist/`, so `go build`/`docker build` never need Node.js):

```bash
cd admin-ui && npm ci && npm run build   # builds straight into internal/adminui/dist/
```

The v0.6.0 hardening update confirms logout through the server, serializes
polls and aborts obsolete reads on navigation. Event readers preserve valid SSE
line endings and whitespace. Debug event panes show bounded previews with an
explicit truncation notice; durable output/API data is separate. IDs in Admin
paths are encoded, while new literal `.` and `..` run/thread IDs are rejected.
Manual dead-letter replay uses indexed ID lookup on built-in stores, including
records older than the latest 1,000. Replay refuses redirects, succeeds only on
2xx and remains unsigned. See [upgrade guidance](ops-runbook.md#hardening-upgrade).

<a id="crash-recovery-in-run-detail-unreleased"></a>

## Crash recovery in Run Detail (v0.11.0)

Run Detail shows the admitted manifest's crash recovery mode separately from
any recorded reconciliation disposition. An older manifest without a mode means
legacy reclaim behavior, not a verified safe-to-repeat operation. A run that
requires reconciliation remains `error` and displays the explicit unknown
outcome, exact attempt generation and observation time. Inspect the downstream
operation before creating new work. This view adds no resume or retry control.
See [recovery operations](ops-runbook.md#per-agent-crash-recovery-unreleased).

<a id="policy-preview-unreleased"></a>

## Policy preview (v0.11.0)

Open **Platform → Policy preview** at `/admin/policy-preview` in v0.11.0,
introduced by [RFE #117](https://github.com/getrunkite/runkite/issues/117).
Published v0.10.0 does not include this page. It compares the active policy evaluator on
the responding HTTP process with a detached candidate. It neither publishes nor
applies policy, creates approvals, nor authorizes execution. Review has no route
or global preview fetch.

1. Select **Load source**. Inspect the process, server sample, effective policy
   revision, raw-layer source digest and overlay digest. The source is the
   currently applied grants/HITL pair, not the latest SQL rows. Configured
   baseline rules and predicates remain private and unchanged in both sides.
2. Edit the full replacement `grants` and `mandatory_hitl` arrays and declared
   cases as raw JSON. Both arrays are required; `[]` removes that overlay layer
   in this comparison, not its configured baseline. Keep exact IDs, scopes and
   tool names. The browser sends the draft text without rounding JSON numbers.
3. Select **Evaluate preview** once. Compare row-ID changes, baseline/candidate identities
   and each paired outcome. A content diff is not a security-impact rating.
   A reached external PDP without an explicit per-side fixture is
   **Indeterminate**, not an allow or a passing test. Fixture identities and
   remote results are declarations, not authenticated runtime observations.

There are no automatic POSTs or retries. Edits invalidate and abort an in-flight
comparison. A source conflict clears its binding and requires **Load source**;
loading resets the editors. Drafts/results stay only in memory. 401/403 clears
all global source, drafts and results. Unsupported versions also clear them.
The reader bounds each request to ten seconds and each response to 2 MiB; the
server bounds requests to 1 MiB and evaluation to five seconds.

Existing **Grants** and **Mandatory HITL** editors still save immediately through
separate CRUD requests. Preview does not gate those saves. Use the separate
[conditional publication and rollback workflow](#conditional-policy-publication-and-rollback-unreleased)
to replace the complete SQL overlay pair; read-only SQL history is another
separate observation. See the
[API contract](api.md#policy-preview-unreleased),
[operator workflow](ops-runbook.md#policy-preview-unreleased) and
[design/learning record](internal/policy-change-preview.md).

<a id="security-posture-unreleased"></a>

## Security posture (v0.11.0)

Open **Platform → Security posture** at `/admin/security-posture`. The page reads
`GET /admin-api/security-posture`, an Admin-only, read-only report for the
responding HTTP process. Published v0.10.0 does not include it. Review has no
global posture route or report. See [RFE #115](https://github.com/getrunkite/runkite/issues/115)
and the [engineering record](internal/effective-security-posture.md).

Read configured intent, the active local policy revision and observation
freshness separately. The server supplies its process ID, start/sample times,
sources and reasons. SQL checks use a 60-second window measured from successful
check start. Last successful check and last apply are separate: unchanged checks
refresh observation without inventing a new apply. A failed refresh can retain
the previous active revision. A recent HTTP response does not establish recent
SQL synchronization or agreement among replicas.

Audit mode/attachment and action-evidence wiring are separate from an actual
observed audit-write result. Read that write's start, completion and policy
revision; a prior success is not current persistence health. Clock anomalies
remain unknown. Backend interface support is not a connection probe. Worker
observations and deployment qualification remain unknown; configured agent
profiles and required protocol version are advisory/contract information.

The reader uses no-store, five-second/64-KiB bounded requests and serialized
15-second polling. A transient refresh failure marks retained data stale.
401/403 clears the global report; 404/501 or unsupported version/shape clears it
and reports no supported posture. Missing values remain unknown, not false.
Nothing is saved in browser storage, and Refresh report performs no repair or
policy mutation. The caller panel reports explicit Admin, legacy unrestricted
or open access; the UI does not grant those rights.

For stale/unsupported results, follow the
[runbook](ops-runbook.md#security-posture-unreleased). `/health` and `/livez` do
not verify policy; `/readyz` checks configured dependencies, not effective policy,
worker isolation or provider credentials.

<a id="connector-destination-metadata-unreleased"></a>

## Connector destination metadata (v0.11.0)

The existing Connectors page reads optional `destination_policy` metadata from
`GET /admin-api/connectors` (also present on connector detail):

```json
{
  "name": "private-mcp",
  "revision": "network-1",
  "proxy_mode": "direct",
  "scope": "mcp_oauth_http"
}
```

The table labels a supported report **Configured** and shows its nonsecret
name/revision and direct MCP/OAuth HTTP scope. It does not expose the destination
allowlist, resolved addresses or credentials, and performs no network probe.
Missing or unsupported metadata is **Not reported**, which is compatible with
an older server and does not establish that a profile is absent or disabled.
This information does not replace verification of actual requests on each
serving replica or the circuit breaker's separate state.

Configure the profile in deployment files using the
[connector guide](connectors.md#connector-destination-policy-unreleased); this
page adds no policy editor. The routing boundary covers the plane's connector
MCP/OAuth HTTP path, with global Vault clients and worker networking separate.
See [rollout](ops-runbook.md#connector-destination-policy-unreleased) and the
[engineering record](internal/connector-destination-policy.md). Published
v0.10.0 does not include the profile or this new report.

<a id="tenant-review-workspace-unreleased"></a>

## Tenant Review workspace (v0.7.0)

`/admin/review/` is a separate authenticated-tenant workspace. Primary identities
with `governance:read` can inspect scoped approval metadata and connector action
evidence. `governance:approve` adds the redacted argument display and approve/deny.
It grants no conversation, policy, grant or break-glass access. Global Admin and
its login remain deployment-wide and unchanged; `auth.admin_keys` is not a Review
credential. Each workspace has its own cookie, CSRF, storage namespace and logout.
Review sessions expire absolutely after at most 15 minutes.

The separate `/review-api` provides session bootstrap, pending-action list/detail/
approve/deny and connector-action list/detail. It never derives scope from an
editable tenant filter. SQL is required for durable approval/evidence operations.
See [Tenant review](../site/support/tenant-review.html) for setup and rollout.

<a id="conditional-policy-publication-and-rollback-unreleased"></a>

## Conditional policy publication and rollback (v0.11.0)

v0.11.0 includes **Platform → Policy publication**, introduced by
[RFE #125](https://github.com/getrunkite/runkite/issues/125).
Published v0.10.0 does not include it.
Both source reads and mutations require an authenticated, verified explicit
`admin` identity, including on deployments that allow older open/legacy Admin
reads. Session writes use normal CSRF. Enable strict permissions for the whole
deployment and upgrade every enforcing HTTP replica/custom integration first.
Tenant Review gains no publication page or global API.

1. Select **Load source**. This explicitly reads coherent SQL preconditions and
   a matching active process preview source. It does not initialize history,
   reload policy or reserve a future write. A stale process, unknown-origin row
   drift or unsupported source blocks a fresh publication.
2. Edit the complete candidate pair and declared fixture cases. Empty arrays
   remove that overlay layer, not the private configured baseline. SQL publication
   supports at most 256 rows per layer and 255-byte row identities. Candidate rows
   must be canonical by exact UTF-8 tenant ID then row ID; empty grant tool filters
   are omitted. **Normalize draft** is explicit, clears old results/operation and
   requires another evaluation. It never trims identity/tool bytes.
3. Evaluate and inspect the detached comparison. It calls no live model, tool,
   credential resolver or external PDP. Indeterminate remote assumptions are not
   passing tests. A preview result is not execution or publication authority.
4. Enter a nonempty reason, explicitly confirm the reviewed proposal and publish.
   SQL compares the observed head and actual row fingerprint before replacing
   both collections in one transaction. A concurrent publisher or immediate CRUD
   writer can make the conditions stale; reload and review rather than forcing it.
5. Read the original durable receipt separately from **Local application**.
   `receipt_applied` describes this process matching it; `newer_applied` means a
   later generation is already applied; `pending`/`unavailable` do not undo the
   SQL commit. Neither receipt nor reload success proves fleet convergence.

To roll back, choose a recorded history detail with complete supported **After**
content and open its restore proposal. Loading a proposal does not change policy.
Review it against the current source and publish it as a **new generation**.
The originating record is retained as structured restore provenance. Historical
approvals, caches and publication identity are never reinstated. Metadata-only,
unavailable, cross-lineage or invalid legacy archives cannot be treated as empty
policy or truncated to make a restore work. This is not full-database restoration
or public drift reconciliation.

After a timeout, interrupted response or `publication_commit_unknown`, keep the
same UUID and exact complete request for explicit retry. The server reconciles
an identical committed operation before testing current freshness; a new UUID
could create another mutation. Do not edit/reload an unresolved request as if it
failed. The UI keeps recovery data in the authenticated application context across
route changes, without browser storage. Use **Save exact recovery request** before
leaving the application, reloading or signing out. A 401/403 clears global contents;
the operation UUID alone cannot recreate its body. After independent outcome
reconciliation, **Finish manual reconciliation** clears only browser recovery
state and does not cancel or undo a committed publication. See
[API contract](api.md#conditional-policy-publication-unreleased),
[runbook](ops-runbook.md#conditional-policy-publication-and-rollback-unreleased)
and [engineering decisions](internal/policy-publication-and-rollback.md).

<a id="applied-sql-policy-identity-unreleased"></a>

## Applied SQL policy identity (v0.11.0)

Security posture now reports optional `policy.overlay_authority`, captured with
the policy revision from the same local engine snapshot. **SQL publication
identity on this process** shows the applied lineage, exact decimal generation,
publication record, content digest/fingerprint and recorded commit time. This
is an applied local tuple, not the latest durable head or a fresh SQL check.
Keep last successful check, last apply, commit and report sample times separate.
An active engine can retain an older tuple when synchronization fails.

`content_only` with null head means no durable publication identity is attached
(for example an uninitialized ledger). Missing metadata means **Not reported**,
not unbound or protected. Unsupported/incomplete metadata stays unknown.
The `policy-v1-` prefix is unchanged and cannot identify support by itself.
No new configuration switch or migration is added beyond the B2 ledger.

Preview shows its captured baseline identity and labels the candidate revision
hypothetical; it creates no future publication ID. Recorded policy history is
still a storage observation and does not attest local application. Tenant Review
gains no global fetch. See [API](api.md#applied-sql-policy-identity-unreleased),
[rollout](ops-runbook.md#sql-policy-authority-generation-unreleased) and the
[RFE #123 record](internal/policy-authority-generation.md). Published v0.10.0
does not contain this change. The separate [conditional publication workflow](#conditional-policy-publication-and-rollback-unreleased) adds SQL mutation controls; fleet acknowledgements remain future work.

<a id="recorded-policy-changes-unreleased"></a>

## Recorded policy changes (v0.11.0)

Open **Platform → Recorded policy changes** at `/admin/policy-history`, then
select **Load history**. This Admin-only read reports durable SQL overlay history,
not the policy currently enforced by a process or the fleet. Published v0.10.0
has neither this ledger nor page. There is no Review route or global Review fetch.

The server reports `uninitialized`, `recorded` or `drift`, its sample time and the
durable head: database lineage, exact decimal storage generation, publication
record ID, content digest, row fingerprint and commit time. Generation is stored
and displayed as a string so values beyond JavaScript's safe integer range stay
exact. `runtime_authority_bound: false` and `authorizes_execution: false` are
explicit for this storage projection. Read applied generation binding separately
in [Security posture](#applied-sql-policy-identity-unreleased).

Previous/Next navigates a page boundary fixed at the first upper generation,
even if the latest head advances. **View record** loads historical detail on
demand. Bootstrap identifies baseline capture, not the original creator of its
rows; reconcile provenance identifies an acknowledger. Unknown actor remains
unknown. Before/after snapshots show escaped legacy strings without trimming.
A missing snapshot means not recorded, not empty policy. Large archives can
retain metadata only with an explicit reason. Application-managed history is not
tamper-proof evidence against a database administrator.

Reads never initialize, repair or reload policy. Requests are no-store,
redirect-refusing and bounded to ten seconds/2 MiB. A transient failure labels
a retained list stale and clears selected detail; 401/403 clears all global data.
Unsupported versions clear old data. A stale cursor requires a manual first-page
reload. Nothing is saved in browser storage. Check
[Security posture](#security-posture-unreleased) separately for local application
observations. Existing Grants/HITL forms still save immediately, now through the
shared ledger transaction. Drift blocks participating writes until explicit
internal reconciliation; B2 does not add a runtime drift-deny gate.
History reads themselves grant no Publish/Restore authority. The separate
[conditional workflow](#conditional-policy-publication-and-rollback-unreleased)
can propose a supported recorded After snapshot as a fresh generation. See
[API](api.md#recorded-policy-changes-unreleased),
[upgrade/runbook](ops-runbook.md#policy-history-foundation-unreleased) and
[design record](internal/policy-history-foundation.md).

<a id="app-owned-approval-policy-binding-unreleased"></a>

## App-owned approval policy binding (v0.11.0)

CPH-04B1 records a supported configured-policy revision for app-owned expiring
approvals as well as managed ones. **Pending → Approval plan and history** shows
**Stored policy revision**. Missing binding requires a fresh submission/review;
it is not repaired in the browser. A displayed stored revision establishes
neither the current process revision nor fleet convergence.

Admin/Review approval checks current authority. App polling rejects active
pending/approved records after a policy mismatch or when the current engine is
unavailable. The app must poll before continuation and stop on rejected status
or errors. It owns the saved exact proposal, deadline and effect idempotency;
Admin never executes or retries the tool. Existing historical votes remain
records. All serving HTTP replicas must be upgraded together. Published v0.10.0
does not include this fence. See [app setup](app-owned-governance.md#policy-changes-during-human-review-unreleased)
and [rollout](ops-runbook.md#app-owned-approval-policy-binding-unreleased).
This approval-binding slice adds no Publish, history-ledger or rollback control.
The separate [conditional publication workflow](#conditional-policy-publication-and-rollback-unreleased)
provides publication and restore controls in v0.11.0.

## Managed runs and in-process decisions

Threads, Runs and Try agent show executions Runkite creates and dispatches to a
runner. The managed AI SDK runner (from v0.5.8) uses these same
records after the app adopts the managed request path. Its initial scope is
text and local JSON-result tools, without native approval/resume or time travel.
See [Runners](runners.md) and the [integration guide](../site/support/sdk-integration.html).

An app that keeps its model loop calls `POST /governance/decide` for one tool
instead. That call creates no managed thread or run, even if its caller is an AI
SDK or Microsoft Agent Framework app. The caller's `run_id` is an operation
correlation ID and its `agent_id` need not be registered. Such IDs in Audit or
Pending do not imply that an Admin run/agent detail record exists.

Approval only changes the pending row. It does not resume a graph, invoke a
connector, or run the app's executor. A connector caller retries the same
argument-bound operation and consumes its one-shot capability. An embedded caller
checks `GET /governance/actions/{action_id}` and continues the exact stored
operation after `approved`, using app-owned idempotency. Embedded approvals still
pending after 24 hours expire; connector rows have no corresponding TTL.

Kill switches, break-glass and spend caps apply to their managed-run/connector
paths, not to standalone decisions. An allow or audit row proves a decision,
not execution. Spend is Estimated USD from metered managed runs, not a provider
invoice; cancellation can settle before trailing usage arrives. Cancellation
signals cooperative runner work and cannot undo an external side effect.

## Governance pages (SQL backends)

**v0.11.0 synchronization correction:**

Successful grant and mandatory-HITL writes keep their normal `201`, `200` or
`204` responses for the committed SQL mutation. The
`X-Runkite-Policy-Reload` response header reports the separate local refresh:
`applied` means a complete snapshot was installed on that replica, `pending`
means the refresh failed and its last applied snapshot remains active until
recovery, and `disabled` means no enabled local policy engine was refreshed.
A pending refresh logs a warning and is retried by background synchronization.
The header is not proof that all replicas, or an already executing caller, use
that policy. It does not supply fleet membership or a global revision barrier.

The Grants and Mandatory HITL pages use that header after create, update and
delete. A `pending` result shows a warning that SQL committed while the prior
local snapshot remains active. `disabled` warns that this replica has no enabled
engine to refresh. Missing or unrecognized headers show an informational
message with local enforcement unconfirmed, including when using an older
server. An `applied` success describes this replica only. The UI does not
automatically repeat the committed mutation.

A committed Admin row and active enforcement are separate facts. Read failures
can delay a local refresh or sibling poll beyond its 15-second cadence. The
v0.11.0 [paired-snapshot correction](trust-governance.md#sql-policy-overlay-synchronization)
keeps the last applied policy during polling errors and retries unchanged SQL
rows after recovery. It adds no fleet-wide acknowledgement or policy-history UI.


| Route | Purpose |
| --- | --- |
| `/admin/grants` | List / create / edit / delete SQL grants. The writer requests a refresh; siblings poll every 15s, subject to successful loading and application. Argument predicates remain config-only in `policy.predicates`. |
| `/admin/mandatory-hitl` | List / create / edit / delete SQL mandatory-HITL overlays using the same refresh/poll contract. |
| `/admin/pending` | Connector and in-process approvals. Connector retry consumes one matching capability; embedded callers poll and continue their exact stored app operation. Args shows the display map. |
| `/admin/kill` | Activate / clear tenant or tenant+agent kill or pause (drain pending/running unless pause-only) |
| `/admin/break-glass` | Mint / revoke time-bounded policy bypass (max 24h; kill/authz/limits still apply) |
| `/admin/audit` | Search policy decisions. Connector `tools/call` rows include an Args column (`attrs.args_digest` + capped `attrs.args`). |
| `/admin/spend` | Usage rollups, budget alerts, CSV/JSON export, and the live FinOps pricebook/budget overlay editor |

Mongo returns `501` on these APIs; the UI empty/error copy calls that out as a SQL requirement.

<a id="connector-action-history-unreleased"></a>

In v0.10.0, the grant editor preserves exact tenant,
agent, connector and grant-row IDs, including surrounding whitespace. Tool lists
use JSON string arrays such as `["read", " read ", "comma,name"]`; commas and
spaces inside a tool name are not separators. Leave both lists empty for the
existing unrestricted-filter behavior. Published v0.9.0 predates this form update.

## Connector action history (v0.7.0)

v0.7.0 adds `/admin/connector-actions`, action detail and a
recent-actions panel in Run Detail. Enable `policy.action_evidence` with required
SQL audit to capture managed MCP `tools/call`. Existing history remains readable
when capture is disabled. Mongo returns `501`. Admin remains globally privileged;
query filters do not narrow its authority.

The timeline separates original policy, approved or break-glass authority,
committed intent and observed response. A response, including an error, is not
proof of business success. Unknown outcomes may have executed and must not be
blindly retried. Action IDs and approval IDs are separate. Archived evidence
survives run pruning; links require the exact original run incarnation. Detail
is bounded to 200 events and marks truncation. Reads stop automatic refresh after
a bounded window; manual Refresh remains available.

See [Connector actions](../site/support/connector-actions.html) for the complete
operator workflow, states, retry guidance and independent retention.

<a id="operation-investigation-unreleased"></a>

## Operator timeline

Runkite v0.12.0 adds this view to **Investigate operation**.
Open an approval or connector action and check the tenant and selected
record. Read the timeline from oldest to newest. Open an ID for the
underlying record. **Unresolved only** isolates attempts with a dispatch
intent or unknown outcome. A later HTTP 200 cannot clear an earlier
uncertain write.

**At evaluation** shows the effective approval, who owns the next step,
the recorded runtime policy revision and the available recovery evidence.
On narrow screens, **Next step** moves directly there. In Admin, use
**Inspect run and recovery** for a matched managed run. **Browse recorded
changes** opens the whole SQL publication ledger. Review keeps the
investigation within its authenticated tenant.

See the [operator walkthrough](../site/support/operation-investigation.html#timeline)
and [engineering rationale](internal/operator-timeline.md).

## Operation investigation (v0.11.0)

v0.11.0 includes **Investigate operation**, introduced by
[RFE #138](https://github.com/getrunkite/runkite/issues/138), on pending-approval and connector-action detail in
Admin and tenant Review. The shared **Operation investigation** page uses manual
**Refresh**. Published v0.10.0 does not include it; bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md).

Admin requires verified explicit Admin authority and an explicit tenant, even
where legacy Admin reads are open. Review uses verified tenant governance read
authority. Both summaries omit arguments, free-form reason, requester identity,
conversations and global credential leases. Existing detail/approval permissions
remain separate.

Read the approval independently from each attempt. Approval does not execute;
an old attempt can remain `approval_required` after another attempt consumes its
approval. Binding matches are local metadata observations, not current authority;
current tool schema stays `not_checked`. App correlation IDs never manufacture
managed runs. Run status/recovery requires the original incarnation and matching
generation. Partial, unsupported and capped sources remain visible in a bounded,
nontransactional snapshot. Next-step ownership is advisory, with no Resume or
automatic execution. See the [operator guide](../site/support/operation-investigation.html)
and [engineering record](internal/operation-investigation.md).

<a id="target-bound-approval-review-unreleased"></a>

## Target-bound approval review (v0.7.0)

v0.7.0 displays the stored `target_revision` on managed
approvals and recorded connector actions. This fingerprints the configured MCP
target, including the optional nonsecret `mcp.revision` label. It does not verify
remote tool code, schema or credential values. Missing or malformed managed
bindings show **Fresh review required** and disable Approve; Deny remains
available on pending rows. A well-formed displayed revision is historical
evidence, not a claim that the current target still matches.

The server checks the current target during approval and matches that revision
again during consumption. A changed target returns HTTP 409 at approval, or
creates a separate pending action on the next protected call. Submit the
operation for fresh review; do not edit the old row or automatically retry a
possibly executed tool. This binding applies even with evidence capture off.
Standalone expiring app-owned decisions remain unchanged. Follow the
[migration procedure](ops-runbook.md#connector-target-revision-upgrade) before
deploying this source to existing SQL databases.

## Playground

Open **Playground > Try agent** (`/admin/try`) to send a real message to a
registered agent. Choose the tenant and agent carefully. The run can spend
budget and call tools. Model keys belong on the runner. To create a local
Python or TypeScript project first, use the [setup builder](../site/setup/index.html).

The [homepage refund simulation](https://getrunkite.com/#refund-demo)
separates the review, the observed tool call and the bank receipt. The $500
run ends at the hold. The $99 comparison shows a call and an acknowledgment
without a payment receipt. These are sample records. The page creates no
Pending row or audit event. To inspect real records, use the local Compose
steps below. If a live payment is uncertain, check the provider's record
before retrying. A missing receipt alone cannot establish that nothing happened.

The [active run example](https://getrunkite.com/#refund-amount) keeps
the same recipient and changes the requested amount from $500 to $5,000.
Compare the amount and request ID when reviewing similar Pending rows.
The original approval remains available for the matching $500 retry only.

In the [dropped response example](https://getrunkite.com/#refund-timeout),
**Unconfirmed** means the agent received no usable reply. With connector
action evidence enabled, the original attempt shows **Outcome unknown**.
The demo checks the fake bank's ledger by the application's refund
reference. That lookup leaves the original connector evidence intact.

For a live incident, save the action and approval IDs for investigation.
Use the application's reference to match the amount and recipient against
the provider's records. Record the source and time of confirmation. If
the result is unclear, pause retries for manual reconciliation.
An approval ID alone cannot prevent a duplicate payment.

**Run checks** is available in v0.12.0. The generated
echo starters have no policy configured. A successful echo there can show
**Disabled** for policy. Long events scroll within Live protocol. In the
[local Compose demo](../site/support/try.html#local-compose), send `hello`
to `echo_agent` to confirm the plane can reach the runner. Then switch to
`pending_agent` and send `Refund $500 to the vendor`. A successful run can
leave the tool held. **Review hold** and **View decision** preserve the matched tenant in
`tenant_id`. Before deciding, check the tenant, run and action against
the original turn. If they disagree, stop and reopen the record from the
correct tenant's Pending list. This example ends
at the hold and recording a decision does not execute the refund.

| If you see | What to check |
| --- | --- |
| Ready, but the run fails | Match the plane's `langgraph.json` registrations to the runner's loaded graphs. Check the runner's connection to the plane and look for stale registrations or other consumers on the queue. |
| Stale or unknown policy | Open the policy link to inspect this process and the latest synchronization. Confirm the run's decision separately. |
| Unverified access | Check the tenant's leases and the intended provider separately. Recorded lease state alone cannot establish access. |
| No confirmed run or partial evidence | Inspect the original thread, Runs and action history before retrying. The guide samples up to five actions and five approvals for the run. |
| Unresolved dispatch | Investigate the action and check the external system before repeating it. |

**Refresh checks** reads existing records. It never resubmits the message.
See the [engineering record](internal/first-run-guide.md) for scope and limits.

### Model gateway

In v0.12.0, open **Playground > Model gateway**
(`/admin/model-gateway`). Compare **Usage requested** and **SDK defaults**
first. Both show the same two text fragments. Only one has measured counts.
**Missing price** shows what happens when counts arrive without a rate.
Compare **Budget reached** and **Unknown alias** to find which service
stopped the request.

The page reads five bundled examples from a local LiteLLM test. It takes
no API key, sends no model traffic and cannot change the live pricebook.
To investigate real requests, inspect the finished run and **Spend**.
See the [operator checks](../site/support/finops.html#model-gateway) and
[reproducible pilot](internal/model-gateway.md).

### Approval evidence

In Admin v0.12.0, open **Playground > Approval evidence**
(`/admin/approval-evidence`) and choose **Run local checks**. Compare a
recorded WebAuthn assertion from a virtual authenticator with two signed
test receipts. Everything needed to replay the example ships in the UI.
The exercise accepts no personal key, live action or evidence file.

1. **Original** shows a vote to publish a document. Only one of the two
   required reviewers has voted. Inspect the vote and checkpoint to
   compare the calculated and recorded SHA-256 values.
2. **Changed vote** flips the decision. Both the binding and the receipt
   comparison fail. **Changed evidence** changes only the later collection
   flag, so the vote still matches and the checkpoint detects the change.
3. **Revoked key**, **Reused challenge** and **Expired challenge** simulate
   current restrictions. Historical signatures can still verify.
4. **Older checkpoint** shows identical evidence with a genuine older
   test receipt. The saved reference identifies a newer receipt.
   **Missing checkpoint** leaves that comparison unavailable.
5. **Reset example** clears the results. For **Checks unavailable**, try
   HTTPS or localhost with Web Crypto and check the build. No live
   authorization or fallback approval is attempted.

The test keys have no independent custodian. Live votes still use the
[existing approval rules](internal/approval-authority-and-quorum.md).
[Scoped exports](internal/scoped-evidence-export.md) remain unsigned.
See the [engineering evaluation](internal/approval-evidence.md) for the
device and archive requirements before a production pilot.

### Coding activity

Runkite v0.12.0 includes **Playground > Coding activity**
(`/admin/coding-activity`). This is an optional exercise to see whether
counts alone help you decide what to check. It starts off. It has no
connection to an editor, runner or coding assistant.

1. Choose **View example** for six read-only sample tasks. One check
   completed, one failed and one has an unknown result. The counts cannot
   tell you which came last or whether they covered the same change.
2. **Stop and clear**, then **Start local preview** for a blank table.
   Select a cell once per task. Count a read, edit or check as completed,
   failed or unknown. If you lack a result, keep it unknown.
3. Open **Inspect report fields**. The preview shows the mode and nine
   counts. It accepts no text, files, commands, paths or credentials.
   No count goes to an API, telemetry exporter, saved file or browser storage.
   The normal Admin session and page requests still apply.
4. At 100 tasks the table stops accepting entries. **Stop and clear**
   discards all counts. Leaving the page, reloading or reaching 15 minutes
   also ends the preview. To correct a mistake, clear and start again.

For a real execution, open **Try agent**. For evidence, inspect the
original run, approval or tool result. The preview cannot establish
identity, enforcement, cost or work quality. Read the
[evaluation and pilot questions](internal/coding-activity.md).

## Operator flow

```mermaid
flowchart LR
  A[Login] --> B[Overview]
  B --> C[Inspect run stream]
  C --> D[Cancel run]
  B --> E[Grants / Mandatory HITL / Pending / Kill / Break-glass / Audit]
  B --> F[Try agent: exercise a registered agent]
  B --> G[Spend: watch usage, edit budgets live]
```

<a id="approval-credential-and-delivery-operations-unreleased"></a>

## Approval, credential and delivery operations (v0.7.0)

v0.7.0 adds approval detail with immutable requester, exact
reviewer history, quorum progress and policy/tool/target revisions. A successful
partial review reports “Review recorded” and leaves the caller pending. Admin and
Review block visibly unsupported historical bindings, while the server also
checks current policy and remote contracts. Read-only Review still omits arguments.

Admin Credential leases requires an explicit tenant and shows lifecycle metadata
without passwords, bootstrap tokens or raw provider handles. Detail permits
current-owner renewal or exact-lease revocation, subject to server checks. Unknown
states are not treated as confirmed cleanup. Review has an own-tenant read-only
lease workspace; it grants no lifecycle mutation authority.

CPH-06A in v0.11.0 adds a metadata evidence view for these registered database
leases only. It separates serving-replica registration, recorded TTL and exact
lifecycle/revocation evidence from access verification, which remains unverified.
Refresh reads metadata and makes no provider operation or lifecycle write.
A recent row update/CAS version is not a credential check; use-start is invocation
intent. Missing or malformed evidence stays unavailable. The [lease evidence
guide](../site/support/credential-health.html) explains current versus historical
bindings, token rotation, unknown cleanup and the unchanged explicit Admin controls.

Admin Evidence deliveries lists existing event exports by explicit tenant, sink
and state. Offset paging is bounded and can shift during updates. A dead-letter
retry queues the same delivery ID for its configured sink; it never executes or
retries a tool. See [the operations guide](../site/support/security-completion.html)
for setup, scope, capacity and incident response.

<a id="explicit-provider-token-inspection-unreleased"></a>

## Explicit provider-token inspection (v0.11.0)

A selected-tenant credential detail can run a configured Vault management-token
check. It requires explicit verified Admin and cookie CSRF even on a compatibility
deployment. The action inspects one token snapshot and fixed reported path
capabilities. It does not issue, renew, revoke or test a database credential.
Receipts are historical, bounded and local to the current detail view. Refresh,
navigation, authentication loss or a lease mutation clears the local result.
No automatic checks or retries run. HTTP 503 can retain a receipt after result
audit failed; do not assume the provider request never happened.
See the [engineering record](internal/vault-provider-verification.md) and
[support guide](https://getrunkite.com/support/provider-verification.html).

HTTP 200 can describe an audited provider denial; inspect the receipt's individual
observations instead of treating the HTTP status as a working credential. A
separate `serving_context` field reports manager replacement without changing the
audited receipt. The [real Vault qualification follow-up](internal/vault-live-qualification.md)
under RFE #133 records passing local race and actual Admin/Review browser results,
with actual database access outside its scope. Its corrected hosted amd64 race
job passed all 14 cases; PR #137 merged as `4a952fd5` after all 18 checks passed.
Runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md).

<a id="scoped-investigation-export-unreleased"></a>

### Scoped investigation export (v0.11.0)

CPH-08 under [RFE #140](https://github.com/getrunkite/runkite/issues/140)
adds evidence preparation to Admin operation investigation. Verify the
selected tenant and pending/action anchor, prepare the bounded NDJSON collection,
then inspect source coverage and terminal validation before choosing **Save checked collection**
or **Save partial collection**. Save remains
unavailable after a truncated, malformed, cancelled, unauthorized or unsupported
response. A validated partial collection stays visibly partial; it is not a
complete-history report. Changing anchor or tenant clears prepared evidence.

Browser digest validation requires HTTPS or a loopback secure context.
The server requires verified explicit Admin and exactly one `tenant_id`, even
when older Admin reads use legacy open mode. Review has no export control or
endpoint. Saved files outlive server sessions, so select recipients and storage
carefully. The format excludes arguments, conversations, free-text reasons,
credentials and provider diagnostics; identifiers and timestamps can still be
sensitive. No provider, approval, dispatch, outbox retry or execution is performed.
Bounded local qualification passed. PR #141 merged as `5c56189d` after all 19
hosted checks passed. Separate [native Chrome Save qualification](internal/browser-evidence-save-qualification.md)
passed under RFE #144, including independent file/server-byte equality on the
named synthetic fixture. Runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md).
Published v0.10.0 has no export.
See [Evidence export](../site/support/evidence-export.html), the
[API contract](api.md#scoped-evidence-export-unreleased) and
[engineering record](internal/scoped-evidence-export.md).

<a id="read-qualification-without-inferring-deployment-health-unreleased"></a>

### Read qualification without inferring deployment health (v0.11.0)

The Security posture Qualification card links to the
[cross-feature qualification guide](../site/support/security.html#milestone-qualification).
RFE #142 exercises installed Python and TypeScript workers plus a native LFX
specialist caller against one Postgres/Redis policy contract. The bounded local
artifact-fresh run passed all three consumers and five cases. Its uploaded hosted
receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all
19 checks passed; runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md).
This is a maintainer fixture, not a new runtime health probe or permission.
**Recorded deployment qualification** stays Unknown.
Use the [engineering record](internal/control-plane-milestone-qualification.md)
for exact source, artifact versions, executed cases and remaining checks. Do not
infer your own worker, provider, fleet rollout or published availability from an
earlier fixture result.

### Source development tooling after v0.11.1

The Admin development dependency repair updates Vite and its Rolldown closure;
it adds no operator control or UI setting. Go continues to serve embedded static
assets. The immutable v0.11.1 checkout retains its original development tooling.
Use the updated source branch for Admin development and keep the development
server on loopback. See the [toolchain record](internal/release-verification-v0111.md#later-source-gate-admin-build-dependency)
and [Admin development guide](../admin-ui/README.md) for tested versions and scope.
