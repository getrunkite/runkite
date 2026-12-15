# MCP Server

> Deep dive moved from the root README. For a 60-second overview see the [root README](../README.md).

<a id="initial-terminal-observation-v0110-candidate-unpublished"></a>

## Initial terminal observation (v0.11.0)

Final qualification found that SQL can commit a terminal run while cancelled
producer finalization prevents the broker's terminal signal. The initial MCP
waiter, also shared by blocking wait/A2A paths, could remain waiting despite that
stored result. The v0.11.0 repair adds original-record-fenced durable polling
at 250 ms and cancels its owned subscription on return; the normal broker path
remains immediate. Repaired source `7f1aa740` passed sixteen targeted local Linux
arm64 SQLite/in-process race tests and the fifteen-case installed-consumer
milestone. Final-source hosted and actual public-artifact qualification
subsequently passed; see the [v0.11.0 publication record](internal/release-verification-v0110.md).

This changes observation, not execution or accounting authority. Unknown remains
an error requiring reconciliation. No effect is repeated, no retained work is
acknowledged and interrupted finalization is not retried by the waiter. Keep the
same saved operation ID/reference under the existing recovery contract; do not
create new work merely because the original call has not returned. Published
v0.10.0 does not contain this repair. The waiter cancels its owned
subscription context; Redis honors it, while the current in-process broker keeps
the subscription until broker close. This does not claim backend-wide resource
removal or unchanged polling cost.

<a id="scoped-specialist-access-unreleased-source-checkout-only"></a>

## Scoped specialist access (v0.10.0)

v0.10.0 adds scoped MCP permissions and durable observation references. It accepts `agents:<id>:run` on `/mcp`, advertises only
runnable agents and rechecks invocation authority. Pair it with the new explicit
`agents:<id>:observe` grant for exact public run GET/wait recovery. No `read` or
`write` grant is needed for that profile. Other REST paths remain separately
authorized. No-auth local mode and existing broad permissions remain compatible.

Stateful sessions capture authority. Every later HTTP request must match its
canonical tenant, identity, permissions, verification, provenance and claims;
permission reordering/duplicates are equivalent. Changed authority requires a
new session. This is request-time checking, not cancellation of an already
admitted call.

On SQL, completed managed tool results add a nonsecret
`_meta["runkite/run_reference"]` identity reference. Public exact run GET/wait
responses return the same value in `Runkite-Run-Reference`. Persist the first
reference and send `Runkite-Expected-Run-Reference` on recovery. Scoped wait
requires it. A supplied reference is checked for broad credentials too. A
missing or replaced retained row cannot dispatch work through these GET routes.
Before any reference is received and saved, the caller cannot prove that a run
ID was never deleted and recreated. Retention still bounds recovery and MCP
create-retry deduplication. See the [complete contract](internal/scoped-specialist-access.md).

The reverse direction of Connectors: Connectors let a Runkite *agent* consume external MCP tool servers (MCP-client); this exposes Runkite's *own* configured agents *as* MCP tools, so any MCP-speaking client (IDEs, desktop apps, or your own tooling) can call them directly.

```
POST/GET/DELETE /mcp   Streamable HTTP MCP transport (session-based, per the 2025-03-26/2025-06-18/2025-11-25 spec revisions)
```

The v0.7.0 [connector action recorder](../site/support/connector-actions.html)
is for the other direction: managed agents calling configured external MCP tools
through Runkite's connector proxy. It does not add an action-evidence record for
every incoming `/mcp` invocation. An incoming invocation still creates a managed
run; outgoing gated tool attempts inside that run can be recorded when enabled.

Every configured agent becomes exactly one MCP tool, named after its `agent_id`, using its `description` if set. Calling one dispatches a real run through the exact same `createRunCtx` + wait-for-result path every client-facing create-and-wait endpoint already uses (the same pattern A2A reuses for agent-to-agent calls) and blocks until it finishes -- MCP's `tools/call` is inherently request/response, there's no streaming variant to map Runkite's own SSE/WebSocket paths onto.

```json
// tools/call arguments
{
  "message": "What's the weather in Boston?",   // wrapped as a single user turn -- the common case
  "input": { "messages": [...] },                 // OR: raw input, for a caller that knows this agent's own shape. Wins if both given.
  "thread_id": "existing-thread-id",               // optional: continue a conversation instead of starting fresh
  "run_id": "client-operation-123"                 // optional, v0.9.0+: retry the same retained run
}
```

The result's text content is the agent's last message; a run that errors or gets interrupted comes back as a **tool-level** error (`isError: true` in the content, not a raw MCP protocol failure) so the calling LLM can actually see what went wrong and self-correct, per the MCP spec's own guidance on tool errors.

<a id="structured-input-discovery-unreleased"></a>

## Structured input discovery (v0.10.0)

v0.10.0 can enrich the nested `input` property in `tools/list` with a
usable stored agent input schema. The existing envelope and message-only calls
stay the same. Missing, stub, unsupported, invalid or oversized reports keep the
generic object shape. Local JSON Pointer references are relocated inside
`input`; external schema references are not fetched.

This is advisory discovery, not invocation validation: Runkite still forwards
raw input without filling defaults or coercing values. Tool metadata identifies
reported versus generic discovery and marks freshness as unknown. An existing
session keeps its catalog snapshot; start a new session after a report changes.
This enrichment requires v0.10.0 or newer. See the
[schema subset, limits and verification](internal/mcp-input-schemas.md).

<a id="stable-operation-ids-unreleased-planned-v090"></a>

## Stable operation IDs (v0.9.0)

v0.9.0 accepts an optional `run_id` in an agent tool's arguments.
Published v0.8.0 does not implement this MCP retry contract. REST already has
caller-supplied run IDs; the new MCP entry point reuses that existing machinery.
Check that `tools/list` advertises `run_id` before relying on it. An older
server may ignore an unknown argument rather than provide retry protection.

Generate and persist one operation ID in the calling application before the
first call. Retry with that same ID, agent and input after a lost response.
Supply the same `thread_id` if you explicitly selected one. If you omitted a
thread, a matching retry finds the originally created thread instead of
generating a replacement. Equivalent JSON objects compare structurally and
numeric values compare exactly. Reusing an ID with different agent, input or
an explicitly different thread is a tool error.

A matching retry observes the retained run. It does not dispatch a second
assignment or bill a second model cycle merely because the caller repeated
the MCP request. Successful output can be read from durable storage after
broker replay expires. Error, interrupted and timeout results remain tool
errors; an in-flight run is not rendered as completed. Without `run_id`, each
call keeps the existing new-run behavior. A shared `thread_id` alone does not
deduplicate calls.

This is a synchronous call and reattachment contract, not a background task
API. A client delivery timeout or disconnect does not prove that the worker
stopped, and it must not trigger a blind retry with a new ID. Observation uses
current caller authority; knowing an operation ID does not grant another
agent's run permission. Published v0.9.0 uses its normal write/admin authentication gate. Current
source adds the scoped profile above; it does not grant general REST reads.

Retain the run for as long as callers need retry protection. Deleting/pruning
the row ends that protection. Run insertion and queue enqueue are not one
cross-store transaction, and external tools can still need their own
idempotency. This contract does not guarantee exactly-once side effects or
turn a raw nonterminal broker event into durable completion. For clients that
need an explicit background run ID/status response, use the existing REST
create/get/wait/stream routes.

For implementation choices and qualification, see the
[engineering record](internal/mcp-retry-and-operator-flow.md).

<a id="a-trinity-caller-unreleased-example"></a>

### A Trinity caller (checkout example)

The [specialist example](../examples/trinity_specialist_mcp/README.md) shows a
Trinity agent using an explicitly installed stdio caller for one configured
Runkite specialist. It saves an immutable operation receipt before dispatch;
subsequent attempts use existing REST identity and durable wait routes without
issuing another tool invocation. A missing retained run requires investigation.
Trinity keeps its surrounding execution; only the specialist has a managed
Runkite thread/run. This is a checkout example included with v0.9.0 source,
with separate source-configuration and real Runkite protocol qualification.
See the [boundary and design](internal/trinity-specialist-boundary.md).

Mounted as a normal client-facing route (`/mcp`, not under `/internal/*`), so it goes through the exact same auth middleware (API key/JWT) as every other endpoint -- an MCP client is configured with a Runkite API key exactly the way any other Agent Protocol client would be. A session's tenant is fixed for its lifetime, resolved once at session establishment (the natural behavior for how MCP clients are actually configured in practice -- one static key per configured server entry) -- see `internal/api/mcpserver.go`'s doc comment for why the request context itself, not just the tenant/identity it carries, can't be reused across a session's later calls.

Uses the stateful (session-ID-based) Streamable HTTP transport rather than the newest stateless-only mode, since real-world MCP clients today predominantly still speak the older, session-based protocol revisions -- the official Go SDK (`github.com/modelcontextprotocol/go-sdk`) negotiates the right one automatically per client.

**Session security: bound to whoever created it.** The MCP Go SDK has its own session-hijack protection, but it keys off an OAuth-specific field none of Runkite's auth providers (API key, JWT) ever populate -- silently making that check a no-op here. Closed with Runkite's own middleware instead: the tenant + identity that established a session is recorded when it's created, and every later request against that same `Mcp-Session-Id` must match, or it's rejected with `403` -- confirmed live: a second, otherwise perfectly valid credential presenting a leaked or guessed session ID from a DIFFERENT tenant is rejected outright, not silently continued under the original tenant. This ownership record is also given an explicit TTL (30 minutes idle, swept every 5) so it doesn't grow unbounded over a long-running process -- and the SDK's own `StreamableHTTPOptions.SessionTimeout` is set to expire *before* that TTL can ever elapse (25 minutes), not left at the SDK's default of "never." A review caught this ordering as a real gap during verification: leaving the SDK's own session immortal while Runkite's ownership record still expired on schedule meant the hijack window reopened after 30 minutes of activity instead of never -- the ownership record would be swept, and the (still-alive) SDK session would then answer a mismatched caller's request instead of ever reaching the check. Fixing it just meant configuring the SDK's own idle timeout deliberately rather than leaving it unset.

**Multi-instance: `/mcp` needs sticky routing, unlike the rest of the API.** Session state (the SDK's own, and Runkite's session-ownership tracking above) lives in one replica's process memory -- a client's `initialize` landing on replica A, then a later call for that same session landing on replica B via plain round-robin, gets a genuine `404 session not found` from B. `docker-compose.multi.yml`'s `deploy/nginx-multi.conf` handles this with `hash $remote_addr consistent` on a dedicated `/mcp` upstream (open-source nginx, no nginx-plus or external session store needed) -- confirmed live, including a real pitfall found while testing it: hashing on the session ID itself (the more obvious-seeming choice) does NOT work, since that ID is an opaque, effectively random string a replica only assigns AFTER already being picked by some OTHER key, so its own hash value has no relationship to which replica actually holds it -- confirmed by reproducing the exact failure this way before switching to the client-address-based hash, which is consistent across a session's entire lifetime by construction (the key never changes), not by chance. If you're running a self-managed multi-instance deployment without this nginx config, you need the equivalent (or a single `/mcp`-serving replica) for MCP sessions to survive longer than one request.
