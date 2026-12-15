# Trust & governance

Runkite is a control plane. Security that fits is **governance of the plane**: who can run which agent, with which connectors/tools/secrets, with kill-switches, break-glass, budgets, and an audit trail — self-hosted. (Admin Spend + FinOps alerts/export/holds/routing ship on SQL; full BI warehouse / multi-currency stay out of scope.)

This page documents the trust boundary and what is (and is not) enforced today. It deliberately under-promises.

**Announce bar (verify, don’t rebuild):** run-binding, connector policy deny + durable audit, Admin audit search, and connector HITL (pending → approve → one-shot retry) are exercised by `make smoke-governance` on Postgres. That smoke is the laptop proof for those exits — not Mongo parity, not in-graph tool sandboxing, not a paid cloud soak, and not a full FinOps BI warehouse (Admin Spend on SQL is separate).

**Admin UI (SQL):** `/admin/grants`, `/admin/mandatory-hitl`, `/admin/pending`, `/admin/kill`, `/admin/break-glass`, `/admin/audit`. See [Admin UI](admin.md#governance-pages-sql-backends).

**In-process tool decide:** `POST /governance/decide` answers one tool call for an app that keeps its own model loop. It does not create a thread or a run, so Admin Threads and Runs stay empty for that app. Grants, argument predicates, mandatory HITL, the pending queue, and configured audit apply. Kill switches, break-glass, and spend caps do not. The app executes the tool after allow, or after the pending row is approved.

The independent Python and JavaScript/TypeScript `runkite-governance` packages
bring that decision boundary into an existing application. They do not require a
runner or an MCP connector. Operators configure primary app authentication, SQL
approval storage and matching policy names on the plane; the app supplies trusted
identities and retains execution responsibility. Follow the
[app-owned governance walkthrough](app-owned-governance.md) for setup, Admin and
Review steps, verification and troubleshooting.

## Trust boundary

```
Clients (SDK / HTTP / Admin UI)
        │  Agent Protocol + client auth
        ▼
┌─────────────────────────────┐
│  Runkite control plane      │  ← enforcement surface
│  auth · tenants · runs      │
│  connectors · MCP proxy     │
│  store/vector proxy         │
└───────────┬─────────────────┘
            │ Runner Protocol (gRPC) + /internal/* HTTP
            ▼
        Runners (framework code, LLM calls, native tools)
```

**What the plane always sees:** client identity (when auth is configured), run create/cancel/stream, job dispatch/fencing, connector session minting, MCP proxy forwards, proxy-mode store/vector calls.

**Data the plane handles:** managed-run input, streamed/final output, thread
values and opaque checkpoints can contain chat text, tool arguments and tool
results. They are not automatically redacted merely because built-in tracing is
metadata-only. Treat the state store, event broker, backups and Admin access as
access to those payloads.

**What the plane does not automatically observe:** every model-provider HTTP
request or response, framework-native tool bodies that bypass connectors, and
direct-mode Postgres/pgvector access from the runner. Runkite does not proxy model
HTTP by default or inspect prompts for safety/PII. Its built-in OTLP spans carry
metadata rather than full prompt/completion capture; `LOG_FORMAT=json` separately
controls stdout log formatting.

**Execution ownership:** an app-owned Decide call has no managed run and an
allow is not evidence of execution. The managed AI SDK runner creates
actual Threads/Runs, but local tools still need real connector gates for policy
enforcement. Cancellation cannot undo completed effects, and trailing usage can
arrive after the plane has settled a cancellation. See
[integration guidance](client-sdk.md#choose-who-owns-execution).

<a id="applied-sql-authority-generation-unreleased"></a>

## Applied SQL authority generation (v0.11.0)

CPH-04B3 under RFE #123 adds the applied durable SQL tuple to the existing policy
hash, so after local application SQL content A-to-B-to-A cannot revive the
original revision. This reaches existing approval/cache/action/dispatch identity
consumers while retaining the `policy-v1-` wire format. The prefix is not an
attestation. An uninitialized ledger remains explicit content-only compatibility
until a real mutation; after binding, malformed/regressing/conflicting or
head/content-drifted snapshots cannot replace last-good local enforcement.

Stale replicas can still enforce their earlier applied state. Generation is not
instant fleet revocation, proof of actual PDP rules, config-file ABA protection
or safe full-database backup restore/restart. B3 itself adds no mutation control;
[conditional publication](#conditional-publication-and-content-rollback-unreleased) is a separate surface. Audit/export callbacks can precede a final changed-revision veto;
recorded evaluation is not proof of returned permission or effect. See
[Admin observations](admin.md#applied-sql-policy-identity-unreleased),
[rollout](ops-runbook.md#sql-policy-authority-generation-unreleased) and
[design/limits](internal/policy-authority-generation.md). Published v0.10.0
retains the earlier path.

<a id="durable-overlay-history-boundary-unreleased"></a>

## Durable overlay history boundary (v0.11.0)

CPH-04B2 under RFE #121 adds an internal conditional SQL replacement and ledger
shared by every immediate grant/HITL writer, plus Admin-only GET history. A
lineage/generation/record ID describes a durable commit, not active policy or
execution authority. B2 alone did not bind generation into runtime consumers;
[applied SQL binding](#applied-sql-authority-generation-unreleased) now addresses
that local SQL guarantee separately.

Head and both overlays load consistently; reads never initialize/repair the
ledger or probe providers. Bootstrap/reconcile provenance cannot reconstruct
original authorship. Application-managed history is not tamper-proof against a
database administrator. Cooperative locking does not fence old binaries or
out-of-band SQL; observed drift blocks upgraded writes until explicit internal
acknowledgement, without adding a runtime drift-deny gate. History has no
mutation authority or Review route. Separate conditional publication/restore does
not publicly reconcile drift. See
[Admin semantics](admin.md#recorded-policy-changes-unreleased),
[upgrade](ops-runbook.md#policy-history-foundation-unreleased) and
[design/qualification record](internal/policy-history-foundation.md).
Published v0.10.0 does not include this foundation.

<a id="app-owned-review-revision-fence-unreleased"></a>

## App-owned review revision fence (v0.11.0)

CPH-04B1 binds expiring app-owned pending rows to the exact policy revision that
returned pending. Creation, review and active-row polling cannot silently reuse
that row after a different local policy becomes active. Legacy unbound records
need fresh submission/review; no historical author or authority is reconstructed.
This adds no managed run, target/schema binding, tool execution or SQL migration.

Polling compares current local revision and review plan, without calling a PDP
or re-evaluating grants. It does not consume approval or atomically fence the
app's continuation. Already returned decisions and effects cannot be revoked by
this correction. Content-derived policy identity still permits A-to-B-to-A reuse;
fresh durable publication generation and every authority consumer remain later
work. Published v0.10.0 lacks this fence. See
[operator setup](app-owned-governance.md#policy-changes-during-human-review-unreleased)
and the [engineering record](internal/embedded-approval-policy-binding.md).

<a id="policy-preview-unreleased"></a>

## Policy preview (v0.11.0)

The Admin-only [policy preview](admin.md#policy-preview-unreleased) compares
one active HTTP-process policy snapshot with a detached replacement of its
SQL-overlay grants/HITL pair. Private configured baselines and predicates stay
unchanged and are bound into the raw-layer source digest. Optimistic source
checks reject an observed conflict; they do not create a publication transaction
or establish fleet convergence. An external PDP is never called: a reached,
unfixtured contract remains indeterminate. Declared principals and remote
fixtures are not verified runtime identities or evidence.

The preview reuses the policy evaluator without auditors, exporters or external
clients. Reports explicitly authorize no execution and omit admission, audit
persistence, credential access, tool execution and rollout. It writes no policy,
approval or history. Existing Admin editors remain immediate, independent CRUD.
Publication and rollback use a separate transaction and a new publication identity;
restoring a content hash alone must not revive historical authority. This is
v0.11.0 functionality tracked under [RFE #117](https://github.com/getrunkite/runkite/issues/117),
not functionality in published v0.10.0.

<a id="security-posture-unreleased"></a>

## Security posture (v0.11.0)

The read-only Admin report in [RFE #115](https://github.com/getrunkite/runkite/issues/115)
separates configured controls, active local policy and dated synchronization/
audit observations. It describes one responding HTTP process, not a tenant's
effective per-operation authorization or fleet-wide state. A policy decision
still requires its normal current server checks; capability/UI visibility is
never authority. Review gains no global endpoint or navigation.

SQL freshness is separate from apply time and report sampling. Unchanged checks
can remain recent; failed checks retain the prior installed revision. Audit-write
observations carry the write's own start/completion/revision and remain historical.
Backend support and evidence wiring are not persistence probes. Worker state
and deployment qualification remain unknown without their own evidence.

The [Admin guide](admin.md#security-posture-unreleased) and
[runbook](ops-runbook.md#security-posture-unreleased) explain stale/unknown values,
access-revocation clearing and process scope. This report performs no live service
probe and adds no sandbox, fleet barrier or independent security certification.
Published v0.10.0 does not include it.

<a id="connector-destination-policy-unreleased"></a>

## Connector destination policy (v0.11.0)

The opt-in per-connector `destination_policy` binds the plane's MCP and OAuth
HTTP routing to allowed schemes, exact hosts, ports and explicit private
prefixes. It validates every DNS answer and dials only validated IPs with normal
TLS hostname verification. JSON and Streamable MCP, pinned discovery and token
acquisition share the operation's guarded client. Direct mode rejects implicit
proxy routing; an operation owns its connection pool and bounded DNS/connect
budget. See [configuration and limits](connectors.md#connector-destination-policy-unreleased).

This boundary is separate from caller authorization. A grant or human approval
does not establish that a hostname resolves to a permitted network. Conversely,
an allowed IP does not authorize a tool or attest the remote implementation.
Profile contents participate in `target-v5-` and token-cache identity so changing
the routing contract cannot silently reuse prior authority. Upgrade all HTTP
replicas before opting in; a legacy binary may ignore unknown configuration.

Admin reports configured profile metadata only. It does not perform a health
probe or acknowledge fleet rollout. Global Vault KV and lease-provider HTTP
clients, direct worker/model-provider networking and app-owned executors remain
outside this profile. It adds no process sandbox or universal egress control.
The [engineering record](internal/connector-destination-policy.md) tracks
[RFE #113](https://github.com/getrunkite/runkite/issues/113), the conservative
address rules and source qualification. Actual v0.11.0 artifacts are recorded in the [publication verification record](internal/release-verification-v0110.md). Published v0.10.0 retains
its earlier transport behavior.

## Run-binding (current)

Proxy paths that touch tenant data or credentials require an **active run**:

| Path | Binding |
|------|---------|
| `POST /internal/connectors/{name}/session` | Required |
| `POST /internal/connectors/{name}/mcp` | Required |
| `/internal/store/*` | Required |
| `/internal/vectors/*` | Required |
| `/internal/checkpoints/*` | Required |
| `POST /internal/a2a/runs` | Required for the active parent |
| Other `/internal/*` (schema, status, connector metadata) | Runner token only |

Runners send `X-Runkite-Run-Id` and `X-Runkite-Generation` (the fencing generation from `GetJob`). The control plane looks up the in-flight `RunAssignment` and derives `tenant_id` / agent (`graph_id`) / principal (`user`) from that record. Runner-supplied `X-Runkite-Tenant-Id` is **not** trusted on bound paths. The supplied generation must exactly match the active assignment, including when either value is `0`. Zero is never a wildcard: a caller sending `0` cannot bind to generation `1` or a reclaimed generation `2`. An actual legacy assignment at generation `0` accepts only `0` until it is reclaimed.

Runners and custom proxy clients must echo the generation received from `GetJob` on every bound HTTP call, Heartbeat, StreamEvents and ReportStatus. Both shipped runners already do this. Older clients that omit the field must be upgraded for positive-generation assignments; the plane does not infer their attempt from the current lease. This closes the old compatibility bypass that let an unversioned stale worker act on a newer attempt.

Stable `reason_code` values on denials include:

| `reason_code` | Meaning |
|---------------|---------|
| `runner_credentials_invalid` | Missing/wrong runner kind token |
| `runner_tenant_denied` | Tenant not on `RUNNER_TENANTS_<KIND>` |
| `run_binding_required` | Missing/invalid run id or generation |
| `run_not_inflight` | No active assignment for that run id |
| `run_generation_mismatch` | Stale/superseded generation |
| `run_binding_lookup_failed` | Queue lookup error |

## Tiers

| Posture | Notes |
|---------|--------|
| Local (`runkite dev`) | Runner auth off; fine for single-user laptops |
| Production baseline | Durable store + shared transport + `RUNNER_TOKEN_*` (optional comma allowlist per kind for fleets/rotation) + client `auth` (admission refuses bare `serve`) |
| Multi-tenant | Client auth + run-binding on proxy paths; `serve` requires `RUNNER_TENANTS_<KIND>` for every tokenized kind so unbound `/internal/*` routes cannot claim arbitrary tenants |

## In-graph `allowed_tools`

Optional per-graph allowlist in `langgraph.json`:

```json
"allowed_tools": {
  "sales-assistant": ["search", "get_record"]
}
```

- **Key absent** for a graph: no runner-side in-graph filter (connector policy still applies on session/MCP paths).
- **Key present** (including `[]`): Python and TypeScript LangGraph runners refuse tool names not listed when they see them in the stream — before ToolNode side effects. Events: `tool_call` → `tool_auth` (`effect: deny`, `reason_code: tool_not_allowed`) → `error` → `end` status error.
- This is **not** sandboxing of arbitrary code, not argument-level policy, and not `AuthorizeTool` RPC. Unwrapped or custom tool paths outside the supported runner invocation hooks are not filtered.
- **Managed Microsoft (v0.6.0):** the same omitted/unrestricted, empty/deny-all and named-list semantics apply at the native local function middleware boundary, before a tool body runs. A configured restriction fails before model execution for custom clients without that supported boundary. A forbidden call emits `tool_auth` (`effect: deny`, `reason_code: tool_not_allowed`) and fails the run while preserving observed usage and previously committed history. This does not turn local tools into connector calls or enable native approval/resume.
- Durable SQL `audit_events` rows for connector Decide remain separate; in-graph denials are visible on the run event stream.

## Explicit non-goals (today)

- Prompt-injection / jailbreak classifiers
- PII scanning or output moderation
- Sandboxing arbitrary tool code inside the runner
- Transparent egress MITM for every BYO `httpx`/`fetch` call
- Replacing your IdP
- Equal security / governance proofs on Mongo or Experimental backends (see [Governance durability](#governance-durability-sql-backends))

## Fixture replay

`runkite sim` drives the same connector policy path with `X-Runkite-Simulation`. FinOps holds and UTC-day run caps skip; concurrent admission, rate limits, kill, and HITL still apply. Not a sandbox. See [Fixture replay](sim.md).

## Execution containment is an external boundary

An operator running shell, browser or generated-code tools on untrusted input
needs controls below an SDK callback. A tool can open a file or make a direct
network request without calling a Runkite connector. Existing runner allowlists
and connector approvals do not confine that process. The Helm chart already
defaults to a non-root identity, disabled privilege escalation and dropped
capabilities in `deploy/helm/runkite/values.yaml`. Its original optional ingress
NetworkPolicy and the newer egress profile are both disabled by default. Its root
filesystem is writable by default.
Those controls are useful but do not establish an arbitrary-code sandbox.

v0.7.0 adds separately credentialed execution pools, an opt-in
Helm egress profile and an experimental external OpenShell 0.1.8 JSONL workload
bridge. The trusted Runkite worker remains outside the workload, owning runner
authentication, MCP authority, checkpoint CAS and launch receipts. Ordinary SDK
adapters continue executing in their trusted worker process; selecting a pool
alone does not hide that process's credential from its agent code.

OpenShell supplies the external filesystem/process/network boundary. Runkite
supplies managed admission and business-tool policy. Either denial remains a
denial. The bridge requires an explicit compatible workload and immutable
image/policy, and refuses automatic relaunch after an uncertain durable launch
intent. A recorded configuration hash does not attest kernel or CNI enforcement.
The initial chart NetworkPolicy is ingress-only; the new optional egress profile
needs explicit allowed destinations and an enforcing CNI. See the implementation,
fixture controls and qualification limits in
[the constrained execution record](internal/constrained-execution.md).
Published v0.7.0 has no isolated model/token-usage settlement contract. v0.8.0
adds [durable cumulative workload reports](internal/isolated-usage.md), including
acknowledged partial usage and terminal settlement on SQL. Unknown usage stays
distinct from an explicitly reported zero. These are workload assertions, not
provider-verified bills or a hard ceiling against dishonest/unreported calls.
Existing native SDK usage reporting is separate. Keep external provider
accounting and limits.

The v0.10.0 checkout [effective-policy qualification](internal/openshell-effective-policy.md)
observes matching current/loaded gateway configuration around fixture execution
and compares it under the pinned OpenShell 0.1.8 checker's model. It changes no
production gate and does not turn snapshot equality into atomic exec binding,
continuous kernel enforcement or an independent security assessment.

## Required audit before access

Availability: v0.7.0. Published v0.6.1 binaries do not
implement this mode.

The optional `policy.audit_required: true` setting requires a durable policy decision before managed admission, connector access or an in-process decision can allow or become pending. It requires auditing enabled and a SQL state backend. Startup rejects an incompatible configuration. The default remains best-effort auditing.

A required-audit outage blocks dispatch, including approved connector retries and break-glass use. Approved capabilities remain unconsumed. Existing explicit denials keep their reason; traces and SIEM separately identify the audit failure. A failed write cannot appear as a successfully saved SQL audit row. Use operational logs, traces and database health to investigate, then retry only a request known to have been blocked before dispatch.

Argument metadata recursively removes common password, token, secret and API-key aliases while preserving the original arguments for policy evaluation and the exact digest. Name-based filtering cannot find credentials embedded in arbitrary text. Avoid secret-bearing tool arguments and sensitive payload capture. A policy decision remains separate from evidence that a downstream operation executed.

<a id="managed-mcp-action-evidence-unreleased"></a>

## Managed MCP action evidence (v0.7.0)

v0.7.0 adds optional `policy.action_evidence` on SQL, requiring
`policy.audit_required`. Each valid managed tool request gets its own identity.
The original policy effect is retained separately from the final approved or
break-glass authority. SQL managed approvals bind to the immutable original run
incarnation even when action capture is off. Historical unbound managed approvals
require fresh submission and review; they are not inferred from a current run
with the same ID. Standalone expiring decision approvals remain separate. SQL commits a generation/incarnation-fenced dispatch intent
with any approval consumption before the protected MCP send. This is an attempt
trail, not a transaction with the external target.

Response observations exclude bodies and distinguish protocol error/tool error
from an unknown outcome. Even an observed response does not establish business
success. A late response remains on the original generation. SQL persistence
retries never replay a tool. Actions survive run pruning and have independent,
opt-in resolved-record retention. Required audit by itself continues to record
decisions only. See the [manual](../site/support/connector-actions.html) and
[design rationale](internal/connector-action-evidence.md). Managed approvals now
bind the [configured target revision](internal/target-bound-approvals.md) and
[configured policy revision](internal/approval-authority-and-quorum.md).
`mcp.pin_tools` optionally binds the observed advertised tool schema. These
digests do not pin upstream implementation or attest a remote PDP's behavior.
Optional [registered Vault database leases](internal/credential-lifecycle.md) and
[durable action-event export](internal/action-delivery-outbox.md) reuse the same
gate and SQL event transactions. Capture alone enables neither option; no second
vault is introduced.

<a id="scoped-human-review-unreleased"></a>

## Scoped human review (v0.7.0)

v0.7.0 adds `/review-api` and `/admin/review/` with primary
`governance:read` / `governance:approve` permissions. Scope comes from a verified
identity and explicit tenant. Global Admin remains global. Reviewers cannot edit
policy/grants, mint break-glass or read conversations. Read-only pending replies
omit arguments; approvers receive the existing redacted display. Free-form
reason text is excluded. Approval still follows current policy and exact binding;
it does not execute the tool.

Separate Review sessions have purpose checks, their own cookie/storage namespace,
CSRF and at most 15 minutes absolute lifetime. There is no anonymous Review mode
or automatic permission from client read/write. Configured target revisions apply
to managed approvals on both Review and Admin. Current source additionally offers
[requester exclusion and distinct-reviewer quorum](internal/approval-authority-and-quorum.md),
configured policy binding and optional advertised-tool-schema binding. The
default remains one approval without requester exclusion. No new user directory,
proof of independent humans, upstream implementation attestation or instant IdP
revocation is claimed. See [Tenant review](../site/support/tenant-review.html).

## Governance durability (SQL backends)

Connector **enforcement** (static grants, sync webhook, fail-closed Decide) runs on every state backend when `policy` is configured. The **durable governance trail** needs SQL:

| Capability | Postgres / MySQL / SQLite | Mongo |
|------------|---------------------------|-------|
| In-process Decide (grants + predicates + webhook) | Yes | Yes |
| Durable `audit_events` + Admin search / Audit UI | Yes | No (writes skipped; Admin `501`) |
| Durable `policy_grants` Admin CRUD overlays | Yes | No (`501`) |
| Durable `pending_actions` HITL approve/deny | Yes | No (pending fails closed to deny; Admin `501`) |
| Durable `kill_switches` (tenant/agent pause + drain) | Yes | No (`501`) |
| Durable `break_glass_windows` (time-bounded policy bypass) | Yes | No (`501`) |
| Durable `mandatory_hitl_rules` Admin overlays | Yes | No (`501`) |
| Durable `usage_events` + Admin usage summary + Spend UI | Yes | No (`501`) |
| Live FinOps overlays (`/admin-api/finops`) | Yes | No (`501`) |
| Run admission Gate (`agents:<id>:run` + kill + optional `run.create` Decide + optional finops budgets) | Yes | Authz works; kill / break-glass / budget durability SQL-only |
| OTel `policy.decide` + optional SIEM `policy_decision` | Yes | Yes (not store-backed) |
| `tool_auth` RunEvents | Yes | Yes |

**Security marketing rule:** claim audit search, Admin grant overlays, connector HITL, kill switches, break-glass, and mandatory HITL for SQL state backends. Mongo is fine for agent runs and connector policy *enforcement* when grants/webhook live in `langgraph.json`, but it is **not** an equal governance proof. Production HA still prefers Postgres + Redis (direct-mode checkpoints; Compose soak); Helm packages that backend profile but cluster install stays Compatible until a cloud soak. MySQL/SQLite share the governance tables.

## Connector policy

When `langgraph.json` has a `policy` section (including empty `"policy": {}`), connector access is **fail-closed**:

| Stage | Gate |
|-------|------|
| `POST .../session` | Grant must match `(tenant_id, agent_id, connector)`; MCP responses include a short-lived `session_token` |
| `POST .../mcp` | `X-Runkite-Connector-Session` must match that token for `(tenant_id, agent_id, run_id, generation, connector)` (15m absolute TTL) |
| `POST .../mcp` `tools/call` | Same grant + optional per-grant tool allow/deny + argument digest / config predicates |

**Exact positive identities (v0.10.0):** published v0.9.0
predates this evaluator update. A grant's tenant, agent and connector scope must
match the exact stored/request identity, and a tool allow entry must match the
exact wire tool name. Baseline/SQL grant overlay keys are exact tuples. App-owned
Decide preserves supplied agent, connector and tool names; its optional tenant
claim must exactly equal the authenticated tenant. Whitespace cannot select a
neighbor's positive grant.

Restrictive predicates and mandatory-HITL rules deliberately retain their legacy
trimmed matching and overlay behavior. Per-grant tool-filter denials are also
retained across trim-equivalent scopes, including with `default_effect: allow`.
This conservative compatibility check can deny more in ambiguous padded-name
configurations; it never grants access. Review such rules explicitly rather than
assuming they now apply only to the exact spelling. Decision-cache keys are
structured exact tuples, including the captured policy revision, so separator
characters cannot alias another decision and an old in-flight evaluation cannot
repopulate the current revision after reload. The evaluator semantics revision
changes managed approval authority even when configured rows are unchanged.
See [the upgrade procedure](ops-runbook.md#unreleased-policy-identity-upgrade).
Standalone approvals or allow decisions already returned to an app are not
revoked by this fingerprint change.

Static grants evaluate in-process. Optional **argument predicates**
(`policy.predicates` in `langgraph.json`) run after grant evaluation and before
the sync webhook. They inspect MCP `tools/call` `params.arguments`, or `args`
submitted to app-owned `POST /governance/decide`, and may `deny` or `pending`;
they never `allow`. Missing `when.path` does not match (the call proceeds to
webhook / allow). Numeric comparisons (`eq` / `neq` / `gt` / `gte` / `lt` / `lte`)
preserve exact JSON decimal values, including configured thresholds, without
binary-float conversion. Both gates evaluate before the cooperating caller's
tool execution. Neither automatically wraps in-graph tools or inspects tool
responses, and this is **not** `AuthorizeTool`. Predicates are config-only this
release (restart the control plane; no Admin CRUD). Copy-paste and the operator
path: [Grants & HITL](../site/support/grants.html#argument-predicates). An optional
sync webhook (HMAC, same shape as `preflight_hooks`) can add an external deny;
first deny wins, and a static allow does **not** bypass the webhook. Policy
denials use JSON-RPC `-32000` with `data.reason_code` on MCP, or HTTP `403` +
`reason_code` on session. App-owned Decide returns HTTP `200` with
`effect: deny`; transport success does not grant execution. **Denials do not trip
the connector circuit breaker.**

When grants and a webhook are both configured, grants act as a first-pass allowlist: a request with no matching grant is denied immediately and the webhook is never called. Predicates are not consulted on a grant deny either. `default_effect: allow` is only honored when there is **no** webhook (grants-only setups). With a webhook and no grants, the webhook decides; `default_effect` is the fallback if nothing else returns.

Every decision is written to `audit_events` on SQL backends when `policy.audit` is true (default). Connector `tools/call` rows include `attrs.args_digest` (a versioned SHA-256 of sorted-key JSON with normalized exact numbers) and a size-capped, secret-stripped `attrs.args` for display. `tool_auth` RunEvents carry the digest only. Mongo skips the write; see [Governance durability](#governance-durability-sql-backends).

**Admin search:** `GET /admin-api/audit-events` lists decisions newest-first with cursor paging (`X-Next-Cursor`) and filters (`tenant_id`, `decision`, `action`, `run_id`, `agent_id`, `connector`, `tool`, `since`/`until` as RFC3339). Example — denials for tenant `acme` in the last 7 days:

```
GET /admin-api/audit-events?tenant_id=acme&decision=deny&since=<RFC3339>
```

Returns `501` on Mongo. The Admin UI **Audit** page (`/admin/audit`) lists the same data with tenant/decision/connector filters.

**Observability:** every Decide adds an OTel span event `policy.decide` (effect, reason_code, run/agent/connector/tool) on the active HTTP span when OTLP is configured. Optional async SIEM export:

```json
"policy": {
  "grants": [ ... ],
  "siem": { "url": "https://siem.example/hooks/runkite", "secret": "..." }
}
```

That registers a `policy_decision` webhook sink (HMAC + retries + dead letters) — it does **not** block connector/MCP paths.

**Run stream DX:** when `policy.run_events` is true (default), session and MCP `tools/call` denials / pending HITL also publish a `tool_auth` RunEvent on the run's event broker so Agent Protocol SSE/WS clients see the decision in-stream (`effect`, `reason_code`, connector, tool, optional `action_id`). Event IDs use `{run_id}_tool_auth_{hex}` (not the runner `{run_id}_evt_{n}` namespace).

**Admin grant CRUD:** `langgraph.json` `policy.grants` are immutable deployment
defaults. Durable SQL `policy_grants` rows override the same exact
`(tenant_id, agent_id, connector)` tuple through `/admin-api/policy-grants`.
A second create for that tuple with another `id` returns `409`. An empty
`"policy": {}` enables the fail-closed engine for an Admin-managed deployment.
The writer requests an immediate local refresh; siblings poll every 15 seconds.
Successful loading and application determine convergence, not elapsed time
alone. Mongo returns `501`. See [synchronization limits](#sql-policy-overlay-synchronization).

**Connector HITL (`pending`):** a webhook or argument predicate can hold a
connector call. Admin approves or denies the row; it does not run the tool or
resume the framework. The caller retries the original active run/generation
with the same tenant, agent, connector, tool and exact argument digest. A
matching approval is consumed once; a changed payload cannot consume it.
Current explicit policy deny wins before consumption, while a matching approval
can bypass another pending result. Pending decisions are not cached. Approval
re-evaluates the stored capped/redacted display map, so predicates must not rely
on omitted secret fields. SQL stores provide durable one-shot consumption;
Mongo cannot persist pending and fails closed.

v0.7.0 also requires the immutable run incarnation
and configured connector target revision. The managed request keeps one target
snapshot through dispatch, and both capture modes enforce the same approval
match. Admin and Review refuse approval of a historical or changed target;
resubmit for fresh review when policy requires it. Credential values can rotate
without changing an otherwise unchanged descriptor. This is configuration
identity, not upstream code or schema attestation. Standalone expiring decision
approvals retain their existing contract. See
[target-bound approvals](connectors.md#target-bound-managed-approvals-unreleased)
and the [maintenance-window upgrade](ops-runbook.md#connector-target-revision-upgrade).

**v0.6.0 approval upgrade:** policy arguments reject ambiguous JSON and preserve numeric value and submitted type. MCP requires object arguments; governance retains its documented null/omitted shorthand. New digests use a v2 namespace. Old hashes and legacy empty digests are not reused. Old pending/approved rows remain audit records, but Admin refuses new approval of them and app action polling returns `rejected` with `approval_binding_legacy`. Resubmit for fresh review; do not automatically replay uncertain external writes. Drain older replicas and follow [the rollout guide](ops-runbook.md#hardening-upgrade).

**Mandatory HITL (`policy.mandatory_hitl` + Admin overlays):** matching
`tool.call` allows become pending with `reason_code: mandatory_hitl`, including
otherwise allowed grant or webhook results. A hard deny stays denied. Empty
`agent_id` covers the tenant; empty `tools` covers the connector. The existing
pending/approval/matching-retry contract applies. Deployment defaults come from
`langgraph.json`; SQL `/admin-api/mandatory-hitl` overlays replace the same scope
tuple. The writer requests a refresh and siblings poll every 15 seconds, subject
to successful snapshot loading and application. Break-glass skips `Decide` and
this override; its audit attributes record `mandatory_hitl_bypassed` when a rule
would match. Mongo returns `501`.

### SQL policy overlay synchronization

**v0.11.0 synchronization correction:** each replica loads grants and mandatory-HITL
rows from one consistent SQL snapshot and applies them together to its existing
engine. With SQL policy enabled, startup refuses a failed or missing initial
snapshot instead of serving a baseline-only engine. After startup it
acknowledges only the applied snapshot. Failed polls keep the last applied
policy and marker; the next successful poll can recover without another Admin
mutation. This preserves local consistency without claiming simultaneous
application across replicas.

A polling failure does not make the replica reject all calls automatically.
It retains its last applied policy, so a newly committed restriction may not yet
be enforced there. The 15-second poll cadence is not a revocation deadline.
Use the [runbook](ops-runbook.md#policy-overlay-synchronization) when a saved
change does not appear active. A committed SQL mutation is not rolled back by a
later local refresh failure. Successful Admin mutations retain their normal
HTTP success status and report the separate local outcome in
`X-Runkite-Policy-Reload: applied|pending|disabled`. A `pending` header means the
committed row still needs local application; even `applied` is not a fleet-wide
acknowledgement. Separate Admin writes still form separate policy states; this
correction adds no multi-request publication transaction.


**Run admission:** every `createRunCtx` path shares one `hooks.Gate` pipeline (same as `preflight_hooks`). The admission Gate checks, in order: (1) SQL kill/pause switch for tenant or tenant+agent, (2) agent-scoped authz `agents:<id>:run` (route-level write only on run-create paths; blanket `write`/`admin` still allow any agent; empty permissions stay unrestricted), (3) when policy is enabled, `Decide` at stage `run.create` (skips connector grants; optional sync webhook can still deny; decisions are audited; break-glass may skip this step), (4) optional `finops.budgets` UTC-day caps (tenant and/or `tenant/agent`) against durable `usage_events` + run counts — soft caps allow + `budget_soft` audit; hard caps deny with `budget_exceeded` (break-glass does **not** bypass hard budgets). Deny → HTTP 403. Kill activation (`POST /admin-api/kill-switches`, Admin UI `/admin/kill`) refuses new creates immediately on every replica (SQL read) and, unless `pause_only`, drains **all** pending/running runs in scope on the writing replica (paginated SearchRuns until empty; interrupted/success/error/timeout are already terminal and are not re-cancelled).

**Run manifest:** the same `createRunCtx` call that runs admission also freezes a dispatch-time snapshot of what the run was authorized to do — resolved agent + version, runner kind, `connector_needs`, `allowed_tools` (nil = unrestricted, present including empty = deny-all), whether connector `policy` was configured for this dispatch, and the requesting principal's identity/permissions when auth is configured. Written once to `run.metadata.run_manifest` and, when the run is actually dispatched to a runner, copied verbatim onto the queued `RunAssignment` so the control plane, the runner, and Admin/audit all reference the identical record — not live config, which can drift after dispatch. LLM cache hits also get a metadata manifest (no `RunAssignment`, since no runner runs); A2A delegation never takes the cache fast-path so depth/parent bookkeeping always runs. No new storage: it rides inside the `metadata` JSON column every run already has, so it works unchanged on every state backend. `GET /admin-api/runs/{id}` has always returned it; Admin UI surfaces it as a formatted card on Run detail (raw JSON one click away). This is a record of intent, not an enforcement layer — the fail-closed grants, mandatory HITL, and break-glass mechanics above are still what actually decides allow/deny/pending; the manifest is what you check afterward to see what any of them were actually working with. See [Run manifest](../site/support/run-manifest.html).

**Usage / FinOps:** optional `finops` in `langgraph.json` — `pricebook`, `budgets`, `alerts.soft_pct` (default 80), `reservation` (`usd_per_run` / `tokens_per_run` / optional `hold_ttl`), and `routing` (`enabled`, `soft_pct`, `aliases`). Terminal runs with `Output.usage` write SQL `usage_events`; open creates may take `usage_holds` counted toward day caps until terminal release. Soft/hard/approach trips emit webhook `budget_alert` and audit rows (`budget_soft` / `budget_exceeded` / `budget_alert`); near-cap alias rewrites audit `budget_route` (does not bypass hard deny). Optional `on_hard_breach: cancel_inflight` drains pending/running runs in scope on hard breach (audit `budget_kill`). Two more audit rows cover usage-integrity gaps rather than budget thresholds: `usage_unpriced` (tokens present, no `cost_usd`, and a non-empty pricebook missing that model id — priced $0 by omission, not by design) and `usage_unmetered` (a reply came back but no extraction path found any token/cost data at all in any recognized shape — a brand-new/unrecognized provider or framework integration, distinct from an agent that genuinely made no LLM call). LangGraph (Python + TypeScript) and adapters that expose metrics (CrewAI `usage_metrics`, LlamaIndex/LangChain/AutoGen best-effort) emit top-level `usage`. Admin: `/admin/spend` plus `GET /admin-api/usage/{summary,alerts,holds,export}`. Mongo → `501` / budgets fail-open.

**Break-glass windows:** a separate SQL table (`break_glass_windows`) for time-bounded **policy** bypass — not kill columns. While a window is active for the tenant (or tenant+agent), admission and connector gates skip `policy.Decide` for `run.create` / `connector.session` / `tool.call` after a durable audit row is written (`reason_code: break_glass`). Fail-closed if the audit write fails. Hard max duration **24h** on mint. Does **not** bypass kill, `agents:<id>:run`, `admission_limits`, rate limits, or **hard finops budgets**. Admin: `GET|POST /admin-api/break-glass`, `GET|DELETE /admin-api/break-glass/{id}`, UI `/admin/break-glass`. Mongo → `501`.

Optional **`admission_limits`** (occupancy/quota, not request-rate): per-tenant / per-agent `max_concurrent` (pending+running) and `max_daily` (UTC day), enforced atomically with run INSERT under a scope lock. Exceed → HTTP 429. See [Configuration](configuration.md).

### Bring your own PDP (sync `policy.webhook`)

Runkite does not ship a proprietary policy product. You point `policy.webhook.url` at **your** decision service (OPA, Cedar, internal ABAC, or a 50-line script). The control plane sends `policy.decide` JSON (HMAC optional), fail-closes on errors, and enforces `allow` / `deny` / `pending` on connector paths.

Reference example (deny `delete_repo`, pending `transfer_funds`, HMAC + `self_check.py`): [`examples/policy_webhook/`](../examples/policy_webhook/). If that PDP works against the contract, any service that speaks the same envelope can replace it. This governs the **control plane** (connectors / admission), not arbitrary in-graph tools that never call a Runkite connector.

Example:

```json
"policy": {
  "default_effect": "deny",
  "grants": [
    {
      "id": "acme-sales-sf-read",
      "tenant_id": "acme",
      "agent_id": "sales-assistant",
      "connector": "salesforce",
      "tools": { "allow": ["query", "getRecord"], "deny": ["updateRecord"] }
    }
  ]
}
```

An absent `policy` section preserves legacy connector access after runner auth
and run-binding; app-owned Decide returns HTTP 409 because the engine is
disabled. An empty `"policy": {}` enables the engine and denies unmatched calls
until grants are configured.

<a id="revision-bound-review-and-lifecycle-controls-unreleased"></a>

## Revision-bound review and lifecycle controls (v0.7.0)

v0.7.0 adds `policy.approvals` for operations already held by policy.
`required_approvals` ranges from one to five; `exclude_requester` prevents exact
requester self-review. Reviewer identities are authenticated and compared exactly,
with no case folding or user directory. Votes are transactional history; partial
quorum remains pending and cannot dispatch. The immutable requester comes from
the durable managed run principal or authenticated standalone caller. Managed
requester exclusion requires the manifest's server-captured
`principal.verified_identity: true`; legacy principals and fallback display names
do not establish verified requester authority. A changed
standalone separation/quorum plan requires fresh review and is rejected when
polling an obsolete result. Standalone still creates no run and gains no managed
kill, spend or break-glass controls.

Managed review additionally binds current configured policy and optional observed
MCP tool schema, alongside arguments, target, generation and incarnation. A manual
PDP revision label does not attest remote policy execution; schema identity does
not pin a remote implementation. Retained historical managed rows with missing
revisions cannot authorize new effects.

Action export inserts a durable metadata delivery in the same SQL transaction as
each opted-in action event. Export retries send the same evidence ID over HTTP;
they do not retry a tool. Registered Vault database bindings issue credentials
only to a trusted configured consumer. Vault retains authentication, encryption
and role/revocation authority. Runkite retains bounded lifecycle metadata and an
encrypted cleanup handle, never a database username/password record. Issuance and
revocation can remain unknown, requiring provider investigation.

See [review design](internal/approval-authority-and-quorum.md),
[export design](internal/action-delivery-outbox.md),
[credential design](internal/credential-lifecycle.md), and
[operations](ops-runbook.md#security-completion-upgrade). These v0.7.0
controls are not a guarantee of exactly-once external effects or arbitrary-code safety.

<a id="conditional-publication-and-content-rollback-unreleased"></a>

## Conditional publication and content rollback (v0.11.0)

[RFE #125](https://github.com/getrunkite/runkite/issues/125) supplies a separate
verified explicit-Admin source/CAS surface. It compares a complete canonical SQL
overlay candidate against a matching local source and exact durable conditions;
ordinary Grants/HITL requests still save immediately. Exact public intent and
actor bind an operation so an unknown response can be reconciled before current
freshness checks without a new write on lookup miss. A timeout is not rollback.

Historical After content can be proposed and restored only as a new generation,
with structured origin, not old approvals or authority. Metadata-only/invalid
archives and current drift block. The original receipt and this process's sampled
application remain separate; no fleet acknowledgement, config/PDP publication or
full database restore guarantee follows. See [Admin workflow](admin.md#conditional-policy-publication-and-rollback-unreleased),
[API](api.md#conditional-policy-publication-unreleased),
[runbook](ops-runbook.md#conditional-policy-publication-and-rollback-unreleased)
and [engineering record](internal/policy-publication-and-rollback.md).


<a id="per-agent-crash-recovery-unreleased"></a>

### Per-agent crash recovery (v0.11.0)

The trusted agent's `crash_recovery` policy is normalized and frozen in the run
manifest at admission. `reclaim` preserves compatible bounded automatic recovery;
`reconcile` first recovers a matching delivered terminal, then retains an explicit
unknown-outcome error rather than another executable attempt after uncertain
dispatch. Run metadata cannot weaken this policy or forge its reserved recovery
disposition. A native adapter receipt alone does not authorize recovery under
`reconcile`. Stricter isolated launch guards remain under both modes. See
[engineering rationale](internal/crash-recovery-policy.md) and
[operator procedure](ops-runbook.md#per-agent-crash-recovery-unreleased).
