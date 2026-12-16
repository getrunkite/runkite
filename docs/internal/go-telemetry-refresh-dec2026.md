# Go telemetry and transport dependency refresh

December 16, 2026. Local preparation for
[dependency maintenance #53](https://github.com/getrunkite/runkite/issues/53).
The five-module candidate resolved and passed the bounded local checks below.
The original preparation snapshot precedes the PR/main acceptance recorded
below. Runtime release acceptance remains separate.
The [maintenance tracker](maintenance-tracker.md) owns sequencing and closure.

## Candidate and dependency relationship

The exported [PR #134](https://github.com/getrunkite/runkite/pull/134), head
`47a8c966a93433f9a58a1003244981d157cceaf4` on base `e15f604a`, proposes five
module changes despite its OTLP-only title. Preparation starts from the later
`71ed083` source baseline, whose relevant existing module versions still match
the old sides of that proposal.

| Module | Existing | Candidate |
| --- | --- | --- |
| `go.opentelemetry.io/proto/otlp` | `v1.11.0` | `v1.11.1` |
| `go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc` | `v0.70.0` | `v0.71.0` |
| `go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp` | `v0.70.0` | `v0.71.0` |
| `google.golang.org/grpc` | `v1.83.2` | `v1.84.1` |
| `github.com/grpc-ecosystem/grpc-gateway/v2` | `v2.30.0` | `v2.31.0` |

The [OTLP module manifest](https://raw.githubusercontent.com/open-telemetry/opentelemetry-proto-go/v1.11.1/otlp/go.mod)
requires gateway `v2.31.0` and gRPC `v1.84.0`. The
[gateway manifest](https://raw.githubusercontent.com/grpc-ecosystem/grpc-gateway/v2.31.0/go.mod)
requires both instrumentation modules at `v0.71.0`. Treat these as one graph.
Actual candidate resolution retained OTel core, SDK and exporters at `v1.47.0`,
protobuf at `v1.36.12`, and the newer existing `x/*` and genproto selections.
Existing exporter manifests still require the earlier OTLP/gRPC versions.
The consuming tests below establish bounded local compatibility; matching
module names alone would not provide that evidence.

OTLP and gateway require Go `1.26.0`. Both instrumentation modules and gRPC
require Go `1.25.0`. The baseline `go 1.26.12` already satisfies those floors.
This set does not require a new toolchain or module-major migration based on
the inspected manifests. Sources:
[otelgrpc manifest](https://raw.githubusercontent.com/open-telemetry/opentelemetry-go-contrib/instrumentation/google.golang.org/grpc/otelgrpc/v0.71.0/instrumentation/google.golang.org/grpc/otelgrpc/go.mod),
[otelhttp manifest](https://raw.githubusercontent.com/open-telemetry/opentelemetry-go-contrib/instrumentation/net/http/otelhttp/v0.71.0/instrumentation/net/http/otelhttp/go.mod),
[gRPC manifest](https://raw.githubusercontent.com/grpc/grpc-go/v1.84.1/go.mod).

## Why use gRPC v1.84.1

The old proposal selects `v1.84.0`.
[gRPC v1.84.1 release notes](https://github.com/grpc/grpc-go/releases/tag/v1.84.1)
record a December 9 security fix for retained stream contexts and deadline
timers after `InTapHandle` rejects an RPC. Direct `InTapHandle` configuration
was not observed in the inspected Runkite `internal/` and `cmd/` source.
That inspection does not establish exploitability or prove its absence across
custom deployments. Choose the verified patched candidate rather than carrying
the older patch level forward.

[gRPC v1.84.0 notes](https://github.com/grpc/grpc-go/releases/tag/v1.84.0)
also change unary dispatch to wait for client half-close, validate outgoing
credential/resolver metadata, distinguish truncated transport reads, and fix
cancellation-related channel idleness. These touch the runner transport even
though the dependency update changes no Runkite RPC contract.
[Contrib v0.71.0 notes](https://github.com/open-telemetry/opentelemetry-go-contrib/releases/tag/v1.46.0)
add failed-RPC error attributes to duration metrics.
[Gateway v2.31.0 notes](https://github.com/grpc-ecosystem/grpc-gateway/releases/tag/v2.31.0)
include stricter header/number parsing and a Go floor increase. No direct
gateway registration was observed in the inspected product packages.
[OTLP v1.11.1 notes](https://github.com/open-telemetry/opentelemetry-proto/releases/tag/v1.11.1)
cover protocol documentation and generated OpenAPI enum corrections.

## Regression at the consuming boundary

`internal/tracing/grpc_wire_test.go` adds an actual disposable OTLP gRPC
collector on literal `127.0.0.1` and an isolated emitter subprocess. The child
uses production `Init`, `Tracer`, batching, propagation and shutdown. Neither
protocol variable is set, so a successful decoded gRPC request checks the
production default instead of forcing the selection under test.

The child receives an explicit environment without inherited OTEL settings,
proxy configuration, credentials or resource data. Its generic endpoint is the
owned listener, and its helper refuses a non-loopback endpoint. The receiver
limits message size and records the actual RPC deadline. The parent bounds the
whole emitter/read to 15 seconds; shutdown has a fresh five-second context.
The configured batch schedule is 60 seconds, so this bounded test requires an
explicit flush during shutdown rather than waiting for the periodic schedule.

Assertions cover one decoded export, synthetic header, bounded RPC deadline,
service-name precedence, resource metadata, instrumentation scope, a completed
span, W3C parent/tracestate and the exact synthetic run metadata. The subprocess
keeps its global provider out of existing no-op tracing tests. The fixture uses
plain loopback transport. It does not qualify TLS, remote authentication,
backend ingestion/persistence, provider access or production performance.

## Local qualification and source identity

Retained local receipts are under
`outputs/runkite-documentation-audit-20261215/go-qualification/` in the
maintainer workspace. These are local command results, separate from hosted
workflow evidence. All commands below used Go `1.26.12` on macOS arm64 and an
allowlisted environment without ambient database, provider, Git credential or
OTEL settings. Completion times are December 15 UTC, December 16 in India.

| Receipt | Command or recorded scope | Result and completion (UTC) |
| --- | --- | --- |
| `baseline-wire.json` | `go test ./internal/tracing -count=1 -timeout=120s` with the earlier dependency family | Passed, 18:42:08 |
| `resolve.json` | Resolve the exact five candidate versions in the table above | Passed, 18:42:50 |
| `candidate-tests.json` | `go test ./internal/tracing ./internal/bridge ./internal/auth -count=1 -timeout=240s` | Passed before tidy, 18:44:57 |
| `vuln.json` | Vulnerability scan, recorded arguments `./...` | Exit 0 and `No vulnerabilities found.` before tidy, 18:49:44 |
| `tidy-write.json` | `go mod tidy` | Passed, 18:50:04 |
| `candidate-graph.json` | `go list -m all` | Passed after tidy, 18:50:12 |
| `verify.json` | `go mod verify` | Passed after tidy, 18:50:14 |
| `race.json` | `go test -race ./internal/tracing ./internal/bridge ./internal/auth -count=1 -timeout=240s` with CGO enabled | Passed after tidy, 18:50:35 |
| `api-cmd.json` | `go test ./internal/api ./cmd -count=1 -timeout=240s` | Passed after tidy, 18:50:48 |
| Final `tidy.json` | `go mod tidy -diff` | Passed with no remaining diff, 18:50:49 |

The baseline receipt covers tracing only, not baseline bridge/auth tests. The
candidate suites cover the new default-gRPC wire regression, existing HTTP
protobuf tracing, gRPC server spans, auth and bridge lifecycle/identity cases.
The API/cmd run separately exercises its available local tests in the same
isolated environment. Optional backend/provider cases retain their normal
opt-in boundaries. No actual remote provider or production qualification is
inferred from a package-suite pass or the vulnerability scan's dated result.
The retained scanner is `govulncheck v1.11.0`; a later version read in the same
isolated environment reports Go `1.26.12`, database `https://vuln.go.dev` and
database update `2026-12-11 21:51:05 UTC`. That identifies the dated scanner
boundary, not the absence of undisclosed or later vulnerabilities.

An initial `go mod tidy -diff` exited 1 at 18:48:44 because ten obsolete
`go.sum` lines remained, consisting of the old module and `go.mod` checksums
for this five-module family. The subsequent tidy removed those ten lines and
left `go.mod`, the new regression and production tracing source unchanged.
The earlier candidate-tests and vulnerability receipts therefore bind the
pre-tidy sum file. The graph, verification, race, API/cmd and final tidy
receipts bind the cleaned file. Do not describe every receipt as running on
identical bytes. The earlier `graph.json` is a baseline graph, distinct from
the actual candidate graph.

The candidate source head is `71ed08368673b8a8faab53ab3dc689614167ab1c` plus
the recorded uncommitted changes. After those local checks, the branch was
fast-forwarded to Action merge `0953d02e`; its full Git tree was confirmed
identical to `71ed083` (`f19b109d34dc2a16855cdf36134265bd86ec3c58`). No Go input
changed in that fast-forward. SHA-256 identities retained in the receipts:

```text
go.mod: 62ceee139fc9ef48035146871223fe4c1d8b156f06ad17c24ca45793ef494c4b
go.sum before tidy: cc0f095fd2505911171b097ef7ff1eac780d833edb29eb128d0d51b0ea9ed6f6
go.sum after tidy: 86f4b1056b28ed65c99f0fc392cff38b29150a1da8c4a01872e9638baa334c1b
grpc_wire_test.go: f33ee068c24b8e34cca751af4f3799fde20cb9c159c9a9e9cec82161aee2b4ed
tracing.go: e7ad1196cfb22fbf369885fa02336e7d4a9781e6b860a2382a7fcbed90a3a35a
```

## Remaining qualification

[PR #161](https://github.com/getrunkite/runkite/pull/161), head
`0ac1b11fd531391beb257b1914ef641c01961a48`, passed all 21 checks and merged as
`7289ab318cf3b1de8d7a7cf7f3d5d4cc2709361a`. The fresh pre-merge read found no
review comments or unresolved threads. Its own full suite, race regressions,
OTLP wire workflow, real-TLS Vault fixture, packaged strict mTLS on both Node
versions, image scans and native integration checks passed. Relevant runs:
[CI](https://github.com/getrunkite/runkite/actions/runs/49621308725),
[OTLP wire](https://github.com/getrunkite/runkite/actions/runs/49621308576),
[policy/identity races](https://github.com/getrunkite/runkite/actions/runs/49621308615).
Retain the existing Python/TypeScript wire scope separately from the new Go
fixture. Separate main-source acceptance also passed: [CI](https://github.com/getrunkite/runkite/actions/runs/49629240681),
[Review HA](https://github.com/getrunkite/runkite/actions/runs/49629240639),
[policy/identity races](https://github.com/getrunkite/runkite/actions/runs/49629240656)
and [OTLP wire](https://github.com/getrunkite/runkite/actions/runs/49629240749).
All 14 runs in the recorded main-source lookup completed successfully, including
the actual [Pages source and deploy jobs](https://github.com/getrunkite/runkite/actions/runs/49636856159).
No new Cloudflare promotion was needed for this unchanged website payload.
Any future runtime release remains a separate gate. Earlier Action-only checks
do not qualify this graph.

The newer target in bot PR #134 is OTLP proto 1.12.0, not this accepted 1.11.1.
Its [separate qualification record](otlp-proto-112-qualification.md) covers the
refreshed graph and patched gRPC 1.85.1 selection. A mistaken superseded closure was
corrected by reopening it with an explicit comment; do not treat it as accepted.

The existing HTTP protobuf wire and actual-run span tests remain separate
coverage. The gRPC fixture creates no model call, external provider request,
customer operation or package publication. Release and deployment qualification
remain separate; published v0.11.0 artifacts are unchanged.
