# Bounded TypeScript loader and declaration refresh

December 16, 2026, under [#53](https://github.com/getrunkite/runkite/issues/53).
Baseline is `119e6d64b56dc11b35cc13f435b220c0c0ab8706`, the #170 merge.
Public v0.11.0 is unchanged.

## Scope and version decisions

This candidate contains the runner loader/declaration family and its directly
reproduced compiled-CLI defect, [#171](https://github.com/getrunkite/runkite/issues/171).
Keep this boundary fixed. Further findings enter the backlog unless they block
this candidate's acceptance. Remaining Admin/Go groups and major migrations
need a release-scope decision; their existence does not require another update
before a release. The [ordered tracker](maintenance-tracker.md) owns that choice.

| Component | Baseline lock | Candidate lock |
| --- | --- | --- |
| tsx | 4.23.1 | 4.23.16 |
| esbuild and its platform packages | 0.28.1 | 0.28.2 |
| @types/node | 26.1.1 | 26.6.12 |
| undici-types | 8.3.0 | 8.9.0 |

The original #53 targets, tsx 4.23.13 and Node types 26.5.0, are historical.
Current public registry metadata selects the later versions above. Use tilde
bounds for the qualified loader and declaration lines. esbuild remains within
tsx's existing ~0.28.0 range; no dependency override is introduced. Reconcile
only the two copied runner declarations in the linked AI SDK example's lock.
That example retains its own Node type pin and has separate typecheck results.

[tsx's release](https://github.com/privatenumber/tsx/releases/tag/v4.23.16)
records POSIX cache, module namespace and signal/watch maintenance.
[esbuild 0.28.2](https://github.com/evanw/esbuild/releases/tag/v0.28.2) records
TypeScript alias, module-cycle and API fixes. These are upstream changes, not
claims that Runkite reproduced every upstream bug or remediated a new CVE.
get-tsconfig is a source build dependency in tsx's repository, not an installed
runner package in either inspected closure. Do not update it independently.

The Node runtime floor stays 22.19. Node declarations 26.6.12 and undici-types
are build types, not a Node executable or runtime fetch upgrade. The compiler,
accepted LangGraph and OpenTelemetry families, runtime Undici, Go and Admin
inputs stay fixed. Upstream's [hook version gates](https://github.com/privatenumber/tsx/commit/f8992f1)
are another reason to check both Node 22.19 and 26.11, rather than infer one
loader implementation's behavior from the other.

## Compiled CLI defect and repair

The compiled LangGraph CLI did not register tsx; only AI SDK startup did.
Node's built-in type stripping could load simple annotations, while a normal
enum graph failed with ERR_UNSUPPORTED_TYPESCRIPT_SYNTAX. Fresh child processes
reproduced this on both supported Nodes with baseline and candidate dependencies.
No parent --import hook or NODE_OPTIONS supplied transformation. Source launchers
and the container's tsx entrypoint can conceal that missing registration.

Add the same public tsx/esm/api registration to the default/langgraphjs branch
before graph loading. Keep help and invalid-framework/configuration behavior
unchanged. This is the only production source change. It does not change graph
semantics, checkpoint ownership, response data or the agent's execution policy.

The permanent bare-CLI regression checks real enum transformation without a
parent loader. A second actual-filesystem regression loads an ESM graph from a
spaced/Unicode path, imports typed namespace and CommonJS helpers, and runs a
static graph plus two factory instances with distinct run configuration.
These use normal graph modules and synthetic data.

## Bounded qualification

Local checks use macOS arm64, Go 1.26.12, Node 22.19.0/26.11.0 and npm 12.2.2,
owned temporary/cache paths and allowlisted child environments.

| Boundary | Observed result |
| --- | --- |
| Real-plane/packaged strict-mTLS native runner suite | All 350 cases passed on each Node, zero skips |
| Explicit new-test typecheck, lint and format | Passed |
| Production builds | All 58 files match across Nodes; only cli.js changes from baseline |
| Linked AI SDK example | Its locked install and typecheck passed on each Node |
| Actual private tarball consumer | All 32 scalar/module-loading/CLI cases passed on each Node |
| Bare compiled and installed CLI probes | Enum graph loaded on each Node, with no parent hooks and cache enabled |
| Native SQLite/proxy matrix | Existing four cases and false after worker restart passed on each Node |
| LOW-threshold npm audit | Zero reported findings in the candidate runner |

The CLI probes establish startup/module loading and terminate their owned child
after the graph loads. They are separate from the completed graph/factory runs,
native dispatch, cancellation and restart cases. Default cache is enabled in
the bare children, while broader tests deliberately disable transform caching.
Cache race isolation, TTL expiry, watch mode, native Windows and a production
soak are not qualified here. Linux/image acceptance belongs to hosted CI.

Retain the initial new fixture's conflicting node/channel-name failure and its
correction. One audit inventory attempt overlapped temporary native fixture
creation and was invalidated by its input guard; the stable-tree rerun passed.
The full native suite preceded a test-only spawn-error cleanup guard. Final CLI
cases and the actual installed consumer passed after that guard. Production
runtime inputs remain bound to the full-suite receipts.

Exact metadata, lock deltas, source/build hashes, baseline CLI failures and final
receipts are in outputs/runkite-documentation-audit-20261215/runner-tooling in
the maintainer workspace. No package upload or provider access was performed.

Local documentation checks passed: 79 HTML pages, 4,575 local references and
60 literal Admin help targets had no broken targets. All nine checker tests,
17 site interaction cases and the 189-file heuristic Markdown inventory passed.
At this batch's qualification, release metadata matched 0.11.0. These checks do not verify external links
or a live website deployment.

## Delivery boundaries

#170 passed all 21 PR checks and merged as `119e6d64`. Its full main CI
`49788091575` and all nine companion runtime workflows passed. [#168 is closed](https://github.com/getrunkite/runkite/issues/168#issuecomment-7770338914)
for that source acceptance. These results qualify the baseline repair, not this
later loader/declaration candidate or new public artifacts.
The baseline's Pages `49794540011` passed source and deploy jobs; live-host
checks and Cloudflare promotion remain separate.

Engineering, package/runner instructions and UI handbook guidance are updated.
Admin runtime behavior is unchanged and needs no asset rebuild for this batch.
Keep PR, merged-main, actual artifacts, Pages deployment and Cloudflare promotion
as separate acceptance steps. #171's source acceptance is recorded below.
#53 remains open for explicit residual decisions; completing every historical
proposal is not a prerequisite to choosing a bounded release scope.


## Merged-source acceptance

PR #172 passed all 22 checks and merged as f19707d7d63b5791bcfdf34004213e188f14b586.
Full [main CI 49804241646](https://github.com/getrunkite/runkite/actions/runs/49804241646)
and all observed companion source workflows passed. [#171 closed](https://github.com/getrunkite/runkite/issues/171#issuecomment-7772624272)
with bounded source acceptance. The separate
[v0.11.1 candidate](release-candidate-v0111.md) freezes further dependency scope
and records private package/image qualification. Public v0.11.0 is unchanged.
