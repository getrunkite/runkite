# API

> Deep dive moved from the root README. For a 60-second overview see the [root README](../README.md).

## Application JSON numbers (v0.6.0)

Managed output, thread values/history, store values and cached output preserve
JSON numeric value across completion and reads. For example, an integer result
`9007199254740993` remains that number on the wire. Equivalent decimal/exponent
spellings may normalize in database JSON formats. Retry identity compares numbers
exactly while keeping `1`, `1.0` and `1e0` equivalent; cache keys retain their
existing raw input/config hashing.

Go callers of application-value maps now receive `json.Number` rather than
`float64` and must make explicit numeric conversions. Predicate values now also
retain exact numbers; unrelated server configuration and control metadata keep
their existing decoding. Application
run input/config snapshots follow the same backend numeric limits. HTTP fields
remain ordinary JSON numbers; a JavaScript client's default `JSON.parse` can
still round them.
Use a lossless parser or string identifiers for browser precision requirements.
The shared UI bridge's safe-integer guard remains in place. Previously rounded
stored data cannot be reconstructed by this change.

Database-native limits still apply. MySQL validates the server's JSON conversion
and rejects values it would change; Mongo requires exact int64/Decimal128.
See [backend boundaries](limitations.md) before using those compatible profiles
for wide integers or high-precision decimal results.

## Authorization and recovery changes (v0.6.0)

The outgoing connector MCP proxy rejects ambiguous JSON, including duplicate nested members and invalid Unicode,
and requires object arguments when present. Governance keeps the submitted JSON
type, with omitted/null arguments still treated as `{}`. Exact, versioned argument
digests prevent approval/cache collisions. A managed connector approval cannot bypass a current
explicit deny. Legacy pending/approved app action polling reports `rejected` with
`approval_binding_legacy`; Admin refuses fresh approval of legacy rows.

Connector capability rejection returns HTTP 401 `connector_session_invalid`
before dispatch. Upstream 401 becomes HTTP 502 `connector_upstream_unauthorized`;
it is not an automatic retry signal. Logout revocation failure returns HTTP 503
`admin_session_revoke_failed` and does not falsely expire the cookie.

Completion `/state` and history snapshots include merged thread values, while
run output remains per-run. New literal `.` and `..` run/thread IDs return 400.
New run IDs containing controls or leading/trailing whitespace also return 400;
Unicode and other custom path characters remain supported. Cached creation on
built-in stores commits output, merged state and checkpoint atomically. Cached
original usage remains in output but is not charged again in the usage ledger.
A delayed child insert whose parent was replaced by another tenant returns 404.

Internal HTTP calls preserve identity exactly. A bound run requires generation
and one run identity representation: `X-Runkite-Run-Id` or
`X-Runkite-Run-Id-B64`. The latter is unpadded base64url UTF-8 for Unicode or legacy
header-unsafe IDs. Unbound tenant claims similarly use `X-Runkite-Tenant-Id` or
`X-Runkite-Tenant-Id-B64`; bound tenant authority still comes from the assignment.
For the identity used by a route, both representations at once, duplicate
headers or malformed encoding are rejected. Upgrade the plane before these runner helpers.
The Compatible NATS backend has a narrower literal run-ID alphabet. Its queue,
event and cancel operations reject wildcards and other unsupported subject/KV
keys, including Unicode. Run creation returns 400 before mutation on this
backend; see [backend limitations](limitations.md). A supported
custom URL component is not necessarily a valid NATS partition key.

See [rollout requirements](ops-runbook.md#hardening-upgrade) and the
[design record](internal/runtime-hardening.md).

## OpenAPI Specifications

Machine-readable API specs live in [`spec/`](../spec/README.md):

| File | Surface |
|---|---|
| [`spec/openapi.json`](../spec/openapi.json) | Public client API (Agent Protocol v0.1.6 + Runkite extensions) |
| [`spec/openapi-admin.json`](../spec/openapi-admin.json) | Admin API (`/admin-api/*`) |
| [`spec/openapi-internal.json`](../spec/openapi-internal.json) | Internal runner API (`/internal/*`) |

**Call the API today** with the [LangGraph SDK](https://github.com/langchain-ai/langgraph) (`pip install langgraph-sdk`) or any Agent Protocol / OpenAPI client against `spec/openapi.json`. There is no separate `pip install runkite` client yet — see [`docs/client-sdk.md`](client-sdk.md) for the roadmap (thin first-party SDK only if traction warrants it). Tagged GitHub Releases attach the three JSON specs as downloadable artifacts.

Quick create → run → stream (control plane + runner already up; `dev` often has no client auth):

```bash
BASE=http://localhost:2026
THREAD=$(curl -sf -X POST "$BASE/threads" -H 'Content-Type: application/json' -d '{}' \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["thread_id"])')
curl -sf -N -X POST "$BASE/threads/$THREAD/runs/stream" \
  -H 'Content-Type: application/json' \
  -d '{"agent_id":"echo_agent","input":{"messages":[{"role":"user","content":"hello"}]}}'
```

Regenerate with `make openapi`; verify completeness with `make openapi-check` (also runs in CI).

## API Reference

### Agents
```
POST   /agents/search                          Search/list agents
GET    /agents/{id}                            Get agent details
GET    /agents/{id}/schemas                    Get agent input/output/state/config schemas
GET    /agents/{id}/versions                   List version history (newest first)
POST   /agents/{id}/versions/{v}/rollback      Roll back to an old version's content
PUT    /internal/agents/{id}/schema            Runner reports its real, introspected schema (see below)
POST   /internal/agents/{id}/schema/recover    Recover an existing all-bootstrap schema only (v0.10.0)
```

`GET .../schemas` starts with a `{"type":"object"}` bootstrap stub in each of
four fields. The plane registers these stubs without loading the graph. The
Python LangGraph runner introspects loaded static graphs using
`get_input_jsonschema()`, `get_output_jsonschema()`, `get_config_jsonschema()`
and Pydantic conversion of `builder.state_schema`, then performs its existing
startup PUT. Factory graphs remain excluded because their shape can depend on
per-run context. TypeScript and other Python profiles retain bootstrap defaults;
LangGraph.js visual graph methods are not equivalent data-schema APIs.

v0.10.0 caches the static reports once and adds independent bounded
background recovery rounds with a 60-second interval. Recovery POST atomically
fills only an existing row whose four fields are all exact bootstrap stubs.
Partial/useful reports are never replaced by recovery, no row is inserted, and
an incoming all-stub report makes no change. The four built-in stores implement
the optional `AgentSchemaRecoveryStore`; unsupported custom stores return 501.
Old planes return 404, with no fallback to a replacement PUT. Both routes check
a known configured runner-kind mismatch when authenticated kind context exists.
Startup PUT keeps its existing replacement semantics; recovery does not prove
code freshness or resolve competing same-kind worker versions.

Use matching plane/worker versions for automatic recovery. Named-tenant
introspection, factory/TypeScript introspection and schema reporter timestamps
or revisions are not added. Existing MCP sessions retain their catalog and need
reconnection after report changes; freshness remains unknown. Schema defaults,
examples and descriptions can contain sensitive data even though reports are
definitions rather than runtime arguments. See the
[recovery contract and operator procedure](internal/schema-publication-recovery.md).

Agents carry a `version` field: starts at 1, increments only when an agent's actual definition (name/description/metadata/capabilities) changes on re-bootstrap -- restarting the control plane with an unchanged `langgraph.json` does not bump it. Every bump writes an immutable snapshot to a separate version-history record (never updated or deleted afterward), so `GET /agents/{id}/versions` can show every definition an agent has ever had. `POST .../rollback` re-applies an old snapshot's content via the same `UpsertAgent` path -- this creates a NEW version whose content matches the old one, rather than deleting or rewriting history (`git revert`, not `git reset`): rolling back from v5 to v2's content produces v6, and v2/v3/v4 remain in history unchanged, showing that a rollback happened rather than erasing what came after it.

**A/B deployment routing**: a client-facing name resolves to one of several REAL, independently-registered agents, weighted-random per run, via `langgraph.json`'s `agent_aliases` section:
```json
{
  "agent_aliases": {
    "my_agent": { "targets": { "my_agent_v1": 90, "my_agent_v2": 10 } }
  }
}
```
Weights are relative, not required to sum to 100 (`{"a": 1, "b": 1}` means an even 50/50 split, same as `{"a": 50, "b": 50}`). A run created against `my_agent` resolves to a real target (`my_agent_v1` or `my_agent_v2`) *before per-agent rate limiting*, agent lookup, or dispatch -- everything downstream sees the real target consistently, never the alias name. (Global / per-user / per-tenant rate limits are HTTP middleware and still run before the body is parsed -- they are not keyed on agent id, so alias resolution does not affect them.) The resulting run's `agent_id` is the resolved target (what actually executed); `metadata.requested_alias` records which alias was asked for, for after-the-fact attribution (e.g. "what fraction of `my_agent`'s traffic actually went to v2").

**Known limitations, stated plainly**:
- **No built-in analytics dashboard.** `metadata.requested_alias` makes "which target did this run use" a queryable field, but comparing conversion/error rates between targets is left to the caller (e.g. via `POST /runs/search` filtered by `metadata.requested_alias`), not a built-in rollup.
- **Rollback only affects future run creations.** It changes what `UpsertAgent` currently serves as the agent's definition; any run already in flight (or already completed) keeps whatever it was actually dispatched with -- there's no retroactive re-execution.
- **Aliases are static config, not runtime-adjustable via API.** Changing a split percentage means editing `langgraph.json` and restarting (or hot-reloading, if the deployment supports that), not a `PATCH` call.
- **Aliases are control-plane-global, not tenant-scoped.** One `langgraph.json` map applies to every tenant -- fine for single-tenant A/B; multi-tenant deployments that need different splits per tenant need separate control planes or a future per-tenant override.

### Registry
```
PUT    /registry/entries/{name}                   Publish (create or new version)
GET    /registry/entries/{name}                   Get current entry
DELETE /registry/entries/{name}                   Unpublish
POST   /registry/search                           Search (name/tags/author)
GET    /registry/entries/{name}/versions          Version history
GET    /registry/entries/{name}/versions/{v}      One specific snapshot
```
See [Agent Marketplace / Registry](registry.md) above for the full design and known limitations.

### Threads
```
POST   /threads                    Create thread
GET    /threads/{id}               Get thread
PATCH  /threads/{id}               Update thread metadata
DELETE /threads/{id}               Delete thread
POST   /threads/search             Search threads
POST   /threads/{id}/copy          Copy thread (fork)
GET    /threads/{id}/state         Get current thread state
POST   /threads/{id}/state         Update thread state
GET    /threads/{id}/history       Get checkpoint history
POST   /threads/{id}/history       Get checkpoint history (with filters)
```

### Runs
```
POST   /threads/{id}/runs          Create run on thread
POST   /threads/{id}/runs/stream   Create and stream run (SSE)
POST   /threads/{id}/runs/wait     Create and wait for completion
GET    /threads/{id}/runs          List runs on thread
GET    /threads/{id}/runs/{runID}  Get run details
GET    /threads/{id}/runs/{runID}/stream   Stream existing run
GET    /threads/{id}/runs/{runID}/wait     Wait for existing run
POST   /threads/{id}/runs/{runID}/cancel   Cancel run
DELETE /threads/{id}/runs/{runID}  Delete run
POST   /runs                       Create background run (no thread)
POST   /runs/stream                Create and stream background run
POST   /runs/wait                  Create and wait background run
POST   /runs/search                Search runs
GET    /runs/{runID}               Get run by ID
DELETE /runs/{runID}               Delete run by ID
GET    /runs/{runID}/stream        Stream run by ID
GET    /runs/{runID}/wait          Wait for run by ID
POST   /runs/{runID}/cancel        Cancel run by ID (query params: wait, action -- see below)
```

`POST .../cancel`'s two Agent Protocol query params (also honored on the thread-scoped `.../runs/{runID}/cancel`): `wait` (bool, default `false`) makes the response wait for the post-cancel grace window that gives the runner a few seconds to emit any final events, instead of backgrounding it -- the run's status is set to `interrupted` synchronously either way, `wait` only changes when the response is sent. `action` (`interrupt` default, or `rollback`) additionally deletes the run record after cancelling it when set to `rollback` -- honest limitation: this does **not** delete checkpoints the way the spec's literal wording describes, since checkpoints in this schema are keyed by `thread_id` (accumulated across every run ever executed on that thread), with no per-run attribution to select just one run's slice, and in direct mode they live in LangGraph's own Postgres tables entirely outside this project's own state store anyway.

Create-run accepts an optional `checkpoint_ref` (opaque past-checkpoint id) for time-travel resume. LangGraph runners map it to `configurable.checkpoint_id`; non-LangGraph runners fail the run rather than ignore it. Empty/whitespace values are treated as absent (resume from the thread's latest checkpoint). The control plane does not verify the id exists before dispatch.

<a id="native-interrupt-responses-unreleased-repair"></a>

<a id="native-interrupt-responses-v0111"></a>

### Native interrupt responses

The TypeScript LangGraph [#168 repair](internal/langgraph-scalar-resume.md)
preserves falsy response values. A create-run body, including `/runs/wait`, can
use the SDK alias `{"agent_id":"approval_agent_ts","command":{"resume":false}}`.
For an explicit target, use
`{"agent_id":"approval_agent_ts","resume_command":{"interrupt_id":"<saved-id>","response":false}}`.
Copy the current ID from the latest native `input.requested` event. The
[v0.12.1 TypeScript runner](runners.md#typescript-interrupt-compatibility)
rejects stale targets. With multiple pending questions, send an explicit ID
or a native map of IDs to answers. An untargeted `true` or `false` is
ambiguous in that case. Try Agent provides no selector.

HTTP `POST /threads/{id}/commands` and WebSocket `input.respond` accept
`{"id":1,"method":"input.respond","params":{"interrupt_id":"<saved-id>","response":false}}`.
The server builds the worker envelope; put the actual answer in params.response
without wrapping it a second time. Null is an explicit response; a missing
response returns a command error without creating a new run. Existing thread
claim/retry guards still apply. These enqueue checks do not qualify native
target selection in every framework, and unsupported runners still reject resume.

Graph code interprets the answer. Framework resume is separate from a connector
approval, and a success result does not prove an external action occurred.
Use matching v0.11.1 server/runner artifacts for this repair. Prior immutable
versions retain their shipped contract.

### Public MCP agent tools

`POST`, `GET` and `DELETE /mcp` serve the existing session-based Streamable HTTP
interface. Configured agents are MCP tools; invoking one creates a managed run.
This incoming interface is separate from the outgoing, run-bound connector MCP
proxy and from app-owned `/governance/decide` decisions.

**v0.9.0:** an agent tool accepts an optional stable
`run_id`, reusing the existing REST run-retry contract. Published v0.8.0 does
not implement this MCP argument. Confirm that `tools/list` advertises it before
relying on retry protection; an older server may ignore an unknown argument.
For example, these are arguments to one configured agent tool:

```json
{
  "message": "Hello",
  "run_id": "client-operation-123"
}
```

Persist the operation ID before the first call. Retry with the same agent,
exact JSON input and any explicitly selected `thread_id`. If the thread was
omitted, the matching retry observes the original thread, including a concurrent
matching first call. Conflicting reuse is a tool error. A retained successful
result comes from durable output; pending/running work is observed rather than
redispatched or treated as a completed cache hit. Error, interrupted and timeout
remain tool-level errors. Omit `run_id` to retain the existing new-run behavior.

A delivery timeout or disconnect does not prove cancellation or absence of an
external effect. Reattach with the saved ID; do not blindly create another ID.
Deleting or pruning the run ends retry protection. Run insertion and queue
enqueue remain separate operations, and downstream effects may still require
their own idempotency. The HTTP endpoint retains its write/admin authentication
gate and session-owner binding. Keep sticky routing for a multi-replica MCP
deployment. For explicit background run/status handling, use the REST routes.

See [MCP server](mcp-server.md#stable-operation-ids-unreleased-planned-v090),
[rollout](ops-runbook.md#mcp-and-operator-flow-upgrade-planned-v090) and
[design rationale](internal/mcp-retry-and-operator-flow.md). This increment adds
no REST route, SQL migration or Runner Protocol message.

### Store
```
PUT    /store/items                Create/update store item (body: ..., ttl_minutes?)
GET    /store/items                Get store item (query params: ns, key, refresh_ttl?)
DELETE /store/items                Delete store item
POST   /store/items/search         Search store items (body: ..., refresh_ttl?)
POST   /store/namespaces           List namespaces
```

### Vector Store
```
PUT    /vectors/items              Upsert a vector item (embed/re-embed)
DELETE /vectors/items              Delete a vector item
POST   /vectors/search             Top-K cosine similarity search
```
501s if `vector_store` isn't configured (see Vector Store section above). Mirrored under `/internal/vectors/*` for a runner's proxy-mode client, same dual-mode convention as `/internal/store/*`.

### Streaming
```
POST   /threads/{id}/stream        Open persistent SSE stream
POST   /threads/{id}/commands      Send command (resume interrupt, etc.)
GET    /threads/{id}/websocket     Bidirectional WebSocket (commands + events, one connection)
```

The WebSocket endpoint is the chatbot use case: one connection instead of a separate command POST and SSE GET. Send the same JSON shape `/threads/{id}/commands` accepts:

```json
{"id": 1, "method": "run.start", "params": {"agent_id": "my_agent", "input": {"messages": [...]}}}
{"id": 2, "method": "input.respond", "params": {"response": true}}
{"id": 3, "method": "run.cancel", "params": {"run_id": "..."}}
```

Each command gets an ack (`{"type": "success", "id": 1, "result": {"run_id": "..."}}` or `{"type": "error", ...}`), and `run.start`/`input.respond` immediately begin pushing that run's events on the same connection -- the same `StreamingEvent` JSON shape SSE uses (`{"type": "event", "method": "values", "seq": 2, "params": {...}}`), replayed from history first so nothing is missed if events were published before the client attached.

### Event Hooks / Webhooks
```
GET    /internal/webhooks/dead-letters   List webhook deliveries that exhausted retries (query param: limit)
```

Observational lifecycle webhooks (`webhooks` in config) cannot reject runs. Sync deny-before-create guardrails use `preflight_hooks` — see the `preflight_hooks` section under Configuration above.

### Governance & connector proxy (see other docs)

```
POST   /governance/decide                 Allow, deny, or pending for one tool call (no run, no job)
GET    /governance/actions/{action_id}    Poll that pending row
```

Permission is `governance:decide` (`read`, `write`, and `agents:<id>:run` do not grant it). Conversely, a key carrying only `governance:decide` cannot create, read or cancel managed runs. Tenant identity comes from the authenticated credential, and a conflicting body `tenant_id` is rejected.

`agent_id` is a policy identity and need not name a registered agent. `run_id` is an opaque application-operation correlation value, required if the decision is pending. It is not resolved against a managed run and provides neither execution idempotency nor proof that an allowed tool executed. Decision-only calls create no rows in Admin Threads or Runs; pending decisions and policy audit use their submitted correlation values.

`pending` includes `action_id`. Admin approval changes that row; it does not invoke the tool or resume an application. The app persists the action ID and exact original arguments, polls, then continues the same operation only after `approved`, using its own execution idempotency. GET does not consume approval. Poll status is `pending`, `approved`, or `rejected` (`consumed` is also exposed for a consumed connector one-shot). An embedded row still pending after 24 hours is rejected with `pending_expired`; connector HITL rows have no expiry.

Run kill switches, break-glass and spend caps are not applied on this path. The independent helpers in [`typescript/runkite-governance`](../typescript/runkite-governance) and [`python/runkite_governance`](../python/runkite_governance) first ship as npm/PyPI `runkite-governance` packages in v0.8.0 and expose decide and bounded polling. `createGovernedExecute` and the optional Microsoft function middleware decide once before a local tool executor; pending continuation stays with the app. For managed AI SDK threads and runs, use the runner path in [Client SDK](client-sdk.md#managed-vercel-ai-sdk-v058). See [`spec/openapi.json`](../spec/openapi.json).

**v0.11.0 app-owned revision fence (CPH-04B1):** a pending Decide captures
the exact `policy_revision` returned by that decision. Persistence and approval
require current local policy; a changed policy creates a distinct request rather
than reusing the old review. Active pending/approved action polling returns
HTTP 200 `status: "rejected"` with `approval_binding_legacy` for unbound or
unsupported bindings, `policy_unavailable` for unavailable policy,
`policy_revision_changed` for a current revision mismatch, or the existing
`approval_requirements_changed` for a changed review plan. The stored row and
votes remain history; obtain a fresh decision/review without automatically
retrying an external effect. Denied/consumed records retain their terminal history.
No schema, target/tool revision or managed run is added to this app-owned path.
Published v0.10.0 retains the earlier behavior. See the
[engineering/rollout record](internal/embedded-approval-policy-binding.md).

App-owned action polling checks the stored approval binding and current review
requirements. The v0.11.0 CPH-04B1 implementation additionally requires its supported
stored policy revision to match the responding process. Polling does not consume
approval, re-evaluate grants or contact a remote PDP.
The 24-hour expiry applies while awaiting review, not to an already-approved
operation. The app owns the exact saved proposal, execution deadline and
side-effect idempotency. See [operator setup](app-owned-governance.md).

Plane policy and SQL Admin governance are documented in full elsewhere — this reference is the Agent Protocol / client surface. Pointers:

| Surface | Where |
|---------|--------|
| Admin governance APIs (`/admin-api/policy-grants`, `mandatory-hitl`, `pending-actions`, `kill-switches`, `break-glass`, `audit-events`) | [Admin UI](admin.md) · OpenAPI [`spec/openapi-admin.json`](../spec/openapi-admin.json) |
| Trust boundary, run-binding, reason codes | [Trust & governance](trust-governance.md) |
| Runner connector session + MCP proxy (`POST /internal/connectors/{name}/session`, `…/mcp`) | [Connectors](connectors.md) · OpenAPI [`spec/openapi-internal.json`](../spec/openapi-internal.json) |

<a id="conditional-policy-publication-unreleased"></a>

### Conditional policy publication (v0.11.0)

[RFE #125](https://github.com/getrunkite/runkite/issues/125) adds
`GET /admin-api/policy-publication` and `POST /admin-api/policy-publication` to
source builds. Published v0.10.0 lacks them. Both require verified explicit
Admin access, independent of open/legacy compatibility, and responses are
`Cache-Control: no-store`. Cookie POST also requires normal Admin CSRF.
No tenant Review or public client analogue exists. The source JSON is bounded
to two MiB; the whole publication request is bounded to one MiB. The source uses a five-second operation context, publication ten seconds, and
post-receipt latest local reload a separate bounded five-second context even if
the client disconnects. These are not a reservation, fleet convergence deadline
or guarantee that waiting for a serialized local operation has no latency.

GET returns `schema_version: 1`,
`source: "conditional_sql_policy_publication"`, process/sample identity,
`authorizes_execution: false`, a matched `preview_source`, canonical `candidate`,
`expected: {head, rows_fingerprint}` and required nullable
`restore_from_publication_id`. A null expected head describes an uninitialized
ledger; a present head uses complete exact positive-decimal generation metadata.
The existing preview GET remains local-only; this new GET reads SQL but never
bootstraps, repairs, publishes, restores or reloads it. Optional query
`restore_from_publication_id=<record-UUID>` proposes a complete supported recorded
After snapshot in the current lineage. Null/unavailable archives are not empty
replacement arrays.

POST accepts only exact unique-key JSON, bounded to one MiB for the whole request:
`schema_version`, `operation_id`, `reason`, `expected`, `preview` and required
nullable `restore_from_publication_id`. `preview` is the complete detached
version-1 PreviewRequest, including source/revision preconditions, candidate and
nonempty declared cases. Candidate collections are complete non-null arrays,
at most 256 rows per layer; row identities are at most 255 bytes. Publication
requires exact UTF-8 tenant-ID/row-ID order and omits empty grant tool filters.
A noncanonical candidate is rejected, not silently reordered. Normalize and
re-evaluate explicitly; the standalone preview API retains its raw semantics.
The server re-evaluates without live gates before a fresh SQL CAS. No actor,
force flag, partial patch or caller-supplied execution authority is accepted.
POST rejects any query string; source GET rejects malformed, duplicate or
unsupported query parameters.

A matching same-operation/caller/complete-intent replay returns the original
receipt before current-source or archive checks. A replay lookup miss performs
no mutation and must pass the fresh source/CAS path. Changed operation input or
actor conflicts. A final read-only replay recheck can reconcile a peer that
committed the same operation during fresh validation. A 409 still does not prove
that an earlier concurrent attempt rolled back. Restore additionally verifies its recorded After content and
commits it as a new generation with structured source-record provenance.
Current drift still blocks; this endpoint does not publicly reconcile it.

HTTP 200 returns a `receipt` (original head, operation UUID, replay flag and
nullable restore origin) and separate `local_application`:
`receipt_applied`, `newer_applied`, `pending` or `unavailable`, with separately
nullable captured revision/authority. A reload can fail after commit or observe
a later head. The receipt never means fleet application or execution permission.
The successful response also uses `X-Runkite-Policy-Reload: checked|pending`.
`checked` confirms only a latest-snapshot reload, not that the receipt is still
current; `pending` leaves the known durable receipt intact.

Recorded history may include optional string `restore_from_publication_id` for
restore commits; it is omitted for ordinary older/normal records. Its existing
storage-only authority flags remain false.

Fixed error families include 403 `publication_admin_required`, 415
`publication_content_type`, 413 `publication_too_large`, 422
`publication_invalid`/`publication_restore_unavailable`, 409
`publication_source_changed`/`publication_source_unavailable`/
`publication_conflict`/`publication_drift`/`publication_restore_changed`/
`publication_operation_conflict`, 501 `publication_unsupported`, and 503
`publication_unavailable`/`publication_commit_unknown`. Preserve the exact body
and operation after an uncertain POST; an explicit same-intent retry reconciles
it. Do not reinterpret a timeout as rollback or automatically create a new UUID.
The same actor must authenticate again if access expires. See
[operator flow](admin.md#conditional-policy-publication-and-rollback-unreleased),
[recovery](ops-runbook.md#conditional-policy-publication-and-rollback-unreleased),
[design/limits](internal/policy-publication-and-rollback.md) and
[`spec/openapi-admin.json`](../spec/openapi-admin.json).

<a id="applied-sql-policy-identity-unreleased"></a>

### Applied SQL policy identity (v0.11.0)

Source builds containing [RFE #123](https://github.com/getrunkite/runkite/issues/123)
add optional `policy.overlay_authority` to the Admin Security posture projection,
`overlay_authority` to preview source, and `baseline_overlay_authority` to preview
results. Current enabled servers report `{mode, head}`: `content_only` requires
null head; `sql_publication` includes the same six-field head shape used by
recorded history, with positive exact decimal generation. The applied tuple and
policy revision are captured under one engine lock. GET performs no new SQL
read, repair or provider probe. Disabled posture can omit the field; older
missing fields mean not reported, not a fabricated content-only state.

The existing `policy-v1-` revision format remains unchanged, with durable SQL
authority now inside the hash when bound. An absent ledger remains content-only
until a real participating mutation creates it. Once bound, invalid, nil,
regressing, equal-conflicting, cross-lineage or head/content-drifted replacement
snapshots are rejected while last-good local enforcement remains active. SQL
check/apply freshness is separate. This is not instantaneous fleet revocation.

New preview reports declare required current-server
`candidate_revision_scope: "hypothetical_from_baseline"`. Baseline authority must
match the captured source exactly. The candidate revision is hypothetical and
mints no future publication identity. Readers can support older responses with
both authority fields and scope absent; unknown scope or one-sided authority
must not be silently promoted. Preview still applies/publishes nothing.

History GETs retain `runtime_authority_bound: false` and
`authorizes_execution: false`: they project storage, not the responding process.
B3 alone introduces no mutation. The separate [conditional publication API](#conditional-policy-publication-unreleased) adds Admin writes, with no Review global analogue. See
[operator semantics](admin.md#applied-sql-policy-identity-unreleased) and the
[engineering/limits record](internal/policy-authority-generation.md).
Published v0.10.0 APIs remain unchanged.

<a id="recorded-policy-changes-unreleased"></a>

### Recorded policy changes (v0.11.0)

`GET /admin-api/policy-history?limit=25&cursor=...` and
`GET /admin-api/policy-history/{publication_id}` are Admin-only, no-store reads
under [RFE #121](https://github.com/getrunkite/runkite/issues/121). Published
v0.10.0 lacks them. The separate [conditional publication API](#conditional-policy-publication-unreleased) supplies publication/restore; there is no public drift-reconciliation POST.
Reads do not initialize the ledger, repair SQL or reload the engine.

Both responses declare `schema_version: 1`, source
`durable_sql_overlay_history`, UTC `sampled_at`,
`runtime_authority_bound: false` and `authorizes_execution: false`.
The list includes state `uninitialized`, `recorded` or `drift`, nullable `head`
and `page: {upper_generation, entries, next_cursor}`. Uninitialized has null
head/upper/cursor and an explicit empty entry list. Limit defaults to 25, maximum
100. Opaque cursors are at most 2,048 characters, bind database lineage and fix
an upper generation. The sampled latest head may advance past that bound.

Head fields are `lineage_id` UUID, `generation` canonical decimal string through
MaxInt64, `publication_id` UUID, `content_digest` (`policy-content-v1-` plus
64 lowercase hex), `rows_fingerprint` (`g:...|m:...`) and `committed_at`.
Do not coerce generation to a JavaScript number or treat it as active authority.
The fingerprint includes row timestamps; it is not the content digest.

Entry metadata includes `head`, nullable `parent_publication_id`, `kind`
(`bootstrap`, `grant_upsert`, `grant_delete`, `hitl_upsert`, `hitl_delete`,
`replace`, `reconcile`), `actor: {identity, provenance, auth_mode}`, nullable
`reason`/`operation_id`, and `snapshot_state`/`snapshot_reason`. Actor provenance
is `unknown`, `authenticated` or `internal`; identity/auth mode can be null.
The server supplies provenance, not body/header claims about authentication.
Bootstrap does not attribute earlier row creation; reconciliation acknowledges
observed content without identifying its origin.

Detail includes `entry`, `before` and `after`. An available snapshot pair has
`grants` and `mandatory_hitl` arrays of recorded row content, preserving exact
legacy IDs/scopes/tools. Bootstrap before is null; reconciliation can also lack
prior content. Metadata-only archives return both null with `size_limit` or
`recording_limit`. Null is not an empty overlay pair. The combined archive limit
is 1 MiB; response/read bounds are 2 MiB. No fixed preview row/scope limits are
imposed on displaying an already recorded legacy archive.

400 indicates invalid limit/cursor, 401/403 access denial, 404 missing detail,
409 stale lineage/cursor requiring manual reload, 501 unsupported backend and
503 unavailable/bounded read. Historical metadata establishes neither current
local application nor fleet convergence. See the generated Admin schema,
[Admin guide](admin.md#recorded-policy-changes-unreleased) and
[transaction/rollout record](internal/policy-history-foundation.md).

<a id="policy-preview-unreleased"></a>

### Policy preview (v0.11.0)

`GET /admin-api/policy-preview` and `POST /admin-api/policy-preview` are
Admin-only, no-store operations in source builds containing RFE #117, absent
from published v0.10.0. Normal cookie authentication and POST CSRF checks apply.
No Review route is added. GET reads the active local engine snapshot, never
reloads SQL, and reports schema version 1, source `active_http_process_policy`,
`instance_id`, `sampled_at`, `preview_only: true`, `authorizes_execution: false`,
`source_digest`, `policy_revision`, `overlay_digest`, `overlays`, `remote_policy`
and the always-present string `remote_policy_revision` (possibly empty).
Only the applied grants/mandatory-HITL overlay pair is exported; configured
baselines and predicates remain private and bound into the source digest.

POST uses this envelope. Send both replacement arrays and at least one case:

```json
{
  "schema_version": 1,
  "expected_source_digest": "<GET source_digest>",
  "expected_policy_revision": "<GET policy_revision>",
  "candidate": {"grants": [], "mandatory_hitl": []},
  "cases": [{"id": "declared-read", "input": {
    "stage": "tool.call", "tenant_id": "example-tenant",
    "principal": "declared-principal", "agent_id": "example-agent",
    "connector": "example-connector", "tool": "read", "args": {}
  }}]
}
```

Case stages are `tool.call`, `connector.session` and `run.create`. Optional
`baseline_remote` and `candidate_remote` each declare `contract_revision` and
`effect` (`allow`, `deny`, `pending`), optionally `reason_code`/`rule_id`.
The revision must explicitly match the captured remote contract, including
`""` for an unversioned contract. No webhook is contacted. Reaching one without
its fixture yields `status: "indeterminate"` with no effect. Local short-circuit
denials can remain determinate. Fixtures are assumptions, not live evidence.

The response repeats process metadata and contains `preview`: schema version 1,
`preview_only: true`, `applied: false`, `authorizes_execution: false`,
`evaluation_scope: "active_policy_evaluator"`, exact source/baseline/candidate
identities, per-layer `diff` lists (`added`, `removed`, `changed`) and ordered
paired case outcomes. `omitted_live_gates` explicitly lists `admission`,
`audit_persistence`, `credentials`, `tool_execution` and `fleet_rollout`.
An overlay digest starts `preview-overlays-v1-`; a source digest starts
`preview-source-v1-`; effective policy revisions start `policy-v1-`.
All use a 64-character lowercase SHA-256 suffix. Source identity binds separate
raw layers even when effective content is unchanged. No report authorizes a run.

The strict parser preserves JSON numbers and rejects unknown/duplicate schema
keys and ambiguous rows. Limits: 1 MiB request, depth 32, 1..256 cases, 256 rows
per overlay list, 64 KiB argument JSON, 256-byte scope/metadata strings and 128
unique tool entries per filter. Candidate/active overlay rows need unique,
nonempty IDs. Unsupported or oversized active sources are refused for preview
without changing live enforcement. GET/POST 409 indicates source changed or
unavailable; explicitly reload and review again. Other statuses include 413
(oversize), 415 (JSON required), 422 (invalid) and 503 (interrupted).
See the generated Admin schema and [setup/workflow](admin.md#policy-preview-unreleased).
Transactional publication/history/rollback are not implemented by these routes.

<a id="security-posture-unreleased"></a>

### Security posture (v0.11.0)

`GET /admin-api/security-posture` returns a read-only, no-store Admin projection
with `schema_version: 1`, `scope: http_process`, `instance_id`,
`instance_started_at` and `sampled_at`. It is not a public/runner/Review endpoint
and grants no permissions. Published v0.10.0 does not contain this report.

`policy` reports `configured`, local `state`, `source`, `reason_code` and optional
active `revision`. `overlays` reports interface support, `recent`, `stale`,
`unavailable`, `unknown`, `disabled` or `unsupported` state, source/reason,
`freshness_window_seconds`, applied revision/fingerprint, last attempt and its
outcome, `last_successful_check_started_at`, `last_successful_check_at` and
`last_applied_at`. The 60-second window uses check start; completion is reported
separately, and unchanged successful checks do not change apply time.

`audit` separates required/attached/enforcement configuration from `last_write`.
That observation has a result (`not_observed`, `succeeded`, `failed` or `unknown`),
optional `started_at`, completion `observed_at`, `policy_revision`, prior
success/failure times and `clock_anomaly`. Missing auditor wiring does not invent
a write. `action_evidence` describes configured capture and supported-store
wiring. `backend` booleans are interface support, never connectivity health.

`caller` describes authenticated/strict-permission state, `management_access`
(`explicit_admin`, `legacy_unrestricted` or `open`) and
`can_manage_governance`. `workers` remains unknown without an observation feed;
`required_assignment_identity_version: 1` is a requirement, not an observed
worker version. `qualification` remains unknown. The response excludes raw
policy rows, credentials, tenant conversations, destinations and raw errors.

Treat a missing/future report as unknown and replace complete snapshots by
responding process. Reading performs no SQL refresh or synthetic persistence
probe. See the generated Admin schema, [Admin guide](admin.md#security-posture-unreleased)
and [engineering record](internal/effective-security-posture.md).

<a id="connector-destination-metadata-unreleased"></a>

### Connector destination metadata (v0.11.0)

Connector list and detail responses under `/internal/connectors` and
`/admin-api/connectors` can include an optional `destination_policy` summary:

```json
{
  "destination_policy": {
    "name": "private-mcp",
    "revision": "network-1",
    "proxy_mode": "direct",
    "scope": "mcp_oauth_http"
  }
}
```

These four fields describe a supported configured profile on the responding
replica. The summary omits destination hosts, private ranges, resolved addresses
and credentials, and performs no network probe. Admin labels this metadata
**Configured**, which establishes neither reachability nor health or fleet
rollout. Missing or unsupported metadata is **Not reported**; older servers may
omit the field, so absence does not prove that no profile exists.

The opt-in profile binds connector MCP and OAuth HTTP routing and adds
`target-v5-` managed approval identity. Existing no-profile target descriptors
are unchanged. Published v0.10.0 artifacts do not contain this contract. Upgrade
every HTTP replica to a qualified matching build before enabling it. Follow
[connector setup and limits](connectors.md#connector-destination-policy-unreleased)
and the generated Admin/internal OpenAPI schemas for the supported fields.

<a id="tools-only-connector-profile-unreleased"></a>

### Tools-only connector profile (v0.10.0)

The existing run-bound MCP proxy honors optional `mcp.tools_only: true`.
It admits only `initialize`, `notifications/initialized`, `ping`, `tools/list`
and `tools/call`. Unsupported requests, including inbound `server/discover`,
receive HTTP 200 with JSON-RPC `-32601`; unsupported notifications receive HTTP
202 with an empty body. Normal runner/session authorization still applies.
This is a connector configuration option, not a new public endpoint.

Initialization exposes only the upstream's tools capability with no
`listChanged`; tool content is not inspected. The profile adds no outbound SDK
method gate or raw-SSE parser. Existing session tokens are not revision-bound,
but each new proxy request still checks its configured profile. A separate
session request can already have acquired credentials before a method is
rejected locally. Connector list/detail projections add `mcp_tools_only`, used
by Admin's **Tools only** badge. An omitted/false setting keeps existing
fingerprints. Without a destination policy, tools-only opt-in uses `target-v4-`
and matching managed approval targets; the v0.11.0 destination profile adds
the `target-v5-` layer described above.
See [configuration and rollout](connectors.md#tools-only-mcp-profile-unreleased).

Laptop proof for the governance announce bar: `make smoke-governance`.

<a id="managed-connector-action-readers-unreleased"></a>

### Managed connector action readers (v0.7.0)

v0.7.0 adds SQL-only Admin readers:
`GET /admin-api/connector-actions` and
`GET /admin-api/connector-actions/{actionID}`. Capture requires
`policy.action_evidence` and required audit. The managed MCP response header
`X-Runkite-Connector-Action-Id` identifies the request attempt; existing pending
approval `action_id` semantics are unchanged. Lists return a bounded array and
`X-Next-Cursor`; detail returns `action`, `events`, `run_available` and optional
`events_truncated`. See [Admin API](admin.md), the generated Admin specification,
and the [operator manual](../site/support/connector-actions.html).

<a id="operation-investigation-unreleased"></a>

### Operation investigation (v0.11.0)

[RFE #138](https://github.com/getrunkite/runkite/issues/138) adds four read-only
metadata projections in source. Published v0.10.0 does not include them;
bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime release remains
pending.

```text
GET /admin-api/operation-investigations/pending-actions/{id}?tenant_id={tenant}
GET /admin-api/operation-investigations/connector-actions/{id}?tenant_id={tenant}
GET /review-api/operation-investigations/pending-actions/{id}
GET /review-api/operation-investigations/connector-actions/{id}
```

GET and HEAD are accepted; HEAD performs the same authorized reads without a
response body. IDs are opaque, including versioned pending IDs, at most 256
UTF-8 bytes and without slash, backslash, controls, `.` or `..`.
Admin requires verified explicit
Admin and exactly one `tenant_id`, even under legacy/default-open Admin settings.
Review requires verified tenant governance read authority and needs no query;
an optional `tenant_id` must exactly match its authenticated tenant.
Tenant selection never widens that authority. No other query is supported.
Responses use `Cache-Control: no-store`, a five-second read deadline and fixed
generic errors. Existing detail reads and approval mutations retain their own
authorization.

The typed allowlist omits arguments, free-form reasons, requester identity,
conversations and global leases for both Admin and Review, including approvers.
Approval state remains separate from each attempt. Related-attempt discovery
scans at most 100 candidates plus one lookahead and retains at most 20 matches,
including the connector-action anchor. Caps, unsupported/failed sources and the
nontransactional sample are explicit; this is not full history. Exact original
identity is required for joins and run recovery. App-owned correlation IDs are
not looked up as managed runs.

`recorded_bindings_match` describes local recorded-binding observations, not
current authorization. Current tool schema is always `not_checked`; GET performs
no discovery, provider/PDP call, credential resolution, approval mutation or
continuation. The next-step owner is advisory. See the
[operator guide](../site/support/operation-investigation.html) and
[design and completeness limits](internal/operation-investigation.md).

<a id="scoped-evidence-export-unreleased"></a>

### Scoped evidence export (v0.11.0)

CPH-08 under [RFE #140](https://github.com/getrunkite/runkite/issues/140)
adds Admin-only, metadata-only NDJSON evidence collection for one exact
investigation. Bounded local qualification passed. PR #141 merged as `5c56189d`
after all 19 hosted checks passed. A separate
[native Chrome Save qualification](internal/browser-evidence-save-qualification.md)
passed under RFE #144, including actual file/server-byte equality. Runtime release
remains pending. Published v0.10.0 has no export. It is separate from usage CSV, trace export and the durable
action-event push outbox.

```text
GET /admin-api/operation-investigations/pending-actions/{id}/export?tenant_id={tenant}
GET /admin-api/operation-investigations/connector-actions/{id}/export?tenant_id={tenant}
```

Verified explicit Admin and exactly one nonempty tenant selection are mandatory,
including in legacy/default-open mode. Opaque ID validation matches investigation.
The raw query is capped at 1,024 bytes. Request bodies, cursors, offsets, alternate formats, custom time windows and all
other query parameters are rejected.
GET and HEAD perform the same authorized collection; HEAD returns no body. Review has no export route. Every request
is independently authorized and returns one batch; no resumable cursor is issued.

The response is `application/x-ndjson`, with a fixed attachment filename,
`Cache-Control: no-store` and `X-Content-Type-Options: nosniff`. It contains a
manifest, the typed investigation summary, per-action source/event records and
exactly one mandatory final `completeness` record. All lines end in LF. The last
record carries prefix byte/count/digest evidence and separate
`collection_complete` and `history_complete` fields. The latter is always false.
A client must verify the terminal, scope, counts and exact preceding UTF-8 bytes
before enabling Save. HTTP success or a valid prefix is insufficient. Partial
collections retain explicit reason codes and cannot be described as full history.

The collection deadline is five seconds. Fixed bounds are 1 MiB for the decoded
NDJSON file, 1,000 retained event records, 200 retained per action and 20 action sources; the reused
investigation scans at most 100 candidates plus a lookahead. Source versions and
original identities are revalidated. Missing, changed, unavailable, capped or
inconsistent sources stay explicit. Generations, versions, event sequences and
RPC codes retain exact decimal strings. Event kind keeps decision, dispatch and
observation distinct; per-action sequence order is not a global timeline.

Browser Fetch may transparently decode HTTP content encoding. The UI applies
`Content-Length` preflight/equality to absent or identity encoding. Coded responses
retain the decoded 1 MiB stream cap and mandatory terminal/digest checks; encoded
HTTP transfer length is not a decoded file-length assertion. The origin response
is uncompressed NDJSON with its explicit length.

The retained-event cap is not a total raw-read limit. At most 20 sources can each
return 201 event rows including lookahead, or 4,020 returned source rows. Discarded
changed/pruned sources can consume read work without contributing retained
events. `source.rows_read` reports known returned rows, not database-internal
scans or locks; fixed database cost is not claimed.

`window_start` is null. The server-captured exclusive `window_end` is a filter,
not a transaction snapshot: older rows may commit later and retained sources may
be pruned between reads. The complete response is buffered before publication;
a later transport disconnect still lacks a valid received terminal. A digest
checks bytes against the unsigned terminal, not external provenance or business
success. No raw arguments, results, identities, conversation, credential, provider
URL, cleanup/claim token or provider diagnostic is projected. Source metadata
can still be sensitive. See [operator handling](../site/support/evidence-export.html)
and [decisions and qualification](internal/scoped-evidence-export.md).

<a id="managed-mcp-target-binding-unreleased"></a>

### Managed MCP target binding (v0.7.0)

Managed connector tool calls pin their configured MCP target before policy and
approval consumption. v0.7.0 introduced the `target-v1-` SHA-256 fingerprint in
`target_revision` on pending actions and recorded attempts. Later optional
profiles add versioned descriptors; the v0.11.0 destination profile uses
`target-v5-` without reinterpreting earlier versions. An approved capability
matches that target as well as the tenant, agent, original run incarnation,
generation, connector, tool and exact arguments, including when evidence capture
is off. Changing the target produces a different pending action, with fresh
review required. Admin and Review refuse approval of missing, invalid or changed
managed target bindings with HTTP 409. Approval does not execute a tool.

The fingerprint covers the endpoint, transport, nonsecret auth configuration,
secret reference locator, tool filters and optional operator `mcp.revision`.
It excludes credential values. Rotating the value at the same secret reference
does not change the fingerprint. It does not attest the remote implementation,
tool schema or credential's resolved principal. Bump `mcp.revision` when a remote
contract changes without a configuration change. Keep all descriptor fields
nonsecret; URLs with userinfo or recognized credential query parameters are
refused for managed target binding.

Standalone expiring `/governance/decide` operations retain their existing
app-owned contract and omit `target_revision`. Historical managed rows remain
readable but cannot authorize another operation without fresh review. See the
[upgrade procedure](ops-runbook.md#connector-target-revision-upgrade) and
[design rationale](internal/target-bound-approvals.md).

<a id="tenant-review-api-unreleased"></a>

### Tenant Review API (v0.7.0)

`/review-api` is distinct from global `/admin-api`. Primary authentication must
supply explicit identity, tenant and `governance:read` or `governance:approve`.
It provides session GET/POST/DELETE, pending-action list/detail/approve/deny and
connector-action list/detail. Approve implies read; read-only replies omit pending
arguments, and both projections omit free-form reason text. Conversation data
and privileged Admin controls are outside this surface.

Review lists default to 50, cap at 100, use one-row lookahead and
`X-Next-Cursor`, and refuse cursor/offset combinations. An ordering cursor is not
an authority token. Foreign tenant selection is forbidden and foreign IDs return
404. Mutation bodies accept empty or `{}` only. Review-cookie mutations require
CSRF. See the Review-tagged operations in `spec/openapi-admin.json` and
[operator manual](../site/support/tenant-review.html).

### Custom Routes
```
*      {mount}/*                  Reverse-proxied to custom_routes.url (default mount `/custom`); mount prefix stripped; X-Runkite-* identity headers injected
```

### Cron Scheduler
```
GET    /internal/cron              List configured cron schedules (name, agent_id, expression, timezone, enabled)
GET    /admin-api/cron             Global Admin schedule definitions; optional history and preview projections
```

v0.10.0 Admin clients can request `include_preview=true` to add
`next_fire_preview`, independently of the existing `include_history=true`.
With neither flag, the API keeps the definition-only response and cost;
history-only adds no preview; preview-only adds no thread/run history fields or lookups. Both flags
combine the projections. `/internal/cron` is unchanged.

Each preview has a UTC `computed_at` shared across that response and a `status`:
`scheduled`, `disabled`, `invalid_expression`, `no_future_fire` or
`relative_interval_unavailable`. Optional `next_fire_at` is a UTC calendar
boundary strictly after the computation time. `effective_timezone` and
`timezone_fallback` describe the parser's applicable timezone outcome. Fallback
is flagged when an invalid configured zone actually drives UTC; an explicit
expression timezone can override it without that flag. `@every` gets no invented
next time because the projection does not read an interval anchor. Disabled,
invalid-expression and relative-interval statuses omit next-time/timezone claims.

Preview uses the scheduler's shared pinned parser, not browser cron logic.
It does not claim a fire, reserve work, query a skip ledger or guarantee
dispatch. See [the preview contract](internal/cron-next-fire-preview.md) and
[Cron operations](../site/support/cron.html#next-fire-preview).

### Retention

Disabled by default -- runs and checkpoints persist forever until an explicit `DELETE /threads/{id}`, until you configure one or more of these in `langgraph.json`:

```json
{
  "retention": {
    "runs_max_age": "720h",
    "checkpoints_keep_last": 50,
    "cron_claims_max_age": "168h",
    "terminal_hook_claims_max_age": "168h",
    "webhook_dead_letters_max_age": "168h",
    "interval_minutes": 60
  }
}
```

A background loop (same pattern as the cron scheduler) runs immediately on startup and then every `interval_minutes` (default 60) and, for whichever fields are set:
- `runs_max_age` -- deletes TERMINAL runs (`success`/`error`/`interrupted`/`timeout`; `pending`/`running` are never touched regardless of age) whose `updated_at` is older than this duration.
- `checkpoints_keep_last` -- keeps only this many most recent checkpoints per thread in runkite's own `thread_checkpoints` table, deleting older ones. Never touches a thread's current-state snapshot (`threads.values_json`), only its history.
- `cron_claims_max_age` -- deletes old rows from the cron scheduler's fire-dedup table.
- `terminal_hook_claims_max_age` -- deletes old rows from the multi-replica terminal-webhook exactly-once claim table. Only written when webhooks (or other hook sinks) are configured.
- `webhook_dead_letters_max_age` -- deletes webhook dead-letter rows whose `failed_at` is older than this duration.

Each field is independently optional; setting none of them is the same as omitting `retention` entirely. Applies across every tenant (a deployment-wide policy, not something an individual caller sets).

**Known limitation**: `checkpoints_keep_last` only prunes runkite's own `thread_checkpoints` table, used in **proxy mode** (the TypeScript runner, or a Python runner without direct DB access). In **direct mode** (the common Python + Postgres production setup), the runner's checkpointer is LangGraph's own `AsyncPostgresSaver`, which manages its own tables (`checkpoints`, `checkpoint_blobs`, `checkpoint_writes`) independent of runkite's `state.Store` -- this retention feature does not clean those up. LangGraph itself doesn't ship a built-in TTL for its own checkpointer tables either; a direct-mode deployment needing this today would run its own periodic `DELETE` against LangGraph's schema directly.

### Run Timeout

Disabled by default -- a hung agent (alive but stuck, e.g. an infinite tool-call loop) stays `pending`/`running` forever unless a client cancels it, until you configure:

```json
{
  "run_timeout": {
    "max_duration": "30m",
    "interval_seconds": 15
  }
}
```

A background loop runs immediately on startup and then every `interval_seconds`
(default 15) and forces any `pending`/`running` run whose `created_at` is older
than `max_duration` to status `timeout`. The v0.6.0 path uses the existing
completion transaction to commit that status, its current attempt generation
and thread release together. The thread becomes `idle` when no other active run
owns it; its previous conversation values remain. Matching delivered usage can
be recorded on the run, while unfinished conversation output is discarded.

Finalization releases usage holds, closes the event broker and uses the same
`on_error` hook path as a failed run. Queue removal follows successful
finalization, and the runner receives a cancellation signal. If finalization
fails after commit, the stored timeout remains authoritative and its queue lease
is retained for ordinary reclaim to retry; runner notification is attempted.
Errors are returned to the sweep loop and logged. Multiple replicas share one
durable transition winner, so only newly applied timeouts increment its count
and transition metrics. See the
[recovery design record](internal/ha-recovery-validation.md#timeout-uses-the-same-atomic-terminal-transaction).

Distinct from crash reclaim (heartbeat lease): reclaim covers a **dead** runner; this covers a **live** one that never finishes. `max_duration` is required for the section to take effect -- absent/empty/invalid disables the sweep entirely. Applies across every tenant (deployment-wide policy).

### Health & Observability
```
GET    /health                     Returns {"status": "ok"} (unconditional, kept for backward compat)
GET    /livez                      Same as /health, under the Kubernetes-conventional name
GET    /readyz                     Actually checks store + transport connectivity -- see below
GET    /metrics                    Prometheus metrics (outside client auth; optional RUNKITE_METRICS_TOKEN)
```

Metrics exposed: `runkite_http_requests_total`, `runkite_http_request_duration_seconds`, `runkite_runs_total`, `runkite_run_duration_seconds`, `runkite_active_runs`, `runkite_queue_depth`, `runkite_active_sse_connections`. HTTP path labels are normalized (UUIDs and resource IDs become `{id}`) to keep cardinality bounded.

`/livez` and `/health` deliberately never fail just because a downstream dependency is unreachable -- restarting this process doesn't bring Postgres back, so a liveness check that reflects dependency health only turns a transient DB outage into a pointless restart-crash-loop. `/readyz` is the one that actually round-trips the state store and job queue (`state.Store.Ping` / `transport.JobQueue.Ping`), and also the event/cancel broker when that's a genuinely separate connection from the queue's own (only the Kafka-queue + Redis-broker/cancelbus combination, since every other pairing shares one connection already covered by the queue check). Returns `503` with a per-dependency `checks` object identifying exactly which one failed, `200` otherwise:

```bash
curl http://localhost:2026/readyz
# {"status":"ready","checks":{"store":"ok","queue":"ok","event_broker":"ok","cancel_broker":"ok"}}
```

Point a load balancer's health check (and Kubernetes' own `readinessProbe`) at `/readyz`, not `/health` -- that's the actual point of the distinction: stop routing traffic to a replica whose database connection died, without also killing/restarting a replica that's otherwise perfectly healthy. `docker-compose.yml` and `docker-compose.multi.yml` both do this already.

### Graceful Shutdown

On `SIGTERM`/`SIGINT`, the control plane stops accepting new work and drains what's already in flight instead of exiting immediately: background loops (queue-depth poller, stale-job reclaimer, cron scheduler, retention, run timeout, store TTL sweep) stop right away since none of them serve a live client request, then the HTTP server stops accepting new connections and lets in-flight requests -- including long-lived SSE run/thread streams and `/runs/wait` -- finish on their own, then the gRPC bridge does the same for in-flight runner RPCs, and finally telemetry is flushed and the store is closed. Live-verified: a `/runs/wait` request that started 2s before `SIGTERM`, for an agent that takes ~6s total, still completes with `"status": "success"` after the signal, rather than being cut off (`test/e2e/graceful_shutdown_test.go`).

The whole sequence has a 15s budget. A runner's `WatchCancels` stream is intentionally long-lived (open for the runner's whole lifetime, not per-run) and will not close on its own just because the control plane is shutting down, so the gRPC side of the drain races `GracefulStop()` against that same 15s budget and force-stops any RPCs still open past it -- in practice this means a shutdown with a connected runner reliably takes close to the full 15s, not near-zero, and that's expected rather than a bug. This is why `docker-compose.yml` and `docker-compose.multi.yml` both set `stop_grace_period: 30s` on the control plane service(s): Compose's own default (10s) would send `SIGKILL` before this budget is ever used. A Kubernetes deployment should set `terminationGracePeriodSeconds` to at least 20-30s for the same reason (its own default of 30s already covers this).

`ReadHeaderTimeout` (10s) and `IdleTimeout` (120s) are set on the HTTP server to close slow-header (Slowloris-style) connections and stale keep-alives; `ReadTimeout`/`WriteTimeout` are deliberately left unset, since either would silently kill a legitimately long-lived SSE/WebSocket/long-poll connection well before this project's own use cases (a multi-minute agent run streamed live) are done with it.

### Logging

`LOG_LEVEL` (`debug`|`info`|`warn`|`error`, default `info`) and `LOG_FORMAT` (`text`|`json`, default `text`) are the same two env vars, with the same values, on the control plane binary and both runners -- set them once in your process manager / container env and every component picks them up consistently.

```bash
LOG_LEVEL=debug LOG_FORMAT=json ./runkite serve --config examples/echo_agent/langgraph.json
LOG_LEVEL=debug LOG_FORMAT=json python -m runkite_runner.worker --config examples/echo_agent/langgraph.json
LOG_LEVEL=debug LOG_FORMAT=json npx runkite-runner --config examples/echo_agent/langgraph.json
```

`json` is the shape a log aggregator (Datadog, Grafana Loki, an OTel Collector's log pipeline, etc.) expects -- every existing log call already passes structured fields (`run_id`, `thread_id`, `error`, ...), so switching the output format is the whole change; no call sites needed touching to get this. `text` (the default) is unchanged from before these env vars existed, so nothing regresses for anyone not setting them.

- **Go control plane**: built on `log/slog`; `LOG_FORMAT=json` swaps in `slog.NewJSONHandler`.
- **Python runner** (LangGraph + all 4 framework adapters -- CrewAI, LlamaIndex, AutoGen, plain LangChain): a minimal stdlib-only JSON formatter, no new dependency.
- **TypeScript runner**: a small logger module (`src/logger.ts`) replacing raw `console.log`/`console.warn`/`console.error` calls; `Error` args are serialized into `{name, message, stack}` in JSON mode instead of being lost to `String(err)`.

### Distributed tracing (OpenTelemetry)

Disabled by default -- zero overhead, no background connection attempts -- until you set `OTEL_EXPORTER_OTLP_ENDPOINT` (or `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`):

```bash
OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4317 \
OTEL_SERVICE_NAME=runkite \
./runkite serve --config examples/echo_agent/langgraph.json
```

Runkite selects an existing OTLP exporter and uses its SDK-supported settings
for endpoint, authorization headers, TLS, compression and timeout. Set the
trace-specific endpoint/protocol variables when a backend needs an exact HTTP
path. The default protocol is gRPC. The current Go and Python HTTP exporters
send protobuf; the current TypeScript HTTP exporter sends JSON. Its HTTP branch
does not switch encoders when labelled `http/protobuf`. Use `http/json` for
that runner and `http/protobuf` for Go/Python when configuring Langfuse. The
SDKs do not offer identical environment/resource behavior. Follow the
[Langfuse recipe](langfuse.md) for the complete traces URL, receiver headers and
data boundary; no additional exporter or backend is embedded.

With tracing configured, HTTP requests use `otelhttp` server spans and the
gRPC bridge uses `otelgrpc` spans for runner RPCs. The plane starts a
`run` child with `run.id`, `thread.id`, `graph.id` and terminal
`run.status` attributes. Its real W3C `traceparent` travels in
`RunAssignment.trace_context`. Runners open `runkite.run` under that
context, with a default service name of `runkite-runner`. The active plane
span handle is process-local; restart or completion on another replica does
not establish a complete original span. Durable run state remains authoritative.

When connector policy is enabled, Decide adds a `policy.decide` event on
the active span with effect, reason code and run/agent/connector/tool metadata.
Python LangGraph, plain LangChain and TypeScript LangGraph.js callbacks add
`runkite.llm` / `runkite.tool` children. CrewAI and LlamaIndex have
adapter-specific event/instrumentation hooks. These built-in observers omit
normal prompt/completion and tool input/output bodies; names, exceptions and
application or third-party instrumentation can still contain sensitive data.
They do not automatically supply GenAI token/cost measurements or translate
Runkite threads/principals into a backend's sessions/users.

Graceful exporter shutdown flushes ended spans when possible. Abrupt process
loss and receiver failures can drop telemetry. OTLP trace delivery does not
replace durable audit or metering, prove a business effect, or export stdout
logs merely because `LOG_FORMAT=json` is set.

### LangGraph SDK Compatibility
```
POST   /assistants/search          Alias for /agents/search
GET    /assistants/{id}            Alias for /agents/{id}
GET    /assistants/{id}/schemas    Alias for /agents/{id}/schemas
```

<a id="approval-and-security-operations-unreleased"></a>

## Approval and security operations (v0.7.0)

v0.7.0 extends pending-action responses with
`requester_identity`, `required_approvals`, `exclude_requester`, `approval_count`,
`approvals[]` (exact reviewer identity and `reviewed_at` on detail),
`policy_revision` and optional `tool_revision`. A successful approve returns the
current row and can remain `pending` until quorum. Managed approvals must match
arguments, run incarnation/generation, target, configured policy and optional
observed schema. Standalone decisions keep their app-owned execution, but changed
separation/quorum plans require fresh review. Obsolete status polling returns
HTTP 200 with `status: rejected` and `reason_code: approval_requirements_changed`,
including a formerly approved row; it does not authorize execution.

Run response metadata documents the typed `run_manifest` snapshot, including
`principal.verified_identity`. Current source sets this marker only for an
explicit identity verified by the primary authentication provider. An identity
string, fallback display name or legacy manifest without the marker cannot
supply requester-exclusion authority. Run creation input cannot grant itself
verified requester status. OpenAPI checks both the Go fields and the actual
public/Admin metadata schema references.

New metadata/lifecycle routes use existing authentication:

- `GET /admin-api/action-deliveries?tenant_id=...`: explicit tenant, optional
  `status` (`pending`, `delivered`, `dead_letter`), `sink_id`, `limit` 1..100
  (default 50), `offset` 0..10000. Offset paging has no cursor guarantee.
- `POST /admin-api/action-deliveries/{id}/retry?tenant_id=...`: empty body or `{}`;
  queue an owned dead letter under its same ID. Response is status/message; no
  tool operation is retried.
- `GET /admin-api/credential-leases?tenant_id=...`: explicit tenant, at most 100
  lifecycle metadata rows. `GET /admin-api/credential-leases/{id}?tenant_id=...`
  reads one exact opaque `cred-...` reference.
- `POST /admin-api/credential-leases/{id}/{operation}?tenant_id=...`: `operation`
  is `renew` or `revoke`, body empty or `{}`. Uses the stored original owner and
  provider binding. An unconfirmed operation returns an error; inspect metadata.
- `GET /review-api/credential-leases` and `GET /review-api/credential-leases/{id}`:
  own-tenant read-only metadata using primary review roles or a separate Review
  session. No tenant override or Review renewal/revocation endpoint exists.

Admin routes retain global Admin authentication and cookie CSRF. Review remains
flat-tenant scoped. Lease JSON omits encrypted cleanup handles and all credential
values. Delivery JSON excludes claim-token authority; exported payloads contain
typed action/event metadata only. Unsupported storage/configuration returns 501;
missing/foreign records return 404; conflicts or unconfirmed operations must not
be automatically replayed. See generated [Admin OpenAPI](../spec/openapi-admin.json)
and the [upgrade procedure](ops-runbook.md#security-completion-upgrade).
