# OTLP proto 1.12 transport qualification

December 16, 2026. Follow-up to the accepted
[Go telemetry batch](go-telemetry-refresh-dec2026.md), under
[dependency maintenance #53](https://github.com/getrunkite/runkite/issues/53).
This updates the existing [PR #134](https://github.com/getrunkite/runkite/pull/134).
Its refreshed target is a new compatibility scope. The earlier 1.11.1 acceptance
does not qualify it.

## Selection and preserved boundaries

| Module | Accepted main | Candidate |
| --- | --- | --- |
| OTLP proto | 1.11.1 | 1.12.0 |
| gRPC | 1.84.1 | 1.85.1 |
| grpc-gateway/v2 | 2.31.0 | 2.34.0 |
| genproto/googleapis/api and rpc | 20260928230214-8a89bd6388cc | 20261208174415-ec42e8b014cb |

The [OTLP manifest](https://github.com/open-telemetry/opentelemetry-proto-go/blob/v1.12.0/otlp/go.mod)
requires gateway 2.34.0, gRPC 1.85.0 and the December 8 genproto pair.
Resolve these together. Select gRPC 1.85.1 to retain the stream-context/deadline
timer security fix already present in the accepted 1.84.1 line.
The [1.85.1 release](https://github.com/grpc/grpc-go/releases/tag/v1.85.1)
fixes retention after an InTapHandle rejects an RPC. The inspected product
configuration uses ordinary grpc.Server.Serve, auth interceptors and OTel stats;
no InTapHandle or application gRPC ServeHTTP path was found. This is a patched
dependency choice, not evidence that Runkite exposed that condition.
The broader gRPC 1.86 migration is outside this proposal.

The selected modules' Go floor is 1.26.0; keep Go 1.26.12. Actual resolution
retains OTel core/SDK/exporters 1.47.0, instrumentation 0.71.0, protobuf 1.36.12
and the accepted x/net, x/sys, x/text, x/sync and x/crypto selections. The
x/tools checksum change follows the selected transitive graph; it is not a
separate application-tool upgrade.

The compared [trace](https://github.com/open-telemetry/opentelemetry-proto/blob/v1.12.0/opentelemetry/proto/trace/v1/trace.proto)/common/resource/TraceService declarations add only
development-status Span.type field 17. The Export signatures, canonical method
path and service name are unchanged. Source comparison helps check the
same-module sender/decoder limitation of a loopback fixture; it does not prove
every receiver version compatible or add SDK support for that field.

## Consuming checks and source identity

Preparation preserves the existing bot branch ancestry and merges main
`380477e012956819ef370e9001218fb9d964cd65` into local source
`ff822cbb54a30ba561e2267e20fb51f59a169dca`. Personal qualification commits
follow that merge. No force push or replacement PR is needed.

Go 1.26.12 on macOS arm64 runs in an allowlisted environment without ambient
provider, database, Git credential or OTEL settings. Local evidence is retained
under `outputs/runkite-documentation-audit-20261215/otlp112/` in the maintainer
workspace. The baseline tracing suite passed on formatter head `67ecc788`;
that head and its merged-main source have identical Git trees.

An initial tidy-diff correctly reported the two obsolete gRPC 1.85.0 checksums
left by selecting 1.85.1. Tidy removed just those lines. Preserve the failed
diagnostic as `initial-tidy-diff`; final qualification uses the cleaned inputs:

```text
go.mod SHA256: 6d5dc04e1e7272f854d8dde8ed543b830c7de1b4a097cc6057356d54a86d2b73
go.sum SHA256: f7ec60ecd1f1b38a94f04d094a0ac50d126bc6e7e00719fea3d07fde1ef63fc1
```

The final module graph, checksum verification, empty tidy-diff and focused
tracing/bridge/auth suites passed. The same suites passed with the race
detector and CGO enabled. Existing fixtures exercise actual default-gRPC export
and explicit HTTP protobuf export, headers, resource/parent identity, bounded
deadline and shutdown flush, plus bridge/auth lifecycle boundaries. Reusing
these meaningful consuming tests avoids adding a version-only assertion.

All final-input local checks completed on December 16 UTC:

| Receipt | Command | Result / finish (UTC) |
| --- | --- | --- |
| candidate-graph | `go list -m all` | Passed, 06:20:04 |
| verify | `go mod verify` | Passed, 06:20:06 |
| tidy | `go mod tidy -diff` | Passed, no diff, 06:20:06 |
| candidate-tests | `go test ./internal/tracing ./internal/bridge ./internal/auth -count=1 -timeout=240s` | Passed, 06:20:08 |
| race | Same packages with `-race` and CGO | Passed, 06:20:33 |
| api-cmd | `go test ./internal/api ./cmd -count=1 -timeout=240s` | Passed, 06:20:54 |
| build | `go build ./...` | Passed, 06:20:50 |
| vuln | `govulncheck ./...` | Exit 0, no findings, 06:20:39 |

The scanner is govulncheck 1.11.0, using Go 1.26.12 and vuln.go.dev database
update December 11, 2026, 21:51:05 UTC. Its dated result is not a guarantee
against undisclosed or later advisories. Source snapshots before and after
each read/test command match the final module hashes above. The original bot's
1.85.0 graph receipt is preserved separately as `bot-original-graph`.

The documentation checker also passed: 79 HTML pages, 4,574 local references
and 60 literal Admin help targets, zero broken targets. Its nine checker tests
and all 17 site-doc interaction cases passed. This validates local links and
existing interactions, not remote Markdown availability or live deployment.
Hosted qualification is recorded below.

## Hosted acceptance and next release

Final head `378c4f2040ad8ea1f2fcdeaed82f13c7eb512ca1` passed all 21 checks.
The fresh pre-merge read found no unresolved threads and a clean merge state.
[PR #134](https://github.com/getrunkite/runkite/pull/134) merged normally through
the personal account as `025da688d419087bc99701e18387b4c2f4a92a0e`.
Relevant accepted PR runs include
[full CI](https://github.com/getrunkite/runkite/actions/runs/49739209569),
[policy/identity races](https://github.com/getrunkite/runkite/actions/runs/49739209498),
[wire contracts](https://github.com/getrunkite/runkite/actions/runs/49739209530)
and [milestone](https://github.com/getrunkite/runkite/actions/runs/49739209513).

Separate Review HA 49744757423 passed after the merge; full main CI 49744757387
was still running in the documentation check. Main acceptance and eventual
rebuilt artifacts retain separate gates. The
[next-release readiness plan](next-release-readiness-dec2026.md) identifies
versioning, publisher preflight, actual artifacts, both website hosts and the
remaining #53 decisions. The unchanged Go input hashes above also bind the
Markdown-only acceptance follow-up in the final head.

## Operator and publication boundaries

Exporter configuration, protocol defaults, endpoint/header precedence and data
capture behavior are unchanged. Existing [tracing configuration](../api.md#distributed-tracing-opentelemetry)
and [Langfuse instructions](../langfuse.md) remain applicable. The public
engineering page links this current-source record; no Admin runtime change or
asset rebuild is warranted by this dependency-only proposal.

Plain loopback wire success does not establish remote collector TLS,
authentication, persistence, Langfuse ingestion, production performance or
compatibility with every backend. Local bridge/API tests and hosted packaged
mTLS retain their own transport scopes. Credential-free local runs retain
configured external-service skips, including Redis/Postgres-dependent cases.
The loopback OTLP receivers return empty successful responses; nonempty
partial-success response handling was not tested here. No external provider
or model is used.

PR checks, merged-main acceptance, rebuilt runtime artifacts and actual website
deployment are distinct gates. Published v0.11.0 binaries, packages and images
remain immutable. A documentation deployment cannot update installed code.
#134 is merged; #53 remains open for its residual scope and acceptance decisions.
