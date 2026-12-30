# Ordered maintenance tracker

Updated December 30, 2026 (India). Run one pipeline at a time. Keep each
release tied to its tested commit and verify the public files before changing
the website or project generator.

## v0.12.2 tracing and Gemini dependencies

The [dependency update](https://github.com/getrunkite/runkite/commit/b241dd2c75ad26a62704b0e904266a016c112b64)
addressed fourteen Dependabot alerts in the Go exporters and the Gemini
example lockfile. The [publication record](release-verification-v0122.md)
identifies the rebuilt artifacts. Installed replicas still require an upgrade.

## December 30 maintenance

The [v0.12.1 publication record](release-verification-v0121.md) covers
the release artifacts. During the December maintenance checks, the published
baseline was [v0.12.0](release-verification-v0120.md).
The checks below used local source `8569338bd083b0ffa66c16d692be39d01811b993`
on top of `fad725dc`. Publication, the final candidate build and CI on the
combined commit each have their own verification step.

### Dependency qualification under [#53](https://github.com/getrunkite/runkite/issues/53)

The December 17 list below records the v0.11.1 freeze. For the new batch,
compare the proposed versions with the linked upstream notes in the original
PRs. The following decisions cover the named targets only.

| Group | Decision and consuming checks |
| --- | --- |
| Go | [#178](https://github.com/getrunkite/runkite/pull/178) brought keyfunc to 3.9.2. This batch uses Prometheus 1.24.1 ([#8](https://github.com/getrunkite/runkite/pull/8)), SQLite 1.57.0 with its matching libc 1.74.4 ([#19](https://github.com/getrunkite/runkite/pull/19)) and the MongoDB driver 2.10.0 ([#58](https://github.com/getrunkite/runkite/pull/58)). Preserve existing SQLite connection options. Check metrics, state, API and MongoDB transactions on a disposable replica set. |
| Admin | [#191](https://github.com/getrunkite/runkite/pull/191) covered scroll area, select, slot and icons. This batch covers the React Vite plugin 6.0.5, oxlint 1.81.0, Radix avatar 1.3.1, label 2.1.17 and popover 1.3.1. The earlier proposals are [#17](https://github.com/getrunkite/runkite/pull/17), [#21](https://github.com/getrunkite/runkite/pull/21), [#60](https://github.com/getrunkite/runkite/pull/60), [#61](https://github.com/getrunkite/runkite/pull/61) and [#63](https://github.com/getrunkite/runkite/pull/63). Keep npm 10.9.2 and rebuild the embedded bundle. |
| Runner | [#59](https://github.com/getrunkite/runkite/pull/59) updates gRPC retries and cancellation in 1.14.7. Align the managed example's linked lock entry. [#183](https://github.com/getrunkite/runkite/pull/183) and [#186](https://github.com/getrunkite/runkite/pull/186) supply the LangGraph.js and managed AI SDK updates. See [resume and rollback behavior](../runners.md#typescript-interrupt-compatibility). |
| Workflow clients | [#179](https://github.com/getrunkite/runkite/pull/179) and [#181](https://github.com/getrunkite/runkite/pull/181) update setup-python and setup-go to 7.1.0. Retain the [reviewed Pages clients](action-runtime-refresh-dec2026.md) and immutable workflow references. |

On macOS arm64, Go 1.27.2 passed module verification, tidy comparison, vet and
build. With the macOS 26.5 SDK, `go test -race -count=1 -p 2 -timeout=12m -v
./internal/state/mongo ./internal/state/sqlite ./internal/metrics ./internal/adminui
./internal/api` passed 765 top-level tests and skipped 18 optional cases.
MongoDB 7.0.45 ran as a disposable single-member replica set. The Admin embed
package has no Go tests. The default 27.0 SDK failed to link on this host.

On Node 22.19.0 and 26.11.0, each run passed 324 Admin, 355 runner and 116
managed chat tests. The runner checks included the local plane, seed and
packaged mTLS profile. The Admin builds matched. Lint and build emitted
warnings. npm audit reported zero findings for those three lockfiles at
test time. These results cover the selected dependencies and test profiles.

Keep major migrations separate. Admin TypeScript 7, Table 9 and Node 26 types
need UI and build compatibility checks. Keep the JavaScript OpenTelemetry API
and SDK changes together until exporter compatibility is tested. Checkout,
setup-node, Docker build/login and nested Pages actions need immutable pins
and tests of the consuming workflows. Keep [#53](https://github.com/getrunkite/runkite/issues/53)
open through combined CI and the remaining compatibility decisions.

The weekly [Dependabot configuration](../../.github/dependabot.yml) covers
Actions, Go, Admin and the TypeScript runner. On December 30 GitHub reported
Dependabot alerts and automatic security updates disabled. No repository
setting changed in this batch.

### Maintainer evidence for [#52](https://github.com/getrunkite/runkite/issues/52)

Use the [reviewer handoff](../security-assessment.md) for scope, case IDs and
evidence fields. The fixture now respects the selected temporary directory
and Python interpreter. Its 31 cases passed. The entrypoint and preview
contracts passed 3 and 7 tests respectively. The clean revision above passed
`scripts/test-identity-security.sh --live` with Python 3.12.15, Node 26.11.0,
Go 1.27.2, dedicated PostgreSQL 16.15 with pgvector and Redis 7.4.12 on
loopback. A previous run on plain PostgreSQL 17 lacked the vector extension
and failed three API cases. Use the [CI image](../../.github/workflows/ci.yml)
when exercising these cases. The entrypoint skipped two optional TypeScript
tests. The separate binary-backed runs above covered both.

The next step is a reviewer independent of the implementation. Agree on a
private channel, share the exact build and redacted evidence, then record
their findings, fixes and retests. Production-duration soak, live customer
providers, Linux race testing and external runtime qualification are outside
this local run. Keep #52 open pending independent delivery.

## v0.12.0

The [five-priority qualification record](release-candidate-v0120.md) covers
the setup builder, operator timeline and three Playground evaluations.
The [runtime decision](distroless-control-plane.md) explains the Alpine arm64
failure and the replacement probe. The [publication record](release-verification-v0120.md)
tracks the release artifacts and evidence boundaries. Earlier maintenance
ideas are outside this release.

Deployment follows publication. Check Pages first, then the Cloudflare
preview. After promotion, compare the live downloads and generated projects
on both hosts using the [delivery procedure](../site-hosting.md). Keep the
previous deployment available for rollback.

## December 17 checkpoint for v0.11.1

Runtime scope is frozen. PR #174 merged as
`d65d7a39da87a72a323bff485c5cd6478868d5ed` after all 13 PR checks passed;
its main CI `49861686110` and Review HA `49861685984` passed separately.
The genuine [v0.11.1 publication](release-verification-v0111.md) now has
actual public archive, package, installed-consumer, provenance and image evidence.
The runner's replacement npm publisher is Valid after its real OIDC upload.
Original Release `49868028948` retains its final runner lookup failure;
successful recovery `49873041900` verified already-matching npm versions and
original retained PyPI files without a new upload.

The final preview version `45242150-6bdd-494a-a460-2f2e1fe15784` passed
197 HTTP checks with all twelve complete archives and actual personal Chrome
save/hash verification. The remaining order at this checkpoint is:

1. Retain the completed three-version preview and its exact Worker version.
2. Repair the critical Admin Vite audit found on #175 main CI. The maintainer
   approved one direct fast-forward main push for this focused patch, followed
   by fresh main CI/Review HA and actual independent Pages deployment/downloads.
3. Promote the exact qualified Cloudflare version, then verify apex and `www`
   delivery and actual browser file saves. No DNS change is needed.
4. Attach live-site acceptance and close #48. #153 is already closed with
   [actual OIDC/public-artifact evidence](https://github.com/getrunkite/runkite/issues/153#issuecomment-7783080827).

The [Vite repair record](release-verification-v0111.md#later-source-gate-admin-build-dependency)
is a narrow exception required by the critical main audit failure. Do not
start another dependency batch during this rollout. Admin plugin-react,
Admin oxlint, Go keyfunc, Prometheus client and SQLite remain deferred under
#53 with the separately scoped major migrations. #52 still requires an actual
independent assessment. Maintainer tests, publication and this documentation
pass do not replace that assessment, customer-provider access or production soak.

## Completed delivery

- **v0.11.0 runtime and Cloudflare publication:** complete within the recorded
  artifact and deployment scopes. [PR #152](https://github.com/getrunkite/runkite/pull/152)
  and its post-merge checks passed. The [publication record](release-verification-v0110.md)
  separates actual archives, packages, installed consumers and images from the
  [website deployment](../../deployment/README.md). The older failed Release
  run remains historical evidence. It does not replace the successful recovery
  and actual-public-artifact checks.
- **README and onboarding:** [PR #154](https://github.com/getrunkite/runkite/pull/154)
  merged after all 13 PR checks passed. Its public-tag echo, streaming, wait,
  corrected curl and native approval/resume examples passed the documented
  local checks. Its separate post-merge
  [CI](https://github.com/getrunkite/runkite/actions/runs/49540368952) and
  [Review HA](https://github.com/getrunkite/runkite/actions/runs/49540368982)
  also passed on merge source `dfd5bd62`.
  No runtime release or Cloudflare upload is required for those Markdown changes.
- **CPH-01 through CPH-08:** merged and shipped within v0.11.0's bounded
  contracts. The [hardening plan](control-plane-hardening-plan.md),
  [installed-consumer milestone](control-plane-milestone-qualification.md) and
  [browser-save qualification](browser-evidence-save-qualification.md) retain
  individual evidence and limitations.
- **Installable governance helpers, #45:** acceptance reviewed and the
  [issue closed](https://github.com/getrunkite/runkite/issues/45#issuecomment-7735109419).
  Both public helpers and their installed behavior were verified outside the
  checkout. Decision-only helpers do not take ownership of application execution.
- **Independent GitHub Pages, #155:** [PR #157](https://github.com/getrunkite/runkite/pull/157)
  merged as `1d965266` after all 13 PR checks passed. Main
  [CI](https://github.com/getrunkite/runkite/actions/runs/49583438136) and
  [Review HA](https://github.com/getrunkite/runkite/actions/runs/49583438197)
  passed. [Pages attempt 2](https://github.com/getrunkite/runkite/actions/runs/49590429950/attempts/2)
  deployed with the actual custom-domain binding empty. The independent
  [project website](https://getrunkite.github.io/runkite/), Cloudflare preview,
  apex and `www` each passed 186 HTTP checks with eight complete archives;
  bounded desktop/mobile, navigation and actual browser file-save checks also
  passed. [Completion evidence](https://github.com/getrunkite/runkite/issues/155#issuecomment-7742811479)
  and the [deployment record](../../deployment/README.md) retain exact source
  and version IDs. #155 is closed. Attempt 1's metadata failure remains recorded
  under the distinct reliability follow-up #158.
- **Documentation audit and Pages readiness, #158:**
  [PR #159](https://github.com/getrunkite/runkite/pull/159) merged as `e1a3f394`
  after all 13 PR checks passed. Main
  [CI](https://github.com/getrunkite/runkite/actions/runs/49613242942),
  [Review HA](https://github.com/getrunkite/runkite/actions/runs/49613242759) and
  actual [Pages source/deploy](https://github.com/getrunkite/runkite/actions/runs/49619043619)
  passed. Pages, the Cloudflare preview, apex and `www` each passed 186 HTTP
  checks with all eight complete archives. Actual personal Chrome downloads
  from preview, Pages and production matched the released size and SHA256.
  Cloudflare version `60240ca7-d688-4da8-ab96-0d25128008f9` is at 100%, deployment
  `c5ede983-00ff-4c2e-beed-7341f28a246e`. The
  [completion comment](https://github.com/getrunkite/runkite/issues/158#issuecomment-7746233711)
  retains the scope and limitations; #158 is closed. The
  [audit record](documentation-audit-dec2026.md) maps the source review.

## Work order

1. **Dependency maintenance, [#53](https://github.com/getrunkite/runkite/issues/53).**
   The [first focused batch](action-runtime-refresh-dec2026.md) updates three
   top-level Actions to reviewed Node24 revisions while preserving existing
   artifact, permission and Helm contracts. [PR #160](https://github.com/getrunkite/runkite/pull/160)
   merged as `0953d02e` after 25 checks passed and the manual-only combined HA
   job skipped as expected. Three real uploaded archives passed SHA256, ZIP
   integrity and structured receipt checks; one actual `gh run download`
   extraction matched the retained bytes. Main CI, Review HA and all observed
   source workflows passed. The updated configure-Pages Action ran in actual
   [Pages deployment 49628347150](https://github.com/getrunkite/runkite/actions/runs/49628347150),
   followed by all 186 public HTTP checks with eight complete archives. A fresh
   read found superseded bot PRs #101, #103 and #104 closed. This is not every
   Action or any application dependency being updated.
   The next [Go telemetry/transport batch](go-telemetry-refresh-dec2026.md)
   resolves the coordinated five-module family with patched gRPC v1.84.1.
   Local wire, race, API/cmd, checksum and vulnerability checks passed within
   their recorded source boundaries. [PR #161](https://github.com/getrunkite/runkite/pull/161)
   merged as `7289ab31` after all 21 checks passed, including its own full suite,
   races, wire and packaged strict-mTLS checks. Separate main CI, Review HA,
   policy/identity races, OTLP wire and all 14 observed source workflows passed,
   including actual Pages source/deploy run 49636856159. Earlier Action checks
   do not qualify these runtime changes. The later #134 target was newer OTLP
   proto 1.12.0, not a superseded 1.11.1 proposal. Its mistaken closure was
   corrected with an explicit reopening; the later acceptance is recorded below.
   The following [TypeScript family](typescript-telemetry-refresh-dec2026.md)
   retains SDK 2/API 1.9 compatibility and patched protobufjs
   7.6.6. Both supported Node versions passed 307 local tests, with two explicit
   integration skips each, plus an actual installed-tarball gRPC wire case.
   Its LOW-threshold audit reports zero findings. [PR #162](https://github.com/getrunkite/runkite/pull/162)
   passed all 22 checks and merged as `21fd2d72`, including its hosted full suite
   and installed real-plane/strict-mTLS gates. Main CI, Review HA, OTLP wire and
   all nine observed source runs passed, including actual Pages source/deploy
   `49713157504`. A fresh read found superseded #102 closed.

   The [Admin candidate](admin-dependency-refresh-dec2026.md) updates paired
   React/DOM/types, Tailwind with its compiler family, Separator and Sonner,
   corrects the Node 22.12 floor and dated README language, and rebuilds the
   Go-embedded bundle. Each Node version passed 283 tests and a production build;
   Node 22 lint and the LOW-threshold audit passed with zero findings. Actual loopback Go serving and bounded desktop/mobile
   browser checks passed within the note's limits. [PR #164](https://github.com/getrunkite/runkite/pull/164)
   passed all 19 checks and merged as `0380a12e`. Separate main CI `49719007874`,
   Review HA and all 14 observed source runs passed, including actual Pages
   source/deploy `49723024679`. A fresh read found #105, #108, #135 and #136 closed;
   no closure actor is attributed here.

   The focused [Search repair, #163](admin-search-focus.md) is locally qualified:
   nine new lifecycle cases, 292 native tests on each Node version, both builds,
   Node 22 lint and actual Go-served desktop/mobile focus checks passed.
   [PR #165](https://github.com/getrunkite/runkite/pull/165) passed all 19 checks
   and merged as `b8b46034`. Its original main qualification was incomplete: the unchanged
   ordinary promptfoo identity fixture failed in run `49725972407`. The original
   focus gap had unchanged baseline wiring; a dependency regression is not proved.
   The repaired main gate and [#163 completion](https://github.com/getrunkite/runkite/issues/163#issuecomment-7762044073)
   are recorded below.

   The [formatter/provider-fixture follow-up](formatter-refresh-dec2026.md)
   pins Prettier 3.10.3, reconciles linked runner metadata and repairs that
   reproduced ordinary-fixture budget. Normal formatting, all 61 source bytes,
   58 compiled files, both runner suites and linked example checks have bounded
   passing evidence. Full supplemental debug-check fails on the same BigInt
   input in both old and new formatters; retain that limit. The ordinary provider
   happy path and three dedicated deadline cases passed under injected sync
   latency, with production deadlines unchanged. [PR #166](https://github.com/getrunkite/runkite/pull/166)
   passed all 23 checks and merged as `380477e0`. Its separate main promptfoo
   run `49733278131` passed and both actual receipts were validated. Full main
   CI `49733278124`, Review HA, wire, audit, milestone and managed AG-UI passed.
   #163 is closed with its source/browser evidence and release limits retained.
   Earlier Pages `49733637707` skipped deployment after its source guard passed.
   Later `49738741873` passed source and actual deploy jobs; live HTTP/browser
   requalification and the Cloudflare support companion remain separate.

   The [OTLP 1.12 follow-up](otlp-proto-112-qualification.md) qualified existing
   [#134](https://github.com/getrunkite/runkite/pull/134):
   proto 1.12.0, gateway 2.34.0, gRPC 1.85.1 and the required genproto pair.
   Local graph, checksum/tidy, actual default-gRPC/HTTP export, auth/bridge
   races, API/cmd, full Go build and dated vulnerability checks passed.
   Final head `378c4f20` passed all 21 checks and merged normally as `025da688`.
   Separate full main CI `49744757387`, Review HA `49744757423` and eight other
   observed runtime qualification runs passed. Runtime publication remains a
   separate gate.
   Exporter setup is unchanged; the public engineering page links the note
   without rebuilding Admin assets.
   Refresh every proposal's actual current diff before closing or merging it.
   The original bot inventories are historical. Formatter #107 and OTLP #134
   are closed, but that does not complete the original #53 backlog. The
   [next-release plan](next-release-readiness-dec2026.md#residual-dependency-decisions-under-53)
   now lists the remaining runner/tooling/Go patch and minor targets explicitly.
   That documentation follow-up, [PR #167](https://github.com/getrunkite/runkite/pull/167),
   passed all 13 checks and merged as `e392ac01`. Separate main CI `49752855965`
   and Review HA `49752855768` passed. Pages `49753236933` skipped deployment;
   later `49758455369` passed both source and actual deploy jobs. Live HTTP/browser
   acceptance and the Cloudflare companion remain separate.

   The [LangGraph/checkpoint family](langgraph-checkpoint-refresh-dec2026.md)
   selects core 1.3.7, graph 1.4.21, checkpoint 1.1.6, Postgres saver
   1.0.6 and SDK 1.12.10. Later primary advisories supersede the old backlog's
   graph/checkpoint targets. Both Node versions passed all 321 current-source
   native runner cases, actual installed-tarball continuation/wire tests, the
   four-case SQLite matrix and a disposable PostgreSQL 17.12 saver round-trip.
   Tilde bounds and the echo graph's own installation preserve the qualified
   storage family. [PR #169](https://github.com/getrunkite/runkite/pull/169)
   passed all 22 checks with no unresolved review threads and merged normally
   through the personal account as `68c46f37`. Separate main Review HA
   `49768081484`, audit, milestone, wire and AG-UI runs passed. Full main CI
   `49768081543` also passed. Pages `49774207799` passed source and actual deploy;
   live-host and Cloudflare acceptance remain separate. New runtime artifacts
   retain their own gate. The baseline and dependency candidate fail scalar-false resume,
   recorded separately in [#168](https://github.com/getrunkite/runkite/issues/168).
   This dependency update does not repair that pre-existing limitation.

   The next [#168 repair](langgraph-scalar-resume.md) preserves falsy responses
   through actual saved interrupt IDs, corrects the input.respond envelope and
   makes the stock example branch on its decision. Both Nodes pass 27 actual
   graph cases, installed-tarball checks, the native SQLite/proxy matrix with
   a new false-after-worker-restart case, and direct Postgres true/false resume.
   The full API suite and HTTP/WebSocket queued-envelope checks pass. Engineering,
   API and Try Agent handbook guidance retain graph-owned decision semantics.
   [PR #170](https://github.com/getrunkite/runkite/pull/170) passed all 21 checks
   with no unresolved threads and merged as `119e6d64`. Full main CI `49788091575`
   and all nine companion runtime workflows passed on that source. The
   [acceptance comment](https://github.com/getrunkite/runkite/issues/168#issuecomment-7770338914)
   records the source and consuming checks; #168 is closed. Pages `49788510115`
   passed its source guard and skipped deployment. Later `49794540011` passed
   source and actual deploy jobs; live-host checks, Cloudflare and new artifacts
   remain separate.

   The bounded [runner tooling candidate](runner-tooling-refresh-dec2026.md)
   selects tsx 4.23.16/esbuild 0.28.2 and Node declarations 26.6.12, retaining
   Node 22.19 and the accepted graph/telemetry families. It also registers the
   loader in the compiled LangGraph command for the independently reproduced
   [#171](https://github.com/getrunkite/runkite/issues/171) gap. Local native,
   installed-package, module/factory, CLI and restart checks pass on both Nodes.
   PR #172 passed all 22 checks and merged as `f19707d7`. Full main CI
   `49804241646` and companion workflows passed; #171 is closed. Scope is frozen for v0.11.1;
   defer the five residual Admin/Go groups and the major migrations below.
   Keep #53 open as the deferred dependency backlog.
   The [v0.11.1 qualification PR #173](https://github.com/getrunkite/runkite/pull/173)
   passed all 25 checks and merged as `3971406c`. Separate main CI
   `49842679135` and all eight companion runtime workflows passed. Later Pages
   `49850952449` passed source and actual deploy. The actual private archive's desktop and
   responsive Chrome checks and a newly saved 2,837-byte evidence file passed
   with exact-response byte verification. The
   [candidate checkpoint](release-candidate-v0111.md#browser-and-publisher-checkpoint)
   preserves source identities, publisher blockers and publication/host limits.
   Foundation Actions/Pages internals, SDK 3/API 1.10, Helm 4, Admin TypeScript 7,
   npm 12, TanStack Table 9 and Admin Node 26 types are separate compatibility scopes.
   Retain security gates, immutable Action pins and independent npm version domains.
2. **Independent assessment, [#52](https://github.com/getrunkite/runkite/issues/52).**
   The [reviewer handoff](../security-assessment.md) now targets immutable
   v0.12.0 and includes the CPH boundaries, reproducible cases, evidence format
   and actual untested areas. Obtain an actual independent reviewer and their
   findings. Existing maintainer tests and this documentation audit do not
   satisfy external assessment, real customer-provider access or production soak.
3. **Runner npm publication acceptance, [#153](https://github.com/getrunkite/runkite/issues/153)
   and [#48](https://github.com/getrunkite/runkite/issues/48).**
   The expired connection was replaced with the explicitly reviewed equivalent
   binding immediately before the genuine v0.11.1 release. Original-run logs
   show initially absent packages, successful runner and governance OIDC steps
   and skipped fallbacks. Actual public bytes, cryptographic provenance and
   installed contracts passed. Fresh personal Settings shows runner Valid.
   [Publication evidence](release-verification-v0111.md) preserves the original
   final lookup failure and successful already-matching recovery separately.
   Close these issues after the linked documentation and both-host rollout
   acceptance, without a throwaway version or any change to older bytes.

Urgent confirmed defects or advisories can change the order. Record the reason
and affected scope before starting another change pipeline.

The Search support-page change also needs a qualified Cloudflare companion
publication after its main gates pass. Pages follows its own current-main
guard. Record each actual deployment separately; a source merge does not prove
both hosts serve the new text. Installed Admin changes still require a newly
qualified runtime release.

## Older issue acceptance ledger

- [#46 usage settlement](https://github.com/getrunkite/runkite/issues/46):
  [closed after acceptance review](https://github.com/getrunkite/runkite/issues/46#issuecomment-7735226210).
  Validation, replay, cancellation, SQL settlement and truthful UI/support
  presentation have implementation and bounded fixture evidence. Do not claim
  provider-verified billing or hard budget enforcement.
- [#47 combined isolated HA/TLS](https://github.com/getrunkite/runkite/issues/47):
  later hosted evidence exists, including
  [run 44278453492](https://github.com/getrunkite/runkite/actions/runs/44278453492)
  on clean source `7a7ae079`. Retained archive/member integrity and source
  binding were reviewed. The [dated reconciliation](identity-and-distribution-plan.md#december-15-acceptance-reconciliation)
  corrects stale pending pointers. [PR #156](https://github.com/getrunkite/runkite/pull/156)
  merged as `d159e2a1` and its separate main CI/Review HA passed. #47 is closed,
  scoped to the recorded November 18 composition.
  A bounded historical pass does not qualify later code, production or a
  long-duration soak.
- [#48 immutable npm recovery](https://github.com/getrunkite/runkite/issues/48):
  implementation, genuine runner/governance OIDC upload, skipped fallback,
  public bytes/provenance and installed contracts have v0.11.1 evidence.
  Final closure is paired with #153 and the public-site acceptance above.
- [#49 workload identity](https://github.com/getrunkite/runkite/issues/49#issuecomment-7735349653):
  closed with certificate/URI/key/expiry ownership, same-fleet rejection,
  reclaim and deployment/rotation evidence. The public v0.11.0 installed npm
  runner also passed four direct-mTLS cases against the public plane, including
  peer rejection and two durable turns. Historical Python HA retains its own
  exact-source scope; production PKI rotation is not established.
- [#50 delegated authority](https://github.com/getrunkite/runkite/issues/50#issuecomment-7735351401):
  closed with operator target/actor constraints, trusted subject binding,
  narrowing/validation and secret-safe test evidence. Issuer actor assertions
  do not establish actor key use or a production external IdP deployment.
- [#51 external audit correlation](https://github.com/getrunkite/runkite/issues/51#issuecomment-7735353237):
  closed with bounded server-owned correlation, tenant-scoped transactional
  export, retry/reclaim tests and the external join recipe. Renewal IDs remain
  credential metadata; final action exports retain known issuance IDs. Dispatch
  is not business success, and a recipe is not a direct vendor/SIEM adapter.

The reviewed identity/delegation/correlation runtime paths are byte-unchanged
from qualified source `0566e2aa` through published `836f9b51` and README main
`dfd5bd62`. The [qualified full suite](https://github.com/getrunkite/runkite/actions/runs/49354181265/job/151883369566)
contains explicit negative-case passes. This evidence review performed no new
live-provider, Vault-service or production deployment check.

## External follow-ups

These are separate from the implementation queue. Their external acceptance
cannot be completed by merging a Runkite PR.

- **Upstream integrations:** the Semantic Router
  [walkthrough PR #5883](https://github.com/vllm-project/semantic-router/pull/5883)
  is merged. Langfuse [PR #4690](https://github.com/langfuse/langfuse-docs/pull/4690)
  and its [scope issue #4693](https://github.com/langfuse/langfuse-docs/issues/4693),
  promptfoo [PR #12793](https://github.com/promptfoo/promptfoo/pull/12793) and
  Langflow [PR #16777](https://github.com/langflow-ai/langflow/pull/16777) remain
  open in the December 15 read. Recheck current reviews/checks and fix actionable
  findings in their own contribution processes. promptfoo's reported checks
  pass or skip; maintainer review is still required. Langfuse's CLA and AI gate
  pass, while the Vercel preview requires upstream team authorization. Langflow
  retains an interrupted image attempt alongside its successful retry; its
  prior [maintainer request](https://github.com/langflow-ai/langflow/pull/16777#issuecomment-7381870227)
  also separates the zero-job labeling startup failure from successful main CI.
  Neither review approval nor that upstream workflow repair is established here.
  Vercel [proposal #25793](https://github.com/vercel/ai/issues/25793) remains open,
  with a bot classification and no maintainer scope response observed today.
- **AAIF:** [proposal #69](https://github.com/aaif/project-proposals/issues/69)
  remains open. Only the maintainer's November 19 and December 2 follow-ups were
  present in the December 15 comment read. Keep the application active; no
  acceptance or review-time guarantee is established.
- **CNCF:** [preparation](../foundation/README.md) is merged, not submitted.
  The December 3 readiness record calculates the six-month age date as January
  27, 2027. Recheck the actual form, dependency/IP questions and foundation choice
  before submission. Do not accept competing asset-transfer commitments.
- **GitHub Support #5106788:** public access has returned and Actions execute.
  Formal clearance, appeal routing and the reason for the restriction remain
  unverified in the release record. Keep the appeal separate from publication.
- **Outreach:** keep the existing personal-account preference and LinkedIn
  restriction to DMs. A future outreach round starts by checking replies and
  existing messages, then verifying incident claims before tailored posts or
  DMs. Do not claim Runkite would certainly have prevented an incident. This
  tracker does not establish a schedule or authorize a new posting batch.

## Update and closure rule

For each change, record the issue/PR, source revision, observed tests and actual
deployment/publication when applicable. Update engineering rationale, support
docs and UI wording where the behavior affects them. Do not add release plumbing
to product UI merely to make a documentation change visible.

Close a GitHub issue with a completion comment linking its acceptance evidence,
then verify its state and update this ledger. Partial implementation, a saved
credential, a green unrelated check or a promise of future validation is not
completion. Keep externally blocked acceptance open with a concrete next action.
