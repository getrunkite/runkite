# Runkite documentation

Focused guides extracted from the root README. Start with the [root README](../README.md) for a short overview, then dive in here.

See the [v0.12.2 publication record](internal/release-verification-v0122.md)
for downloads, packages and images. Follow the [tracing upgrade steps](ops-runbook.md#v0122-tracing-upgrade)
to update each replica. Read the
[TypeScript upgrade notes](runners.md#typescript-interrupt-compatibility)
before changing runners with pending LangGraph.js questions.

The [v0.12.0 qualification record](internal/release-candidate-v0120.md)
covers five priorities. Use it to distinguish the public starter, features
in Admin and exercises that use sample data. See the
[v0.12.0 publication record](internal/release-verification-v0120.md) for the
verified downloads, runner images and native Compose health check.

The [v0.11.1 publication record](internal/release-verification-v0111.md) binds
actual public artifacts to tag source d65d7a39. Four archive executions, six
registry distributions, five installed-consumer contracts, six image variants
and publisher provenance passed their recorded checks. Website preview and
live-host acceptance remain separate. The
[candidate record](internal/release-candidate-v0111.md) preserves earlier evidence.

**v0.11.0 is published and its actual release artifacts are verified.** The
[publication record](internal/release-verification-v0110.md) binds final source
`836f9b51` to eight GitHub files, all four executable archives, four registry
projects, four installed-consumer contracts and six image platform variants.
The original release run failed its npm verification; the separate package-only
recovery passed. Personal runner npm publication does not validate its automated
OIDC authority. Cloudflare follows its own preview and promotion procedure.
Read the [coordinated upgrade plan](ops-runbook.md#v0110-policy-authority-upgrade).
The [candidate record](internal/release-candidate-v0110.md) preserves dated
qualification history and each earlier result's measured scope.

Start with the [integration guide](integrations.md#unreleased-current-source)
for discovery, specialist authority, operator visibility and UI examples.
Use matching v0.12.2 runtime artifacts. Application examples and qualification
tools remain in the checkout. Contributors should also use the
[integration and qualification checklist](internal/ecosystem-integration-checklist.md).

| Doc | Topic |
|-----|-------|
| [Quick Start](quickstart.md) | Longer getting-started walkthrough |
| [Client access and SDK integrations](client-sdk.md) | Managed AI SDK and Python profiles, shared chat/reconnect, app-owned tool decisions and package availability |
| [Configuration](configuration.md) | `langgraph.json` and environment variables, including opt-in `payload_shrink` |
| [Auth](auth.md) | Auth, TLS/mTLS, multi-tenancy |
| [Trust & governance](trust-governance.md) | Trust boundary, run-binding, non-goals; `make smoke-governance` |
| [Fixture replay](sim.md) | `runkite sim`: YAML against a live plane; spend/daily skip, policy kept |
| [Admin UI](admin.md) | Embedded ops + SQL governance pages (grants, HITL, kill, audit, …) |
| [Model gateway](admin.md#model-gateway) | Trace a managed Python call through LiteLLM and distinguish missing counts, missing prices and two rejection paths. [Reproduce the pilot](internal/model-gateway.md) |
| [Approval evidence exercise](admin.md#approval-evidence) | Compare a virtual WebAuthn vote and two signed test receipts in v0.12.0 Admin. [Engineering evaluation](internal/approval-evidence.md) |
| [Coding activity preview](admin.md#coding-activity) | Local count exercise in v0.12.0 Admin and [design decisions](internal/coding-activity.md) |
| [Factory Graphs](factory-graphs.md) | LangGraph SDK factory-graph compatibility |
| [Vector Store](vector-store.md) | Vector store backends and APIs |
| [Connectors](connectors.md) | Connectors, MCP proxy, optional payload shrink |
| [A2A](a2a.md) | Agent-to-Agent protocol |
| [MCP Server](mcp-server.md) | MCP server surface |
| [Registry](registry.md) | Agent marketplace / registry |
| [Architecture](architecture.md) | Control plane, backends, dual modes |
| [Runners](runners.md) | Published LangGraph, AI SDK, Microsoft, OpenAI Agents, Pydantic AI and Google ADK profiles; checkout-only adapters |
| [Integrations](integrations.md) | Strands Agents and FastMCP tool approvals, MCP clients, framework runners, Semantic Router and OTLP backends |
| [Runner Protocol](../runner-protocol/README.md) ([public mirror](https://github.com/getrunkite/runner-protocol)) | Worker contract (gRPC + opaque checkpoints) |
| [Deployment](deployment.md) | Docker, Helm/kind (Compatible), Compose soak |
| [Public website hosting](site-hosting.md) | Cloudflare production, independent GitHub Pages, static Admin availability and backend boundaries |
| [Ops runbook](ops-runbook.md) | Supported install, reclaim, kill, secrets |
| [API](api.md) | OpenAPI and HTTP API reference |
| [Known Limitations](limitations.md) | Release summary + full caveats (link from GitHub Releases) |
| [Test plan crosswalk](test-plan-crosswalk.md) | Internal test-plan IDs → done / mixed / gap (honesty map) |
| [Agent skills](../skills/README.md) | Cursor skill: scaffold a new Runkite agent |
| [Releasing](releasing.md) | Tag → GitHub Release, GHCR, PyPI, npm |

The [focused Action runtime refresh](internal/action-runtime-refresh-dec2026.md)
records the three reviewed Node24 client updates, preserved artifact/Helm
contracts and completed bounded PR/main/Pages acceptance.
The [Go telemetry and transport refresh](internal/go-telemetry-refresh-dec2026.md)
records the coordinated module graph, the patched gRPC selection and the actual
default-protocol export regression, with local and hosted evidence separated.
The [OTLP proto 1.12 follow-up](internal/otlp-proto-112-qualification.md) qualifies
the newer Go graph separately, preserving exporter configuration and immutable
public v0.11.0 artifacts.
The [v0.11.1 preparation plan](internal/next-release-readiness-dec2026.md)
records how the team selected changes, verified artifacts and prepared
the package and website releases.
The [TypeScript telemetry refresh](internal/typescript-telemetry-refresh-dec2026.md)
records the paired SDK/exporter family, API peer bound, compatible protobuf
security patch and actual source/installed-package wire qualification.
The [LangGraph/checkpoint refresh](internal/langgraph-checkpoint-refresh-dec2026.md)
records the coherent patched family, bounded graph installations, actual
continuation and Postgres saver checks, and the separate scalar-false limitation.
The subsequent [native response repair](internal/langgraph-scalar-resume.md)
records exact falsy values, command envelopes, selected interrupts and actual
worker-restart qualification without changing a graph's response schema.
The [bounded loader/declaration refresh](internal/runner-tooling-refresh-dec2026.md)
records the actual compiled CLI, TypeScript graph/factory loading, package
consumer evidence and the scope boundary before the next release decision.
The [Admin dependency refresh](internal/admin-dependency-refresh-dec2026.md)
records coherent UI families, the corrected Node floor, current audit and actual
Go-served desktop/mobile observations, including a separate Search focus gap.
The [Search focus repair](internal/admin-search-focus.md) follows that finding
through lifecycle regressions, responsive fallback and the rebuilt Go-served UI.
The [formatter and provider-fixture qualification](internal/formatter-refresh-dec2026.md)
records the exact contributor-tool pin, unchanged source/output bytes and the
reproduced persistence-budget correction in the ordinary promptfoo fixture.

Public HTML walkthroughs live in [site/support](../site/support/), including the
[SDK integration guide](../site/support/sdk-integration.html). Start the
[engineering notebook](internal/engineering-notebook/README.md) for the connected
design story from the v0.10.0 foundations through v0.11.0: ownership, recovery,
policy/credential authority, operator evidence and final release qualification.
Its ordered path now continues through [website portability and the dated
two-host rollout](internal/engineering-notebook/06-publication-resilience.md).
The decision map links actual code/tests and distinguishes recorded history
from reconstructed rationale.
The [Vault inspection qualification record](internal/vault-live-qualification.md)
under [RFE #133](https://github.com/getrunkite/runkite/issues/133) documents the
isolated real-provider setup, local arm64 and hosted amd64 qualification evidence,
separately from database login.
The [operation investigation record](internal/operation-investigation.md)
under [RFE #138](https://github.com/getrunkite/runkite/issues/138) documents
bounded, redacted joins across approvals, managed attempts and original-run
recovery, with explicit partial-source limits. Start with the
[operator walkthrough](../site/support/operation-investigation.html).
Bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; these controls ship in v0.11.0.

The [scoped evidence export record](internal/scoped-evidence-export.md)
explains Admin-only bounded NDJSON, source versions, mandatory terminal
completeness and byte-digest limits. Bounded local qualification of its first
slice passed. PR #141 merged as `5c56189d` after all 19 hosted checks passed.
[Native Chrome filesystem verification](internal/browser-evidence-save-qualification.md)
passed separately under RFE #144; these controls ship in v0.11.0.
See the [operator guide](../site/support/evidence-export.html) before
sharing a saved collection.

The [installed-consumer milestone record](internal/control-plane-milestone-qualification.md),
RFE #142, records a bounded local artifact-fresh pass across Python, TypeScript
and native LFX against one Postgres/Redis policy contract. Its uploaded hosted
receipt also passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all
19 checks passed; these controls ship in v0.11.0. This is not deployment attestation.

The [historical walkthrough](internal/architecture-deep-dive.md) preserves the
earlier foundation and its current-contract correction map; the
[embedded governance design record](internal/embedded-governance-next-release.md)
is historical and points to the implemented API.

The v0.8.0 [identity and distribution milestone](internal/identity-and-distribution-plan.md)
maps RFEs #45 through #52 to code, qualification and availability gates. Read
[workload ownership](internal/workload-identity.md),
[delegation and audit correlation](internal/delegation-and-audit-correlation.md),
[isolated usage](internal/isolated-usage.md) and
[governance package distribution](internal/governance-distribution.md) for the
design rationale. The [assessment handoff](security-assessment.md) distinguishes
automated qualification from pending independent review.

The v0.6.0 [runtime hardening design record](internal/runtime-hardening.md)
explains the failure cases, invariants, tests and upgrade requirements for current
authorization, recovery, connectors and Admin changes. The follow-up
[atomic results and exact runtime identities](internal/atomic-results-and-identities.md)
record covers transactional cache results, child ownership and SDK identity boundaries.

The v0.6.0 [local HA validation record](internal/ha-recovery-validation.md)
separates steady load from bounded cache, cancel, reclaim and retained-stream
recovery checks, with fixture setup and measured rehearsal limits.

The [Apache-2.0 transition record](internal/apache-2.0-transition.md) explains
current-source licensing, the unchanged terms of published v0.6.0 artifacts,
third-party notices and the packaging checks retained for release archives.

Feature availability follows [CHANGELOG](../CHANGELOG.md), not the presence of a
README or packaging metadata. Checkout-only adapters, independent governance
helpers and managed runner packages have separate installation contracts.

The [December dependency security refresh](internal/dependency-security-refresh-dec2026.md)
records the OpenTelemetry and Admin updates, historical audit-test
inputs and the difference between a source fix and a deployed artifact.

[Foundation review materials](foundation/README.md) describe the project's
intended users, current stewardship, dependency review scope and community
roadmap. They link the active AAIF application and the
[CNCF Sandbox preparation checklist](foundation/cncf-readiness.md). CNCF
submission remains pending eligibility and evidence review. Neither record is
a foundation admission claim.

- [Identity and distribution qualification](internal/identity-distribution-qualification.md): executed maintainer checks and remaining external gates for v0.8.0.
- [Node fetch and TLS compatibility](internal/node-fetch-tls-compatibility.md): the Node 22 dispatcher failure found by hosted qualification, its dependency adapter and regression coverage.
- [v0.8.0 package recovery](internal/release-recovery-v080.md): release-client assumptions, public-index visibility and immutable source/controller recovery.
- [v0.9.0 publication verification](internal/release-verification-v090.md): immutable source, archive and package checks, six image variants, actual publishing authority and qualification limits.
