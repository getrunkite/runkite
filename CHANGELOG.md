# Changelog

All notable releases are documented here. Version source of truth: [`VERSION`](./VERSION).

## Unreleased

## 0.12.2 (published)

See the [publication record](docs/internal/release-verification-v0122.md)
for the release files, package versions and image digests.

- Deploy the new control-plane binary or image on each replica. Use matching
  runner versions. No new Runkite SQL migration is required from v0.12.1.

- Update the control plane's OpenTelemetry Go SDK and OTLP trace exporters
  to 1.48.0. Existing v0.12.1 binaries and images still use 1.47.0.
- Refresh the [Gemini LangGraph.js example](examples/gemini/langgraphjs_agent)
  to use LangChain Core 1.x, LangGraph 1.x and Zod 4. Run `npm ci` in the
  example directory to install the updated dependencies.

## 0.12.1 (published)

See the [publication record](docs/internal/release-verification-v0121.md)
for the release files, package versions and image digests.

- Resume the current LangGraph.js question by ID. Stale IDs and ambiguous
  answers to multiple pending questions fail before graph execution. Complete
  tasks with grouped interrupts on the newer runner before rollback.
  See [checkpoint compatibility](docs/runners.md#typescript-interrupt-compatibility).
- Use `ai@7.1.7` for the managed AI SDK runner and example. The separate
  decision-only example keeps its own peer. Update gRPC retry and cancellation
  handling with `@grpc/grpc-js` 1.14.7.
- Refresh embedded Admin controls and the SQLite, MongoDB, Prometheus and
  key-discovery dependencies. Preserve backups and use matching plane and
  runner versions. No new Runkite-managed SQL migration is required over v0.12.0.
- Try tool approval with [Strands Agents](examples/governance_strands/README.md)
  or [FastMCP](examples/governance_fastmcp/README.md) from the checkout.
  These examples use the existing decision API.
- Open external website links in a separate tab. Product pages stay in the
  same tab. Website delivery is independent of runtime publication.

## 0.12.0 (published)

- The control plane uses a digest-pinned distroless runtime. Replace custom
  shell or `wget` checks with [the native Compose probe](docs/deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
  when upgrading. The two runner images and Helm HTTP probes retain their existing contracts.

- Build local Python and TypeScript starters in the browser. The generated
  Compose projects pin the v0.12.0 image indexes by digest and wait for
  the built-in readiness check before starting the runner.
- Inspect a turn in Try agent, follow a hold or decision with its tenant
  intact and trace attempts in the Admin and Review operator timeline.
- Compare manual coding activity counts, synthetic approval signatures and
  model gateway outcomes in three local Playground exercises. These examples
  add no editor collection, signing requirement or model proxy.
- See the [qualification record](docs/internal/release-candidate-v0120.md)
  for the test boundaries and upgrade order.

- Qualify public website downloads with actual default Python urllib, preserve
  client identity through redirects and record the scoped Cloudflare delivery
  repair, live checks and configuration read-back limits. Original release
  files and runtime versions stay unchanged. See the
  [engineering record](docs/internal/python-download-compatibility.md).

- Repair the Admin development toolchain with Vite 8.2.6 and Rolldown 1.2.19,
  rebuild the embedded UI and retain the required dependency audit gate. See
  the [source qualification](docs/internal/release-verification-v0111.md#later-source-gate-admin-build-dependency).
  Published v0.11.1 files and its tagged source remain unchanged.

## 0.11.1 (published)

Scope is frozen through #172. The [candidate record](docs/internal/release-candidate-v0111.md)
orders source, artifact, publisher and website acceptance. Deferred #53 groups
remain in the backlog. This patch adds no Runkite-managed SQL migration;
upgrades from older lines still require the existing coordinated sequence.

- Refresh the runner's bounded tsx 4.23.16/esbuild 0.28.2 and Node declaration
  26.6.12 family while preserving the Node 22.19 runtime floor. Register the
  existing loader in the compiled LangGraph CLI so normal TypeScript enums and
  namespaces load without a parent hook. Add actual module/factory and bare-CLI
  regressions; see the [bounded qualification](docs/internal/runner-tooling-refresh-dec2026.md).

- Preserve falsy native TypeScript interrupt responses without changing the
  graph's response schema. Resolve actual saved interrupt IDs, honor explicit
  targets and fail ambiguous/missing state before execution. Correct the
  HTTP/WebSocket input.respond worker envelope and distinguish missing response
  from null. Make the stock approval example branch on its decision, and add
  actual graph, command-envelope and worker-restart regressions. See the
  [#168 repair record](docs/internal/langgraph-scalar-resume.md).

- Refresh the TypeScript LangGraph/checkpoint family to graph 1.4.21,
  checkpoint 1.1.6, Postgres saver 1.0.6, core 1.3.7 and compatible SDK 1.12.10.
  Bound direct ranges and align the stock echo graph's own installation.
  Add actual saved-state approval/denial continuation coverage; record installed
  consumer, SQLite and Postgres qualification in the
  [engineering note](docs/internal/langgraph-checkpoint-refresh-dec2026.md).
  Its separate pre-existing scalar-false limitation is addressed by the
  subsequent [#168](https://github.com/getrunkite/runkite/issues/168) repair above.

- Refresh Go OTLP proto to 1.12.0 with its coordinated gateway/genproto graph
  and patched gRPC 1.85.1. Preserve the Go compiler, OTel SDK family, exporter
  configuration and public v0.11.0 artifacts. See the
  [separate consuming qualification](docs/internal/otlp-proto-112-qualification.md).

- Pin the runner's contributor formatter to Prettier 3.10.3 and reconcile the
  managed AI SDK example's copied runner declarations. All 61 TypeScript source
  files and 58 generated files retain their bytes. Correct the ordinary
  promptfoo identity fixture's budget after a reproduced slow-fsync failure,
  preserving production deadlines and the dedicated timing cases. See the
  [qualification and diagnostic limits](docs/internal/formatter-refresh-dec2026.md).

- Restore Admin Search focus to its invoking control after dismissal, including
  shortcut toggling and responsive trigger fallback. Preserve newer focus and
  navigation/sign-out destinations, and fence delayed close callbacks to their
  owning opening. Add lifecycle regressions and actual Go-served browser checks
  under [#163](https://github.com/getrunkite/runkite/issues/163); see the
  [engineering record](docs/internal/admin-search-focus.md).

- Refresh the Admin React/DOM/types, Tailwind compiler, Separator and Sonner
  families, correct the Node build floor and rebuild the Go-embedded bundle.
  Preserve npm 10 and the current Vite/TypeScript tools. Record actual native
  tests, served assets and bounded browser checks in the
  [engineering note](docs/internal/admin-dependency-refresh-dec2026.md).

- Refresh the TypeScript runner's coordinated OpenTelemetry family while
  retaining API 1.9 compatibility, and select patched protobufjs 7.6.6 through
  its existing range. Add an actual default-gRPC exporter regression and keep
  owned HTTP fixture temp/cache settings isolated. Record the source and
  installed-candidate checks in the [engineering note](docs/internal/typescript-telemetry-refresh-dec2026.md).

- Refresh the coordinated Go OTLP, gRPC and HTTP instrumentation graph, selecting
  gRPC v1.84.1 with its upstream stream-context security fix. Add an actual
  loopback gRPC exporter regression for the default protocol, propagation and
  shutdown flush. Keep the Go compiler and OTel SDK families unchanged; see the
  [qualification and limits](docs/internal/go-telemetry-refresh-dec2026.md).

- Simplify the root README around current capabilities, execution ownership and
  a local echo run using matching releases. Align linked onboarding guides, retain stable
  anchors and move detailed operator procedures behind complete setup links.

- Update website/support availability for verified v0.11.0 artifacts and preserve
  both versions in the immutable Cloudflare download mirror. Add version-aware
  preparation, complete-download checks and the exact-version promotion runbook.

## 0.11.0 (2026-12-15)

The actual public artifacts passed verification against immutable tagged source
`836f9b51`: eight GitHub release files, four archive executions, four registry
projects/six distributions, four installed-consumer contracts and six container
platform variants. The [publication record](docs/internal/release-verification-v0110.md)
preserves the original failed npm jobs, personal runner recovery and successful
package-only verification. The release requires a
[coordinated upgrade](docs/ops-runbook.md#v0110-policy-authority-upgrade).
Checkout examples, provider qualifications and deployment assurances retain
their documented boundaries. Earlier v0.10.0 artifacts remain immutable.

- Let initial blocking wait, MCP and A2A callers observe the original run's durable terminal result if producer finalization loses its broker signal. Preserve unknown outcomes and physical-record fencing without redispatch, and cancel each initial waiter's owned subscription when observation ends. Add deterministic lost-finalization, replacement and caller-cancellation regressions. The 250ms fallback adds periodic state reads; deployment load qualification remains separate.

- Refresh the TypeScript echo example's direct Zod requirement to `^4.6.6`, locked at upstream-patched 4.6.7, for [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5). The stock TypeScript runner image includes this separate example closure and needs a fresh qualified build. Record the clean audit and native graph checks in the [dependency refresh notes](docs/internal/dependency-security-refresh-dec2026.md#typescript-echo-image-closure-december-6).

- Reduce repeated API test setup by copying a pristine, fully migrated SQLite seed into independent private fixtures, retaining cold migration/memory coverage and the original race/time budget. Close MCP test client sessions and use owned transports to remove a reproduced cross-test race. See the [qualification evidence](docs/internal/api-fixture-qualification-20261214.md) under [RFE #146](https://github.com/getrunkite/runkite/issues/146).

- Make the promptfoo deadline regression tests reach their actual stalled fetch/body-read phase before controlled expiry, preserving the production deadline and no-replay behavior. Add an expired-intent dispatch guard regression. Record the reproduced slow-I/O failure and qualification limits under [RFE #146](https://github.com/getrunkite/runkite/issues/146) in the [engineering follow-up](docs/internal/promptfoo-deadline-qualification-20261214.md).

- Refresh the Go build floor and paired production/Vault compiler images to Go
  1.26.12, and select `golang.org/x/net` v0.64.0 with its required module updates
  for the December 8 upstream HTTP security fixes. Refresh the checkout-only
  promptfoo MongoDB driver chain to Mongoose 9.13.4/MongoDB 7.9.1 for the OIDC
  callback advisory, preserving the pinned caller and strict audit. Keep vulnerability checks
  blocking. Track requalification under [RFE #146](https://github.com/getrunkite/runkite/issues/146)
  and the [engineering record](docs/internal/go-security-refresh-20261214.md).
  Newly qualified binaries/images are required; published v0.10.0 artifacts
  and earlier candidate evidence are unchanged.

- Qualify the actual CPH-08 saved file under [RFE #144](https://github.com/getrunkite/runkite/issues/144): native Chrome 158.0.8127.37 arm64 on macOS 26.7.1 saved the checked fixture collection, and independent filesystem validation matched all 5,456 bytes to the authenticated capture while retained records stayed unchanged. Add a maintainer-only defensive checker, offline regression guards, operator download guidance and [engineering evidence](docs/internal/browser-evidence-save-qualification.md). Preserve earlier unobserved in-app Save attempts. This is a bounded browser/source pass, not an automated CI browser run, deployment attestation or runtime release.

- Track the installed-consumer control plane milestone under [RFE #142](https://github.com/getrunkite/runkite/issues/142): exercise the same policy transition contract through managed Python and TypeScript workers and a native LFX specialist caller on owned Postgres/Redis state. Record packaging, authority, fixture credential rotation and uncertain recovery boundaries in the [engineering record](docs/internal/control-plane-milestone-qualification.md), support guide and Admin qualification help. Bounded local artifact-fresh qualification passed all three consumers and five cases on PostgreSQL 17.12/Redis 7.4.11, with exact source/package hashes, unchanged installed inputs and owned cleanup validated. The uploaded hosted milestone receipt also passed on PR #143 head `6edcd6d`, with the startup repair and unexplained prior timeout retained in the engineering record. [PR #143](https://github.com/getrunkite/runkite/pull/143) merged as `20cb7949` after all 19 checks passed, including the unchanged Full CI rerun. Runtime artifacts are verified separately in the publication record. No deployment attestation is implied.

- Add CPH-08 Admin-only scoped investigation evidence export under [RFE #140](https://github.com/getrunkite/runkite/issues/140): one authorized tenant/anchor, bounded redacted NDJSON, original-parent revalidation, source versions and sequence ordering, fixed row/byte/time limits, mandatory terminal counts/digest and explicit collection versus history completeness. Add prepare/validate/save UI, operator/support guides and [engineering rationale](docs/internal/scoped-evidence-export.md). Bounded local Go/race, API, UI/browser, contract and static qualification passed within the [recorded scope](docs/internal/scoped-evidence-export.md#qualification-and-remaining-gates). The earlier in-app browser pass did not observe filesystem-save completion. A later [RFE #144 native Chrome qualification](docs/internal/browser-evidence-save-qualification.md) saved the actual file and independently matched its bytes to the authenticated server capture. [PR #141](https://github.com/getrunkite/runkite/pull/141) merged as `5c56189d` after all 19 hosted checks passed on `cad61bf`. Cross-feature local and uploaded hosted milestone qualification passed separately under RFE #142; runtime artifacts are verified separately in the publication record.

- Add read-only operation investigation under [RFE #138](https://github.com/getrunkite/runkite/issues/138), CPH-07: join exact pending/action identities, separate historical approval from each managed attempt, refuse replacement-run joins, retain partial/capped nontransactional coverage, and keep app/managed-caller/operator ownership advisory. Add Admin/Review detail links, strict tenant/authentication and metadata allowlists, operator guidance and [engineering rationale](docs/internal/operation-investigation.md). Bounded local Go/race, actual built Admin/Review browser, UI and schema/static qualification passed within the recorded sequence and scope. [PR #139](https://github.com/getrunkite/runkite/pull/139) merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime artifacts are verified separately in the publication record.

- Repair the hosted qualification runner's private-evidence ownership boundary under [PR #137](https://github.com/getrunkite/runkite/pull/137): preserve mode `0600`, align workload and host UID/GID, and keep unreadable-report/hash failures from masking the sanitized failure record. The first hosted run failed report consumption and artifact ZIP creation. Corrected cold-cache local race qualification passed all 14 cases, actual Admin/Review browser qualification passed against the same source and 34 runner unit regressions passed. The corrected hosted Linux amd64 Go 1.26.11/Vault 2.2.2 race job passed all 14 cases on `9e99326`; all 18 checks passed and PR #137 merged as `4a952fd5`. Runtime artifacts are verified separately in the publication record. See the [engineering lesson](docs/internal/vault-live-qualification.md#hosted-correction-private-evidence-must-reach-its-consumer).

- Add opt-in isolated real Vault qualification under [RFE #133](https://github.com/getrunkite/runkite/issues/133), using a pinned official server, normal TLS, the production destination client and disposable private fixture material. Add a blocking Ubuntu real-TLS race CI job, sanitized artifacts, runner failure tests and stable executable-source snapshots. Document inspection permissions, provider response compatibility, negative controls and the [qualification record](docs/internal/vault-live-qualification.md). Final local Linux arm64 Go 1.26.11/Vault 2.2.2 qualification passed all 14 race cases and actual Admin/Review browser checks against identical frozen inputs. Hosted Linux amd64 qualification then passed all 14 race cases, with matching executable-input hashes. PR #137 merged as `4a952fd5` after all 18 checks passed. Runtime artifacts are verified separately; database login is outside this qualification.

- Add explicit, opt-in Vault management-token snapshot inspection under [RFE #131](https://github.com/getrunkite/runkite/issues/131), CPH-06B. Require verified Admin, audit intent, pinned HTTPS destination and an unlimited-use token contract. Return bounded historical self-lookup and capability observations without changing lease lifecycle or claiming database access. Update Admin, API, support and [engineering decisions](docs/internal/vault-provider-verification.md). Bounded local Go/race, HTTP/TLS, Admin/browser, API and static qualification passed. PR #132 merged as `e15f604a` after all 18 hosted checks passed. Runtime artifacts are verified separately in the publication record.

- Add metadata-only registered database lease evidence under [RFE #129](https://github.com/getrunkite/runkite/issues/129), CPH-06A. Separate serving-replica registration, recorded TTL, lifecycle/revocation evidence and uniformly unverified access. Keep provider operations and writes out of GET, preserve tenant Review scope and document timestamp, rotation and cleanup limits in the [engineering record](docs/internal/credential-health-evidence.md). Bounded local Go/race, API, Admin/browser, schema and static qualification passed. PR #130 merged as `9797051d` after all 18 checks passed. Runtime artifacts are verified separately; explicit provider inspection is tracked separately under RFE #131.

- Add per-agent crash recovery under [RFE #127](https://github.com/getrunkite/runkite/issues/127): freeze trusted `reclaim` or `reconcile` intent at admission, recover delivered terminals first and retain an explicit unknown outcome instead of reexecuting uncertain dispatched work under `reconcile`. Preserve compatible reclaim, original-record fencing, known usage and stricter isolated guards. Update Run Detail, configuration, runner/support manuals and [engineering rationale](docs/internal/crash-recovery-policy.md). Bounded local Go/race, real SQL, four actual installed/packed-worker profiles and Admin/browser qualification passed. PR #128 merged as `0d930c0b` after all 20 hosted checks passed on `91c696c`. Runtime artifacts are verified separately in the publication record.

- Add conditional Admin SQL policy publication and historical After-content rollback under [RFE #125](https://github.com/getrunkite/runkite/issues/125). Bind a complete canonical preview/candidate to exact durable conditions and verified actor, reconcile identical operations before fresh-source checks without writing on a miss, and restore content as a new generation with structured provenance. Separate durable receipts from current local application, retain exact retry after unknown outcomes and update Admin, API, support/operations and engineering records. Bounded local Go/race, real SQL-consuming API, Admin/browser, schema and site qualification passed. PR #126 merged as `64fccb15` after all 18 checks passed; all nine observed post-merge workflows succeeded. Runtime artifacts are verified separately; no fleet acknowledgement is added.

- Bind applied SQL publication identity into the existing policy revision under [RFE #123](https://github.com/getrunkite/runkite/issues/123), preventing local SQL A-to-B-to-A reuse after newer authority applies. Reject invalid/regressing/conflicting snapshots while retaining last-good enforcement, fence decisions after observer callbacks, expose optional process/baseline identity in Admin/preview and preserve hypothetical candidate semantics. Keep history a storage-only projection and document coordinated rollout plus config/PDP/fleet/restore limits. Public mutation is implemented separately in CPH-04B4, with independent qualification.

- Keep MySQL policy-history rollback qualification compatible with database-scoped CI accounts by using a temporary CHECK constraint instead of a trigger requiring server-wide privileges. Preserve the real history-insert failure and atomic rollback assertions; see the [qualification correction](docs/internal/policy-history-foundation.md#hosted-ci-correction-test-faults-must-fit-the-database-account).

- Make the custom-routes example/CI Python dependency profile explicit: retain FastAPI 0.165.1 with compatible OpenTelemetry API/SDK/OTLP exporter family `>=1.45.2,<1.46` and run `pip check`. Repair the reproduced post-merge framework telemetry HTTP 500 without disabling telemetry or real HTTP tests. Runtime optional dependency ranges remain unchanged; see the [compatibility record](docs/internal/python-custom-app-telemetry-compatibility.md).

- Add the SQL policy head/history foundation under [RFE #121](https://github.com/getrunkite/runkite/issues/121), sharing atomic ledger transactions across conditional internal replacement and all four grant/HITL CRUD writers. Add bounded Admin-only recorded-change GETs and read-only UI with explicit bootstrap, drift, metadata-only and storage-versus-runtime distinctions. This storage foundation alone does not bind runtime authority or expose mutation controls. Add engineering/support/upgrade guidance.

- Bind app-owned expiring approvals to the exact policy revision that produced pending ([RFE #119](https://github.com/getrunkite/runkite/issues/119), CPH-04B1). Preserve that revision through SQL deduplication, require current authority for review and reject active polling under missing, unavailable or changed policy. Keep historical votes and app-owned execution/idempotency, surface stored binding in Admin and document coordinated upgrade. This adds no publication ledger, rollback or A-to-B-to-A authority generation.

- Add Admin-only, side-effect-free policy preview under [RFE #117](https://github.com/getrunkite/runkite/issues/117): bind a captured active HTTP-process evaluator and raw policy layers to an exact candidate overlay pair, compare bounded declared cases, retain indeterminate remote-policy results, and show identities/diff without publishing or authorizing execution. Add raw JSON editing, stale-response/access clearing and support/engineering guidance. Preview itself does not publish, restore or authorize policy.

- Add the read-only Admin security posture report under
  [#115](https://github.com/getrunkite/runkite/issues/115), separating configuration,
  active local policy, synchronization freshness and actual audit-write observations.
  Preserve unknown worker/qualification state and the separate Review boundary;
  document sources, timestamps and limits in the [engineering record](docs/internal/effective-security-posture.md).

- Add the opt-in connector destination policy under
  [#113](https://github.com/getrunkite/runkite/issues/113), with direct pinned-IP
  MCP/OAuth routing, explicit private ranges and target/cache binding. Surface
  configured profile metadata in Admin and document rollout and the separate
  Vault/worker boundary. Candidate qualification is tracked in the
  [engineering note](docs/internal/connector-destination-policy.md).

- Refresh the promptfoo example's Mongoose resolution to upstream-patched
  9.12.2 for its December 4 filter/projection advisories. Keep promptfoo 0.125.1
  pinned and the strict audit gate; no historical exception is renewed. See the
  [repair and qualification record](docs/internal/promptfoo-managed-provider.md#mongoose-audit-repair-december-4-2026).

- Fix [#111](https://github.com/getrunkite/runkite/issues/111): apply one coherent
  SQL grant/mandatory-HITL snapshot before acknowledging it, serialize local
  refreshes and surface committed-but-pending Admin writes. Preserve valid
  NULL tools and record bounded SQL-replica recovery in the
  [engineering note](docs/internal/policy-overlay-synchronization.md).

- Update the control plane to OpenTelemetry 1.47.0 for GO-2026-6974 and rebuild
  the embedded Admin with React Router 8.5.3 for upstream security fixes.
  Refresh the promptfoo example's affected transitive packages while retaining
  its qualified 0.125.1 provider contract.
  Preserve the old audit inputs only as historical test fixtures; no exception
  is renewed or extended. These source changes require new artifacts and do
  not alter published v0.10.0 downloads. See the
  [dependency refresh record](docs/internal/dependency-security-refresh-dec2026.md).

- Prepare CNCF Sandbox application materials and a dated submission checklist,
  add the community Code of Conduct, and make maintainer participation explicit
  in the required table. Keep the AAIF application active and foundation status
  accurate. This is documentation preparation, not a submitted CNCF application,
  foundation admission or runtime release.

- Make Pages deployments use one artifact name per workflow attempt and wait
  briefly for the uploaded artifact's metadata before deployment. Retrying a
  failed job no longer collides with an artifact retained from its first attempt.
  Deployment errors remain blocking; no runtime or package release is required.

- Add official integration artwork and protocol labels to the homepage cards,
  with local assets, source provenance and original notices. Preserve the
  existing setup links, availability labels and keyboard navigation.

- Make ecosystem integrations discoverable from the homepage and a public
  support hub, with task-oriented links to existing setup guides and explicit
  package, checkout, recipe and experimental boundaries. Clarify that the
  promptfoo smoke test qualifies ordinary evaluation delivery, not a complete
  red-team assessment. No runtime or package availability changes.

- Align the Microsoft governance example with the public `@tool` decorator and
  verify model-facing parameters, defaults and governance outcomes in streaming
  and non-streaming calls. The pinned SDK already infers parameters for the
  previous direct constructor; this adds explicit contract coverage and a tool
  description.

- Add a connected [engineering notebook](docs/internal/engineering-notebook/README.md)
  through v0.10.0, with five source-backed chapters, a decision map and study
  prompts. Preserve the historical walkthrough and distinguish recorded history,
  reconstructed rationale and current implementation. This is a documentation
  addition, separate from the immutable v0.10.0 artifact payloads.

- Release-controller follow-up: npm public-artifact verification waits up to
  300 seconds for registry visibility after upload, matching the existing PyPI
  bound. Authentication errors and content mismatches still fail immediately;
  no artifact is uploaded again merely because metadata is temporarily absent.
  This controller change does not modify the immutable v0.10.0 runtime tag.

## [0.10.0](https://github.com/getrunkite/runkite/releases/tag/v0.10.0) - 2026-11-18

The [publication record](docs/internal/release-verification-v0100.md) identifies
the immutable source, verified public artifacts, actual publishing authority
and qualification limits. Integration applications and qualification scripts
remain checkout assets, separate from the registry packages.

### Coordinated upgrade required

- Stop submissions, cron dispatch and affected app-owned continuations; drain
  workers and queued/inflight assignments, stop all writers and verify restorable
  database, queue and receipt backups before applying the new schema.
- Apply Postgres/SQLite migration 23 or MySQL migration 24 with the matching
  plane, then deploy matching protocol-1 planes, runners and custom integrations
  before restoring traffic. Missing original-record proof has no fallback.
  Automatic downgrade is refused; rollback requires a reviewed backup restore
  and accounting reconciliation.
- Preserve and reconcile legacy unbound accounting, bare terminal-hook claims
  and ambiguous same-ID receipts. Never infer their original owner from a
  current row or delete evidence to force a retry. Use fresh IDs for intentional
  new operations.
- Re-evaluate managed connector operations carrying the old policy fingerprint.
  The update does not revoke app-owned approvals or allows already returned;
  their owners must discard old execution authority and resubmit saved proposals
  for fresh evaluation/review. Review exact grant/tool names before resuming.
- Kafka requires explicit `RUNKITE_KAFKA_ALLOW_NONATOMIC_FENCES=true` to accept
  its weaker Compatible mode. Redis does not add atomic Kafka queue fencing.

Follow the [complete upgrade sequence](docs/internal/release-candidate-v0100.md#upgrade-sequence)
and preserve the existing tenant, TLS, checkpoint and review prerequisites.

### Added

- Add optional Admin cron calendar previews using the scheduler's shared pinned
  parser, with UTC computation/next-boundary times, effective timezone and
  explicit disabled/invalid/no-future/relative-interval states. Independent
  history and preview flags preserve existing read costs and response shapes.
  Preview is not a dispatch guarantee or a per-fire receipt ledger.

- Add optional `mcp.tools_only` for the existing connector proxy, with a narrow
  inbound method surface, local unsupported-method replies and tools-only
  initialize capabilities. Opt-in uses target-v4 managed approval binding and
  an Admin configuration badge; defaults keep their existing fingerprints.
  Tool results are not inspected and SDK-originated upstream negotiation is
  unchanged. Upgrade every HTTP replica before enabling it.

- Extend the opt-in isolated fixture qualifier with pinned OpenShell 0.1.8
  effective/loaded-policy capture and whole-policy containment checking before
  execution and observed-policy consistency checks before deletion. Add native
  checker controls and a Linux qualification workflow. Production worker and
  checkpoint contracts remain unchanged.

- Add a Langfuse deployment recipe using the existing OTLP exporters, with
  per-language HTTP encodings, receiver authorization and explicit observation,
  privacy and qualification boundaries. Add three-language wire checks and a
  bounded local qualifier, with seven ordinary spans persisted by Langfuse
  4.81.0. No backend or additional SDK is embedded.

- Show retained schedule-thread history in Admin Cron, with explicit empty and
  unavailable states and exact tenant/run-incarnation links. Definition-only API
  clients retain the existing list shape unless they request history.

- Add advisory configured-profile descriptors and support conditions in Agent
  Detail and Try Agent. Preserve opaque capabilities and stable definition
  versions during bootstrap; unknown profiles and pools stay unknown.
- Document an optional versioned catalog requirements convention and show
  publisher metadata read-only in Admin. It does not install dependencies,
  verify compatibility, deploy source or grant connector authority.

- Add a checkout-only Langflow MCP caller recipe with pinned native LFX client
  qualification against a real local plane and Python runner, plus baseline
  and run-only scoped-source CI gates. Visual-editor and model-loop behavior remain
  outside the headless qualification.

- Add a checkout-only promptfoo managed-run provider with private saved intent,
  one create attempt per intentional evaluation, and read-only result recovery.
  Qualify the pinned native evaluator and CLI with a scripted local worker;
  broader evaluator strategies and real model execution remain separate checks.

- Add a checkout AG-UI text bridge using the official protocol packages,
  shared managed-run delivery, durable completion, full retained replay,
  detach and explicit app-authorized Stop. No-text and unsupported streams
  fail delivery instead of inventing tool, interrupt or approval events.

- Add `runkite policy test` for bounded offline static policy expectations,
  reusing the existing engine without model, Vault, downstream or durable-state
  calls. Logical pending results do not create approval records. Live `sim`
  remains unchanged.

- Add explicit `agents:<id>:observe` specialist access, scoped MCP discovery
  and invocation, canonical session authority binding, SQL run-reference
  preconditions and durable reference pinning in the Trinity checkout caller.
  Observation is agent-wide and retention-bounded, with no requester/thread
  privacy or new cancellation permission. See
  [the design and rollout boundaries](docs/internal/scoped-specialist-access.md).

- Enrich MCP nested input discovery from usable bounded stored agent schemas,
  with generic fallback, local reference relocation and explicit unknown
  freshness. Preserve the existing raw execution and session-snapshot contracts.

### Fixed

- Correct the governance qualification fixture to capture its in-flight run's
  original-record proof instead of borrowing from the durable store. Run the
  binding check without a Postgres prerequisite too, with missing/stale record
  and generation controls. Production identity fences remain unchanged.
  Supply the same original-record proof to the embedded ADK tracing fixture's
  run context and assignment so its content-privacy assertions execute.

- Separate Admin dependency auditing from the full CI suite while preserving
  `test` as a blocking summary of both jobs. An audit finding no longer prevents
  backend/SDK/UI tests from executing; it still blocks the summary. Activate the
  conditionally approved Admin-only picomatch exception after all 53 steps of
  the full hosted suite pass at `47534f3`. Bind it to exact dependency hashes,
  the complete reviewed audit report and verified qualification; it expires on
  November 25 at 00:00 UTC without automatic renewal. Admin accepts only zero
  findings or that exact case; other npm callers retain their existing
  high/critical threshold. Five HIGH findings remain visible as accepted risk,
  not a fixed vulnerability. Current functional and remaining release gates
  stay blocking.

- Remove the vulnerable picomatch watcher chain from the pinned promptfoo example
  by mirroring its upstream Nunjucks/Chokidar resolution. Keep the framework pin,
  audit thresholds and native baseline/scoped qualification unchanged. This
  does not resolve the separate Admin build-tool advisory.

- Require assignment identity protocol 1 before workers dequeue work. Matching
  planes and Python/TypeScript runners echo the original record identity on
  bound HTTP and lifecycle RPCs; missing proof cannot inherit a replacement's
  authority. Scope events, cancellation and queue fences to the record as well
  as its attempt. Atomically bind SQL usage events, reservations and terminal-hook
  claims to the original record. Back up and drain all writers, apply
  Postgres/SQLite migration 23 or MySQL migration 24, and deploy matching builds.
  Preserve and explicitly reconcile legacy unbound accounting, hook claims and
  ambiguous same-ID receipts; intentional new operations need fresh IDs.
- Refuse Kafka queue startup unless operators explicitly set
  `RUNKITE_KAFKA_ALLOW_NONATOMIC_FENCES=true`. Compatible mode still lacks
  cross-replica atomic queue fencing, including when Redis supplies events,
  cancellation and the reclaim leader.

- Retain cron fire claims after admitted, completed or uncertain dispatch
  outcomes. Retry only after a definite precreation rejection or positive atomic
  proof that the original run never started. Preserve ordinary HTTP errors and
  tenant/thread continuity without a new fire ledger or schema migration.

- Isolate newly created named-tenant cron threads so same-named schedules can
  dispatch independently on supported tenant-scoped stores. Reuse an existing
  exact-owned legacy thread to preserve conversation/checkpoint continuity;
  share resolution with Admin history and scope the full dispatch context.
  Default IDs stay unchanged. Stop all cron writers for upgrade or rollback;
  mixed versions can split first-fire history. No schema or state migration.

- Fence opaque checkpoint PUT and DELETE to the original stored run record,
  preventing an authorized slow request from mutating a deleted/recreated run
  with the same ID and generation. Reuse SQL incarnation IDs and Mongo's existing
  ObjectID privately; missing dispatch identity fails closed. Blob CAS and
  Mongo's public SQL-only capability boundaries remain unchanged.

- Fence enqueue-failure cleanup to the original pending run before any worker
  attempt begins. A lost publication acknowledgement no longer overwrites a
  committed result, clears an accepted worker's thread claim or mutates a run
  reusing the same ID. Use the existing completion transaction and idempotent
  finalization; the caller still receives the original delivery error.

- Make MySQL cron fire claims independent of `clientFoundRows`: atomic inserts
  report only duplicate-key conflicts as lost claims, preserving exact tenant,
  schedule and fire-time scope without changing valid DSN options or schema.

- Harden the existing combined isolated-workload HA fixture for RFE #47 with
  deliberate child environments, shared structured evidence acceptance,
  bounded local execution/cleanup and read-only worker-cancellation absence
  observations before the final fixture sweep. Pass OpenShell checker/evidence
  paths explicitly across the sterile child boundary in the workflow and
  documented reproduction, with executable command regressions. Historical
  qualification and independent RFE #52 assessment remain separate; no new
  production runtime or cleanup reconciler is introduced.

- Reject malformed cron timezone prefixes without a parser panic, stop on zero
  or non-advancing next times, and retain the local not-due anchor for `@every`
  so intervals longer than the scheduler tick can become due. Calendar
  bookkeeping, equal-fire claims and overlap/latest-only catch-up remain;
  relative schedules gain no globally synchronized phase.

- Cache static Python LangGraph schemas once and recover existing exact
  bootstrap rows through a new atomic internal POST after registration resets
  or failed publication. Preserve useful/partial reports and the original
  startup PUT; old planes get no unsafe PUT fallback. Reject known configured
  runner-kind mismatches on both schema routes. No factory/TypeScript/named-tenant
  introspection, reporter provenance or MCP session refresh is added.

- Correct current isolated-workload guides that still omitted the v0.8.0
  cumulative usage and settlement contract. Provider verification and unreported
  usage limits remain explicit.

- Guard retained Admin run reads before returning payload and make referenced
  views read-only snapshots. A deleted/recreated run ID cannot redirect their
  stream or Cancel actions. SQL run searches surface iteration errors.

- Keep exact Admin tenant and registry identities across links, reads, edits and
  deletion. Existing entries named `new` have an unambiguous edit URL, and
  switching records resets stale form state before a save can be submitted.

- Preserve stored opaque capability and catalog numbers across SQL reads and
  registry browser edits, using lossless JSON decoding and explicit raw metadata
  transport. Corrupt nonempty control maps fail reads. MySQL native JSON and
  Mongo numeric limits remain; no column migration or new PUT merge mode.

- Bind positive connector policy grants and tool allows to exact identities.
  Preserve legacy restrictive coverage, isolate decision caches by exact tuple
  and policy revision, and require fresh managed approvals after the evaluator
  upgrade. Admin grant edits preserve identities and accept exact tool-name JSON
  arrays. Follow the coordinated upgrade procedure before restoring traffic.

- Match scoped agent grants against exact stored IDs, preserving surrounding
  whitespace rather than aliasing another configured agent's authority.

- Preserve an existing registry entry's opaque metadata when saving edits from
  Admin, including unchanged saves. The form still edits only its visible
  fields; registry PUT requests retain their existing replacement semantics.

## [0.9.0](https://github.com/getrunkite/runkite/releases/tag/v0.9.0) - 2026-11-16

Coordinated MCP retry and operator workflow release. The governance walkthrough
and Trinity specialist integration remain checkout examples. No SQL migration
or Runner Protocol change is introduced.

### Added

- A checkout-only Trinity specialist MCP example with a fixed destination,
  private caller intent receipts and read-only retry observation. Its stdio
  launcher reuses the official pinned Go MCP SDK. Source configuration checks
  target a pinned public Trinity revision; this does not establish native
  Trinity runtime qualification or upstream endorsement.
- Optional stable `run_id` for public MCP agent calls. Matching retries observe
  the retained run through existing REST retry identity and durable observation,
  including concurrent first calls and omitted thread IDs. Conflicting input,
  thread or agent reuse remains an error. No-ID calls still create new runs.
- Exact approval-record navigation from managed connector action detail in
  global Admin, with the broader run approval list retained as a secondary link.
- Escaped plain-text final-answer previews for supported successful terminal
  assistant messages, alongside complete raw JSON. Ambiguous, structured,
  tool/reasoning and incomplete output remains raw-only; truncation is labelled.
- An explicit provider-free scripted mode and guided review/continuation
  walkthrough in the existing app-owned AI SDK note example. Runkite still
  supplies real SQL-backed policy, approval and audit. The application continues
  to own its execution and idempotency.

### Fixed

- Require stored-agent execution authority on run-create retry observations,
  including concurrent creation fallbacks. A retained run ID cannot bypass the
  agent permission normally enforced by admission.
- Preserve tenant scope while using bounded cleanup after canceled admission,
  subscription or enqueue failures, so a disconnected caller does not prevent
  an owned thread claim from being released or a known failed dispatch from
  being marked failed.
- Stop MCP result delivery promptly on cancellation without redispatching or
  reporting in-flight work as success. Durable error, interruption and timeout
  remain tool errors.
- Keep Admin event-log auto-follow inside the log viewport, so replay no longer
  moves the whole page away from the run details and final answer.
- Consolidate app-owned governance setup for administrators and application
  developers, including the independent Python/npm helpers, separate credentials,
  SQL grants and review, pending continuation and Admin visibility. Correct the
  documentation that limited argument predicates to connector calls; the same
  predicates also apply to submitted app-owned decisions. This documentation
  update changes no runtime or published v0.8.0 artifact.
- Correct package publication tooling after the immutable v0.8.0 tag for npm
  12's package-keyed `pack --json` response. A manual, package-only recovery
  controller builds npm artifacts from the original tag and verifies the
  original retained PyPI distributions without uploading them again. The
  source and artifact checks still fail closed. This changes release
  orchestration after the tag, separately from v0.8.0 runtime code, binaries,
  container images and already-published packages. See the
  [recovery procedure](docs/releasing.md#recover-an-existing-release-without-moving-its-tag).

## [0.8.0](https://github.com/getrunkite/runkite/releases/tag/v0.8.0) - 2026-11-15

Coordinated identity and distribution release, including the first independent
TypeScript and Python governance helper packages.
[RFEs #45 through #52](docs/internal/identity-and-distribution-plan.md) track
implementation, qualification and external gates separately. Publication does
not establish independent assessment or a particular publishing-authentication path.

### Added

- [RFE #49](https://github.com/getrunkite/runkite/issues/49): opt-in externally
  issued mTLS workload identities, exact URI-to-kind/pool mapping and public-key
  retirement. Queue capture and SQL commit bind one holder to each generation;
  same-fleet peers cannot borrow it. In-process/Redis plus SQL only. Certificate
  rotation drains/reclaims attempts; key retirement requires all replicas to
  load the new configuration. Runkite does not issue identities or attest code.
- [RFE #50](https://github.com/getrunkite/runkite/issues/50): strict admission JWT
  provenance and constrained existing RFC 8693 exchange. Audiences, resources,
  scopes, actor references and TTL limits are operator-owned and revision-bound.
  A typed assertion preserves the actual authenticated JWT; worker user context
  cannot replace it. Actor assertions and configured intent remain distinct
  from proof of key possession.
- [RFE #51](https://github.com/getrunkite/runkite/issues/51): metadata correlation
  across action export, workload identity, Vault request UUIDs and optional
  downstream MCP headers. Admin/Review show those facts without credentials.
  Background lease liveness checks remain separate from worker-use authority.
- [RFE #46](https://github.com/getrunkite/runkite/issues/46): versioned cumulative
  isolated usage reports with durable SQL acknowledgement, original reporter
  attribution and one terminal settlement. Unknown, partial and declared-zero
  measurements stay distinct. Workload claims are not provider-verified billing.
- [RFEs #45 and #48](docs/internal/governance-distribution.md): governance helper
  installed-artifact checks and coordinated npm/PyPI release jobs, plus immutable
  publication recovery. Registry errors and mismatching existing artifacts fail
  closed. Both governance helpers first ship as independent npm/PyPI packages
  in v0.8.0. Registry verification remains distinct from evidence of a genuine
  OIDC publication.
- [RFEs #47 and #52](docs/security-assessment.md): reproducible adversarial and
  combined external-runtime HA/TLS qualification tools, an explicit manual CI
  gate and an independent-review handoff. The external bridge remains
  experimental. Actual bounded-run evidence and outstanding external assessment
  are recorded separately from the implementation.

### Upgrade

Drain all writers, verify a backup, run the SQL upgrade and deploy matching plane
and runner revisions before enabling the new profiles. Postgres/SQLite add
migration 22 and MySQL adds migration 23 for private usage snapshots. Do not run
mixed old/new writers. Older runs/sessions with only legacy extra token fields
need fresh strict JWT admission for constrained exchange. Preserve unresolved
credential cleanup configuration and evidence export destinations.

Runner HTTP clients now refuse plaintext whenever a client certificate is
configured, including deployments without the new workload identity profile.
Deployments using gRPC mTLS with a plaintext HTTP checkpoint or connector URL
must enable HTTPS and update that URL before upgrading their runners.

### Fixed

- Correct the external-runtime qualification fixture on native Linux: bind the
  trusted gateway and supervisor callback to the same host-loopback port, pin
  all owned infrastructure to one local Docker socket, and override inherited
  image bind flags explicitly. Workload network isolation, Landlock requirements
  and mTLS verification stay enabled. Reject remote Docker selectors before
  creating fixture infrastructure.
- Adapt the TypeScript runner's custom-CA and mTLS HTTP dispatcher to Node 22's
  built-in fetch callback contract. HTTPS preflight and checkpoint requests
  retain certificate verification and the client-certificate HTTPS requirement.
- Load client certificates into Python HTTP SSL contexts and use them with
  system trust in both runners. Certificate-configured HTTP clients refuse
  plaintext requests before sending headers or bodies. Owned preflight fails
  closed on unavailable or mismatching authority.
- Align the TypeScript runner's Node minimum with its locked HTTP client:
  Node.js 22.19 or newer.
- Fail promptly with an actionable DNS endpoint diagnostic for gRPC TLS IP
  literals on Node.js 26 or newer. The current gRPC client sends IP literals
  as SNI, which that Node version rejects. Certificate verification stays on;
  use a DNS endpoint with a matching certificate DNS SAN.

- Install npm 12.2.2 explicitly in the release job. Node 22's bundled npm 10
  cannot perform trusted publishing; the v0.7.0 attempt exposed this failure.
  Existing tags and published artifacts remain unchanged.

## [0.7.0] - 2026-11-14

Coordinated security and operations release. Upgrade all SQL writers together
using the [maintenance procedure](docs/ops-runbook.md#security-completion-upgrade).
Governance helper packages remain checkout-only; the external workload bridge
remains experimental.

### Image qualification

- Install only production dependencies in the TypeScript runner image, preserve
  its locked optional AI SDK and local TypeScript loader, and remove global
  npm/npx and unused development compilers. Custom agent dependencies are built
  in a separate Node stage. Add offline native LangGraph/AI SDK image checks and
  extend CI image builds, smoke checks and vulnerability scans to all three
  images. Final local Linux/arm64 scans report no fixable HIGH/CRITICAL findings;
  see the [qualification record](docs/internal/security-completion-qualification.md).

### Added

- Add optional requester exclusion and one-to-five distinct-reviewer quorum with
  transactional review history. Bind managed approvals to configured policy and
  optional actual MCP tool-schema revisions; retain target-v1 descriptors and use
  target-v2 for new opt-in contracts. Historical managed bindings require fresh review.
- Add a durable action-event HTTP outbox with stable delivery IDs, HMAC signing,
  leased claims, bounded retry and dead letters. Destination identity prevents
  rerouting old queues. Delivery retries resend evidence, never tools.
- Add registered Vault database credential lifecycle for trusted external MCP
  consumers, private encrypted cleanup handles, actual-TTL callback bounds,
  manual Admin renew/revoke, metadata-only tenant Review and cleanup reconciliation.
- Add separately credentialed execution pools, proxy-only Helm egress profiles
  and an experimental external OpenShell JSONL workload bridge. Qualify the
  installed Python runner with a real SQLite plane, pooled worker and OpenShell
  0.1.8, including Landlock hard requirements, parent restart, committed-receipt
  reclaim, uncertain-intent refusal, cancellation and confirmed runtime cleanup.
  Separately qualify 10 chart egress cases on kind 0.33.0/Kubernetes 1.37.0 with
  default kindnet. No unchanged SDK, live-provider or multi-replica external
  workload qualification is claimed. The experimental JSONL profile has no model
  usage/spend-settlement contract; zero recorded usage does not establish zero cost.
- Add SQL migrations Postgres/SQLite 19/20/21 and MySQL 20/21/22, updated Admin
  navigation and contract tests, and end-to-end operator/engineering guidance.
  These controls are opt-in and require matching deployment configuration.

- Bind managed MCP approvals to a `target-v1-` connector configuration digest
  in both recorded and unrecorded paths. Pin request configuration through
  dispatch; require fresh review after a target change. Add optional nonsecret
  `mcp.revision` for operator-managed remote contract changes. Resolved credential
  values stay outside the digest. The target descriptor alone does not identify
  remote schema or implementation; optional actual schema binding is separate.

- Add reproducible two-process Review/action-evidence qualification on disposable
  Postgres/Redis, with cross-replica auth/approval races, process-loss recovery,
  bounded repetition and a separate CI job. Use synthetic assignments and MCP
  effects without model/provider calls.

- Add a separate tenant Review workspace/API with explicit primary identity,
  tenant and `governance:read` / `governance:approve`. Keep global Admin unchanged.
  Scope pending reads/mutations in SQL, omit arguments for read-only reviewers,
  and preserve all current approval fences.
- Use isolated Review cookies/session namespaces, CSRF and absolute expiry at
  most 15 minutes. Recheck purpose/authority on cookie requests, retain legacy
  Admin session compatibility, and reject unsupported custom Review session
  stores. Include operator guidance, API contracts, engineering rationale and UI.

- Opt-in SQL managed MCP action evidence with `policy.action_evidence` plus
  required audit. Atomically record dispatch intent and one-shot approval
  consumption, retain original generation and run incarnation, and append bounded
  response observations. Unknown outcomes never trigger a tool replay.
- Admin Connector actions list/detail, a Run Detail evidence panel, correlation
  IDs and an operator investigation guide. Preserve evidence across run pruning;
  optional independent retention removes only resolved records. Add SQL schema
  migrations Postgres/SQLite 17 and MySQL 18. These changes do not rewrite
  previously published artifacts.

### Documentation

- Correct the engineering guide's managed approval and audit narratives: current
  policy still runs on retry, consumed approvals remain history, required-audit
  failures block exceptional authority, and target/run bindings require an exact
  match. Explain the recorded and capture-off dispatch paths, shared runner-token
  limits and cancellation's external-effect boundary. Runtime behavior is unchanged.

- Distinguish implemented reviewer permissions from operator rollout requirements.
  Document reproducible HA qualification, the external execution-containment
  boundary and the external OpenShell workload contract. Correct the support guide's
  best-effort versus required-audit guarantees; distinguish actual disposable
  runtime/CNI evidence from unit tests, rendered policy and unqualified deployments.

- Use consistent homepage link cues and keyboard feedback. Add section links to
  Engineering articles and connect public guides to the client walkthrough and
  website hosting runbook.
- Serve the public product website and handbook from GitHub Pages through the
  canonical domain. Preserve the public Admin URL as an availability page while
  the demo backend is offline, with local setup and future restoration guidance.
- Refresh published SDK availability and recovery guidance across Markdown and
  the public handbook. Framework links open their contracts, and Engineering
  has consistent navigation with desktop and mobile topic menus.
- Highlight the published vLLM Semantic Router walkthrough with an attributed
  publisher logo and a fully clickable, keyboard-accessible card. Add an
  offline public-site link and asset check before Pages publication.
- Restore the animated managed-execution flow on the product page, with the
  original Agent Protocol/LangGraph client view alongside the framework runner
  and model-call view. The Admin walkthrough and both flow views start in play
  mode by default, with Pause controls and reduced-motion preferences respected.
  Mobile flows animate their directional arrows while desktop uses SVG motion.
- Balance the homepage operations cards and improve small-screen and enlarged-
  text reflow across the product, handbook and Engineering notes. Correct the
  FinOps JSON sample and qualify MCP versus non-MCP credential boundaries.

### Fixed

- Reject a release tag when it disagrees with coordinated Python, npm or Helm
  metadata before any publication job runs. Check owned lockfile versions in CI
  as well, including file-linked examples. API/protocol versions and framework
  dependency pins retain their independent version contracts.
- Make TypeScript runner `--help` and `-h` exit successfully before reading
  agent configuration or starting worker setup. Reject malformed, nonpositive
  and unsafe concurrency values instead of accepting a numeric prefix.
- Refresh Debian runner image packages during builds to include current vendor
  security updates.

- Add Postgres/SQLite schema 18 and MySQL schema 19 for target-bound approvals,
  without assigning a target to historical managed rows. Those rows need fresh
  review. Downgrade refuses this security migration; restore a reviewed backup
  for rollback. Stop/drain all writers, back up, upgrade and replace every replica
  before traffic. Reject a newer-than-supported schema at startup in current
  source; this cannot protect already-released older binaries.

- Preserve completion history when terminal run IDs are deleted and reused;
  use bounded opaque checkpoint IDs on SQL and Mongo. Fix SQLite fractional
  timestamp ordering, normalize retained timestamps during upgrade, and order
  new completion snapshots after their locked parent at backend precision.
- Bind SQL managed connector approvals to an immutable run incarnation, so a
  retained approval cannot authorize a replacement run with the same ID and
  generation. Older unbound managed approvals require fresh submission and
  review, including when action capture is off. Standalone decisions retain
  their separate expiry/continuation contract. Match connector sessions on
  tenant and agent as well as run, generation and connector.
- Count an OAuth-backed MCP request once in its circuit breaker and let one
  half-open probe cover token preparation plus the protected call. The proxy no
  longer rejects its own refresh probe or counts a token failure twice.

- Build with Go 1.26.11, including the net/http MaxBytesReader header-race
  security fix (GO-2026-6859). Update the module minimum and image builder
  together; existing binaries require rebuilding to receive the fix.
- Bind A2A delegation to the active parent run and exact generation. Derive
  identity from the assignment and frozen manifest; reject foreign parents,
  elevated permissions and replaced claims. Custom callers must send current
  parent binding. Python and TypeScript helpers validate and carry it.
- Sanitize OAuth provider and connector transport diagnostics before logging.
  Retain recognized safe error classifications while excluding raw endpoint and
  provider-body content. Expand nested argument-display credential redaction
  without changing policy evaluation or canonical argument digests.
- Add optional `policy.audit_required: true` on SQL backends. Refuse startup
  without an enabled durable auditor and block access on required-write failure,
  including cache hits, approved retries and break-glass. Preserve approvals
  during outages. See [design and upgrade guidance](docs/internal/action-authority-hardening.md).

- Correct handbook link colors, catalog alignment and a misleading second
  selected-page highlight. Improve selected-topic contrast and keyboard access
  to scrollable code and Engineering diagrams. Retain the public Admin URL with
  the neutral "Open Admin" label and availability guidance.
  Keep section headings visible when mobile navigation wraps with enlarged text.
- Public docs report clipboard failures honestly, retain keyboard focus and
  continue working when browser storage is blocked. Sidebar scrolling stays
  inside the navigation container, preserving section links. Every handbook
  page includes a keyboard skip link.

### Security

- Update the indirect `github.com/klauspost/compress` dependency to v1.20.2 to fix crafted-input zstd decoder crashes ([GO-2026-6865](https://pkg.go.dev/vuln/GO-2026-6865)).
- Update the indirect `golang.org/x/net` dependency to v0.62.0 to address the HTML parser denial-of-service advisory reported by the control-plane image scan ([GO-2026-6860](https://pkg.go.dev/vuln/GO-2026-6860)).

## [0.6.1] - 2026-10-31

First Apache-2.0 release of current source. Same feature surface as v0.6.0;
published v0.6.0 and earlier artifacts remain BUSL-1.1.

### Changed
- License this source tree and future releases under Apache-2.0, replacing the first-party BUSL-1.1 license copies, package metadata and current documentation. Commercial use, redistribution and hosting are permitted under the license terms. Copyright ownership and third-party licenses are unchanged. Published v0.6.0 and earlier artifacts retain their shipped BUSL terms; existing tags and package versions are not rewritten. See the [transition record](docs/internal/apache-2.0-transition.md).
- Include first-party attribution in `NOTICE` files and distribute the embedded Admin fonts' original license notices with release archives and images.

## [0.6.0] - 2026-10-31

Managed Python SDK runners (Microsoft, OpenAI Agents, Pydantic AI, Google ADK),
shared chat bridge, stream/recovery hardening and FinOps attribution. Preview
(BUSL), not a 1.0 production claim, and **not** a hosted control plane.

### Added
- A disposable multi-plane recovery harness checks concurrent cache retries, positive synthetic usage without replay billing, cross-replica cancel, process-loss reclaim and retained raw SSE. Reports distinguish the short local rehearsal from the 30-minute announce bar and cloud HA.
- The application UI bridge supports managed Microsoft, OpenAI Agents, Pydantic AI and Google ADK Python runs through the existing AI SDK UI transport. Server-selected profiles validate the current turn, durable framework and generation before finish; Pydantic final JSON uses a separate result part. Includes Next/Nuxt route recipes and authenticated application route hooks, retaining app-owned UI storage, reconnect and explicit Stop.
- Managed Google ADK Python profile (`python-google-adk`) for one native text agent, local function tools, session-local history, cancellation/usage and CAS receipt recovery. The source-built `google-adk` extra pins `google-adk==2.13.0`; its installed command is `runkite-runner-google-adk`. Shared app/user state, native confirmation/resume, workflows, delegation, memory, artifacts and live audio are outside the first profile. Ships in the v0.6.0 `runkite-runner` wheel.
- Managed Pydantic AI Python profile (`python-pydantic-ai`) for native text and validated JSON results, conversation persistence, cancellation/usage and CAS committed-turn receipts. The source-built `pydantic-ai` extra pins `pydantic-ai-slim==2.63.0`; the installed CLI is `runkite-runner-pydantic-ai`. Provider packages remain application choices. Ships in the v0.6.0 `runkite-runner` wheel.
- Admin Run Detail displays the saved output already returned by its API, including structured agent results after the live stream has ended.
- Managed OpenAI Agents SDK Python profile (`python-openai-agents`), with a per-run native `Agent` factory, text streaming, local function tools, native history, usage/cancel and CAS committed-turn recovery. The optional `openai-agents` extra pins `openai-agents==0.24.0`; the installed CLI is `runkite-runner-openai-agents`. Includes an offline example and authenticated installed-wheel integration tests. Ships in the v0.6.0 `runkite-runner` wheel.
- Managed Microsoft Agent Framework Python runner (`python-agent-framework`): factories, text streaming, local tools, durable `AgentSession`, cancellation/usage/tenant isolation, and CAS committed-turn recovery. Offline example under `examples/managed_agent_framework`. Decision-only governance middleware remains separate.
- Optional Microsoft install profile in the same `runkite-runner` wheel and sdist: `agent-framework` extra pinned to `agent-framework-core==1.23.0`, installed `agent_framework_adapter` module and dedicated `runkite-runner-agent-framework` CLI. Ships in the v0.6.0 `runkite-runner` wheel. The four older adapters remain checkout-only; the stock Python image does not install this extra.
- The managed AI SDK application bridge can detach browser delivery and reattach an owned run through GET without creating another run. The pinned native transport consumes a full replay with `resumeStreamIsReplay: true`. The app retains authentication, UI-message storage and its chat/turn-to-run mapping.
- Explicit managed-run Stop helper, separate from stream disconnect. Create defaults to cancel; detach requires a saved run ID. Attach defaults to detach. The app persists the first assistant ID before display and supplies it as a reconnect precondition. Reconnection is limited to complete retained history from one attempt; missing start, replay gaps and expiration fail without fabricating a transcript or re-executing tools.

### Fixed
- Tool-call hook subscription is attempted before enqueue, so a fast runner cannot outrun a successful observer registration. Event consumption and sink delivery remain asynchronous; watcher completion cancels its bounded broker subscription. Existing hook delivery/drop semantics remain unchanged.
- Redis reclaim returns poison identities as validated structured fields, preserving caller-selected colon IDs without cross-run parsing. Ready-list write failures retain the original payload and generation; the destination write precedes lease cleanup. No Redis key or stored-record migration is required.
- Cancellation retains its recoverable lease when the interruption committed but finalization failed. The API returns the error, attempts to notify the runner, and ordinary reclaim can retry usage/hold/hook bookkeeping without another cancel request.
- Run timeout commits its terminal result and thread release through the existing completion transaction, fences the current attempt and retains only matching delivered usage. Unfinished conversation values are not committed. Finalization failures retain the lease for reclaim, and the sweep returns errors while counting only newly applied timeouts.
- Bundled multi-plane runners select HTTP proxy checkpoints so default cron thread IDs satisfy the native identity boundary. The soak sink port now reaches listener and fixture URLs consistently; loaders accept optional API-key auth for test overlays. Existing native history is not imported automatically.
- In-process Nack/reclaim retains the original lease and generation on full-buffer or cancelled ready-write failure. Handoffs do not block under the queue lock, and reclaim counts/advances only successful ready writes. Local memory still has no process-restart durability.
- Authenticated dispatch validates the actual dequeued assignment kind before durable attempt advancement or input delivery and generation-Nacks a misroute. NATS consumer creation reuses identical same-kind configuration but refuses conflicting filters from colliding derived durable names; existing names and no-token local behavior stay unchanged.
- NATS queue/event/cancel operations reject run IDs that could become wildcard filters or invalid JetStream KV keys. Run creation returns 400 before thread/run/cache mutation on this backend. Event and cancel consumers require exact subjects. Valid keys retain their layout; unsupported legacy queued assignments stay retained with delayed negative acknowledgement for operator reconciliation. This Compatible-backend boundary does not restrict Postgres/Redis IDs.
- Built-in cache hits commit admission, run output, merged thread state and checkpoint together. Failed writes no longer leave partial successful runs. Replay does not bill original tokens or refresh source TTL; matching concurrent retries reuse the committed quota winner. Custom stores without optional `CachedRunCreator` use ordinary dispatch.
- Run and checkpoint insertion verify exact parent tenant ownership inside the write transaction. Mongo thread deletion and tenant-scoped child cascades commit together, preventing delayed writes/deletes from affecting a replacement tenant. Historical malformed links are not repaired automatically.
- TypeScript pre-execution status checks include the assignment tenant, and both SDKs encode custom run IDs in that URL. Task-local identities remain exact. Unicode/legacy header-unsafe identities use additive base64url HTTP headers; upgrade the plane before runners. New run IDs with controls or outer whitespace return 400.
- Direct Postgres LangGraph now refuses every non-default tenant before factory/state access: even a delimiter-safe new named key can read older default-tenant history. Named LangGraph tenants must use HTTP proxy checkpoints and explicitly resolve prior native state. Safe default direct keys remain readable; fresh memory retains its delimiter guard. Default cron threads need proxy mode. No owner marker, automatic import or blank fallback is provided; managed opaque SDK profiles are unaffected.
- MySQL schema version 17 replaces insensitive identity/security-column comparison with binary NO PAD comparison, preventing case/accent tenant and resource collisions. Existing installations require a verified backup and a stopped-writer maintenance upgrade. Preflight rejects aliased references and inconsistent tenant ownership; interrupted DDL resumes, unsafe downgrade is refused, and historical overwritten data cannot be recovered automatically. See the [upgrade procedure](docs/ops-runbook.md#hardening-upgrade).
- Approval hardening preserves exact numeric arguments and JSON types, rejects ambiguous MCP/decision input, versions argument hashes, removes legacy empty-digest approval wildcards, and prevents prior approval from bypassing current policy deny. Old pending/approved operations require fresh submission and review; see the operator upgrade guide.
- Negative acknowledgements now fence the dispatch generation on every queue. Redis returns jobs atomically without dropping a lease on write failure; in-process assignments no longer alias reclaimed generations; reclaim leader identities are unique per loop.
- Completion checkpoints contain merged thread state while run outputs remain per-run. Pending argument reads retain JSON numbers. Built-in stores use indexed dead-letter ID lookup so old records remain replayable.
- Connector helpers use one bounded operation, cancellation and immutable run/request snapshots. Automatic renewal requires an explicit pre-dispatch session rejection; upstream 401 is an ambiguous 502 and is not replayed. Heartbeat RPCs are bounded and stopped calls cannot deliver late supersession.
- Credential and decision transports refuse redirects, including Vault and vector clients. Webhook auth caches the full forwarded context, requires bounded complete successful responses and honors cancellation. Vault paths are validated after decoding. Policy/preflight reject truncated or failed response reads.
- Logout requires confirmed session revocation. Admin polling cannot overwrite newer state, SSE decoding preserves framing/whitespace with bounds, debug previews are capped, and resource IDs are encoded. New dot-only IDs are rejected; managed chat intake is bounded before dispatch.
- The managed Microsoft runner enforces the dispatched `allowed_tools` snapshot before native local function execution. An omitted list remains unrestricted, an empty list denies all tools, and forbidden calls fail the run with `tool_auth` denial while retaining observed usage and previous committed history. Custom clients without the supported invocation boundary reject a configured restriction before model execution; this does not add connector policy or native approval/resume.
- Application JSON numbers retain their numeric value through managed completion, thread state/history, store items, cached results and wait responses. Retry identity no longer treats neighboring large integers as equal. SQLite and Postgres preserve numbers without a Go float conversion; MySQL rejects values its native JSON conversion would change, and Mongo uses exact native int64/Decimal128 or rejects unsupported precision. This prevents future rounding and does not reconstruct previously rounded records. JavaScript clients still need their existing safe-number guard or a lossless parser.
- Run SSE, thread SSE and WebSocket streams confirm terminal events through the existing durable completion fence. A superseded terminal no longer closes a replacement attempt's stream; early broker closure uses retained replay and durable-state checks. Event IDs preserve attempt boundaries, and sequence cursors do not hide a replacement's restarted sequence. Raw nonterminal output remains advisory during reclaim and must not be merged across attempts.
- Managed Microsoft runs retain model identity with observed usage so the configured pricebook can estimate spend. Success, cancellation, errors and committed-turn replay preserve that attribution without double counting. Unknown or mixed model totals remain unpriced and retain token accounting.
- Managed Microsoft Responses streams accept final confirmations of already streamed text without appending them twice, including multiple tool rounds. Genuine replacement text remains unsupported and fails explicitly.
- Durable dispatch now marks runs `running` in the same transaction as their attempt generation. Active workers no longer remain `pending` in Admin/API records. Terminal and superseded attempts remain fenced.
- Generic Python worker events use compact UTF-8 JSON on the wire. Non-ASCII output that fits the managed event limit no longer expands past gRPC's receive cap through ASCII escapes, including committed-turn receipt replay.
- Managed Microsoft runner uses `RUNNER_TOKEN` consistently for gRPC and checkpoint HTTP, and the offline config routes to `python-agent-framework`. Invalid, foreign or unversioned native state fails before execution. Receipts validate their graph and output, replay with the current attempt generation, and enforce output bounds before commit. All accepted text messages reach the native agent; unsupported approval/resume fails explicitly. Cancellation and provider failures retain observed usage and the last committed session. Stream and checkpoint clients close on every path.
- Control-plane cancellation retains usage already delivered by the current attempt without committing unfinished conversation history. The transaction drops that usage if reclaim advances the attempt before cancellation commits. Usage not yet delivered when cancellation starts cannot be recovered.
- Run-bound opaque checkpoint writes and deletes check the durable attempt and terminal status in the same transaction as the mutation. An upload authorized before reclaim or cancellation can no longer replace or remove a newer attempt's saved history. Blob ETag checks remain separate.
- Python and TypeScript workers isolate supersession cancellation per attempt. An older generation cannot cancel its replacement or remove its cancellation registration when both execute in the same worker. Genuine run cancellation still reaches all attempts and racing registrations.

### Notes
- Optional Python extras in this release: `agent-framework`, `openai-agents`, `pydantic-ai`, `google-adk`. Older checkout-only adapters remain outside the wheel. Stock images do not install optional SDKs by default.
- The Release workflow still publishes only `runkite-runner`. `runkite-governance` stays unpublished; install from the repository or a local pack/wheel.
- MySQL installs require schema v17 with a verified backup and stopped writers before upgrade. Named LangGraph tenants and `cron:<name>` threads require HTTP proxy checkpoints.
- Bounded local HA recovery checks are included as fixtures/docs; they do not replace a 30-minute announce soak or cloud HA claim.
- **Self-host only.** A managed/hosted control plane is not in this release.

## [0.5.8] - 2026-10-29

Managed AI SDK runs, opaque checkpoint fail-closed behavior, and docs/Admin copy
aligned to the current ownership model. Preview (BUSL), not a 1.0 production
claim, and **not** a hosted control plane.

### Added
- TypeScript `createGovernedExecute` guards a single-result app-owned tool with one decide call. The AI SDK example uses it, including `streamText` coverage for ordinary tools. Pending continuation stays in the app. The helper remains unpublished on npm.
- Optional Python `GovernanceFunctionMiddleware` for Microsoft Agent Framework local function tools. Same decide API, app-owned pending continuation, and an offline example. Install via the `agent-framework` extra. The helper remains unpublished on PyPI.
- Managed AI SDK TypeScript runner, selected with `--framework ai-sdk`, using public `ToolLoopAgent` APIs and per-run factories. Native history and committed-turn receipts use run-bound opaque checkpoints with CAS. Managed executions appear in Admin Threads and Runs.
- Application-side AI SDK UI stream bridge and an offline example in `examples/managed_ai_sdk`. The bridge confirms durable completion before UI finish and keeps Runkite credentials and chat ownership in the app.
- Small TypeScript execution interface shared by the existing LangGraph backend and optional AI SDK backend. The SDK peer is pinned to the tested `ai@7.0.155`.

### Fixed
- Non-LangGraph Python adapters with opaque persistence stop on failed state reads. Completion and HITL-ready events follow a confirmed state save. Failed writes leave the assignment recoverable; rejected `run_not_inflight` writes no longer pretend to succeed.
- Malformed or unsupported adapter message checkpoints fail before execution instead of silently discarding history.

### Notes
- Managed AI SDK ships in this release's `runkite-runner` npm package and TypeScript runner image. Install optional peer `ai@7.0.155`. Initial support is new text turns and local JSON-result tools. Native approval/resume, binary/client/provider tools, streaming tool outputs, time travel and whole-run caching are unsupported. See [Runners](docs/runners.md) and [Limitations](docs/limitations.md).
- The Release workflow still publishes only `runkite-runner`. `runkite-governance` stays unpublished; install from the repository or a local pack/wheel.
- SQLite/in-process and single-plane Postgres/Redis integration checks cover restart and crash-after-commit receipt recovery. They do not establish a new multi-replica HA soak or exactly-once external writes before state commit.
- **Self-host only.** A managed/hosted control plane is not in this release.

[0.6.1]: https://github.com/getrunkite/runkite/releases/tag/v0.6.1

[0.6.0]: https://github.com/getrunkite/runkite/releases/tag/v0.6.0

[0.5.8]: https://github.com/getrunkite/runkite/releases/tag/v0.5.8

## [0.5.7] - 2026-10-29

The control plane image and Go binaries use Go 1.26.10. Preview (BUSL), not a 1.0 production claim, and **not** a hosted control plane.

### Fixed
- Admin UI uses Vite 8.2.4. Vite 8.2.2 has a high advisory.
- The control plane builds with Go 1.26.10. Go 1.26.9 is affected by CVE-2026-111943 (`crypto/x509`).
- golangci-lint passes on the v0.5.6 completion code. Deferred SQL rollbacks and best-effort run cleanup no longer leave errors unchecked. Test nil checks return after `t.Fatal`, which staticcheck does not treat as an exit on Go 1.26.10.

### Notes
- No runner behavior change.
- The governance helpers are still unpublished.
- **Self-host only.** A managed/hosted control plane is not in this release.

[0.5.7]: https://github.com/getrunkite/runkite/releases/tag/v0.5.7

## [0.5.6] - 2026-10-29

Runner identity, completion, and approval fixes from the v0.5.5 review. Preview (BUSL), not a 1.0 production claim, and **not** a hosted control plane.

### Fixed
- A runner token is bound to its kind. That kind cannot dequeue, watch cancels, heartbeat, stream, or complete another kind's run. Local mode with no runner tokens is unchanged.
- A run result is stored before its queue lease is acknowledged. A failed write leaves the job reclaimable. Events and stored output stay on the attempt that produced them. Generation 0 cannot renew, acknowledge, or complete a later attempt.
- An assignment that has used its reclaim retries stays leased until completion and finalization succeed.
- An open approval is reused only for the same tenant, agent, and call. Approving an expired embedded row is rejected in the same database write.
- MCP allow and deny use one strict JSON reading, and that reading is what is forwarded. Duplicate or differently spelled method and tool names are rejected. Request and response bodies are size-capped.
- Governance helper deadlines cover the blocked HTTP call. Python and TypeScript workers report their own runner kind. Helm `runner.extraEnv` accepts `value` or `valueFrom`. Admin Run Detail reloads the stored run after the live stream ends.

### Added
- Connectors can set `mcp.transport` to `streamable_http`. The default remains a single JSON POST. Each call uses its own upstream session, and a failed response is not retried as another tool call.
- `examples/deepagents_agent` and `examples/governance_ai_sdk` show an offline Deep Agents graph and an app that keeps its own model loop.

### Notes
- Runners must send the generation from the assignment. Omitting it no longer matches a newer attempt.
- The governance helpers are still unpublished.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak). This cut did not add a new multi-replica soak.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.6]: https://github.com/getrunkite/runkite/releases/tag/v0.5.6

## [0.5.5] - 2026-10-16

The TypeScript runner image can be built again. Preview (BUSL), not a 1.0 production claim, and **not** a hosted control plane.

### Fixed
- `Dockerfile.runner-ts` can see `package-lock.json`. The control-plane image still drops example lockfiles after copy, so its vulnerability scan stays clean.

### Notes
- No runner behavior change.
- **Self-host only.** A managed/hosted control plane is not in this release.

[0.5.5]: https://github.com/getrunkite/runkite/releases/tag/v0.5.5

## [0.5.4] - 2026-10-16

Patch so the control-plane image and the TypeScript runner clear the current vulnerability scan. Preview (BUSL), not a 1.0 production claim, and **not** a hosted control plane.

### Fixed
- Control plane builds with Go 1.26.9. `golang.org/x/net` is v0.60.0 and OpenTelemetry is v1.45.0. Example lockfiles are no longer copied into the image.
- The custom-route proxy uses `Rewrite` instead of the deprecated `Director`.
- Admin UI lockfile resolves `source-map-js` 1.2.2.
- TypeScript runner lockfile resolves `@grpc/grpc-js` 1.14.6 and `undici` 8.12.2.

### Notes
- No runner behavior change beyond those dependency patches. The governance helpers are unchanged.
- **Self-host only.** A managed/hosted control plane is not in this release.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.4]: https://github.com/getrunkite/runkite/releases/tag/v0.5.4

## [0.5.3] - 2026-10-16

In-process tool governance for an app that keeps its own model loop. Preview (BUSL) -- not a 1.0 production claim, and **not** a hosted control plane.

### Added
- `POST /governance/decide`: allow, deny, or pending for one in-process tool call. Permission `governance:decide` (not implied by `read`, `write`, or `agents:<id>:run`). Pending returns `action_id` and requires `run_id`. `GET /governance/actions/{action_id}` polls it. Admin approve and deny use the existing pending row. Embedded rows still pending after 24h are rejected. Connector HITL rows are not expired. Kill switches, break-glass, and spend caps are not applied. Admin Threads and Runs do not list that caller.
- TypeScript helper `typescript/runkite-governance`: `decide`, then poll until approved or rejected. Not the full client SDK. Not published.
- Python helper `python/runkite_governance`: the same decide-then-poll calls. Stdlib only. Not the full client SDK. Not published.
- Governance helpers stop polling when the caller aborts. TypeScript takes an `AbortSignal`. Python takes a `threading.Event`.

### Notes
- No Python or TypeScript runner package logic change -- version lockstep only. The helpers live in the repo and are not the published runner packages.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.3]: https://github.com/getrunkite/runkite/releases/tag/v0.5.3

## [0.5.2] — 2026-09-29

Try Agent hop: agent → plane → tool, live from connector `tool_auth`. Preview (BUSL) -- not a 1.0 production claim, and **not** a hosted control plane.

### Added
- Read-only hop strip on Try Agent (SSE `tool_auth`; amber hold clicks through to Pending)
- Pending Actions reads `run_id` / `tenant_id` query params so that deep link filters the queue

### Fixed
- Delayed hop particle stays invisible until `animateMotion` begin (same origin-flash as the landing diagram)

### Notes
- No Python or TypeScript runner package logic change -- version lockstep only.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.2]: https://github.com/getrunkite/runkite/releases/tag/v0.5.2

## [0.5.1] — 2026-09-26

First-hour Try loop: connector Pending on a fake bank refund. Preview (BUSL) -- not a 1.0 production claim, and **not** a hosted control plane.

### Added
- `pending_agent` example: no-LLM graph calls connector MCP `refund`; predicate `amount >= 100` holds in Admin Pending; digest-bound retry after approve
- Fake bank MCP (`examples/pending_agent/mcp_server.py`) and `pending-mcp` in `docker-compose*.yml`
- Try Agent defaults to `pending_agent` and links connector pending to Admin Pending
- Public Try-it / admin-guide / feature-map copy for the refund hold

### Notes
- No Python or TypeScript runner package logic change -- version lockstep only. Policy pending stays JSON-RPC `-32000` in the MCP body (HTTP 200).
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.1]: https://github.com/getrunkite/runkite/releases/tag/v0.5.1

## [0.5.0] — 2026-09-24

Fixture replay (`runkite sim`) and opt-in connector MCP payload shrink. Preview (BUSL) -- not a 1.0 production claim, and **not** a hosted control plane.

### Added
- Fixture replay: `runkite sim -f fixtures.yaml` creates runs with `X-Runkite-Simulation` (admin-gated). Spend holds, usage ingest, and UTC-day run caps skip; concurrent admission, rate limits, kill, and connector policy stay. Admin `sim` badge. YAML matcher for deny/pending audit rows (SQL). See [docs/sim.md](docs/sim.md).
- Opt-in connector MCP payload shrink (`payload_shrink` in `langgraph.json`, default off). Over-cap `tools/call` results stash in Redis; the runner sees a preview plus `runkite_retrieve_payload`. Not a token SLA; audit keeps the preview, not the original body.

### Notes
- No Python or TypeScript runner logic change -- version lockstep only.
- Fixture replay is in this tag. CI uses an admin key on purpose (same blast radius as Admin).
- Payload shrink is off by default. Enabling it means durable audit keeps the preview plus ref, not the original MCP body. No Redis = no shrink.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.5.0]: https://github.com/getrunkite/runkite/releases/tag/v0.5.0

## [0.4.1] — 2026-09-15

Security patch: connector HITL one-shot is bound to this `tools/call`'s argument digest. Preview (BUSL) — not a 1.0 production claim, and **not** a hosted control plane.

### Added
- `pending_actions.args_digest` / `args` / `decided_by` (schema 14); consume and find match the digest
- Admin Pending **Args** column; approve records `decided_by` when Admin auth carries an identity

### Fixed
- Approving a $500 transfer no longer forwards a $5,000,000 retry on the same tool (consume used to match `(run_id, generation, connector, tool)` only)
- `google.golang.org/grpc` 1.83.1 → 1.83.2 (already on `main` before this tag)

### Notes
- No Python or TypeScript runner logic change — version lockstep only.
- Consume still skips Decide so mandatory HITL cannot re-pending the approved retry. Digest match *is* the retry check.
- Rows created before this binding (`args_digest` empty) still consume once on the old tuple.
- Display map omits secret-looking keys; approve re-eval uses that map. Predicates must not key on `password|token|secret|authorization|api_key`.
- Fixture replay (`runkite sim`) is not in this tag.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.4.1]: https://github.com/getrunkite/runkite/releases/tag/v0.4.1

## [0.4.0] — 2026-09-14

Argument-aware connector policy: MCP `tools/call` arguments reach Decide, config predicates, webhook, and audit. Preview (BUSL) — not a 1.0 production claim, and **not** a hosted control plane.

### Added
- Connector MCP `tools/call` arguments bound into policy Decide (SHA-256 digest for cache / webhook / audit; size-capped, secret-stripped display map)
- Config `policy.predicates` — deny or pending from argument values after a matching grant and before the sync webhook (never allow; restart to reload; no Admin CRUD)
- Bounded expirable LRU for policy decisions (max 10_000); cache key includes `ArgsDigest`; `pending` is not cached
- Admin Audit **Args** column; Grants / Pending copy points operators at `langgraph.json` for predicates
- Operator how-to: [Grants & HITL](site/support/grants.html#argument-predicates)

### Changed
- Policy webhook `data` includes `args_digest` plus capped `args` on `tool.call`
- `tool_auth` and SIEM carry the digest only

### Notes
- Connector MCP, pre-call only — not in-graph `AuthorizeTool`, not tool-result inspection. Pending rows still store connector / tool / reason; the triggering arguments are on the audit event.
- Fixture replay (`runkite sim`) is not in this tag.
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.4.0]: https://github.com/getrunkite/runkite/releases/tag/v0.4.0

## [0.3.0] — 2026-09-05

Self-host preview: FinOps, opaque adapter checkpoints, plane-side secrets/RLS/`allowed_tools`, Admin playground + Spend, docs rewrite. Preview (BUSL) — not a 1.0 production claim, and **not** a hosted control plane.

### Added
- FinOps continuum on SQL: pricebook, daily USD/token/run caps, reservation holds, routing aliases, alerts/export, cancel-on-hard-breach, Admin Spend + live overlay editor
- Universal opaque checkpoints for non-LangGraph adapters (`adapter-state`); proxy HITL/CAS still for LangGraph
- Per-graph `allowed_tools`; connector `auth.secret_ref` (env/file/Vault); Postgres RLS fail-closed
- Run manifest snapshot at dispatch; Admin Try-agent playground, registry editor, DocsLink
- Kind K0–K3 ops proofs plus a named EKS smoke/reclaim
- Docs site rewrite, Admin UI 15-screen guide, Gemini dogfood QA hub
- Admin login rate limit (TCP peer, not `X-Forwarded-For`); GitHub Actions SHA-pinned

### Fixed
- Store `ListNamespaces` suffix on every backend; Python store `batch()` fail-fast on the store loop
- Proxy checkpoint lock map capped; RunDetail SSE list capped
- Alpine runtime image digest-pinned; Docker `GIT_COMMIT` is a release build-arg

### Notes
- **Self-host only.** A managed/hosted control plane is not in this release.
- **Supported HA:** Postgres + Redis. Kubernetes/Helm is Compatible (kind + EKS smoke, not a multi-hour cloud HA soak).
- Governance + FinOps durability remain SQL-only; Mongo returns `501` / fail-closed on those routes.
- Runner Protocol stays independently versioned (Draft 0.1.0). Agent Protocol OpenAPI remains 0.1.6.
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.3.0]: https://github.com/getrunkite/runkite/releases/tag/v0.3.0

## [0.2.0] — 2026-08-10

Governance-preview cut: plane policy + Admin governance on SQL backends, announce-bar proof, packaging smokes. Preview (BUSL) — not a 1.0 production claim.

### Added
- Fail-closed connector policy (grants, sync webhook PDP, durable SQL audit)
- Connector HITL (`pending` → Admin approve → one-shot agent tool retry)
- Mandatory HITL overlays, kill/pause switches, time-bounded break-glass
- Run admission (agent-scoped authz, concurrent/daily `admission_limits`)
- Admin UI pages: grants, mandatory HITL, pending, kill, break-glass, audit
- `make smoke-governance` / CI announce-bar coverage on Postgres
- Kind Helm packaging smokes (`kind-helm-smoke` … `kind-helm-net`)
- MCP connector session tokens; Redis-shared Admin sessions; Helm pod TLS wiring
- Trust notes: [`docs/trust-governance.md`](docs/trust-governance.md)

### Fixed
- Policy decision cache key includes `principal` (no Alice→Bob allow leak when `cache_ttl_ms` > 0)

### Notes
- **Supported HA:** Postgres + Redis (Compose soak). Kubernetes/Helm remains **Compatible** (kind install/ops smokes; paid EKS deferred).
- Connector HITL approve is Admin-only; agent must retry the tool after approve (not Agent Protocol interrupt/resume).
- Mongo is not equal for durable governance (audit / grants / pending → `501` / fail-closed).
- Limitations: [`docs/limitations.md`](docs/limitations.md)

[0.2.0]: https://github.com/getrunkite/runkite/releases/tag/v0.2.0

## [0.1.1] — 2026-08-06

### Changed
- Richer PyPI / npm package READMEs and clearer root README links
- GitHub Release notes lead with download links (assets still listed by GitHub below)
- Helm default image tags use `:latest` for floating pulls

[0.1.1]: https://github.com/getrunkite/runkite/releases/tag/v0.1.1

## [0.1.0] — 2026-08-06

First public preview release of Runkite.

### Added
- Go control-plane binaries via GitHub Releases (linux/darwin, amd64/arm64)
- Container images on GHCR: `ghcr.io/getrunkite/runkite`, `runkite-runner`, `runkite-runner-ts`
- PyPI package `runkite-runner` (Python LangGraph runner)
- npm package `runkite-runner` (TypeScript / LangGraph.js runner)
- OpenAPI specs attached to the GitHub Release
- Helm chart defaults pointed at GHCR images

### Notes
- Preview quality: use the Supported profile (Postgres + Redis + auth) for anything serious.
- Honest gaps: [docs/limitations.md](./docs/limitations.md) release summary.
- Site: https://getrunkite.github.io/runkite/

[0.1.0]: https://github.com/getrunkite/runkite/releases/tag/v0.1.0
