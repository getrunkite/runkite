# LangGraph and checkpoint maintenance

December 16, 2026, under [#53](https://github.com/getrunkite/runkite/issues/53).
Baseline is documentation merge `e392ac01dc78b8a28c437614c68792ddb16d93d4`.
The [maintenance tracker](maintenance-tracker.md) owns sequencing and closure.
This candidate is unreleased.

## Why this family comes next

The original backlog's graph 1.4.14/checkpoint 1.1.5 targets predate later
published fixes. Review the actual upstream advisories rather than treating
those historical targets or a successful audit as current security evidence:

- [Graph control-directive recognition](https://github.com/langchain-ai/langgraphjs/security/advisories/GHSA-wp87-994x-j95x)
  is fixed in graph 1.4.21.
- [Checkpoint constructor deserialization](https://github.com/langchain-ai/langgraphjs/security/advisories/GHSA-j87f-x5h5-gr75)
  is fixed in checkpoint 1.1.4 and graph 1.4.12's dependency floor.
- [Shared SDK headers](https://github.com/langchain-ai/langgraphjs/security/advisories/GHSA-432w-3h3v-2pv4)
  require SDK 1.12.3 and graph 1.4.21.
- [Postgres/Redis store namespaces](https://github.com/langchain-ai/langgraphjs/security/advisories/GHSA-8p8h-xj5r-m5wf)
  are fixed in the Postgres package at 1.0.6.

The locked baseline is within those affected package ranges. That does not
establish exploitation in a deployment. Runkite uses PostgresSaver and its own
RunkiteStore, not the inspected upstream PostgresStore path. Public npm consumers
may also resolve different versions through older caret declarations; inspect
the actual installed closure before making an installation-specific claim.

Both baseline and candidate LOW-threshold npm audits returned zero findings in
this qualification. Those observed reports do not negate the primary advisories.
The reason for that difference was not established. No audit gate was changed.

## Selected closure and package boundaries

| Component | Locked baseline | Candidate |
| --- | --- | --- |
| @langchain/core | 1.2.3 | 1.3.7 |
| @langchain/langgraph | 1.4.8 | 1.4.21 |
| @langchain/langgraph-checkpoint | 1.1.3 | 1.1.6 |
| @langchain/langgraph-checkpoint-postgres | 1.0.4 | 1.0.6 |
| @langchain/langgraph-sdk | 1.9.28 | 1.12.10 |
| langsmith | 0.8.7 | 0.15.0 |
| @cfworker/json-schema | 4.1.1 | 4.1.8 |

Use tilde declarations for the four direct LangChain family components.
Existing carets would let an installed runner choose graph 1.8/checkpoint 1.2
despite a lock qualified on the older storage contract. Graph's SDK range
selects 1.12.10, whose core peer requires 1.3.2 or newer. Accept core 1.3.7
coherently rather than leaving incompatible peer copies or artificially holding
the SDK back. The existing Node 22.19 floor satisfies core's Node 20 minimum.

Protocol 0.0.19 at the graph and 0.0.20 at the SDK are legitimate separate
copies because their 0.0.x ranges differ. The SDK's p-queue/p-timeout patches
also move. Other runner dependency families retain their locked versions.
Core's schema and LangSmith changes account for their transitive movements.
Core 1.3 changes raw tool-argument event slices; SDK 1.12.10 meets its minimum.
Normal messages, tool checks, usage/callbacks and cancellation retain their
actual suite coverage. No live LangSmith API or model-provider qualification
is inferred; its 0.15 pagination changes are outside the inspected direct usage.

The stock echo graph resolves packages in its own directory. Update its
LangGraph line and explicitly declare matching checkpoint/core bounds too.
Its lock is part of the TypeScript image closure. Reconcile the four copied
runner declarations in the linked managed AI SDK example, preserving other
example package records. An AI SDK example pass alone cannot qualify LangGraph.

Graph 1.5+, checkpoint 1.2 and Postgres package 1.1+ carry separate replay and
task-path/storage changes. They remain outside this batch.

## Consuming regression and observed tests

`langgraphCompatibility.test.ts` uses actual StateGraph, interrupt and
MemorySaver through LangGraphAdapter.execute. It pauses after a completed
preparation node, verifies the saved state and real interrupt ID, then builds
a fresh graph/adapter sharing the saver. Object-shaped approval and denial
responses resume with the new run ID/generation. Preparation is not repeated;
only the approved branch reaches its synthetic completion counter.
This is in-process continuation, not process-persistent MemorySaver storage.
The regression is explicitly typechecked because production tsconfig excludes
test files.

Local qualification used macOS arm64, Go 1.26.12, Node 22.19.0/26.11.0 and npm
12.2.2, empty npm configurations and owned cache/temp directories. No ambient
provider, database or OTEL credentials were inherited.

| Boundary | Observed result |
| --- | --- |
| Baseline runner suites | 309 cases per Node; 307 passed, two explicit integration skips |
| New in-memory object-decision regression | Passed on baseline and candidate |
| Candidate ordinary suites | 311 cases per Node; 309 passed, same two skips |
| Candidate with current-source real plane and packaged strict mTLS | All 321 cases passed on each Node, zero skips |
| Production builds | All 58 emitted files identical across baseline/candidate and both Nodes, matching tracked output |
| Lint/format and focused regression typecheck | Passed; lint retains its pre-existing tenantCtx warning |
| Linked AI SDK example | Clean install, typecheck and 116 offline cases passed on each Node |
| Actual private tarball consumer | Normal continuation and default OTLP/gRPC wire tests passed on each Node |
| Native SQLite/inprocess TypeScript matrix | happy path, cancellation, HITL and worker restart passed on each Node |
| Direct PostgresSaver | Save/load/resume through a fresh pool/saver passed on each Node against owned PostgreSQL 17.12 |

The native matrix uses the updated runner and echo installations, not an older
example closure. The private tarball's actual dist/proto bytes were checked
before installation. Its LangGraph family matches the table; semantic-conventions
resolves 1.45.0 there versus source-lock 1.43.0 through its existing range.
The installed-consumer continuation and wire results bind that actual graph,
not an assertion that every dependency equals the source lock.

The Postgres fixture used a new, loopback-only disposable container with
temporary data, then removed that exact container. It exercises saver
continuation, not the upstream PostgresStore API, production TLS or a database
upgrade of existing native history. Memory, proxy and direct-mode results keep
their separate scopes. These tests use synthetic data and no external model.

## Retained failures and separate follow-up

The initial normal-flow test used a literal false response. Both baseline and
candidate returned EmptyInputError instead of continuing. Track that pre-existing
limitation in [#168](https://github.com/getrunkite/runkite/issues/168).
The accepted fixture's graph explicitly reads an approved field from its
response object; that is not a universal wrapper workaround for other graphs.
This dependency update does not fix scalar-false continuation.
The subsequent [response-repair candidate](langgraph-scalar-resume.md) preserves
the original scalar through saved interrupt IDs and fixes the command envelope;
its tests and acceptance are separate from this dependency qualification.

An initial matrix attempt exceeded macOS's Unix-socket path limit under the
long workspace TMPDIR. After permission for a short owned temporary directory,
another attempt encountered a fixture port collision. A subsequent preflight
found both ports unused; both complete matrix cells passed and their cleanup
ran normally. No workflow, timeout or production transport was weakened.
The first Postgres setup also failed its first SQL command after a readiness
probe; TCP SQL readiness was required for the passing fixture. Earlier logs and
failed receipts remain retained; do not describe every attempt as successful.

Private metadata, module graphs, exact input hashes, failed attempts and final
results are under `outputs/runkite-documentation-audit-20261215/langgraph/`
in the maintainer workspace.

The local documentation checks passed: 79 HTML pages, 4,574 local references
and 60 literal Admin help targets had no broken targets; all nine checker and
17 site interaction tests passed. The heuristic Markdown inventory found no
broken local file/fragment references across 187 Markdown files. External links
and live website content are outside those checks. Release metadata remains
consistent at 0.11.0, and `git diff --check` passed.

## Delivery and remaining acceptance

#134's separate main CI 49744757387 and its other source qualification runs
passed. #167 then passed all 13 checks and merged normally through the personal
account as `e392ac01`. Separate main CI 49752855965 and Review HA 49752855768
passed. Pages 49753236933 skipped deployment; later 49758455369 passed both
source and deploy jobs. Neither observation establishes Cloudflare promotion
or live browser acceptance for this candidate.

The dependency [PR #169](https://github.com/getrunkite/runkite/pull/169) later
passed all 22 checks with no unresolved review threads and merged normally as
`68c46f37`. Its separate full main CI 49768081543, Review HA 49768081484, audit,
milestone, wire and AG-UI runs passed. Pages 49774207799 passed source and actual
deploy jobs. New artifacts and live-host/Cloudflare qualification retain their
own acceptance.

This batch updates engineering rationale, the package/echo installation profile
and support compatibility guidance. It adds no Admin runtime behavior and
changes no compiled runner bytes or public package version. Keep candidate PR,
merged-main acceptance, actual new runtime artifacts and each website deployment
separate. Published v0.11.0 remains immutable. Keep #53, #168 and the publisher
acceptance issues open until their respective requirements are met.
