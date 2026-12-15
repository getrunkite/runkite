# Configuration

> Deep dive moved from the root README. For a 60-second overview see the [root README](../README.md).

<a id="per-agent-crash-recovery-unreleased"></a>

## Per-agent crash recovery (v0.11.0)

Use `"crash_recovery": {"invoice": "reconcile", "search": "reclaim"}` alongside
`graphs`, with exact graph IDs. Only these two values are accepted; invalid
configuration fails loading, including invalid discovered bootstrap files.
Bootstrap records the trusted agent policy, and admission freezes a normalized
`metadata.run_manifest.crash_recovery`. Absent configuration and legacy manifests
keep `reclaim`. Run callers cannot weaken it through metadata.

`reclaim` preserves bounded automatic retry and existing native receipt recovery.
`reconcile` recovers matching terminal delivery first, then refuses another
executable attempt when prior dispatch may have executed. The durable run becomes
`error` with `_runkite_crash_recovery.outcome: "unknown"` and
`disposition: "reconciliation_required"`. It does not automatically inspect an
adapter-only receipt. Choose this availability tradeoff for non-repeatable work;
it does not add downstream idempotency. Global reclaim age/ceiling and stricter
isolated-launch rules remain separate. Changes apply to future admissions.
Deploy matching planes/runners together before enabling this v0.11.0 field.
Read [operations](ops-runbook.md#per-agent-crash-recovery-unreleased) and the
[design record](internal/crash-recovery-policy.md).

File bootstrap registers the default tenant only. A named tenant's existing
trusted provisioning process must set `metadata.crash_recovery` on that tenant's
exact agent row. This feature adds no HTTP configuration editor/API and does not
automatically apply a file map to every tenant. In Admin, inspect the current row
with its tenant, then verify the admitted run's frozen manifest for that same
tenant. Qualification's Go seed helper is a test fixture, not a public setup
command or a published client SDK.

### langgraph.json

```json
{
  "graphs": {
    "my_agent": "./agent/graph.py:graph"
  },
  "dependencies": ["./agent"],
  "runner_kind": "python-langgraph",
  "auth": {
    "type": "jwt",
    "jwks_url": "https://sso.example.com/.well-known/jwks.json",
    "audience": "my-agent-api"
  },
  "connectors": {
    "salesforce": { "config_ref": "./connectors/salesforce.yaml" }
  },
  "allowed_tools": {
    "my_agent": ["search", "get_record"]
  },
  "rate_limit": {
    "backend": "redis",
    "global": { "rps": 100, "burst": 200 },
    "per_user": { "rps": 10, "burst": 20 },
    "per_agent": { "rps": 5, "burst": 10 }
  },
  "admission_limits": {
    "per_tenant": { "max_concurrent": 50, "max_daily": 1000 },
    "per_agent": { "max_concurrent": 10, "max_daily": 200 }
  },
  "webhooks": [
    { "url": "https://example.com/hook", "secret": "whsec_...", "events": ["run_complete", "error", "interrupt"] }
  ],
  "preflight_hooks": [
    { "url": "https://guardrails.example/check", "secret": "whsec_...", "timeout_ms": 2000 }
  ],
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
    ],
    "predicates": [
      {
        "id": "transfer-over-100",
        "tenant_id": "acme",
        "agent_id": "payroll",
        "connector": "bank",
        "tool": "transfer",
        "when": { "path": "amount", "op": "gt", "value": 100 },
        "effect": "pending",
        "reason": "approval required for transfers over 100",
        "reason_code": "predicate_amount"
      }
    ],
    "webhook": {
      "url": "http://127.0.0.1:8099/decide",
      "secret": "dev-policy-secret",
      "timeout_ms": 2000
    },
    "cache_ttl_ms": 0,
    "mandatory_hitl": [
      { "tenant_id": "acme", "connector": "github", "tools": ["delete_repo"] }
    ],
    "siem": { "url": "https://siem.example/hooks/runkite", "secret": "siem-hmac" }
  },
  "llm_cache": {
    "my_agent": { "ttl_seconds": 3600 }
  },
  "custom_routes": { "url": "http://127.0.0.1:8100", "mount": "/custom" },
  "cron": {
    "daily-report": {
      "agent_id": "my_agent",
      "expression": "0 9 * * *",
      "timezone": "America/New_York",
      "input": { "messages": [{ "role": "human", "content": "generate the daily report" }] }
    }
  }
}
```

`runner_kind` is the routing label for every agent in this file. It defaults to `python-langgraph`; `typescript-langgraphjs` selects the existing TypeScript fleet. The control plane accepts configured kind strings rather than a built-in enum, but a worker must poll that exact kind and understand the referenced agents. Use separate config files for different runner implementations. See [Runners](runners.md).

The managed AI SDK runner (published from v0.5.8) uses
`runner_kind: "typescript-ai-sdk"` and must be started with `--framework ai-sdk`.
Setting the kind alone does not switch the TypeScript CLI away from its default
LangGraph.js backend. An explicit `--runner-kind` override must match the file.
Install the tested `ai` peer alongside the npm runner, or provide the agent code
and dependencies in its worker image. Current v0.6.1 Python packages expose the
managed Microsoft, OpenAI Agents, Pydantic AI and Google ADK profiles through
their dedicated commands; see [Runners](runners.md).

`allowed_tools` is per-agent and opt-in. An absent agent key applies no local name filter; a present empty list refuses every local tool. LangGraph runners reject an unlisted name observed in the stream before ToolNode side effects and emit `tool_call`, `tool_auth` with `reason_code: tool_not_allowed`, then `error` / `end`. The managed AI SDK adapter checks the name in its local `execute` wrapper before invoking the tool; it does not emit that LangGraph `tool_call` / `tool_auth` sequence. This is a runner capability, not a universal filter on arbitrary framework code. Connector `policy` grants remain separate and apply on the actual MCP/session paths. See [Trust & governance](trust-governance.md).

`llm_cache` is per-agent and opt-in -- never on by default, since an agent with side effects (e.g. "send an email") must never have its result cached and replayed for a repeated input. The control plane caches whole-run results (keyed by a hash of `tenant_id` + `agent_id` + `input` + `config`), not individual LLM calls -- it never sees inside a runner's execution to do the latter without becoming framework-aware. A cache hit short-circuits entirely: no queue entry, no runner dispatch, the run comes back immediately with `metadata.cache_hit: true` and the previously-produced output. Resumes (`command.resume`) are never served from or written to the cache -- they continue a specific prior execution, never a fresh cacheable computation. Cache entries expire via `ttl_seconds`; there's no active cleanup sweep for expired rows (they're just never returned), so a very long-running deployment with many distinct inputs would want a periodic `DELETE WHERE expires_at < NOW()` -- not built.

v0.6.0 cache completion uses the existing transaction for admission, output,
merged state and checkpoint on built-in stores. A failed write returns an error;
custom stores without optional `state.CachedRunCreator` dispatch normally instead.
Cache hits retain original output metadata but create no new model usage or hold.
They still count as new runs for daily quotas, and reads do not refresh entry TTL.

The managed AI SDK adapter does not support whole-run `llm_cache`: its loader rejects a configured entry for one of its agents. Keep caching disabled there. An externally configured cache hit can return durable output without native UI events, which the managed chat bridge reports as a delivery failure. This is separate from a model provider's own prompt caching.

`webhooks` is opt-in and control-plane-wide, same first-file convention as `auth`/`rate_limit`. Each entry gets an HTTP POST for every event type it subscribes to (omit `events` to subscribe to all): `run_start`, `run_complete`, `tool_call`, `error`, `interrupt`, `policy_decision`, `budget_alert`. The body is the event JSON (`type`, `run_id`, `thread_id`, `agent_id`, `tenant_id`, `data`, `timestamp`); if `secret` is set, requests carry `X-Runkite-Signature: sha256=<hmac>` over the raw body for verification. Delivery retries up to 3 times with exponential backoff (500ms, 1s); a delivery that still fails is persisted as a dead letter, inspectable at `GET /internal/webhooks/dead-letters`. `tool_call` only fires if a runner emits a RunEvent with `method: "tool_call"` -- the control plane doesn't parse LangGraph/LangChain message shapes to detect tool calls itself (staying framework-agnostic); this is a hook a framework-aware runner can choose to populate. `policy_decision` fires from the policy engine on every Decide (including cache hits) when policy is enabled ; prefer dedicated `policy.siem` (below) unless you intentionally want one URL for run lifecycle and policy. Terminal-hook scheduling (`run_complete`/`error`/`interrupt`) is deduplicated per run across control-plane replicas: a shared DB claim (`TryClaimTerminalHook`) lets only one replica dispatch when cancel and ReportStatus race across an LB (within one process, an in-memory guard skips a redundant claim). They are not gated on the create replica's in-memory OTel span -- ReportStatus often lands on a different process under multi-replica LB. A claim-store error is retryable: terminal bookkeeping is not reported complete or acknowledged until the claim succeeds. Receivers should still use `run_id` as an idempotency key because downstream delivery is not exactly once.

Dispatch itself runs on a small bounded worker pool (20 workers, a queue depth of 500), not one goroutine per sink per event -- a burst of run completions, each fanning out to every configured sink, each of which can itself hold a delivery attempt open for up to ~30s while retrying an unreachable endpoint, would otherwise grow goroutines/sockets without limit. Still fully non-blocking for the caller either way: if the pool and its queue are both saturated, the event is dropped (logged, and counted in `runkite_webhook_queue_dropped_total`) rather than delaying run execution or growing the queue without bound. One real, documented trade-off from sharing a pool across every sink: a genuinely slow or hung endpoint can occupy enough workers to delay (not silently lose -- the retry/dead-letter path is unaffected once a job is actually picked up) a different, healthy sink's delivery. A well-sized pool makes this rare, not impossible.

In the v0.6.0 run-creation path, the plane attempts the tool-call broker
subscription synchronously before enqueue. A successful registration therefore
precedes the runner's first event; event consumption and sink dispatch remain
asynchronous. Subscription failure is logged and run creation continues. The
watcher cancels its broker context when it finishes, with a two-hour ceiling for
an orphaned run. This fixes observer startup ordering, not durable or exactly-once
tool-hook delivery. It does not change the requirement for an explicit runner
`tool_call` event or turn that hook into a policy gate.

Event hooks are also usable directly from Go code by embedding runkite as a library: any type implementing `hooks.Sink` can be registered on the `*hooks.Dispatcher` via `apiServer.SetHookDispatcher`, independent of the webhook config above.

`preflight_hooks` are **synchronous** gates that can **allow or deny** a run **before** any thread auto-create, thread claim, or run row (Promptfoo-style guardrails). They are separate from `webhooks`: observational sink delivery does not decide whether a run may start, while preflight hooks can refuse it. Tool-hook observer registration still happens before enqueue as described above. Same first-file / control-plane-wide convention as `webhooks`.

Each entry POSTs a `before_run` event JSON (`type`, `run_id`, `thread_id`, `agent_id`, `tenant_id`, `data.input`, `timestamp`) to `url`, with the same optional `X-Runkite-Signature` HMAC as webhooks. The gate must respond `2xx` with `{"allow": true}` or `{"allow": false, "reason": "..."}`. Deny, non-2xx, timeout, or malformed JSON → **fail closed** (`403` to the client; no thread auto-created for a new `thread_id`, no run persisted, no `run_start` webhook). `timeout_ms` defaults to `2000`. Multiple entries all must allow (first deny wins). Library embedders can `RegisterGate` any `hooks.Gate` implementation on the same Dispatcher.

`policy` is opt-in and control-plane-wide (first-file). When the key is absent, connector access stays V1-open after runner auth + run-binding. When the `policy` section is present (even as `"policy": {}`), connector access is fail-closed and grants may be supplied via config, Admin `/admin-api/policy-grants` overlays, and/or a sync `webhook`; a grant must match `(tenant_id, agent_id, connector)` from the in-flight run (see [Trust & governance](trust-governance.md)). Optional `webhook` is a sync PolicyProvider (same HMAC / fail-closed culture as `preflight_hooks`, not the async `webhooks` path); its response may use `"effect": "pending"` for connector tool HITL (Admin `/admin-api/pending-actions` on SQL backends; approval requires Admin authority or a verified tenant Review identity with `governance:approve`, and remains subject to the pending row's applicable exact argument, target, policy and review-authority bindings; the agent must retry the same arguments after approve; a different amount is a new row). Optional `predicates` are config-only argument checks on connector MCP `tools/call` (not in-graph `AuthorizeTool`): after a matching grant, before the sync webhook. `effect` is `deny` or `pending` only; predicates never grant access. `when.path` is a dotted map path (numeric segments index arrays); missing path does not match. Ops: `eq` `neq` `gt` `gte` `lt` `lte` `in` `contains` `exists`. Numeric compares use JSON numbers only (string `"100"` vs number `100` does not match). Empty `agent_id` = whole tenant; empty `tool` = every tool on that connector. Invalid rows are skipped at engine start (logged), not silently treated as allow. Optional `cache_ttl_ms` (default `0` = off) caches allow/deny decisions for that duration in a 10,000-entry LRU; the key is a structured exact tuple `(policy_revision, stage, tenant_id, agent_id, principal, connector, tool, args_digest)` so a BYO PDP that differs by principal or a predicate that differs by amount cannot leak Alice's allow to Bob (or a $50 allow to a $250 call). Empty digest (session / `run.create`) keeps the previous name-only behavior. Any webhook field that changes the decision must stay in that key (or leave cache off). Pending is never cached. Optional `mandatory_hitl` is a list of `{tenant_id, agent_id?, connector, tools?}` deployment defaults that force matching `tools/call` **allows** to pending (`reason_code: mandatory_hitl`) even when grants/webhook would allow; hard deny is not elevated; empty `agent_id` = whole tenant; empty `tools` = all tools on that connector. Durable SQL overlays (`/admin-api/mandatory-hitl`) win on the same `(tenant_id, agent_id, connector)` without redeploy. Optional `siem` is an **async** export sink for `policy_decision` events only (same delivery / HMAC / dead-letter path as top-level `webhooks`; never blocks Decide). Decisions are written to SQL `audit_events` when `audit` is true (default); Mongo skips durable audit. Every Decide also emits an OTel span event `policy.decide` on the current request span when `OTEL_EXPORTER_OTLP_*` is set. When `run_events` is true (default), connector policy denials / pending also publish a `tool_auth` RunEvent onto the run's stream (see [Trust & governance](trust-governance.md)); set `"run_events": false` to disable. Durable grant overlays (Admin CRUD on SQL) are separate from this config block; see `/admin-api/policy-grants`. There is no Admin CRUD for predicates this release.

**Policy identity semantics (v0.10.0):** positive grant tenant/agent/connector
scopes and tool allow entries match exact identity bytes. Restrictive predicates,
mandatory review and legacy per-grant tool denials retain conservative trimmed
coverage. Ambiguous padded configurations can therefore deny more. The evaluator
fingerprint changes, so managed approvals require fresh review. Published v0.9.0
does not contain this update. Follow
[the policy upgrade procedure](ops-runbook.md#unreleased-policy-identity-upgrade),
including app-owned continuation handling.

`rate_limit` is opt-in and control-plane-wide (read from the first discovered `langgraph.json`, same convention as `auth`); any subset of `global`/`per_user`/`per_agent`/`per_tenant` may be set, unconfigured dimensions are unlimited. Each is a token bucket: `rps` is the sustained rate, `burst` is how many requests can arrive back-to-back before limiting kicks in. `global`/`per_user`/`per_tenant` are enforced at the HTTP layer (per-user keyed on the authenticated identity, per-tenant keyed on `tenant_id` -- see Multi-tenancy -- both unlimited when no auth provider is configured, since there's no identity/tenant to key on); `per_agent` is enforced in the shared run-creation path, so it applies uniformly across REST, WebSocket, and streaming-command run starts. Exceeding a limit returns `429` with a `Retry-After` header.

`admission_limits` is opt-in and control-plane-wide (first-file), separate from `rate_limit` on purpose: these are **occupancy/quota** ceilings counted from the state store, not request-rate token buckets. Any subset of `per_tenant` / `per_agent` with `max_concurrent` and/or `max_daily` may be set (`<= 0` or omit = unlimited). `max_concurrent` counts runs in `pending` or `running`; `max_daily` counts runs with `created_at` on or after the start of the current **UTC** day. Enforced in the shared run-creation path via `CreateRunAdmitted`: a per-tenant / per-agent scope lock (Postgres advisory xact lock, MySQL `GET_LOCK`, SQLite `BEGIN IMMEDIATE`, Mongo lock-doc + transaction) then COUNT then INSERT on the **same** connection/transaction, so a burst of concurrent creates cannot all pass a stale COUNT. Exceeding a limit returns `429` with `Retry-After` (concurrent: `1`; daily: seconds until next UTC midnight). A rejected create may still leave an idle auto-created thread (claim is released); that is preferred over a non-atomic early check.

`finops` is opt-in and control-plane-wide (first-file). Optional `pricebook` maps model id → `{input_per_1k, output_per_1k}` USD for `usage_events.usd_estimate` when Output has tokens but no `cost_usd` (Admin Spend labels this **Est. USD** — estimate, not invoice). When a gateway/runner reports inline `cost_usd` (OpenRouter `usage.cost` / `total_cost`), that figure wins over the pricebook. With a non-empty pricebook, a terminal run that has tokens, no `cost_usd`, and a model id missing from the book audits `usage_unpriced` (empty pricebook = tokens-only, no alert; a present `$0`-rate row is intentional free tier). A terminal run whose reply the runner recognizes as an AI turn but from which it could extract zero token/cost data in any shape at all (an unrecognized provider/framework `usage_metadata` shape) audits `usage_unmetered` instead — this fires regardless of whether a pricebook is configured, since the gap here is missing token data, not missing pricing. Optional `budgets.tenants` / `budgets.agents` (agent keys `tenant_id/agent_id`) set UTC-day caps (`max_usd_per_day`, `max_tokens_per_day`, `max_runs_per_day`); `soft: true` allows + audits `budget_soft`, otherwise hard deny `budget_exceeded` at admission (after kill/authz/policy; break-glass does not bypass hard budgets). Optional `alerts.soft_pct` (default 80) emits approach `budget_alert` audits/webhooks under a hard cap. Approach alerts are deduped once per tenant/agent/scope/kind/UTC day per process (soft/hard still emit every time; multi-replica may still duplicate). Optional `reservation.usd_per_run` / `tokens_per_run` places optimistic `usage_holds` counted toward day caps until terminal release (0 = off). Optional `reservation.agents` map (`tenant_id/agent_id` → `{usd_per_run, tokens_per_run}`) overrides the global hold size per agent so expensive and cheap agents need not share one estimate. Optional `reservation.hold_ttl` (Go duration, e.g. `"24h"`) expires open holds older than that age so a crashed runner cannot pin day caps forever (omit / `"0"` = no sweeper; keep TTL longer than your longest expected run or an in-flight hold can expire and under-reserve until terminal). Optional `routing.enabled` + `routing.aliases` rewrites to a cheaper configured agent near soft_pct (audits `budget_route`; never bypasses hard deny). Subscribe webhooks to `budget_alert` for outbound delivery. Optional `on_hard_breach: "cancel_inflight"` drains pending/running runs in the breached tenant/agent scope when a hard cap is already exceeded (default: deny new creates only). Requires a SQL state backend for durable usage; Mongo skips writes and Admin `/admin-api/usage/*` returns `501`.

**Live Admin overlays (SQL):** the file `finops` section is the bootstrap baseline. Admins can change pricebook / budgets (and the rest of the FinOps patch shape) at runtime via `GET|PUT|DELETE /admin-api/finops` and the Spend page **Live FinOps config** editor. The writer requests a local refresh and siblings poll every 15 seconds; SQL/read failures can delay application beyond that cadence. FinOps uses a separate poller from connector grants and mandatory HITL. Overlay map keys win over the file; clearing the overlay restores file-only effective config. Writes are validated server-side (bounds, agent key shape, swapped-rate heuristics). No control-plane restart required for overlay changes.
`backend` selects where the buckets live:
- `"redis"` -- shared Lua token buckets on `REDIS_URL`, so N control-plane replicas share one ceiling (required for real multi-instance rate limiting). Fails startup if `REDIS_URL` is unset.
- `"memory"` -- process-local buckets (the historical default). Explicit opt-out of sharing even when Redis is present.
- omit -- auto: uses Redis when `REDIS_URL` is set, otherwise memory.

Redis keys are `rk:rl:{scope}:{id}` (same `rk:*` prefix as the Redis transport). A Redis eval error fails open (allows the request and logs) rather than turning an infra blip into a 429 storm; `/readyz` already surfaces Redis unavailability separately.

`cron` schedules runs on a standard 5-field cron expression (`minute hour day-of-month month day-of-week`), keyed by a schedule name that must be unique across every discovered `langgraph.json` (schedules are bootstrapped from every file, not just the first -- the same convention as `graphs`, not the control-plane-wide `auth`/`rate_limit`/`webhooks`/`custom_routes` singletons). `timezone` is an IANA name (e.g. `America/New_York`); omit it for UTC. `enabled` defaults to `true`; set it to `false` to keep a schedule registered but dormant. Every fire creates a run on a fixed thread `cron:<schedule-name>` -- the same thread every time, so a schedule's run history is browsable as one continuous thread via `GET /threads/cron:<schedule-name>/history` like any other -- and is enqueued exactly like a client-triggered run, so `llm_cache`, rate limiting, event hooks, and everything else in this list apply to it unchanged. If a previous fire's run is still in flight when the next one comes due, the new one is rejected the same way any overlapping run on a busy thread would be (no concurrent runs stack up on one schedule).

**Named-tenant cron routing (v0.10.0):** configuration-file schedules above
remain in the default tenant. For named schedules created through supported
tenant-scoped store callers, dispatch and Admin history share a bounded
`cron-tenant:v1:<digest>` ID. An existing exact-owned legacy `cron:<name>` thread
is reused when canonical is absent, preserving its state and checkpoint key.
Stop all cron writers for upgrade or rollback; older schedulers can split new
history during a mixed-version rollout. No data is renamed or imported. See
[tenant routing and older-schema limits](ops-runbook.md#cron-tenant-thread-routing-unreleased).

The scheduler polls every 15 seconds. A **restarting** schedule (one that has fired at least once before, per `cron_claims`) catches up to the single latest fire missed while the process was down, not a backlog of every missed one -- a catch-up storm isn't what "cron" means to most users. A **brand new** schedule (never claimed before) starts counting from the moment it's registered instead, so adding a schedule doesn't surprise-fire it immediately just because its expression's most recent occurrence already passed before it existed. With multiple control-plane replicas sharing one Postgres database, the `cron_claims` table (`INSERT ... ON CONFLICT DO NOTHING` keyed on `(schedule_name, fire_time)`) admits one winner for each retained equal-fire claim. A bounded live test with two real Postgres/Redis planes observed two minute-boundary fires with one winner each. A delivery error can follow queue acceptance or completed work. v0.10.0 retains the fire claim for admitted, completed or uncertain outcomes rather than retrying them automatically. Reconcile the original run and use downstream idempotency. Shared claims do not guarantee exactly-once dispatch or business effects. A proven precreation rejection (including atomic admission-limit denial) or positively applied never-started rollback releases its claim so the next tick can retry the same fire. Ambiguous run writes, cleanup failures and finalization failures retain the claim; a dispatch rejected because the schedule's own previous run is still in flight keeps the claim (that occurrence is skipped, not retried) rather than resigning it to overlap with a run that's still busy. This claim table grows by one row per schedule per fire (typically hourly/daily -- slow, but unbounded without cleanup); see the Retention section above's `cron_claims_max_age` for the periodic sweep that covers it. Inspect what's actually registered at `GET /internal/cron`. See `examples/cron_agent/`.

### SQL policy overlay synchronization

Admin grant and mandatory-HITL mutations commit durable SQL rows, then request
an immediate refresh on the writing replica. Other replicas poll every 15
seconds. Application depends on a successful SQL load and engine update;
15 seconds is not a maximum propagation time or a fleet-wide revocation
acknowledgement. A saved row alone does not prove that every replica enforces it.

**v0.11.0 synchronization correction:** grants and mandatory-HITL overlays are loaded
from one consistent SQL snapshot and applied together to the existing engine.
With policy enabled on SQL, startup must load the initial coherent snapshot
before constructing the engine; a failed or missing snapshot stops startup.
After startup, a load failure keeps the last applied snapshot and its
acknowledged marker; a later successful poll retries unchanged rows.
Separate Admin requests remain
separate SQL mutations. This does not add policy publication/history or make
FinOps overlays part of the same snapshot. Successful Admin writes expose the
local refresh result through `X-Runkite-Policy-Reload: applied|pending|disabled`;
`pending` does not roll back the committed row. The header is not a fleet
acknowledgement. See the [Admin contract](admin.md#governance-pages-sql-backends),
[engineering record](internal/policy-overlay-synchronization.md) and
[recovery procedure](ops-runbook.md#policy-overlay-synchronization).

<a id="applied-sql-authority-generation-unreleased"></a>

### Applied SQL authority generation (v0.11.0)

RFE #123 adds no switch or SQL migration beyond B2. A nil ledger head remains
content-only until the first real participating mutation. A valid applied head
binds lineage/generation/publication/content metadata into `policy-v1`; once
bound, unversioned/regressing/conflicting or drifted replacements are rejected.
Failed refresh retains last-good enforcement and does not imply global deny.
Upgrade every HTTP replica/custom integration together. Configuration-only/PDP
label ABA and database restore/restart are not covered by this SQL guarantee.
See [rollout](ops-runbook.md#sql-policy-authority-generation-unreleased) and
[process metadata](admin.md#applied-sql-policy-identity-unreleased). Published
v0.10.0 does not include it.

<a id="durable-policy-history-foundation-unreleased"></a>

### Durable policy history foundation (v0.11.0)

RFE #121 introduces SQL ledger migration 24 (Postgres/SQLite) or 25 (MySQL), with
no new configuration switch or public publish action. All four immediate SQL
grant/HITL upsert/delete paths participate in head/history transactions. Stop
and upgrade every writer before relying on recorded coverage. Read-only history
never initializes or repairs it. Old binaries/direct SQL remain outside the
cooperative protocol; observed drift blocks participating writes, not current
runtime execution. The history response is storage metadata;
[applied binding](#applied-sql-authority-generation-unreleased) is a separate local observation. Published v0.10.0 remains unchanged. See
[upgrade guidance](ops-runbook.md#policy-history-foundation-unreleased).

<a id="app-owned-approval-revision-fence-unreleased"></a>

### App-owned approval revision fence (v0.11.0)

CPH-04B1 requires supported local policy-revision binding on app-owned pending
rows, without adding a configuration switch, schema migration or helper request
parameter. Upgrade all Decide/poll/review HTTP replicas together and resubmit
unbound reviews. `policy.webhook.revision` remains an operator declaration;
advance it when remote rules change. It does not attest their actual contents.
See [rollout](ops-runbook.md#app-owned-approval-policy-binding-unreleased).
Published v0.10.0 keeps the earlier app-owned approval behavior.

<a id="policy-preview-unreleased"></a>

### Policy preview (v0.11.0)

[Policy preview](admin.md#policy-preview-unreleased) adds no configuration flag,
SQL migration or worker protocol. It needs an enabled, supported, bounded active
policy engine on the responding HTTP process. GET exports only applied grants
and mandatory-HITL overlays; configured baselines, predicates and remote contract
stay private and unchanged in the detached comparison. Unsupported legacy source
shapes are refused for preview without changing their live evaluator. Both
candidate arrays are complete replacements, not patches. This is v0.11.0
functionality under RFE #117; published v0.10.0 is unchanged.

<a id="security-posture-unreleased"></a>

### Security posture (v0.11.0)

The read-only Admin posture report adds no deployment configuration switch,
migration or runner message. It projects existing policy/audit/evidence wiring,
backend interface support and dated process-local check/write observations.
The server defines a 60-second SQL-check freshness window; this is separate
from apply time and the browser's report receipt. Worker observations and live
deployment qualification remain unknown. See the [Admin guide](admin.md#security-posture-unreleased)
and [RFE #115 record](internal/effective-security-posture.md).

<a id="connector-destination-policy-unreleased"></a>

### Connector destination policy (v0.11.0)

A connector can opt into `destination_policy` beside `auth` and `mcp`, either
inline or through `config_ref`. It specifies a nonsecret name/revision, schemes
(default HTTPS), exact `allowed_hosts`, explicit `allowed_ports`, optional
`allowed_private_cidrs` inside RFC1918/ULA and `proxy_mode: direct` (the only
supported mode). Policy keys are strict; the complete candidate schema and
example are in [Connectors](connectors.md#connector-destination-policy-unreleased).
When using `config_ref`, write the profile in that referenced file. A non-null
inline profile beside `config_ref` is rejected rather than ignored. `config_ref`
itself must use that exact spelling and appear at most once; replacement by a
duplicate empty/null reference or a noncanonical alias is rejected. The loader
requires exactly one YAML/JSON document in each referenced file; trailing
comments/whitespace are allowed, extra documents or values are not. It
also rejects duplicate destination fields, reserved destination-name variants,
misplaced destination fields, global destination fields and duplicate connector
definitions. Write YAML profile values directly instead of using profile aliases
or destination-bearing merges; a whole safely resolved connector alias is allowed.
A single explicit null profile remains absent; unrelated extension fields retain
their earlier behavior. See the connector reference for the exact reserved
namespace and compatibility limits.

The profile governs connector MCP and OAuth HTTP requests on the plane. It
validates all DNS answers and pins connections while preserving TLS hostname
verification. It does not govern global Vault clients or arbitrary worker
networking. It participates in v5 managed target identity and token-cache
isolation. Upgrade every HTTP replica before enabling it; published v0.10.0
does not implement this new contract. Admin metadata describes configuration only, with no
health or fleet acknowledgement. Follow the [rollout procedure](ops-runbook.md#connector-destination-policy-unreleased)
and [RFE #113 record](internal/connector-destination-policy.md).

### Required policy audit

Availability: released control planes since v0.7.0 include this setting,
including v0.10.0. Use matching released artifacts and follow the
[coordinated upgrade](ops-runbook.md#assignment-identity-upgrade) when moving to
v0.10.0.

Set `"audit_required": true` inside the existing `policy` block to require durable decision writes before admission or connector access proceeds. `audit` defaults to true; combining required audit with `"audit": false` is invalid. Startup requires a SQL audit store (Postgres, MySQL or SQLite). Mongo cannot enable this mode.

Required audit is checked on every decision, including cache hits. If persistence fails, allow or pending becomes deny with `policy_audit_failed`; existing denials retain their original reason. Approved connector actions are not consumed during the failure, and break-glass cannot bypass it. Traces and SIEM mark strict failures with `policy.audit_failed` and `audit_failed` respectively. Restore the database and retry only operations known not to have been dispatched. Omit `audit_required` to retain best-effort audit behavior.

### Managed connector action evidence

v0.7.0: set `"action_evidence": true` in the existing
`policy` block and also enable `"audit_required": true`. SQL is required
(Postgres, MySQL or SQLite); auditing cannot be disabled. Both flags default off.
Apply capture consistently to every serving replica after the
[database upgrade](ops-runbook.md#connector-action-evidence-upgrade).

This records managed MCP `tools/call` attempts, not arbitrary SDK tools or
standalone decisions. Before the protected send, SQL commits dispatch intent
and any approval consumption together. Observations distinguish complete
responses from unknown outcomes; neither is an external-effect guarantee.
`retention.connector_actions_max_age` optionally prunes old resolved action
history independently of runs, for example `"720h"`. It is off by default and
preserves unresolved/unknown records. See the
[operator manual](../site/support/connector-actions.html) for configuration,
state meanings, privacy, capacity planning and safe investigation.

### Payload shrink

Opt-in cap on **connector MCP `tools/call` results** after a successful downstream response. Off by default (missing section or `"enabled": false` is byte-identical to a plane without this feature). First-file, like `policy` / `finops`. Restart to change. No Admin CRUD.

```json
"payload_shrink": {
  "enabled": false,
  "max_bytes": 32768,
  "preview_bytes": 2048,
  "cache_ttl": "15m",
  "max_store_bytes": 67108864
}
```

| Field | Default | Notes |
|-------|---------|-------|
| `enabled` | `false` | missing section = off |
| `max_bytes` | `32768` | shrink when the JSON-RPC **body** is longer than this |
| `preview_bytes` | `2048` | prefix kept in the stub (`0` is valid: notice only) |
| `cache_ttl` | `15m` | Redis TTL (`time.ParseDuration`); must be in `[1m, 24h]` |
| `max_store_bytes` | `64 MiB` | per `(run_id, generation)` stash budget |

`max_bytes >= 1024`, `preview_bytes < max_bytes`, `max_store_bytes >= max_bytes`. Invalid config exits at serve.

Requires `REDIS_URL`. Enabled without Redis: original body is forwarded (warn once at startup). Shrink never fails the tool call: a Redis error after a successful downstream response passes the original body through.

No-op (original `respBody`) when: disabled; Redis nil; method is not `tools/call`; JSON-RPC `error`; body `<= max_bytes`; stub would be larger; stash/budget Redis error; budget would exceed `max_store_bytes`.

`tools/list` gains `runkite_retrieve_payload` only when shrink is live. Retrieve is plane-served (session-bound) and does not need a connector grant. Keys: `rk:payload:v:{run}:{gen}:{ref}` and `rk:payload:b:{run}:{gen}`.

See [Connectors](connectors.md).

### Fixture replay header

`X-Runkite-Simulation` is an HTTP header on create-run (`runkite sim`), not a `langgraph.json` field. See [Fixture replay](sim.md).

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `HTTP_PORT` | `2026` | HTTP API listen port |
| `GRPC_PORT` | `50051` | gRPC bridge listen port |
| `POSTGRES_DSN` | (unset) | Postgres connection string; enables Postgres state backend |
| `MYSQL_DSN` | (unset) | MySQL connection string (`user:pass@tcp(host:3306)/db?parseTime=true` -- the `parseTime=true` param is required); enables MySQL state backend (checked after `POSTGRES_DSN`, before `MONGO_URI`) |
| `MONGO_URI` | (unset) | MongoDB connection URI; enables MongoDB state backend (checked after `POSTGRES_DSN`/`MYSQL_DSN`, so setting multiple backend env vars at once is deterministic, not a race). **Must point at a replica set** (even a single-node one, e.g. `?replicaSet=rs0&directConnection=true`) -- `UpsertAgent`/`PublishRegistryEntry`/`DeleteRegistryEntry` run inside real Mongo transactions, which a standalone `mongod` rejects outright rather than silently degrading to non-atomic writes |
| `MONGO_DB` | `runkite` | MongoDB database name (used when `MONGO_URI` is set) |
| `REDIS_URL` | (unset) | Redis URL; enables Redis transport (queue + broker + cancel) |
| `NATS_URL` | (unset) | NATS URL; enables NATS/JetStream transport (queue + broker + cancel) -- checked after `REDIS_URL`, ignored if that's also set |
| `KAFKA_URL` | (unset) | Kafka broker address(es), comma-separated for multiple; enables Kafka for the job queue only (see `internal/transport/kafka`'s own package doc for why) -- checked before `REDIS_URL`/`NATS_URL`, so setting both `KAFKA_URL` and `REDIS_URL` means "Kafka queue, Redis broker/cancelbus," not "Redis for everything" |
| `RUNKITE_KAFKA_ALLOW_NONATOMIC_FENCES` | `false` | v0.10.0: Kafka queue construction fails before broker access unless this is explicitly `true`. Compatible mode has no cross-replica atomic queue CAS, even with `REDIS_URL`. Redis only supplies separate event/cancel and reclaim-leader functions. |
| `KAFKA_JOB_PARTITIONS` | `1` | Partitions per Kafka job topic, only applied the first time a topic is created -- raise to match/exceed your replica count for genuine concurrent multi-replica dequeue (see the Kafka transport section's own honest default-1 ceiling) |
| `DATABASE_PATH` | `./runkite.db` | SQLite file path (used when none of `POSTGRES_DSN`/`MYSQL_DSN`/`MONGO_URI` is set) |
| `QDRANT_URL` | (unset) | Qdrant REST base URL; fallback for `vector_store.url` when `vector_store.type` is `"qdrant"` (only read if `vector_store` is configured at all -- doesn't enable Qdrant by itself, unlike `POSTGRES_DSN`/`MYSQL_DSN`/`MONGO_URI` for the state backend) |
| `WEAVIATE_URL` | (unset) | Weaviate REST base URL; fallback for `vector_store.url` when `vector_store.type` is `"weaviate"` (same opt-in-only convention as `QDRANT_URL`) |
| `PINECONE_URL` | (unset, defaults to `https://api.pinecone.io`) | Fallback for `vector_store.url` when `vector_store.type` is `"pinecone"`; override to point at a self-hosted Pinecone Local instance |
| `PINECONE_API_KEY` | (unset) | Fallback for `vector_store.api_key`; required for a real Pinecone account, ignored entirely by Pinecone Local |
| `LANGGRAPH_CONFIG` | (unset) | Path to langgraph.json (alternative to --config flag) |
| `RUNNER_TOKEN_<kind>` | (unset) | Runner auth for that kind (e.g. `RUNNER_TOKEN_PYTHON_LANGGRAPH`). One token or comma-separated allowlist (fleet/rotation); runners send a single `RUNNER_TOKEN`. Soft max 16 tokens/kind. |
| `RUNNER_TENANTS_<kind>` | (required when client auth + `RUNNER_TOKEN_*`) | Comma-separated tenant allow-list for that kind's `X-Runkite-Tenant-Id` on unbound `/internal/*` (e.g. `RUNNER_TENANTS_PYTHON_LANGGRAPH=acme,beta`). With client-facing auth and runner tokens, **every** tokenized kind must have a list or `serve` refuses to start; use `default` for single-tenant. Missing header counts as `default`. |
| `RUNKITE_POSTGRES_RLS` | (unset) | When `true`/`1`/`on` with `POSTGRES_DSN`, enable FORCE row-level security on tenant-scoped tables, stamp `app.tenant_id` / `app.is_system` on each pool checkout, and `SET ROLE runkite_app` (NOBYPASSRLS) on tenant requests so RLS still applies when the DSN user is a superuser (typical CI/dev). The DSN role needs `CREATEROLE` (or superuser) so Init can `CREATE ROLE runkite_app` and `GRANT … WITH SET TRUE` (Postgres 16+). After Init, `SET ROLE` failures are fail-closed (no silent bypass). Turning the flag off and restarting drops Runkite's policies / FORCE so sticky deny-all does not linger. Defense-in-depth under application `WHERE tenant_id` filters — see [Multi-tenant](../site/support/multi-tenant.html). Off by default. |
| `VAULT_ADDR` | (unset) | HashiCorp Vault base URL for connector `auth.secret_ref` `vault:` scheme (KV v2 `…/data/…` or KV v1 without `/data/`). See [Secrets](../site/support/secrets.html) / [ops runbook](ops-runbook.md#4-secrets-patterns). |
| `VAULT_TOKEN` / `VAULT_TOKEN_FILE` | (unset) | Vault token, or path to a token file (prefer Agent Injector). One of these is required when any connector uses `vault:`. |
| `VAULT_NAMESPACE` | (unset) | Optional Vault Enterprise namespace (`X-Vault-Namespace`). |
| `VAULT_ALLOWED_PREFIX` | `secret/data/runkite/` | Fail-closed allowlist for `vault:` paths after `path.Clean` (rejects `..`). Default matches KV v2; for KV v1 set e.g. `secret/runkite/`. |
| `LOG_LEVEL` | `info` | `debug`\|`info`\|`warn`\|`error` (case-insensitive). Same variable, same values, on the control plane and both runners. |
| `LOG_FORMAT` | `text` | `text`\|`json`. `json` is the shape a log aggregator (Datadog, Grafana Loki, etc.) expects -- see [Logging](api.md#logging) below. |
| `TLS_*` / `GRPC_TLS_*` / `RUNKITE_TLS_*` | (unset) | Pod/process TLS and mTLS — see [Auth → TLS](auth.md#tls--mtls). Helm chart `tls:` mounts Secrets and sets these; see [chart README](../deploy/helm/runkite/README.md#pod-tls--mtls). |

### Database CLI

Backend selection matches `serve` (`POSTGRES_DSN` → `MYSQL_DSN` → `MONGO_URI` → SQLite `DATABASE_PATH`):

| Command | Behavior |
|---------|----------|
| `runkite db upgrade` | Apply pending numbered schema migrations (`schema_migrations`). `serve`/`dev` also do this on startup via `Init`. Pre-versioned DBs run baseline Up (self-heal ADD COLUMN) then stamp v1. |
| `runkite db downgrade` | Roll back the most recently applied migration (prints a warning first). Baseline (v1) Down drops application tables/collections (destructive). Exits `1` when already at version 0. |
| `runkite db reset` | Truncate (or delete the SQLite file) and re-upgrade to latest. |

### Vector-store CLI

Requires a `vector_store` section in `langgraph.json` (`--config` / `LANGGRAPH_CONFIG`). Does not share the state `schema_migrations` table.

| Command | Behavior |
|---------|----------|
| `runkite vector upgrade` | Apply pending vector schema (pgvector: numbered Ups via `vector_schema_migrations`; Qdrant/Weaviate/Pinecone: create-if-missing `Init`). `serve`/`dev` also call `Init` when vector_store is configured. |
| `runkite vector downgrade` | Roll back one pgvector migration (baseline Down drops `vector_items`). Exits `1` for backends without a Down step, or when already at version 0. |

Future pgvector schema changes are new numbered Up/Down steps -- not ad-hoc `ALTER` trails inside a single growing `Init`. Dimension changes are still not migrated (drop/recreate).

<a id="approval-authority-and-quorum-unreleased"></a>

## Approval authority and quorum (v0.7.0)

Availability: v0.7.0. The existing
policy gate must already hold an operation; these requirements do not force
otherwise allowed operations to become pending. For example:

```json
{
  "policy": {
    "audit_required": true,
    "action_evidence": true,
    "approvals": {"required_approvals": 2, "exclude_requester": true}
  }
}
```

`required_approvals` defaults to 1 and accepts 1 through 5. A quorum above one
or requester exclusion requires distinct authenticated reviewer identities.
Exclusion also requires a known immutable requester: the durable run principal
for managed operations, the authenticated caller for standalone decisions.
Partial reviews leave status `pending`; HTTP 200 does not mean quorum completed.
The default-one local mode retains its existing empty-actor behavior. Identity
providers must give one person a stable identity; Runkite does not merge accounts.

Managed approvals bind `policy-v1-<sha256>` from the effective configured policy.
Set `policy.webhook.revision` to a nonsecret operator-managed contract label when
remote PDP rules change. This records declared policy identity, not attestation
of remote code. Secret values are excluded. `mcp.pin_tools: true` opts a connector
into actual `tools/list` schema discovery and dispatch recheck, producing optional
`tool-v1-<sha256>` authority. It does not identify remote implementation.
Connectors using schema pinning or registered credential bindings use target-v2;
unchanged legacy descriptors retain target-v1. See [connectors](connectors.md#managed-policy-and-tool-contracts-unreleased).

<a id="durable-action-export-unreleased"></a>

## Durable action export (v0.7.0)

Configure one first-file `policy.action_export` destination alongside required
audit and action evidence:

```json
{"policy":{"audit_required":true,"action_evidence":true,"action_export":{
  "name":"security-events","url":"https://collector.example/runkite",
  "secret_ref":"file:/private/runkite/export-hmac", "max_attempts":10
}}}
```

`max_attempts` defaults to 10, with an upper bound of 100. HTTPS is required;
`allow_insecure_loopback: true` permits HTTP only for literal-loopback tests.
URLs cannot contain userinfo, query parameters or fragments. `secret_ref` resolves
the HMAC signing key outside this configuration; rotating the key does not move
a queue. The effective sink ID hashes the logical name, exact URL and envelope
schema. Changing destination creates another sink ID, leaving its old queue
held until the original destination is configured again.

SQL inserts each metadata-only delivery with its action event before dispatch.
An asynchronous worker uses the existing HMAC HTTP sender without hidden retries,
then records acknowledgement or bounded retry/dead-letter state. Delivery is at
least once with a stable delivery ID, not exactly-once remote processing. This
is distinct from best-effort `policy.siem` decision hooks. See
[action delivery operations](../site/support/security-completion.html#evidence-delivery).

<a id="registered-vault-database-credentials-unreleased"></a>

## Registered Vault database credentials (v0.7.0)

Top-level, first-file `credential_leases` requires SQL, required audit and action
evidence. This is a registration example with placeholder destinations and
private mounted files, not a ready-to-run Vault deployment:

```json
{"credential_leases":{"keyring_file":"/private/runkite/handle-keyring.json",
 "bindings":[{"id":"reporting-v1","address":"https://vault.example",
 "token_file":"/private/runkite/vault-token","mount":"database",
 "role":"report_reader","consumer_id":"reporting-mcp",
 "max_ttl_seconds":300,"renew_seconds":60}]}}
```

Bindings also accept optional `namespace`, `retired` and test-only
`allow_insecure_loopback`. Max TTL is 1 second through 24 hours; renewal increment
must be positive and no greater than that ceiling. Vault must independently
enforce its database role's maximum TTL, including lost issuance responses.
`consumer_id` must identify a configured MCP connector whose auth is
`{"type":"vault_database","credential_binding":"reporting-v1"}`. The trusted
external executor accepts privately forwarded HTTP Basic database credentials.
The agent does not receive a Vault path, role, username, password or lease handle.
Ordinary bearer-only MCP servers require a credential-aware adapter.

Relative token/keyring paths resolve from the first configuration file. Both
files must be private process-owned regular files, mode 0600, without symlinks.
Mount the same retained keyring on every replica. Keep old keys and retired
provider bindings until their exact leases have confirmed cleanup. Actual
provider TTL bounds the consumer callback; there is no automatic renewal loop.
See [lease operations](../site/support/security-completion.html#credential-lifecycle).

<a id="registered-database-lease-evidence-unreleased"></a>

### Registered database lease evidence (v0.11.0)

A build containing CPH-06A adds metadata interpretation to the existing lease
GETs without a new provider configuration or probe. Admin selects an explicit
tenant; Review sees only its verified tenant's lease rows. Registration describes
this serving replica, not the fleet or working credentials. Keep old revisions
and keyring keys for cleanup. Token rotation does not change the configured
binding hash or prove that access works.

The schema-version-1 `health` projection separates registration, recorded TTL,
revocation evidence and `access_verification`. Verification stays unverified
with reason `no_scoped_check_recorded`, null `checked_at` and null `valid_until`.
No provider operation, secret-file read or lifecycle write runs on GET. Missing
old-server evidence stays unavailable. See [the operator guide](../site/support/credential-health.html)
and [engineering rationale](internal/credential-health-evidence.md).

<a id="execution-pools-and-external-workloads-unreleased"></a>

## Execution pools and external workloads (v0.7.0)

`execution_pools` maps a pool to an existing framework kind and explicit tenant
and agent sets; a graph file selects `execution_pool`. The effective queue kind
is `pool-<name>`. Configure a distinct `RUNNER_TOKEN_POOL_<NAME>` on the plane
and its matching worker `RUNNER_TOKEN`; broad framework or tenant tokens cannot
widen pool membership. Python and TypeScript workers select the pool with
`--execution-pool` or `RUNKITE_EXECUTION_POOL`.

Optional Helm `networkPolicy.egress.enabled` requires proxy-only runners and
operator-listed DNS/model/telemetry/backend destinations. An enforcing CNI is
required. The separate experimental `python-isolated` profile uses an external
OpenShell 0.1.8 supervisor and an explicit JSONL workload. It does not rehost an
unchanged SDK adapter. See [the implementation and qualification boundaries](internal/constrained-execution.md).

<a id="assignment-identity-protocol-unreleased"></a>

## Assignment identity protocol (v0.10.0)

Current source requires matching plane and runner builds. `GetJob` and
`WatchCancels` advertise `assignment_identity_version: 1`; an older or custom
worker without that capability is rejected before work is dequeued. Each
assignment supplies a nonempty `run_incarnation_id`. Preserve its exact printable
ASCII value (1 to 256 bytes), without trimming or replacing it from a later read.

Bound HTTP requests send `X-Runkite-Run-Incarnation` alongside the existing exact
run-ID header and `X-Runkite-Generation`. Lifecycle gRPC messages echo the same
record identity. The tuple is `(run_id, run_incarnation_id, generation)`:
reclaim preserves the record and advances generation; deletion/recreation creates
a different record. A missing proof has no fallback. Fleet credentials and any
configured workload-owner certificate still authorize the caller.

Follow the [coordinated upgrade](ops-runbook.md#assignment-identity-upgrade) and
[engineering contract](internal/assignment-identity.md). Published v0.9.0 packages
do not implement this source contract. SQL finalization also requires migration
23 on Postgres/SQLite or 24 on MySQL: usage events and holds bind to the original
record, with event uniqueness per run/record/source. Back up and drain all writers
before `runkite db upgrade`, then deploy matching planes, runners and custom store
implementations. Legacy unbound accounting and bare terminal-hook claims are
preserved, not guessed or backfilled; a collision requires explicit reconciliation
and fresh operation IDs for intentional new work. No new public Run field is
added. Mongo's internal ObjectID proof does not enable SQL-only public run
references, governance or durable usage.

<a id="conditional-sql-publication-unreleased"></a>

## Conditional SQL publication (v0.11.0)

No new policy configuration flag is needed for the separate
[conditional publication workflow](admin.md#conditional-policy-publication-and-rollback-unreleased)
under [RFE #125](https://github.com/getrunkite/runkite/issues/125). It requires an
enabled supported SQL policy engine with matching applied source, the B2/B3
protocol and verified explicit Admin access. Upgrade all enforcing HTTP replicas
and enable strict permissions deployment-wide. Null ledger head remains valid
before the first real mutation; source GET does not initialize it. Configuration
baselines, predicates, actual PDP rules and FinOps overlays are not changed by a
SQL full-set publication or historical After-content restore. Published v0.10.0
lacks this endpoint/UI. See [API](api.md#conditional-policy-publication-unreleased)
and [recovery runbook](ops-runbook.md#conditional-policy-publication-and-rollback-unreleased).

<a id="explicit-vault-provider-inspection-unreleased"></a>

## Explicit Vault provider inspection (v0.11.0)

CPH-06B adds optional per-binding `provider_verification` with
`token_use_policy: "unlimited"` and a required HTTPS `destination_policy`.
Absence disables checks; invalid/unknown/duplicate configuration fails startup.
The existing `token_file` is the exact runtime management-token source, not a
separate checker identity. Inspect the [full contract and example](internal/vault-provider-verification.md#opt-in-without-changing-lifecycle-behavior).
Authenticated inspection can consume a limited token use if the operator's
unlimited-use contract is incorrect. This profile does not change existing lease
binding hashes or apply its network guard to all lifecycle Vault requests.

Permission to make the observations is separate from the four reported operation
capabilities: the checked token needs `read` on `auth/token/lookup-self` and
`update` on `sys/capabilities-self` for both inspection steps to succeed. Failure
of either step does not establish an invalid database credential. See the
[isolated qualification setup and limits](internal/vault-live-qualification.md)
under RFE #133. Final local Linux arm64 race/browser qualification passed against
Vault 2.2.2. The corrected hosted amd64 race job also passed all 14 cases;
PR #137 merged as `4a952fd5` after all 18 checks passed. Runtime release remains
pending.
Fixture settings are not a production deployment recipe.
