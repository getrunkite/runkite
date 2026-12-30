# Ops runbook (Supported profile)

The **Supported** production profile uses **Postgres + Redis**, client auth and runner tokens. The linked guides explain the architecture and individual controls.

<a id="v0122-tracing-upgrade"></a>

## v0.12.2 tracing upgrade

v0.12.2 updates the OTLP trace exporters in the control plane to 1.48.0.
When upgrading from v0.12.1, preserve backups and use matching plane and
runner versions. This patch adds no database migration. For older installations,
follow the [earlier upgrade steps](internal/release-candidate-v0120.md#upgrade-sequence)
before switching versions.

Replace the binary or container on every control-plane replica. Check
`runkite version` on each replica and verify readiness. If tracing is enabled,
run a test request and confirm its trace arrives at the configured collector
over the protocol you use. A healthy HTTP endpoint alone cannot verify export.

For the [Gemini LangGraph.js example](../examples/gemini/langgraphjs_agent),
run `npm ci` in the updated example directory to replace the old dependencies.

<a id="v0110-policy-authority-upgrade"></a>

<a id="v0110-policy-authority-upgrade-unpublished-candidate"></a>

## v0.11.0 policy authority upgrade

The [publication verification record](internal/release-verification-v0110.md) binds v0.11.0 to its final
source, actual public artifacts and installed-consumer checks. Historical
source-slice and native Chrome results retain their exact versions and scope;
they do not attest to your deployment. Cloudflare website publication follows a separate version-preview and
production-verification procedure. GitHub Pages publishes a separate static
bundle from qualified current `main`. Neither static deployment upgrades your
self-hosted runtime or embedded Admin. See [website hosting](site-hosting.md)
for URLs, acceptance and rollback.

Before deploying v0.11.0:

1. Read the [complete upgrade sequence](internal/release-candidate-v0110.md#upgrade-sequence).
   Pause submissions, cron, affected MCP callers and app-owned continuations;
   drain workers and stop every SQL/queue writer. Retain restorable database,
   queue and native-receipt backups. Earlier starting releases retain their
   identity/accounting prerequisites.
2. Run the v0.11.0 `runkite db upgrade` while writers remain
   stopped. The policy history ledger requires Postgres/SQLite migration 24 or
   MySQL migration 25. Upgrade all HTTP replicas and cooperating policy writers,
   runners and custom integrations before relying on the new fences. An old
   writer or direct SQL is outside their cooperative contract.
3. Use strict permissions and explicit verified Admin authority. Inspect
   **Security posture** on each serving process, including applied SQL identity
   and check/apply times. Read **Recorded policy changes** separately from local
   application. Preview declared cases before conditional publication; retain
   the exact request and durable receipt after an uncertain response. Neither
   preview nor one replica's receipt proves fleet application.
4. Preserve earlier decisions as history. Obtain fresh policy-bound review when
   authority changes. App-owned tools retain their own continuation, expiry,
   idempotency and target-side reconciliation. Review destination profiles before
   enabling connector guards, and distinguish registered credential evidence
   from an explicit provider probe and actual service access.
5. Choose per-agent `reclaim` or `reconcile` deliberately for future runs. Use
   [operation investigation](../site/support/operation-investigation.html) to
   inspect original approval/attempt/outcome records before retrying uncertain
   work. A [scoped evidence file](../site/support/evidence-export.html) preserves
   bounded observations; collection completeness is not complete history or
   business success. Deployment qualification remains Unknown without separate
   deployment evidence.
6. Resume traffic only after rollout and required reconciliation are checked.
   Pin matching qualified plane/runner tags or immutable digests explicitly;
   mutable `latest` is not candidate identity. Policy content rollback publishes
   a new generation. It does not downgrade software/schema or undo effects.
   Software rollback requires a reviewed backup/restore and stopped writers.

Do not promote these source features to published availability because the
website, Pages or Cloudflare deployment passes. Static pages and embedded Admin
ship through different artifacts. Final candidate, publishing-authority and
actual-publication gates remain separately tracked in the
[qualification checklist](internal/release-candidate-v0110.md#qualification-gates).

**Historical v0.10.0 deployment:** use matching plane and runner artifacts. The chart's
`image.tag` and `runner.image.tag` default to mutable `latest`; explicitly set
both to `0.10.0` for this upgrade, or select matching images built from the same
source. Do not combine new configuration or schema changes with older released
writers. See [release verification](releasing.md).

<a id="dependency-security-refresh-unreleased-december-2026"></a>

## Dependency security refresh (v0.11.0, December 2026)

The [dependency refresh record](internal/dependency-security-refresh-dec2026.md)
tracks the OpenTelemetry 1.47.0 and React Router 8.5.3 updates. A source merge
does not update an installed binary or its embedded Admin. Deploy newly built,
qualified control-plane artifacts on every serving replica to receive these
fixes. Rebuilding only the public static website does not update Admin.
These dependency updates add no database migration or protocol change; the
existing upgrade requirements for your starting release still apply.
Published v0.10.0 artifacts retain their original dependencies.

The [December 14 Go follow-up](internal/go-security-refresh-20261214.md), under
[RFE #146](https://github.com/getrunkite/runkite/issues/146), raises the current
source build floor to Go 1.26.12 and selects `golang.org/x/net` v0.64.0 with its
required module updates. Rebuild and qualify the plane and its container image;
installing a newer compiler on the host does not patch an existing binary.
Use a newly qualified release or source build, preserve matching component and
upgrade requirements, and do not replace original files at an immutable URL.
The same follow-up refreshes the checkout-only promptfoo Mongoose/MongoDB
lockfile chain for its OIDC callback advisory. Use the repaired checkout and
run a fresh `npm ci` with the example's declared npm client; updating the plane
binary does not update a separately installed evaluation example.

For the checkout-only promptfoo example, use a revision containing the refreshed
`examples/promptfoo/package-lock.json` and run `npm ci` with its declared npm
client. The [example guide](../examples/promptfoo/README.md) documents its audit
and qualification. Updating the public website does not update a copied example.

<a id="sql-policy-authority-generation-unreleased"></a>

## SQL policy authority generation (v0.11.0)

RFE #123 binds a valid applied SQL publication tuple into existing policy hashes.
It adds no schema migration/configuration switch beyond the B2 ledger (Postgres/
SQLite 24, MySQL 25). Deploy the qualified source build to every HTTP replica and
custom store/engine integration before relying on it. Old binaries can still use
content-only checks; the unchanged `policy-v1-` prefix is not proof of support.
Published v0.10.0 does not include this fence.

1. In **Security posture**, read the reported applied identity on the responding
   process. Missing is Not reported. Explicit content-only/null head is a legacy
   or uninitialized snapshot, not empty policy. A real SQL binding has positive
   generation and a full tuple; do not infer it from a revision's prefix.
2. Read successful-check start/completion and last apply separately from commit
   and sample times. A failed loader can retain older local enforcement. Reasons
   `overlay_authority_conflict`, `overlay_authority_required` and
   `overlay_snapshot_invalid` require investigation of snapshot lineage,
   generation/content consistency and writers. No GET repairs it and no new
   deny-all-on-read-failure mode is implied.
3. Do not backfill guessed authority into historical approvals. A newer applied
   SQL generation changes policy identity even when rules return to prior content;
   obtain a fresh decision/review where the old operation no longer matches.
   Preserve app-owned continuation deadlines/idempotency and reconcile effects
   already attempted. Never automatically replay an uncertain write.
4. Preview baseline identity is captured, candidate identity hypothetical.
   Recorded history is a separate SQL observation. Neither constitutes a future
   commit, latest fleet application or public restore command.

Audit/export callbacks can record an older captured evaluation before a final
post-callback policy-change veto returns deny. An audit allow is not proof of
returned allow or executed effect; inspect the operation's final evidence.
Config/PDP-label A-to-B-to-A without SQL advancement and full database restore
followed by restart remain outside this guarantee. Stop traffic/writers and use
reviewed lineage/review invalidation for restore. See the
[design and learning record](internal/policy-authority-generation.md).

<a id="policy-history-foundation-unreleased"></a>

## Policy history foundation (v0.11.0)

RFE #121 adds SQL ledger migration 24 on Postgres/SQLite and 25 on MySQL in current
source. Published v0.10.0 does not include these changes. Before deploying the
qualified source build, stop writers, take a verified backup and run the matching
`runkite db upgrade`. Upgrade every control-plane writer. Already-running old
binaries and direct SQL do not obey the new cooperative head lock. Use strict
permissions and system-only access to global head/history. Do not infer complete
writer upgrade from a successful GET or new instance.

1. Open **Recorded policy changes → Load history**. Record lineage, storage
   generation, publication record ID and server sample separately from active
   process observations. Uninitialized does not mean no existing policy rows.
2. Inspect historical detail only as recorded SQL content. Bootstrap has unknown
   prior author; a reconcile actor acknowledges content rather than creating it.
   Missing/metadata-only snapshots are not empty policy. History is not a
   tamper-proof audit against a database administrator.
3. If state is **Drift**, preserve the actual rows and known writer evidence.
   Upgraded CRUD and internal conditional replacement refuse drift until explicit
   internal reconciliation. Do not edit the head, guess authorship or use a
   restore workaround. Reads never repair anything. Ordinary snapshot loading
   and runtime content-derived policy enforcement are unchanged in B2.
4. A 409 cursor conflict requires manual Load history. Access denial clears global
   data. Treat retained data after a failed read as stale; retry only the read.
   No browser publication or restore request exists in this slice.

A durable receipt is not proof of local application. Use
[Security posture](#security-posture-unreleased) separately; no fleet
acknowledgement is inferred. Internal commit transport errors can leave outcome
unknown: reconcile by the same operation ID, not a fresh replacement intent or
an old receipt's content. New operation retries must read a fresh SQL snapshot.
Downgrade/backup restore requires reviewed maintenance and matching binaries;
editing schema stamps or restoring an old lineage is not a safe live rollback.
See the [record and remaining B3 requirements](internal/policy-history-foundation.md).
B2 alone did not close runtime A-to-B-to-A reuse. Follow the separate
[applied SQL authority procedure](#sql-policy-authority-generation-unreleased)
for that local guarantee and its config/PDP/fleet/restore limits.

<a id="app-owned-approval-policy-binding-unreleased"></a>

## App-owned approval policy binding (v0.11.0)

The CPH-04B1 correction is included in v0.11.0; publishing
support pages does not upgrade binaries. Upgrade every HTTP replica handling
Decide, action polling and Admin/Review approval before relying on revision
fencing. Use strict permissions and authenticated reviewers. No new SQL schema
or helper request parameter is required. The app-owned target/tool/run binding
remains separate from a managed connector capability.

1. Pause affected app-owned continuations. Reconcile operations already attempted;
   a current policy check cannot undo an external effect or recall a prior response.
2. Preserve legacy unbound pending/approved records for investigation. Resubmit
   their exact intended proposal through Decide and obtain new review. Do not
   stamp a guessed revision into historical rows or transfer old votes.
3. Poll the new action before continuation. `approval_binding_legacy` means its
   binding is unsupported; `policy_revision_changed` needs a new decision/review;
   `policy_unavailable` needs policy availability restored before a new decision;
   `approval_requirements_changed` needs fresh review under the current plan.
   These active-row failures return HTTP 200 with rejected status, not approval.
4. Keep the effect blocked on helper/protocol/deadline errors. Preserve the app's
   execution deadline and downstream idempotency. Never automatically repeat a
   possibly executed write to clear a stale approval.

Polling checks the responding process's configured revision and current review
plan without calling the PDP or re-evaluating tool grants. It proves neither
fleet synchronization nor actual remote rules/health. B1 alone does not solve
A-to-B-to-A reuse. Read-only history and the separate
[applied SQL authority contract](#sql-policy-authority-generation-unreleased)
alone do not add mutation controls. Use the separate [conditional publication and rollback workflow](#conditional-policy-publication-and-rollback-unreleased). See the
[design and deferred ledger contract](internal/embedded-approval-policy-binding.md).

<a id="conditional-policy-publication-and-rollback-unreleased"></a>

## Conditional policy publication and rollback (v0.11.0)

Use source builds containing [RFE #125](https://github.com/getrunkite/runkite/issues/125)
and the B2 ledger/B3 applied-generation prerequisites. Published v0.10.0 lacks
this surface. Upgrade every enforcing HTTP replica and custom store/engine
integration first, keep all writers cooperative, enable strict permissions and
use a verified explicit Admin credential. The new GET/POST require that identity
even on older open/legacy-compatible deployments. This is not fleet acknowledgement.

Before a change, retain a bounded reviewed candidate/cases and use **Policy
publication → Load source**. The source read must show matching process and SQL
preconditions; it never initializes or reloads policy. A stale source requires
normal synchronization and a fresh manual read, not fabricated head values.
Observed drift requires investigation and the existing reviewed internal recovery
procedure. Public restore is not an acknowledgement of unknown-origin row edits.

Evaluate the complete canonical candidate and cases. If **Normalize draft** is
needed, re-evaluate after it clears the result/operation. Check exact identity
bytes, full overlay removal, shared configuration baseline and any unresolved
remote assumptions. Enter an auditable reason and explicitly confirm publication.
Record the returned operation/publication IDs and generation. Compare the separate
local-application observation with each serving replica's posture and sampled
check/apply times. Pause sensitive traffic or remove stale replicas when required
by the deployment's availability/security tradeoff; a receipt is not a fleet fence.

**Unknown response or commit.** A timeout, interrupted connection or 503
`publication_commit_unknown` may follow a committed transaction. Keep the exact
operation ID and whole request. Use explicit same-body retry under the same
verified actor; do not generate another UUID, alter the candidate or replace
conditions automatically. An identical replay can return the original receipt
even after later writes. A mismatch conflicts. Check the receipt and recorded
history, without assuming that a failed HTTP call rolled SQL back. The UI keeps
request recovery in its authenticated context across route changes, without
browser storage. Use **Save exact recovery request** before leaving, reloading
or signing out. After 401/403, global request/source contents are cleared, so
manual recovery requires the retained body plus renewed authorized access.
**Finish manual reconciliation** only clears that browser state after independent
investigation; it does not cancel or undo SQL. Never put
secrets in reasons or fixture data intended for shared evidence.

**Committed, local application pending.** A receipt remains committed when reload
fails. Restore SQL access and let normal synchronization recover. Do not repeat
the publication as a new operation merely to trigger refresh. A successful reload
may apply a newer head; `newer_applied` is a separate observation, not proof that
the original receipt is still the current SQL head. Previously returned decisions
and already sent external requests remain outside revocation by this change.

**Content rollback.** Open a historical detail with complete supported After
content and prepare its restore proposal. Compare it against the current source,
evaluate, confirm and publish as a fresh generation. Preserve source-record
provenance. Metadata-only, unavailable, cross-lineage or invalid legacy archives
are not restorable and must not be truncated or converted to empty arrays.
Older approvals/cache identities must stay invalid. This endpoint does not restore
configuration files, actual PDP rules, a database backup, run state or external
business effects. Full database restore/restart still needs its separate reviewed
lineage and review-invalidation procedure.

See [Admin workflow](admin.md#conditional-policy-publication-and-rollback-unreleased),
[API contract](api.md#conditional-policy-publication-unreleased) and
[engineering decisions](internal/policy-publication-and-rollback.md).

<a id="policy-preview-unreleased"></a>

## Policy preview (v0.11.0)

Use **Platform → Policy preview** only on a source build containing RFE #117;
published v0.10.0 lacks this view. **Load source** captures the responding
process's active policy, not current SQL intent. If synchronization is stale,
investigate the [posture report](#security-posture-unreleased) first. Record
process/sample/source digest and policy/overlay revisions with your review.

Replace both overlay arrays in the candidate, add declared cases, then select
**Evaluate preview**. Compare exact row IDs and both outcomes, not just their effects.
Configured baselines/predicates stay unchanged. Removing an overlay does not
necessarily remove an effective configured rule. A remote-dependent
**Indeterminate** result needs an explicit contract-bound fixture or separate
live qualification; never count it as a successful allow test. A determinate
allow still omits admission, audit persistence, credentials, tool execution and
fleet rollout.

409 requires a manual **Load source** and renewed review. Loading resets editors;
copy wanted draft text beforehand. Access denial clears all global data.
Unsupported source/version or input errors need correction, not repeated POSTs.
No automatic retry, browser storage, webhook/tool/model call, audit probe or
policy write occurs. Existing Grants/HITL forms save immediately and separately;
preview is not a publication fence, rollback or authorization. See
[Admin workflow](admin.md#policy-preview-unreleased) and the
[engineering record](internal/policy-change-preview.md).

<a id="security-posture-unreleased"></a>

## Security posture (v0.11.0)

Use **Platform → Security posture** on a qualified source build containing
[RFE #115](https://github.com/getrunkite/runkite/issues/115). Published v0.10.0
does not include this view. `GET /admin-api/security-posture` is Admin-only;
Review remains tenant-scoped and has no global report. This read does not apply
policy, write an audit event or probe dependencies.

1. Record `instance_id`, process start and server sample time. Behind a load
   balancer, compare complete reports from the intended serving processes. One
   response establishes neither fleet membership nor all-replica convergence.
2. Read policy configuration/active revision separately from SQL observation.
   A recent successful unchanged check can coexist with an old apply time. The
   server's 60-second freshness window starts when the successful check began,
   so a slow read cannot turn old data into a fresh observation on completion.
3. For stale or unavailable SQL state, inspect the fixed reason, last attempt,
   successful-check times and process logs. Verify backend access and normal
   synchronization recovery. A failed refresh retains its prior active snapshot;
   do not repeat a committed Admin mutation merely to chase an applied badge.
   Unsupported snapshot interfaces require a supported backend/implementation.
4. For required audit without an attached auditor or unavailable evidence wiring,
   repair deployment configuration. Actual audit-write observations are historical
   and carry their own revision. A prior success does not verify the next write;
   unknown/clock-anomalous observations do not establish success. Do not add live
   writes merely to make this read-only page look favorable.
5. Missing/future reports mean unreported posture, including on older binaries.
   Upgrade every relevant HTTP process to a matching qualified build. A transient
   browser error marks retained data stale; access denial erases the prior report.
   Refresh report repeats only a GET. Worker observations and deployment
   qualification remain unknown without separate dated evidence.

The caller panel distinguishes explicit Admin, legacy unrestricted and open
access. Enable authentication and strict permissions for the intended production
boundary; a page label supplies no authorization. A green `/health`, `/livez`
or `/readyz` result is not proof of effective policy, provider credentials or
worker isolation. Follow [Admin details](admin.md#security-posture-unreleased),
[trust boundaries](trust-governance.md#security-posture-unreleased) and the
[engineering record](internal/effective-security-posture.md).

<a id="connector-destination-policy-unreleased"></a>

## Connector destination policy (v0.11.0)

[RFE #113](https://github.com/getrunkite/runkite/issues/113) adds an opt-in
connector MCP/OAuth HTTP routing profile. Use a qualified matching source build;
published v0.10.0 does not provide it. This is deployment configuration, with no
new SQL migration or Runner Protocol message. Qualification is recorded in the
[engineering note](internal/connector-destination-policy.md).

1. Inventory every HTTP replica and every actual MCP and OAuth token endpoint
   used by the connector, including issuer-derived token URLs. Upgrade all
   serving replicas before adding the profile. Do not rely on an older binary
   rejecting a field it does not understand.
2. Select exact allowed hosts and effective ports. Prefer HTTPS. Add only the
   private prefixes required by trusted internal services; prefixes must fit
   wholly within RFC1918 or ULA. Loopback, metadata, link-local and conservative
   special-purpose exclusions remain denied. Confirm a permitted direct route:
   hardened mode does not inherit environment proxies or support proxy forwarding.
3. Keep credentials in their existing secret references and deploy the
   [documented profile](connectors.md#connector-destination-policy-unreleased)
   with a nonsecret name/revision. Write it inside `config_ref` when using a
   referenced connector. Resolve rejected duplicate, misplaced or reserved
   destination-name variants instead of deleting the restriction to make the
   configuration load. Use one exact `config_ref` field; a duplicate or alternate
   spelling cannot replace a guarded reference. Each referenced file must contain
   one document, with no second document or trailing value. YAML profile values must be direct
   definitions, without aliases or destination-bearing merges. A profile changes managed target identity to
   v5 and isolates token-cache authority. Inventory held approvals before rollout
   and resubmit changed operations for fresh review. Do not edit stored hashes
   to preserve old approval across a new routing contract.
4. On each replica, use an isolated synthetic request to verify the actual
   permitted private/public service and the expected denied destination. Check
   the MCP transport and OAuth grant modes used in your deployment. A saved
   config, DNS lookup, Admin badge or successful token request alone does not
   verify the final MCP socket path.
5. Confirm normal TLS trust and hostname verification for the original service
   name. Repair the trust chain, hostname or routing configuration when it
   fails. Do not disable certificate validation or weaken a private prefix to
   make an unrelated destination pass.

For a denied request, inspect the configured host/port and the resolver's
complete answer set through your normal trusted network tooling. One forbidden
answer denies the set. Correct the endpoint or intended private range, then
verify a fresh synthetic operation; a transport failure is not permission to
replay an operation that may already have reached a tool. Existing cancellation,
response bounds and no-replay rules still apply.

The profile has a 30-second HTTP operation limit and a 10-second total
resolution/connect budget, shortened by earlier cancellation/deadline. A
resolver stall is part of that budget. Admin's **Configured** label describes
reported intent, not a live probe; **Not reported** leaves the metadata unknown.
The profile does not extend to global Vault KV/lease clients, worker/provider
networking or an app-owned executor. Keep their existing independent controls.

<a id="policy-overlay-synchronization"></a>

<a id="policy-overlay-synchronization-unreleased"></a>

## Policy overlay synchronization (v0.11.0)

The grant and mandatory-HITL correction requires a matching source build;
released v0.10.0 has the earlier separate-read synchronization path. Upgrade
every HTTP replica that serves governed traffic. This changes policy loading,
not the database schema, Runner Protocol or the app-owned execution boundary.
Qualification for this patch is tracked in the
[implementation record](internal/policy-overlay-synchronization.md).

Enabled SQL policy now requires an initial coherent snapshot before engine
construction. If loading fails or returns no snapshot, startup fails. Restore
SQL read access rather than remove the policy section to make the process start.
A custom Go store exposing legacy grant/HITL lists must implement
`state.PolicyOverlayStore.LoadPolicyOverlaySnapshot`; advertising only separate
lists is refused. Config-only stores exposing neither SQL overlay surface keep
their existing path.

Each enabled SQL policy loads the two overlay collections as one consistent
snapshot and installs them together. An acknowledged change marker identifies
applied rows, not merely rows that were observed during a prior read. Polling
runs every 15 seconds. A successful poll after a transient load failure must
retry unchanged rows. This is eventual convergence after successful loading and
application, not a maximum 15-second delay or simultaneous revocation.

If a saved change does not appear active:

1. Read the exact grant/rule back through Admin and confirm the intended tenant,
   agent, connector and tools. A successful read proves persistence, not active
   enforcement on another replica.
2. Inspect `X-Runkite-Policy-Reload` on the successful Admin mutation:
   `applied` records a local snapshot application, `pending` reports a failed
   local refresh, and `disabled` means no enabled engine was refreshed. The
   normal successful HTTP status confirms the SQL mutation, not fleet rollout.
   The Grants and Mandatory HITL pages surface pending/disabled warnings after
   saves and deletes. An older server without the header leaves local status
   unconfirmed in the UI rather than implying enforcement.
   Inspect policy synchronization logs on every serving replica. A pending
   refresh does not undo the committed row; inspect it before repeating a create.
3. Restore SQL read access. A polling error keeps the last successfully applied
   snapshot active; a newly committed deny or mandatory review may still be
   absent from that replica until a successful application.
4. Use a synthetic connector request on each serving replica to verify the
   expected deny or pending result. Restore ordinary load-balanced traffic only
   after the policy behavior needed for the rollout is observed. A healthy
   process or an Admin row is insufficient evidence.

Pause sensitive callers or remove stale replicas from traffic when a restriction
must take effect before the next successful poll. This patch adds no per-request
freshness gate or fleet status page. File predicates and other deployment
configuration still require their documented restart procedure. Separate Admin
mutations remain separate committed states; do not assume a grant and rule
edited in two requests publish atomically. FinOps has a separate overlay poller.

<a id="mcp-and-operator-flow-upgrade-planned-v090"></a>

## MCP and operator flow upgrade (v0.9.0)

Availability: v0.9.0. These changes add no SQL migration, Runner Protocol message
or new credential role. An upgrade from an older release still needs its existing
schema, identity and TLS procedures below; this section does not waive them.

1. Deploy the qualified control-plane build, including its rebuilt embedded
   Admin bundle. Keep the normal matching-artifact deployment profile. Upgrade
   every replica that can serve `/mcp` before enabling stable-ID retries in a
   caller. An older server may ignore the new argument and dispatch another run.
2. Retain the existing sticky routing for session-based `/mcp`, or use one
   MCP-serving replica. Retry protection does not create a shared session store
   or remove the need to reconnect when a process loses its MCP session.
3. Confirm that the actual server's `tools/list` schema advertises `run_id`.
   Have the application persist an operation ID before its first call, then
   reuse it with the same agent, input and any explicit thread. Set run retention
   long enough for the required retry window; deleting the run removes this
   protection. Use an isolated synthetic operation to check replayed success,
   concurrent matching requests and rejected conflicting input.
4. Treat a client delivery failure as an unknown delivery result, not proof that
   the worker stopped. Retry the same retained operation or inspect it through
   REST/Admin before considering new work. Known pre-dispatch failures trigger
   bounded, tenant-preserving cleanup of the owned run/claim. If the state store
   was unavailable, verify the durable run and thread state before proceeding.
   A retained terminal error does not authorize redispatch with the same ID.
   Queue-write acknowledgement loss and
   uncertain external effects still require investigation and downstream
   idempotency. Run insertion and enqueue are not an atomic cross-store commit.
5. In Admin, open a managed connector action and follow **Open approval record**.
   It must reach the exact stored approval ID; **Browse this run's approvals**
   remains the broader list. A missing approval is not recreated by navigation.
   Tenant Review must stay inside its own route/API namespace. Check successful
   run text previews alongside **Output (raw JSON)** and confirm that incoming
   events scroll only the log viewport. Previews do not change stored output,
   infer a business effect or reinterpret tool/reasoning output as an answer.

For an app-owned evaluation, follow the
[scripted AI SDK walkthrough](../examples/governance_ai_sdk/DEMO.md) on an
isolated SQL plane. Only the model is scripted. The real decision API, separate
app/reviewer/operator credentials, exact proposal storage and app continuation
remain in use. Installing this example creates no managed Thread/Run and adds
no run kill switch, spend cap or automatic approval resume. Already-approved
app actions require an app-enforced execution deadline and idempotency; polling
does not consume approval or recheck current tool grants.

If reverting this candidate to v0.8.0, stop callers relying on the MCP `run_id`
argument before sending them to the older endpoint. Keep retained runs available
and use the existing REST read/wait interfaces for investigation. There is no
new schema to downgrade for this increment. Do not roll back earlier identity
or approval migrations by editing tables or migration stamps. See the
[MCP contract](mcp-server.md#stable-operation-ids-unreleased-planned-v090) and
[release verification](releasing.md#v090-candidate-unreleased).

<a id="enqueue-acknowledgement-failures-unreleased"></a>

## Enqueue acknowledgement failures (v0.10.0)

A delivery error can follow queue acceptance. Before creating replacement work,
inspect the original run through REST or Admin and preserve its exact tenant and
run identity. An error response alone does not prove that a model or tool stopped.

The source rollback path now commits `enqueue failed` only when that original
run is still pending and no worker attempt has started. If worker admission
already won, its thread remains busy until ordinary completion, cancellation or
reclaim settles it. A committed terminal result or a replacement row is never
rewritten by delayed enqueue cleanup. A store failure retains the claim for
reconciliation, and a custom store without immutable row proof fails closed.

For an admitted attempt, use normal cancel/reclaim procedures rather than
manually setting its thread to idle. For a definite pre-dispatch rejection,
conditional completion releases the thread and finalizes bookkeeping once.
The caller still receives the original delivery error. Database insertion and
queue publication remain separate; automatic retries with a fresh run ID and
uncertain external effects still need caller reconciliation and downstream
idempotency. This correction adds no migration, protocol field or new setting.
Upgrade every HTTP and cron-serving replica to obtain the protection on each
enqueue path. Custom Go stores must enforce `FailUnstarted` and
`ExpectedIncarnationID` inside the completion transaction and pass the shared
conformance suite; these conditions are required. See the [transaction and regression notes](internal/atomic-results-and-identities.md#enqueue-acknowledgement-is-not-execution-proof-unreleased).

Cron now retains an occurrence's fire claim and advances its local anchor when
the original run was admitted, completed or remains uncertain. It releases the
claim for automatic retry only after a proven precreation failure or this
call's successful atomic never-started rollback. An ambiguous run insertion,
missing original identity, cleanup/store error or finalization error retains
the claim. A previously applied rollback replay is not new retry proof.

Use the retained-fire warning's exact tenant, schedule, fire time and original
run ID to reconcile an uncertain outcome. Do not infer its identity from the
latest run on the schedule thread, or delete its fire claim to force a retry.
An explicit replacement operation still needs downstream idempotency. Upgrade
all cron-serving replicas before relying on this correction; older schedulers
can release a claim after acknowledgement loss. No fire-to-run receipt table,
automatic replay of uncertain work or cross-system transaction is added. See
the [cron retry contract](internal/cron-run-visibility.md#acknowledgement-loss-and-fire-claims-unreleased).

<a id="static-graph-schema-publication-recovery-unreleased"></a>

## Static graph schema publication recovery (v0.10.0)

v0.10.0 adds automatic recovery for the default-tenant static Python
LangGraph reports already produced at startup. A plane registration can reset
stored schemas to bootstrap stubs; a matching newer worker retains its captured
schema bytes and runs bounded recovery independently of job polling. There is
no DDL or Runner Protocol migration. Upgrade the plane and Python worker
together; older planes return 404 and custom stores without the optional atomic
extension return 501. Recovery never falls back to a replacement PUT.

Inspect `GET /agents/{agentID}/schemas` or the existing Admin Agent Detail
schema view. Allow recovery rounds while checking fixed diagnostics and HTTP
status, not a live-worker capability label. Recovery changes only an existing
row with four exact object stubs. A partial/useful report stays intact, so
reconcile competing worker versions explicitly. The original startup PUT keeps
its replacement behavior. Restart the worker when deploying changed graph code;
recovery does not re-introspect a live process or attest its code version.

The recovery interval is 60 seconds, with bounded requests/rounds and cache
limits; it is not a per-agent delivery SLA. Factories, TypeScript, other Python
adapters and named-tenant introspection gain no new support. A 403 can indicate
configured-kind, credential or pool-scope mismatch. Check registration and plane
version for 404; restore HTTP/TLS reachability for request failures. No run or
tool retry is needed to republish a schema. Reconnect stateful MCP clients after
an update because their tool catalog remains a snapshot with unknown freshness.

Schema definitions can contain sensitive defaults, examples and descriptions.
Share only redacted diagnostics, not schema dumps, credentials or upstream error
bodies. See the [exact algorithm and recovery procedure](internal/schema-publication-recovery.md).

<a id="cron-tenant-thread-routing-unreleased"></a>

## Cron tenant thread routing (v0.10.0)

The source dispatch path and Admin history share tenant-aware thread selection.
Default schedules keep `cron:<name>`. A named tenant prefers its canonical
`cron-tenant:v1:<digest>` thread, otherwise reuses its own existing legacy thread,
otherwise selects canonical. An unreadable store does not trigger a fallback.
Existing thread IDs and checkpoint keys are never renamed or imported.

1. Stop every cron writer before deploying or rolling back this change. Include
   external callers of `DispatchScheduledRun`. Mixed versions can split a new
   named schedule's conversation because older schedulers always use legacy IDs.
2. Back up schedule definitions and retained thread/checkpoint data. Inspect
   existing legacy history before removing a thread or choosing fresh context.
   Preserve exact tenant bytes; do not trim or normalize the identifiers.
3. Upgrade all cron-serving processes together. Open Admin Cron with
   `include_history=true` and follow its resolved thread link. An owned legacy
   conversation stays on its original thread unless canonical already exists.
   If both exist, inspect both: canonical wins and no state is merged.
4. Use an isolated synthetic schedule to verify dispatch and retained history
   for the intended tenant. A foreign existing ID, store failure or busy thread
   must remain an error or overlap, never permission to switch conversations.
   Named LangGraph tenants still need proxy checkpoints. This adds no native
   checkpoint migration or provider-side idempotency.

Configuration files still bootstrap default-tenant schedules with names unique
across discovered files. Tenant-scoped store callers can use the new routing
for named schedules. There is no new schema migration: pre-tenancy databases
that retain a global schedule-name primary key need separate schema assessment
before claiming same-name schedule support. Do not edit migration stamps to
remove that constraint. See the [selection and continuity contract](internal/cron-run-visibility.md#named-tenant-thread-routing-unreleased).

<a id="cron-calendar-preview-unreleased"></a>

## Cron calendar preview (v0.10.0)

Admin Cron can request `include_preview=true` independently of retained history.
The preview-only API adds no thread/run/claim reads. A single UTC computation
instant is shared across its schedule rows. Use a matching server and rebuilt
Admin bundle, then inspect **Next boundary (projection)**, status and effective
timezone before relying on a definition. This adds no migration or scheduling
service. Existing definition-only and history-only callers keep their shape and
read cost; `/internal/cron` stays definition-only.

Treat `next_fire_at` as a projection strictly after `computed_at`, not a reserved
dispatch. Correct invalid expressions and investigate timezone fallback;
expression-level `TZ=`/`CRON_TZ=` can override the configured zone. `@every`
reports `relative_interval_unavailable` rather than guessing its anchor.
Disabled/no-future states supply no next execution promise. DST transitions
follow the pinned backend parser, not the browser's timezone interpretation.
For `@every`, a not-due poll retains the previous anchor, and a handled fire
advances to its fire timestamp rather than poll time. Success, a lost equal-fire
claim and a skipped busy-thread overlap preserve that phase; retryable errors
retain the old anchor. This keeps a common starting phase aligned across
different poll times, but cannot align staggered fresh anchors. Shared claims
coordinate equal timestamps only, so one fire per relative interval across all
replicas is not promised. Prefer calendar expressions such as `*/5 * * * *`
with the same explicit timezone for an HA shared cadence. Malformed-prefix and
zero/non-advancing-next guards are separate liveness fixes, not dispatch proof.

Refresh using the existing list flow when the computation timestamp is stale.
If a projected boundary passes without a run, inspect scheduler logs, actual
retained runs, claims, overlap, admission and workers. A claim can precede a
failed dispatch, and a retained row can have come from another caller on the
same thread. Neither projection is a skip ledger or exactly-once proof. See
the [preview engineering note](internal/cron-next-fire-preview.md) and
[public guide](../site/support/cron.html#next-fire-preview).

<a id="tools-only-connector-rollout-unreleased"></a>

## Tools-only connector rollout (v0.10.0)

For callers that require only tools, the new optional `mcp.tools_only: true`
restricts inbound connector MCP methods. It works with both existing transports
and adds no DDL. Keep the existing auth, tool filters, grants and approval policy.
See the [configuration and exact scope](connectors.md#tools-only-mcp-profile-unreleased).

1. Inventory non-tool method use before opting in. Resources, prompts,
   completions, logging, tasks and cross-request cancellation are not exposed by
   the tools-only profile. Tool return values can still contain arbitrary data
   and resource links; they are not inspected or redacted.
2. Upgrade every HTTP replica first with the setting still false. Older binaries
   may ignore the boolean and retain the wider surface; older target validators
   cannot recognize the new v4 descriptor. Avoid mixed-version enforcement.
3. Pause affected callers and drain/reconcile in-flight work. Apply the same
   configuration on every replica and restart using the deployment's normal
   procedure. Inspect `mcp_tools_only` and Admin's **Tools only** badge on each
   replica, then run synthetic allowed/blocked method and initialize checks.
4. Inspect outstanding managed approvals. The changed profile changes the target
   fingerprint to `target-v4-`; obtain fresh review for the changed operation
   when required. Existing tokens are not revision-bound, so their continued
   validity is not profile attestation. New proxy requests enforce the configured
   profile, while already admitted requests retain their snapshot.
5. Resume callers after checking the configured surface. A local unsupported
   request is JSON-RPC `-32601` with HTTP 200, or an empty HTTP 202 for a
   notification. Do not confuse that with tool denial or uncertain execution.
   Reverting the flag restores the default target contract, not permanent
   revocation of prior approvals. Review retained authority before rollback.

The profile's method gate runs before that proxy operation's breaker,
credential resolution and upstream discovery, but a previous `GetSession` may
already have acquired credentials. JSON and SDK-negotiated initialization have
different parsing boundaries; no new raw-SSE validator or outbound SDK gate is
added. Follow the [engineering contract](internal/tools-only-connectors.md)
for capability narrowing, evidence and explicit limits.

<a id="identity-and-distribution-candidate"></a>

## Identity and distribution upgrade (v0.8.0)

**v0.8.0:** the following steps deploy the
[eight-RFE milestone](internal/identity-and-distribution-plan.md). These additions
are not in v0.7.0 artifacts. Keep matching plane and runner versions or builds
from one reviewed source revision. Read the [executed qualification and remaining gates](internal/identity-distribution-qualification.md).

1. Verify a backup and drain runners and all SQL writers. Apply `runkite db
   upgrade` with the v0.8.0 binary. Usage snapshots add Postgres/SQLite
   migration 22 or MySQL migration 23. Replace every writer before traffic;
   mixed old/new writers are unsupported.
2. Before upgrading certificate-configured runners, enable HTTPS on their
   HTTP checkpoint, status and connector paths. This guard applies with the new
   identity profile off too. See [HTTP TLS compatibility](#runner-http-tls-compatibility).
3. Enable strict workload ownership only after replacing every HTTP/gRPC
   replica and runner. Use SQL state, Redis/inprocess queues, verified direct
   mTLS and the complete operator URI allowlist. NATS, Kafka and Mongo are
   refused for this profile. The shared HTTP listener also requires trusted
   certificates for direct Admin/API clients. Follow [identity deployment,
   rotation and retirement](auth.md).
4. For constrained delegation, require both `strict_identity: true` and
   `forward_token: true` at JWT admission plus the registered connector exchange
   contract. Obtain fresh admission for legacy sessions/runs that only hold
   extra token fields. See [delegation and correlation](internal/delegation-and-audit-correlation.md).
5. Retain unresolved credential cleanup handles, historical decryption keys
   and provider bindings. Exercise cancellation and report acknowledgement on
   the intended runtime. Unknown or partial [isolated usage](internal/isolated-usage.md)
   is not free usage or a provider-verified bill.

## Connector target revision upgrade

**v0.7.0:** managed MCP approvals now require a
configured target revision, with action capture on or off. This adds
Postgres/SQLite schema 18 or MySQL schema 19, after the evidence migrations
below. Published v0.6.1 binaries do not enforce this contract.

Treat this as a maintenance-window upgrade:

1. Inventory pending, approved and uncertain connector operations. Establish
   whether an external write occurred before considering a retry. An old
   approval is not execution evidence.
2. Drain incoming traffic and dispatch. Finish or explicitly investigate active
   protected calls, then stop every control-plane replica and other database
   writer. Cron, background jobs and older binaries must not continue writing.
3. Take a verified backup and confirm its restore procedure. Retain the matching
   nonsecret connector configuration. Keep credentials in their existing secret
   system rather than copying them into an upgrade artifact.
4. Check all MCP URLs, OAuth issuer/token URLs and other descriptor fields for
   embedded credentials. Use final HTTP(S) URLs, separate auth fields or
   `secret_ref`, consistent target configuration, and an optional nonsecret
   `mcp.revision` label when coordinating a remote contract change.
5. With all writers stopped, run `runkite db upgrade` using the reviewed new
   binary and the deployment's configured database environment. Apply every
   pending migration; the earlier MySQL identity and evidence requirements still
   apply. If upgrade fails, keep writers stopped while repairing and retrying.
6. Replace every replica with the same new build before restoring traffic.
   Confirm readiness and the intended target descriptor on every replica.
   Do not use a mixed-version rollout or send traffic to an older binary against
   this schema. Current source rejects a newer-than-supported schema, but that
   check cannot protect already-released older binaries.
7. Qualify a synthetic MCP operation: hold it, inspect its target revision,
   approve it, and verify one matching dispatch. Change the fixture target or
   manual label and verify that the old approval cannot authorize it. Repeat
   with action capture off if that is the production setting.
8. Resume traffic after these checks. Historical managed rows with an empty
   target revision remain history and require fresh submission/review. Do not
   fill their revision from today's configuration. Standalone expiring decision
   approvals are unchanged.

Admin or Review returns `409` when an old managed row has no current target
binding, or its connector target changed or is unavailable. Check the current
configuration on the serving replica. If policy still requires approval, issue a
new request on the valid active run/generation and obtain fresh review. Preserve
old rows for investigation. Never replay an uncertain external write simply to
clear a stale approval.

`db downgrade` refuses this security migration. Rollback requires a reviewed
pre-upgrade backup, stopped writers and matching binaries/configuration. Reconcile
any external effects and post-backup records before restoring traffic. Dropping
the column or editing migration stamps discards the authority boundary.

Custom Go pending stores must accept `targetRevision` after `argsDigest` in
`ConsumeApprovedAction` and, where implemented, `FindOpenPendingAction` before
its `embedded` argument. Managed `PendingAction` creation requires a valid
`TargetRevision`; new recorded actions require a valid target pointer too.
Obtain it from the trusted registry snapshot. Do not accept a caller's claimed
revision or silently fall back to the old tuple. Standalone expiring rows leave
it empty. HTTP clients and the public Runner Protocol need no new parameter.

See [connector configuration](connectors.md#target-bound-managed-approvals-unreleased)
and the [engineering rationale](internal/target-bound-approvals.md).

<a id="operation-investigation-unreleased"></a>

## Operation investigation (v0.11.0)

Source builds under [RFE #138](https://github.com/getrunkite/runkite/issues/138)
add a read-only **Investigate operation** link to approval and connector-action
detail in Admin and tenant Review. Bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md). There is no new
execution, resume or recovery mutation.

1. Select the exact anchor and tenant. Admin requires verified explicit Admin
   authority plus the tenant selection; Review stays in its verified tenant.
2. Check source availability, caps and the nontransactional observation first.
   A failed secondary source is not proof of an absent attempt. The candidate
   scan is 100 plus one lookahead and only 20 matching attempts are retained.
3. Compare the approval separately from the attempts. An approved row does not
   mean invoked; a historical `approval_required` attempt need not reflect its
   approval's later state. Response observed can include tool/RPC errors.
4. Check exact original-run availability before interpreting run/recovery data.
   A reused public RunID cannot supply the replacement's state. App correlation
   IDs never supply managed run observations.
5. Follow the advisory app, managed-caller or operator next-step ownership through
   the existing workflow. For uncertain effects, inspect target-side evidence
   and idempotency before any intentional retry. Refresh never executes.

`recorded_bindings_match` is not current authority, and tool schema is
`not_checked`. The GETs perform no tool discovery, provider/PDP checks or writes.
Both projections exclude arguments, reason, requester identity, conversations
and global leases. Store sensitive incident references according to your own
access policy. See the [support walkthrough](../site/support/operation-investigation.html)
and [decision record](internal/operation-investigation.md).

## Connector action evidence upgrade

**Available since v0.7.0:** use matching released control-plane artifacts;
v0.10.0 includes `policy.action_evidence`. When moving to v0.10.0, follow the
[coordinated upgrade](#assignment-identity-upgrade) as well as this capture
procedure. Take a verified backup and
stop control-plane writers before `runkite db upgrade`. This adds Postgres/SQLite
schema 17 and MySQL schema 18, including action history and immutable run
incarnations. The later [target-binding upgrade](#connector-target-revision-upgrade)
also applies to current source. On MySQL, upgrade also includes the earlier
identity-collation requirements below. Existing rows are not reconstructed into tool histories.

Managed connector approvals now carry the original stored run's immutable
incarnation, even when action capture is off. Historical managed approvals
without this binding remain audit records but cannot be approved or consumed.
Resubmit the operation with its exact arguments and obtain fresh review; do not
backfill authority onto old rows. Deleting and recreating the same run ID and
generation does not transfer an existing approval to the replacement run.
Standalone decision approvals remain in their separate, expiring namespace and
do not require a managed run.

The SQLite upgrade also normalizes retained checkpoint timestamps to fixed-width
UTC text without changing their instants or payloads. This repairs latest/history
ordering for whole-second or trimmed fractional timestamps. Normalization uses
bounded pages in one transaction; invalid historical timestamps stop the upgrade
for explicit repair instead of assigning a new time or dropping history. Allow
time for this scan and keep writers stopped until the upgrade succeeds.

Leave capture off during upgrade. Deploy matching binaries and set both
`policy.audit_required: true` and `policy.action_evidence: true` consistently on
every serving replica before relying on write-before-dispatch evidence. An old
or flag-off replica still uses the prior path. Verify SQL availability, a safe
fixture tool response in Admin Connector actions, approval behavior and a denied
request with no protected side effect before production traffic.

Before dispatch, evidence failure blocks the tool. A confirmed SQL rollback leaves
its approval unconsumed; a lost commit acknowledgement can leave a committed
intent and consumed approval even when this handler refuses to send. Investigate
the action and approval records rather than assuming rollback. After intent,
502/503 or disconnect can mean the tool executed.
Investigate using the action ID and target's own records before retrying. The
30-second reconciler only marks expired intent unknown; it never replays tools.
A late observation can remain attached to the original attempt after reclaim.

Turning new capture off does not remove history or stop reconciliation of retained
intents. Run pruning also retains it. `retention.connector_actions_max_age` is
optional and off by default; it prunes only old blocked, not-dispatched and
response-observed records. Pending and unknown history remains, so plan capacity
and backup/archive procedures. Do not downgrade/drop evidence tables to silence
an unresolved operation. Preserve a verified backup and explicitly review any
pending/uncertain effects before rollback. See the
[manual](../site/support/connector-actions.html) and
[engineering rationale](internal/connector-action-evidence.md).

Completion checkpoints now use bounded opaque IDs on SQL and Mongo. Existing
IDs remain valid; callers must use returned IDs rather than construct one from a
run ID. New SQL completion history follows its locked parent by at least one
microsecond; Mongo uses one millisecond. History timestamps can lead wall time
when a parent was future-dated. Upgrade does not reconstruct old commit order or
change historical payloads. Before resuming sensitive retained conversations,
compare the selected checkpoint with current thread state and repair any known
mismatch explicitly.

<a id="assignment-identity-upgrade"></a>

<a id="assignment-identity-upgrade-unreleased"></a>

## Assignment identity upgrade (v0.10.0)

v0.10.0 requires assignment identity protocol 1 across every plane and
runner. This is a coordinated upgrade, not a mixed-version rolling compatibility
promise. Deploy matching v0.10.0 images, wheels and npm packages. Older released
artifacts retain their earlier contract and cannot be mixed into this upgrade.

1. Stop new submissions and schedule dispatch, then drain workers and queued or
   inflight assignments under the existing cancellation/reconciliation procedure.
   Preserve database, queue and receipt backups. Missing original identity on an
   old queued assignment is rejected before input delivery; do not populate it
   from a row that may have been recreated.
2. Keep every writer stopped and verify a restorable database, queue and receipt
   backup. Run `runkite db upgrade` using the matching new plane binary. SQL
   migration 23 on Postgres/SQLite or 24 on MySQL adds original-record binding to
   `usage_events` and `usage_holds`, and makes usage-event uniqueness
   `(run_id, run_incarnation_id, source)`. Startup also migrates. Allow for SQLite's
   usage-table rebuild and MySQL's implicit-commit DDL; do not begin a rolling
   old/new deployment. If upgrade fails, keep writers stopped, inspect the failure
   and complete the upgrade before opening traffic. Downgrade is refused; restore
   a reviewed backup and reconcile usage instead.
3. Deploy matching plane and runner builds together. Custom workers must advertise
   `assignment_identity_version: 1` on `GetJob` and `WatchCancels`, preserve the
   assignment's exact `run_incarnation_id`, and echo it on bound HTTP and gRPC
   lifecycle messages. HTTP uses `X-Runkite-Run-Incarnation` plus run ID and
   generation. Missing, duplicate or mismatched proof fails closed. There is no
   compatibility switch to borrow the current assignment's identity.
   Custom stores must implement the original-record accounting and hold
   capabilities used by their deployment (`state.RunUsageEventStore` and
   `state.RunUsageHoldStore`), plus `state.RunTerminalHookStore` for terminal
   hooks. Validation and mutation must share the original run-row fence. A
   separate current-record read followed by a public-ID-only write is unsafe.
4. Preserve retained native state. A same-public-ID legacy receipt without its
   original record identity is ambiguous and cannot establish replay for the
   replacement. Reconcile it, or use a fresh run ID for intentional new work.
   Do not rewrite or discard receipts to bypass that refusal. Reclaim of the
   same record keeps its identity while generation advances.
5. Inspect finalization failures for legacy unbound accounting or a bare run-ID
   terminal-hook claim. The migration preserves those historical rows with no
   inferred owner; it does not bind them using a current row, timestamp or run ID.
   New same-ID finalization fails closed instead of overwriting old accounting,
   silently inserting another charge or borrowing an old hook claim. Reconcile
   the original operation, estimated charges, remaining reservations and any
   delivered webhook against retained evidence before an explicit repair. Use
   fresh operation IDs for intentional new work. Do not bulk delete rows, fill
   identity columns from current runs or replay an uncertain external effect to
   bypass a collision. A durably terminal run can still have unconfirmed
   accounting or hook finalization; investigate that condition before treating
   the operation as settled.
6. Prefer the supported Postgres/Redis profile. Kafka now refuses startup unless
   `RUNKITE_KAFKA_ALLOW_NONATOMIC_FENCES=true` explicitly accepts Compatible mode.
   Its materialized-view checks and state-topic appends are not cross-replica
   atomic queue CAS, even with Redis. Redis supplies separate event/cancel and
   reclaim-leader functions. Test this opt-in separately from strict profiles.

The run identity itself reuses SQL's `incarnation_id`; the accounting migration
above extends its atomic finalization boundary. Terminal-hook claims use an
original-record key, and legacy bare claims are never adopted. Mongo uses its
existing nonzero ObjectID privately, with record-bound terminal-hook claims in its
existing transaction path. Mongo public Run JSON and SQL-only public
references, governance and durable usage remain unchanged. Non-ObjectID imported
Mongo records fail closed for explicit repair. Event and cancel channels are
record-scoped; transient pre-upgrade replay is not automatically imported into
the new namespace. Blob ETags remain an independent optimistic lock. See the
[engineering contract](internal/assignment-identity.md).

## Tenant review upgrade

The Review permissions/session slice adds no SQL migration by itself. The
v0.7.0 also includes the
[target-binding migration](#connector-target-revision-upgrade); apply the complete
maintenance-window procedure before issuing reviewer credentials.
Deploy matching new binaries to every serving replica before issuing
`governance:read` / `governance:approve` grants. Old JWT permission filtering does
not understand these strings. Do not rely on mixed-version/default-open behavior
for reviewer isolation. Use `strict_permissions: true` and explicit primary
identity/tenant mapping, then grant the minimum role required. Keep a working
global Admin credential for bootstrap and lockout recovery.

Review uses its own `runkite_review_session` cookie and `rk:review:sess:` Redis
namespace. Admin sessions and keys retain their existing behavior. Review role
snapshots expire absolutely after at most 15 minutes regardless of activity;
IdP grant changes do not instantly revoke an existing cookie. Logout confirms
store deletion or reports an unconfirmed failure. Independent Admin and Review
sessions have independent logout. A custom session store must implement the
optional isolated Review-session creation capability; unsupported stores refuse
Review login rather than reuse Admin authority.

Verify two differently scoped synthetic users before granting operational access:
readers cannot mutate, approvers cannot reach another tenant, and both remain
outside global Admin/conversation routes. No-provider/default-open Review must
remain denied. The [operator guide](../site/support/tenant-review.html) covers
login, fixed expiry, 403/404/409/501 and recovery. The
[engineering note](internal/tenant-scoped-review.md) records scope, session
purpose, SQL predicates and regression rationale.

The replica upgrade is an operator rollout step, not a missing permission
implementation. Configured API-key/JWT/webhook providers already default to
strict permissions unless explicitly overridden, and the Helm example sets it
to true. A new binary cannot teach an older replica the new role vocabulary.

For a disposable local qualification, run `make test-review-ha`. It starts two
real strict-auth control planes sharing its own Postgres/Redis pair, then checks
cross-replica sessions, tenant isolation, approval/dispatch races and process-loss
reconciliation. Use `RUNKITE_TEST_REVIEW_REPETITIONS=3` for bounded repetition.
The target uses synthetic credentials and MCP effects, makes no model-provider
calls, prints its evidence directory and cleans up its own infrastructure.
Use an isolated CI worker or firewall-protected workstation: database mappings
are loopback-only, but the CLI's HTTP/gRPC listeners follow their existing
all-interface binding. This is a finite qualification, not a long cloud soak.

## Hardening upgrade

**MySQL operators:** state schema version 17 changes identity/security columns to
`utf8mb4_0900_bin` (NO PAD). Take a verified backup and stop all writers, including
old control-plane replicas, before running `runkite db upgrade`. Allow time for
ALTER operations; startup also runs migrations, so avoid rolling this upgrade.
The server must support that MySQL 8 collation. Display/search fields retain
their existing rules. That identity-collation migration does not change Postgres,
SQLite or Mongo; the later action-evidence migration is described above.

Preflight rejects aliased foreign-key IDs, mismatched child/parent tenants and
incompatible custom constraints before DDL. Investigate and repair explicitly;
do not disable foreign-key checks. DDL autocommits. If an ALTER fails, keep
writers stopped, fix its cause and rerun upgrade. The migration resumes without
stamping version 17 until constraints are restored. Confirm upgrade success
before reopening traffic. Version 17 downgrade refuses unsafe identity merging;
rollback requires the verified backup. Data overwritten under the old insensitive
collation cannot be reconstructed by this migration. See the
[MySQL engineering rationale](internal/runtime-hardening.md#mysql-identity-comparison-must-preserve-tenant-boundaries).

Upgrade the plane before runners and use canonical API endpoint URLs without
redirects. New helpers renew capabilities only after the plane explicitly returns
`connector_session_invalid`. A new helper against an old unmarked 401 fails safely.

Drain older control-plane replicas before relying on v2 approval binding. Old
argument digests were produced by a lossy parser and are intentionally not reused.
Resubmit pending operations with their exact original arguments and obtain fresh
review. Old pending/approved rows remain audit records; Admin rejects new approval
of them, and app action polling returns `rejected` with `approval_binding_legacy`.
Do not replay an uncertain external write merely because its old approval is no
longer usable. There is no approval migration or repair of historical precision.

Expect HTTP 502 `connector_upstream_unauthorized` when the upstream returns 401.
The tool may have executed; automatic capability renewal is inappropriate. HTTP
503 `admin_session_revoke_failed` means logout is unconfirmed. Restore session
storage and retry; clearing local UI state is not server revocation.

Completion checkpoints now contain merged thread state. Run outputs remain per-run
results, and old checkpoint rows are not rewritten. New exact `.` and `..` resource
IDs are rejected with 400. Custom Go queue/session implementations must adopt the
new generation-bearing `Nack` and error-returning `SessionStore.Delete` signatures.
The public Runner Protocol wire format is unchanged.

See [the engineering record](internal/runtime-hardening.md) for the rationale,
validation boundaries and retained product limitations.

## Follow-up identity and completion upgrade

New cache hits do not bill the original result's usage again. Historical usage
ledger rows are retained; audit earlier cache-hit accounting before correcting
estimated spend. No vendor invoice or historical refund is changed automatically.

Upgrade the plane before runners that use `X-Runkite-Run-Id-B64` or
`X-Runkite-Tenant-Id-B64` for exact Unicode/legacy identities. Safe printable ASCII
uses the existing headers. Do not strip identities in a proxy. Tenant allowlists
match exact identities; configuration-list whitespace is not part of a tenant ID.
New run IDs with controls or outer whitespace return 400. Existing stored IDs are
not renamed, and encoded bindings preserve their exact value.

**Review direct Postgres LangGraph before rollout: every named tenant must use
HTTP proxy checkpoints.** The runner refuses non-default tenants before factory,
state access or execution. A delimiter-safe new named identity can still alias
an old default-tenant native row, and there is no ownership attestation to prove
that row belongs to it. Default direct thread IDs without `:` keep their existing
history; default colon thread IDs remain refused.

Fresh shared memory retains the delimiter guard: default thread IDs containing
`:`, named tenant IDs containing `:`, and tenant IDs with outer whitespace or
ASCII controls fail before factory/state access. **Default cron threads are
`cron:<name>` and need HTTP proxy mode too.** Unset runner `POSTGRES_DSN` and set
`RUNKITE_HTTP_URL`. Proxy supports all tenants, but switching modes imports no
history. Inspect and explicitly resolve prior native history before continuing;
a blank proxy transcript is not a successful migration. No owner marker,
automatic import or silent blank/memory fallback is provided. Managed AI SDK,
Microsoft, OpenAI Agents, Pydantic AI and Google ADK already use opaque HTTP
state and are unaffected by this direct LangGraph restriction.

Cached results now use atomic admission/completion on built-in stores. A failed
write returns an error instead of exposing partial success. Cache replay does not
bill original tokens again, create a usage hold or refresh source TTL; newly
created runs still count toward daily run quotas. Custom Go stores without the
optional `state.CachedRunCreator` use ordinary dispatch on a cache lookup.

**Compatible NATS operators:** run IDs must use nonempty ASCII letters/digits,
`-`, `_`, `/`, `=` or single internal dots, without leading/trailing dots or
empty dot segments. Wildcards, whitespace, colons and Unicode are rejected by
queue, stream and cancel operations. Run creation rejects unsupported IDs with
400 before thread/run/cache mutation. Valid keys/subjects are unchanged; there is
no namespace migration. Legacy unsupported metadata may remain readable, but its
stream/cancel operations fail closed. An unsupported queued assignment is retained
with a delayed negative acknowledgement and explicit error. Inspect the stored
run and any external effects before repairing or resubmitting it; do not assume
it completed or delete work merely to silence the error. These transport limits
do not apply to the Supported Postgres/Redis pair.

NATS runner kinds must also have distinct derived durable names. A dot becomes
an underscore, so `a.b` and `a_b` both request `jobs-a_b`. The plane now refuses a
conflicting consumer filter rather than retargeting an existing fleet. Inspect
its configuration and pending work, then rename the conflicting kind consistently
in agent config, token/tenant environment and runner flags. Do not delete or
retarget the durable without reconciling queued work. Existing names and identical
same-kind replica configuration are unchanged; consumer/history migration is not
automatic. The bridge independently rejects an actual dequeued assignment for a
different authenticated kind before attempt advancement and returns its lease.

In local in-process mode, a full ready buffer or cancelled return/reclaim call
now reports an error while retaining the lease and original generation. Once
capacity is available, normal retry/reclaim can recover it; partial reclaim counts
include only successful ready handoffs. This is not process-restart durability
or an HA upgrade. Use the Supported Postgres/Redis profile for that deployment.

Parent ownership is checked inside child-write transactions, and Mongo thread
removal cascades atomically within the deleted tenant. These changes need no
schema migration and do not repair historical malformed links. The separate
MySQL version 17 maintenance instructions above still apply when upgrading from
an older schema. See [the follow-up design record](internal/atomic-results-and-identities.md).

## Retained recovery work

Redis reclaim now keeps caller-selected run IDs separate from poison metadata
and retains the original lease and generation if a ready-list write fails. The
structured result exists only between the Lua call and Go parser; no Redis key
format or stored-record migration is needed. If logs report an incorrectly typed
queue key, inspect and reconcile that key's contents before repair. Do not delete
an in-flight lease merely to clear a reclaim error.

Finish upgrading all control-plane replicas before relying on literal poison-ID
handling. Old colon parsing could select a different prefix ID and generation,
including another tenant's run. If custom colon IDs were used, review affected
historical runs and dead-letter records explicitly. This patch does not rewrite
prior outcomes or reconstruct lost history.

A cancel request can fail after its interruption committed if usage, hold,
broker or hook finalization is unavailable. Read the durable run before treating
the request as ineffective. The plane keeps its lease so normal reclaim can
retry finalization after the backend recovers, and attempts a runner notification.
This does not undo an external side effect or guarantee immediate cooperative
stop. See [the recovery design record](internal/ha-recovery-validation.md#keep-retry-identity-and-leases-intact-on-failures).

The opt-in `run_timeout` sweep now commits timeout and thread release atomically
through the existing completion transaction. It retains prior conversation state,
records only available matching-attempt usage and releases a busy thread as
`idle` when no other run is active.
Finalization failures keep their lease for recovery; a timeout error in logs can
therefore coexist with an already stored `timeout` result. Restore the affected
backend and verify the durable result, usage hold and thread state. Do not start
another external operation merely to clear a bookkeeping error. Historical busy
threads or old timeout outcomes are not rewritten automatically.

## 1. Supported install

**What “Supported” means:** multi-replica control plane + at least one runner, durable Postgres, Redis for shared queue/broker/cancel, runner tokens + client `auth`. Compose soak (`make smoke-multi` / `make soak-multi`) is the correctness proof. Helm/kind packages the same shape; cluster installs stay **Compatible** until a named cloud soak exists.

### Compose (fastest real multi-CP)

```bash
cp .env.example .env   # set required secrets (see file comments)
docker compose -f docker-compose.multi.yml up -d --build
curl -sf http://localhost:2026/readyz
```

The bundled multi-plane runners now use HTTP proxy checkpoints, with runner
`POSTGRES_DSN` empty and `RUNKITE_HTTP_URL` set. The plane still persists to
Postgres. This lets default cron threads (`cron:<name>`) satisfy the native
checkpoint identity guard. Proxy mode does not import existing native history;
resolve that history before changing an existing deployment.

`make smoke-multi` checks readiness and a successful run. The load harness and
its 30-minute announce criteria are separate from the v0.6.0 bounded
[recovery harness](../bench/soak/WRITEUP.md#bounded-recovery-checks).
Run the recovery harness only against an explicitly named disposable local
project. It interrupts runner and plane processes and checks cache completion,
cross-replica cancel, reclaim and retained raw SSE. Read the case report before
claiming recovery passed. The [validation record](internal/ha-recovery-validation.md)
labels the earlier short load rehearsal separately from later scripted
retained-backend outage probes. The probes pause and restore the same containers;
they do not establish a cloud deployment, lost Redis state recovery or universal
SDK outage behavior.

Zero-deps laptop demo (SQLite + in-memory, **not** Supported):

```bash
docker compose -f docker-compose.dev.yml up -d --build
```

Static walkthrough: [Demo guide](https://getrunkite.com/support/try.html).
The [public Admin route](https://getrunkite.com/admin/) currently shows demo
availability rather than a running backend. The Compose instance above serves
its own Admin at `http://localhost:2026/admin/`. See
[website and backend hosting](site-hosting.md) for the public-domain boundary.

### Helm

This v0.12.2 example pins both the control plane and the Python runner to
the `0.12.2` image tag. Update both tags together when upgrading.

Postgres and Redis are **external**. Prefer an existing Secret (keys from the chart README):

```bash
kubectl create secret generic runkite-creds \
  --from-literal=POSTGRES_DSN='postgres://…' \
  --from-literal=REDIS_URL='redis://…' \
  --from-literal=RUNNER_TOKEN_PYTHON_LANGGRAPH='…' \
  --from-literal=RUNNER_TENANTS_PYTHON_LANGGRAPH='default' \
  --from-literal=RUNNER_TOKEN='…' \
  --from-literal=RUNKITE_API_KEY='…'

helm upgrade --install runkite ./deploy/helm/runkite \
  -f deploy/helm/runkite/values.yaml \
  -f deploy/helm/runkite/values-supported.yaml \
  --set-string image.tag=0.12.2 \
  --set-string runner.image.tag=0.12.2 \
  --set secrets.existingSecret=runkite-creds
```

Ops smokes (not a soak): `make kind-helm-all` (K0–K3) or the individual `kind-helm-smoke` / `kind-helm-rotate` / `kind-helm-reclaim` / `kind-helm-net` targets. Results: [k8s-kind-proof.md](k8s-kind-proof.md).

Details: [Deployment](deployment.md) · [Helm README](../deploy/helm/runkite/README.md#supported-profile).

### Health

For a v0.12.0, v0.12.1 or v0.12.2 Compose service, run
`docker compose exec -T runkite /usr/local/bin/runkite healthcheck`
using your plane service name. Exit zero means the local readiness endpoint
answered HTTP 200 within two seconds. A nonzero exit with an HTTP status
means the server answered. Check the plane logs and dependency health.
For no response, check startup and the in-container port first. A missing
`sh` or `wget` indicates a legacy probe or wrapper. Use the
[exec probe](deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
and recreate the service with the matching image. Check a disposable run
separately to verify the runner. Keep logs private.

| Probe | Use |
|-------|-----|
| `/livez` | Process up (liveness) |
| `/readyz` | Dependencies reachable — **LB / readinessProbe** |
| `/health` | Legacy alias; prefer `/readyz` for routing |

`serve` refuses to boot without durable store + shared transport + runner tokens + client auth + `RUNNER_TENANTS_*` for each tokenized kind (use `default` for single-tenant) unless `RUNKITE_ALLOW_INSECURE_SERVE=1`. `runkite dev` stays open for local work.

<a id="per-agent-crash-recovery-unreleased"></a>

## Per-agent crash recovery (v0.11.0)

Before enabling `"crash_recovery": {"invoice": "reconcile"}`, upgrade every
participating control-plane replica and Python/TypeScript runner using matching
builds. Review/drain existing work as appropriate. Existing admitted manifests
keep their recorded policy; a legacy missing field retains `reclaim`. Invalid
configuration values fail loading. Verify the admitted manifest, rather than
assuming a file edit changed an existing run.
File bootstrap covers the default tenant only. Named-tenant policy must be set on
the exact trusted agent row through the deployment's existing provisioning
process. No new HTTP editor/API or automatic cross-tenant propagation is added.
Inspect Admin's tenant-specific agent row and the resulting admitted manifest.

`reclaim` retains the global age/ceiling and native receipt recovery rules below.
`reconcile` first recovers an eligible delivered terminal. If dispatch may already
have executed without such a terminal, no further executable attempt is admitted.
The durable status is `error`, with reserved metadata containing
`mode: "reconcile"`, `disposition: "reconciliation_required"`, `outcome: "unknown"`,
an exact decimal-string `attempt_generation`, `observed_at` and
`reason: "prior_dispatch_may_have_executed"`. This is a recovery disposition,
not evidence that a downstream action failed or succeeded.

1. Inspect the stored run or `/wait`, its frozen manifest, original record and
   attempt evidence. Raw stream fragments are not final authority.
2. Inspect the downstream operation and retained native receipts using that
   system's supported procedures. An adapter-only receipt is deliberately not
   promoted automatically under `reconcile`.
3. Record whether the effect occurred and any repair/compensation needed. Retain
   known usage and the unknown-outcome record for investigation.
4. Create an explicit new run only after deciding another execution is
   appropriate. There is no manual resume/force-retry API in this feature.

Do not delete the old run, erase launch intents or rewrite manifests/receipts to
force execution. Storage/broker/finalization failure must leave work recoverable;
a missing acknowledgement does not prove no effect occurred. Reclaim mode cannot
weaken isolated uncertain-launch refusal. Neither mode supplies exactly-once
effects, immediate process termination or a fleet acknowledgement. See the
[design and qualification boundary](internal/crash-recovery-policy.md).

## 2. Reclaim (crash-loop ceiling)

When a runner dies mid-job, the control plane reclaims the lease and may re-enqueue. Generation fencing already exists on Redis, NATS, and Kafka.

**Staleness (`max_age`):** how long an in-flight job may go without a successful Heartbeat/Renew before reclaim re-enqueues it. Default **6s** — sized for ~2s runner heartbeat cadence and the 2s reclaim ticker. Lower → false reclaims (duplicate LLM work); higher → slower crash recovery.

```json
"reclaim": { "max_age": "6s", "max_retries": 3 }
```

- Absent `max_age` → default `6s`
- Env override: `RUNKITE_RECLAIM_MAX_AGE` (Go duration string, loaded at process start)

**Ceiling (`max_retries`):** when another generation would exceed the ceiling,
the queue retains the current assignment and stops re-enqueueing it. The reaper
first tries to recover a terminal event from that exact attempt; otherwise it
attempts an error completion. It acknowledges the retained generation only after
durable completion and finalization succeed. Database, broker or finalization
failures leave it for the next tick. The poison record names the rejected next
generation, not a newly dispatched attempt.

- Absent section / field → default `3`
- Explicit `0` → unlimited (legacy)
- Env override: `RUNKITE_RECLAIM_MAX_RETRIES` (loaded at process start)

This is distinct from **cancel** (live runner) and **kill switches** (admission + drain). See [Limitations](limitations.md).

**Upgrade custom runners together with the plane.** Every run-specific RPC and
bound HTTP call must echo the generation assigned by `GetJob`. Generation zero
matches only an actual legacy-zero assignment. Kind tokens cannot dequeue,
watch or act on another kind's run. A stale/zero event is not promoted into the
current attempt. A delivery failure must leave completion recoverable instead
of reporting a replacement agent error.

**Reconcile durable completion.** Raw SSE is advisory during the check/publish
race. Read the stored run or use `/wait` before presenting success as final.
For failed opaque state writes in the v0.6.0 adapter update, expect withheld
completion and reclaim rather than a successful run with lost history. Inspect
state availability before retrying external writes; they still need idempotency.

## 3. Kill and cancel

| Action | When | How |
|--------|------|-----|
| **Cancel one run** | Live run should stop | Agent Protocol / Admin cancel → runner sees cancel stream |
| **Kill / pause** | Stop new work for a tenant or agent; optionally drain in-flight | Admin UI `/admin/kill` or `POST /admin-api/kill-switches` (SQL backends). Unless `pause_only`, cancels non-terminal runs in scope |
| **Break-glass** | Time-bounded **policy** bypass (max 24h) | Does **not** bypass kill, `agents:<id>:run`, or rate/admission limits |

Mongo: kill/break-glass Admin APIs return `501` — governance durability is SQL-only. Details: [Admin UI](admin.md) · [Trust & governance](trust-governance.md).

## 4. Secrets patterns

| Secret | Where | Notes |
|--------|-------|--------|
| `POSTGRES_DSN` / `REDIS_URL` | CP env or K8s Secret | Required for Supported; never bake into images. Redis also holds connector sessions (`rk:conn:sess:*`), Admin sessions (`rk:admin:sess:*`), rate-limit buckets (`rk:rl:*`), and opt-in payload shrink (`rk:payload:*`) |
| `RUNNER_TOKEN_<KIND>` | CP env | Kind encoding: `PYTHON_LANGGRAPH` → `python-langgraph`. Value may be a **comma-separated allowlist** for rotation |
| `RUNNER_TENANTS_<KIND>` | CP env | Required with client auth + runner tokens; tenant allow-list for unbound `/internal/*` (use `default` for single-tenant) |
| `RUNNER_TOKEN` | Runner env | Single token the runner presents; must match one allowlisted value for its kind |
| Client `auth` (API key / JWT) | `langgraph.json` + env substitution | `serve` admission requires this in production (`RUNKITE_API_KEY` in the stock Helm config) |
| Connector OAuth / API keys | Connector YAML via `${ENV}` or `auth.secret_ref` | Prefer env/file/Vault refs; MCP session tokens are short-lived and run-bound |
| Vault (`vault:` secret_ref) | CP env: `VAULT_ADDR`, `VAULT_TOKEN` or `VAULT_TOKEN_FILE`, optional `VAULT_NAMESPACE` / `VAULT_ALLOWED_PREFIX` | KV v2 (`…/data/…`) or KV v1; paths cleaned then prefix-checked (no `..` escapes). Default prefix `secret/data/runkite/`. Site: [Secrets](../site/support/secrets.html) |
| Postgres RLS (opt-in) | CP env: `RUNKITE_POSTGRES_RLS=true` | FORCE RLS + `app.tenant_id` / `app.is_system` + `SET ROLE runkite_app` (DSN needs `CREATEROLE` + `GRANT … SET TRUE`). Flag off + restart clears sticky FORCE. Defense-in-depth only; app `WHERE tenant_id` remains required. Site: [Multi-tenant](../site/support/multi-tenant.html) |

**Rotation (runners):** set CP allowlist to `old,new` → restart CP → roll runners to `new` → drop `old` → restart CP. Allowlists load at process start. Full auth surface: [Auth](auth.md).

**Do not:** put runner tokens in Redis/NATS/Kafka connection strings; embed long-lived connector secrets in the run assignment payload (helpers mint at use time).

## 5. Checkpoint mode reminder

The modes below describe LangGraph. The managed AI SDK backend (v0.5.8+) uses
the run-bound HTTP opaque API, even when the plane stores data in Postgres. It
does not use LangGraph's direct-mode tables or support native approval resume.
Successful-turn receipts support recovery after commit; a new turn after cancel
uses only previously committed history.

| Mode | Runner needs | Survives restart |
|------|----------------|------------------|
| **Direct** | `POSTGRES_DSN` (same DB as CP) | Yes — LangGraph Postgres tables |
| **Proxy** | `RUNKITE_HTTP_URL`, no runner DB creds | Yes — opaque blobs on CP (`/internal/checkpoints/*`) |
| **Memory** | neither | No |

Retention `checkpoints_keep_last` prunes Agent Protocol history **and** opaque proxy blobs — never LangGraph direct-mode tables. Threat model: [Runner Protocol §6.4](../runner-protocol/PROTOCOL.md#64-threat-model-proxy-checkpoints).

## See also

- [Deployment](deployment.md) — Docker, Helm, graceful shutdown
- [Configuration](configuration.md) — `langgraph.json` knobs
- [Auth](auth.md) — client + runner credentials, TLS
- [Limitations](limitations.md) — Supported vs Compatible honesty

## Authority hardening upgrade

Build this source with Go 1.26.12 or a newer fixed toolchain. The module and
paired compiler images include the earlier net/http header-race fix
[GO-2026-6859](https://pkg.go.dev/vuln/GO-2026-6859) and the
[December 8 HTTP fixes](internal/go-security-refresh-20261214.md). Existing binaries and images
must be rebuilt; a source or documentation update does not patch a running
process. This toolchain patch does not require a state migration.

This change has no database migration. Before rolling out the plane, verify that custom A2A callers send their current parent run and generation binding. Deploy compatible runner helpers with the plane release; requests with missing binding or elevated `on_behalf_of` are rejected. Existing client-facing run creation is unchanged.

Enable `policy.audit_required: true` only after checking durable SQL audit availability. An audit outage intentionally blocks admission and connector calls, even under break-glass. Restore audit storage rather than disabling the gate as an automatic recovery action. A request rejected before dispatch is safe to resubmit; an earlier downstream timeout still requires reconciliation. The normal mode remains best-effort unless this option is selected.

OAuth endpoint errors retain status and recognized standard OAuth codes, but omit arbitrary provider bodies. Custom connector error mappings that matched descriptive body text must use the supported safe codes. Token files are reread on resolution; existing OAuth access tokens can remain cached until expiry. Rotating a client secret does not revoke those tokens. Vault lookup failure does not silently enable a stale-secret fallback.

See [design and regression coverage](internal/action-authority-hardening.md), [A2A upgrade guidance](a2a.md#upgrade-and-troubleshooting), and [required audit configuration](configuration.md#required-policy-audit).

<a id="registered-database-lease-evidence-unreleased"></a>

## Registered database lease evidence (v0.11.0)

CPH-06A / [RFE #129](https://github.com/getrunkite/runkite/issues/129) adds
metadata-only interpretation to existing Admin/Review lease reads. It adds no
provider probe, new issuance route, migration or automatic cleanup mutation.

1. Select the exact retained tenant/lease in Admin, or use the verified-tenant
   Review workspace. Refresh observes the responding replica only.
2. Compare recorded binding/revision with its local registration observation.
   Current registration does not prove a token, owner or database login is valid.
   A superseded/retired/missing binding needs configuration investigation; do not
   send an old cleanup handle to whichever newer binding has the same name.
3. Read recorded TTL separately from stored state. An elapsed or unknown expiry
   is not confirmation that a provider revoked the credential.
4. Interpret cleanup by the exact lifecycle state and reason. Local intent,
   an unconfirmed outcome and synchronous provider confirmation are different.
   `issuance_commit_unconfirmed` must not be called a revocation attempt merely
   because its enclosing state is `revocation_unknown`.
5. Keep access unverified unless a separately documented exact scoped check
   exists. This slice records none. Existing explicit Admin renewal/revocation
   remain externally effectful operations with server checks, not page refresh.

`updated_at` and `version` can advance during bounded scan rotation or failed
reconciliation; they are not last-provider-check time or secret generation.
`use_started_at` is invocation intent. Missing local files/configuration or a
redacted handle does not establish revocation. Retain old keys and revisions,
use provider audit/database evidence for unresolved effects and do not issue
another credential simply to make the page look healthy.
Read [the support guide](../site/support/credential-health.html) and
[engineering record](internal/credential-health-evidence.md).

## Security completion upgrade

Read the [qualification record](internal/security-completion-qualification.md)
for the exercised scenarios, final release gates and explicit limits.

Availability: v0.7.0. This adds Postgres/SQLite migrations
19 (review authority/history), 20 (action outbox), 21 (credential leases); MySQL
uses 20, 21 and 22 respectively. Earlier target-bound migrations 18/19 still
apply when upgrading older data. No historical identity, managed revision, vote,
lease or export delivery is guessed or backfilled into authority.

1. Stop admission and drain every control-plane/runner writer. Verify a restorable
   database backup and separately back up the private retained handle keyring.
2. Run `runkite db upgrade` with the new binary. Replace all replicas and workers
   before resuming traffic. Do not mix older writers with the new authority fields.
3. Resubmit historical managed approvals for fresh review. Inspect standalone
   pending operations after changing their separation/quorum plan; obsolete plans
   cannot be approved or polled as current authority.
4. Configure optional controls consistently across replicas, then test denied,
   pending, partial quorum and final quorum with synthetic operations. Confirm
   metadata pages through Admin and an own-tenant read-only Review identity.

These security migrations refuse unsafe downgrade. Recovery requires a reviewed
pre-upgrade backup and explicit reconciliation of external effects and outstanding
leases. The new binary's newer-schema guard cannot protect an old released binary
that does not understand that guard. Do not erase migration stamps or guess
missing authority fields.

### Review and export incidents

A successful review request can leave an operation `pending`: inspect
`approval_count/required_approvals` and retained exact reviewer history. Never
tell the caller to continue before status is approved. Self/duplicate review,
missing requester, revision drift, expiry and current deny remain server gates.

Open Admin Evidence deliveries, select an explicit tenant and inspect sink ID,
action/event sequence, attempts, worker claim and last fixed reason code. The
outbox survives action/run pruning. A failed collector does not trigger tool
replay. Retry only a dead-letter delivery, using its existing ID. The receiver
must deduplicate. Removing/changing a destination leaves its prior queue held;
restore the exact prior name/URL/schema contract to deliver that queue. Preserve
capacity and define manual delivered-record retention instead of deleting
unresolved rows to hide an outage.

### Credential incidents and rotation

Open Admin Credential leases with an explicit tenant. Review users can read their
own tenant's metadata but cannot renew or revoke. `active` records actual granted
TTL; `revoked` requires provider confirmation. Unknown issuance, renewal or
revocation is not evidence of absence. Investigate Vault audit and database state
without repeating issuance or a tool. Provider-side role `max_ttl` is essential
when a lost response also lost the cleanup handle.

Private token/keyring files must be process-owned regular 0600 files, not symlinks.
Rotate the external token through its existing issuer. Keep historical decryption
keys and retired provider bindings on every replica until exact old leases have
confirmed cleanup. Renewal requires current action/owner authority and never
extends an already released callback's deadline. Revocation can clean an exact
old lease after cancel/reclaim/run pruning; it does not revoke a replacement's
lease or undo completed work. The bounded reconciler does not issue credentials
or retry tools. See [the lifecycle record](internal/credential-lifecycle.md).

### Pool and external workload rollout

Use distinct pool credentials and exact tenant/agent membership, proxy-only
workers and operator-specified egress destinations. Test on an isolated disposable
cluster with an enforcing CNI before claiming egress protection. The experimental
OpenShell profile requires a compatible JSONL workload, external pinned runtime
and policy. A retained launch intent without a committed receipt is uncertain:
inspect the owned sandbox/effects and cleanup before explicitly starting fresh
work. Historical v0.7.0 qualification passed with an installed Python runner, real SQLite
plane and OpenShell 0.1.8, and separately with kind 0.33.0/Kubernetes 1.37.0 default
kindnet. Repeat these checks on the intended runtime/kernel/CNI; neither result
qualifies cloud metadata, unchanged SDKs, the later combined multi-replica
profile or live providers. A failed fixture cleanup exits nonzero and preserves its private
recovery directory. See [qualification procedures and evidence scope](internal/constrained-execution.md).
Published v0.7.0 has no supported isolated usage-reporting contract.
v0.8.0 adds [durable cumulative reports](internal/isolated-usage.md). Upgrade the
SQL store and every parent/plane together before using it. Acknowledged partial
reports survive cancellation; sent but unacknowledged work remains uncertain.
Unknown usage and an explicit reported zero are different states. Counters and
costs are workload claims, even when the reporting worker has a verified identity.
Keep provider accounting and quotas to bound unreported or dishonest usage.

The existing v0.8.0 combined fixture is `scripts/test-isolated-ha.sh`. It owns disposable
Postgres/Redis, two TLS planes and an external runtime, uses the installed runner
wheel, and supports one to twenty bounded fault cycles. See the constrained
execution note for its exact inputs and qualification limits. A fixture pass
does not qualify an indefinite production soak or live-provider billing. This
wrapper is an operator command, also available through the manually dispatched
`identity-qualification.yml` workflow. It is not an automatic PR or release gate;
workflow presence alone does not establish a successful hosted run.
Its TLS scope includes both Runkite HTTP/gRPC surfaces and the disposable
authenticated OpenShell gateway. The gateway's local CA/client bundle stays in
private task-owned state. The old standalone fixture still defaults to loopback
HTTP unless `--tls` is explicitly selected. Review the separate gateway TLS
preflight/outage report as well as workload and cleanup evidence.
The three-cycle hosted pass on revision `96051cc` is historical evidence for
that combined path, not a result for every later source revision. See the
[actual hosted record](internal/constrained-execution.md#hosted-linux-evidence-november-15-2026).

For the v0.10.0 RFE #47 fixture, use the prepared exact candidate binary,
runner wheel and checksum-verified CLI with the existing wrapper. Child
processes use a deliberate fixture environment rather than inheriting ambient
OTLP exporters or provider settings. Shared local/hosted evidence validation,
bounded execution and confirmed cleanup determine success together. Do not
approve an inner `passed: true` after an outer timeout, failed cleanup or missing
receipt. Keep private recovery material for reconciliation and publish only
safe structured summaries.

Inspect the worker-cancellation observation separately from the wrapper's final
cleanup. Require workload activity, a matching live generation and exact
sandbox presence before cancel. The cancelled attempt's sandbox must be absent in a
bounded read-only query, without the assertion deleting it. Routine cancellation
does not prove cleanup of an uncertain-intent orphan after parent death or undo
external effects. The repetition flag repeats failover/partial-usage cycles;
other lifecycle cases run once, and gateway outage probes occur after the child
test. Record measured duration and faults instead of calling every repeat a
production soak. See the [RFE #47 scope and current-candidate requirements](internal/constrained-execution.md#rfe-47-current-source-qualification-hardening-unreleased).

<a id="effective-policy-fixture-inspection-unreleased"></a>

### Effective-policy fixture inspection (v0.10.0)

For the experimental isolated profile, the checkout qualifier accepts
`--prover /absolute/path/to/openshell-prover`. Use the checksum-verified official
0.1.8 CLI and prover with a disposable local TLS gateway. Follow the
[complete setup and invocation](internal/openshell-effective-policy.md#reproduce-on-a-disposable-local-engine).
The helper checks the gateway's current effective policy, its exact loaded
revision and the pinned checker's boundary result around the fixture workload.
It rejects ambiguous composition, unsupported results and observed drift.
No flag means `not_requested`, not policy-comparison success.

Review the policy summary, gateway TLS report and confirmed cleanup together.
Retain private recovery state after failures and reconcile only the owned
sandbox; do not publish policy bodies, management keys or upstream diagnostics.
The measured local macOS run passed; inspect the separate Linux workflow's
actual current result for that environment. This adds no production gate or
atomic snapshot-to-exec fence. It does not replace runtime probes,
deployment-specific review, provider
limits or the separate HA qualification above.

### Runner HTTP TLS compatibility

The 0.8.0 runner clients refuse plaintext HTTP whenever a client certificate is
configured. This applies even when `RUNKITE_WORKLOAD_IDENTITY` is off. If an
existing deployment uses mTLS for gRPC but a plaintext HTTP URL for checkpoints,
connectors or status, enable HTTPS on that HTTP path and update the runner base
URL before upgrading. A CA bundle without a client certificate does not enable
this additional guard. Do not remove a required client certificate to restore
plaintext connectivity.

For the TypeScript runner on Node.js 26 or newer, configure a DNS gRPC endpoint
whose server certificate contains the matching DNS SAN. The current gRPC client
sets IP literals as SNI, which Node.js 26 rejects. The runner reports this
configuration error before polling. HTTPS URLs with matching IP SANs are still
supported. See the [runner requirements](runners.md).


<a id="unreleased-policy-identity-upgrade"></a>

## Policy identity upgrade (v0.10.0)

The v0.10.0 evaluator changes positive identity matching; published v0.9.0
retains its earlier evaluator contract.
Positive grants now match exact tenant, agent and connector identities, and tool
allow lists use exact wire names. Configure the bytes actually stored or sent;
outer whitespace no longer borrows a different identity's grant. SQL grant
overlays replace only the same exact scope tuple.

Before upgrading, pause affected connector callers and app-owned pending
continuations. Upgrade every serving replica before resuming them; a replica
running the old evaluator still has its old matching behavior. Check intended
grants against registered agents, authenticated tenant IDs, configured connector
keys and native tool names. No automatic identifier renaming or rule migration
is performed.

Existing predicate and mandatory-HITL restrictions retain legacy trimmed scope
matching. Per-grant tool-filter denials retain conservative trim-equivalent
coverage as well, including under default allow. A previously ambiguous padded
configuration may deny more after the update. Review those restrictions and
expectations explicitly; do not remove them merely to make a positive grant
match. The offline fixture CLI, when available in the same source checkout,
tests the current evaluator only and is not evidence about an older deployment.

The policy fingerprint now includes evaluator semantics. Previously pending or
approved **managed connector** actions carry the old fingerprint and cannot be
approved or consumed as current authority. Resubmit the exact intended operation
for fresh policy evaluation and operator review through the existing retry and
retention contract. Preserve old rows as history; changing a row's revision is
not a migration or renewed consent.

Standalone app-owned approvals and allow decisions already returned to an app
are outside that managed capability boundary. This update does not revoke them
or stop work already executing. Keep those continuations paused, discard their
old execution authority in the app, and resubmit the saved proposal for fresh
review under the new evaluator. Use the existing expiration and review contract
for obsolete pending rows. The app remains responsible for its continuation
state and downstream idempotency; no new revocation service is introduced.

<a id="vault-provider-check-interpretation-unreleased"></a>

## Vault provider-check interpretation (v0.11.0)

Configure the optional HTTPS verification profile and unlimited-use token contract
before explicitly checking an existing selected-tenant lease's registered provider.
A self-lookup acceptance is token authentication for that operation. Reported
capabilities omit parameter constraints; database access remains unverified.
Superseded or expired receipts cannot describe current mounted credentials.
Start-audit failure prevents external work; result-audit failure can follow a
completed request and returns any receipt. Observe 429 cooldown without automatic
retry. Limits are per replica, not a fleet rate guarantee. Page reads and Review
never trigger provider checks. See [design, failure windows and bounds](internal/vault-provider-verification.md).

For repeatable development qualification, use the
[isolated real Vault runner](internal/vault-live-qualification.md#isolated-setup-and-prerequisites)
under RFE #133, not production credentials or an existing Vault deployment. The
runner's default network publishes no host ports and uses ordinary TLS validation
plus the production pinned-destination client. Its final local Linux arm64
14-case race and actual browser qualification passed. The corrected hosted
Ubuntu amd64 race job also passed all 14 cases on `9e99326`; PR #137 merged as
`4a952fd5` after all 18 checks passed. Runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md). Database role existence, plugin configuration, parameter constraints,
SQL access and Enterprise namespaces need separate evidence.

For Linux qualification runners, keep private report files at `0600` and align
the workload's numeric UID/GID with the host process that validates and uploads
them. A report existing on a bind mount does not establish that its consumer can
read it. PR #137 exposed this boundary: private sidecar reads and artifact ZIP
creation failed, and an unguarded final hash read masked the failure JSON.
The [ownership correction](internal/vault-live-qualification.md#hosted-correction-private-evidence-must-reach-its-consumer)
passed a corrected cold-cache local race run with all 14 cases, matching host/workload
UID/GID and readable mode-0600 reports. Corrected actual browser qualification
also passed. The corrected [hosted job](https://github.com/getrunkite/runkite/actions/runs/47530988939/job/145707895475)
then passed on Linux amd64 with workload/host UID/GID `1001:1001`, private mode-0600
sidecars and matching executable-source hashes. See the
[validated hosted record](internal/vault-live-qualification.md#hosted-amd64-qualification-and-merge). Treat unreadable evidence as failed qualification;
preserve a sanitized failure result without weakening report permissions.

<a id="preserve-one-investigation-collection-unreleased-cph-08"></a>

### Preserve one investigation collection (v0.11.0 CPH-08)

Use the Admin investigation for the exact tenant and original pending/action ID.
Prepare the evidence file, wait for terminal/count/digest validation and inspect
its completeness before Save. The 1,000-event file cap can involve up to 4,020
returned source rows across 20 sources and their lookaheads; it is not a database
scan-cost bound. Treat `collection_complete` as the declared bounded
read's result; `history_complete` remains false. Missing or duplicate terminal,
trailing data, a count/digest mismatch or a disconnected transfer is not a valid
completed collection. Do not repeat an uncertain tool operation to improve a file.

Partial source reasons, original identities, captured versions, fixed limits and
window observations belong with an incident report. The upper time is not a
transaction snapshot. Late commits and independent action retention can change
another collection, so two files need not be identical or exhaustive. There is no
cursor or automatic multi-batch continuation in this first slice.

Only verified Admin can export. Review stays read-only online without this
export route. The allowlist omits arguments, conversation, credentials and raw
provider text, but metadata still needs appropriate storage and recipients.
Saved copies persist after permissions or sessions expire. The unsigned file's
SHA-256 is an integrity check, not independent attestation. Keep the existing
outbox's at-least-once retry/deduplication and retention procedures separate;
a pull download never claims, retries or acknowledges deliveries.
Bounded local qualification passed. PR #141 merged as `5c56189d` after all 19
hosted checks passed. Separate [native Chrome filesystem verification](internal/browser-evidence-save-qualification.md)
passed under RFE #144 on the named local fixture; it does not qualify every
browser or deployment. Runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md). See the
[operator guide](../site/support/evidence-export.html),
[API contract](api.md#scoped-evidence-export-unreleased) and
[engineering lesson](internal/scoped-evidence-export.md).

### Keep milestone evidence separate from deployment qualification

RFE #142's [installed-consumer milestone](internal/control-plane-milestone-qualification.md)
passed its bounded local artifact-fresh run across all three consumers and five
cases. Its uploaded hosted receipt also passed on head `6edcd6d`. PR #143 merged
as `20cb7949` after all 19 checks passed; runtime availability is verified in [v0.11.0](internal/release-verification-v0110.md). It uses owned
Postgres/Redis state and installed Python,
TypeScript and native LFX consumers for denied connector, changed policy, stale
approval, rotated fixture credential and uncertain worker outcome cases. It is
a disposable maintainer test that deliberately changes policy and kills workers.
Do not point it at a live deployment or reuse production credentials.
Its loopback HTTP/gRPC paths use API-key and runner-token authentication, while
owned PostgreSQL trust authentication and unauthenticated Redis use loopback
ephemeral ports. Matching the Supported backend pair does not qualify production
TLS, database authentication, RLS or network posture.

Before relying on a source build, read the exact artifact/source hashes,
environment and completed cases in its receipt. A package still stamped 0.10.0
may have been built from unreleased source and differ from registry 0.10.0.
Per-process **Recorded deployment qualification** stays Unknown; this fixture
does not attest to another installation, external provider, multi-replica rollout
or independent assessment. Preserve a target-side correlation for unknown
operations and reconcile before any retry. The surrounding Langflow workflow
and app-owned continuation retain their existing responsibility.
