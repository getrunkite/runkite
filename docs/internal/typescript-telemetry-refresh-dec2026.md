# TypeScript telemetry refresh, December 2026

Recorded December 16, 2026 in India. The local qualification receipts use
December 15 UTC timestamps. The [maintenance tracker](maintenance-tracker.md)
owns sequencing and closure under [#53](https://github.com/getrunkite/runkite/issues/53).

## Decision and compatibility boundary

Resolve the coordinated OpenTelemetry SDK `2.12.1` and experimental exporter
`0.223.2` families. Constrain the API to `~1.9.1`, excluding API `1.10` because
several SDK packages require an API below that version. The retained official
registry preflight checked all 15 selected OTel packages, both supported Node
engine intersections, 12 API peers and 35 OTel dependency edges. Sources:
[SDK metadata](https://registry.npmjs.org/@opentelemetry%2Fsdk-trace-base/2.12.1),
[gRPC exporter metadata](https://registry.npmjs.org/@opentelemetry%2Fexporter-trace-otlp-grpc/0.223.2).

Keep the existing `sdk-trace-base` constructors. Version `2.12.1` supplies
upstream shims for `BasicTracerProvider` and `BatchSpanProcessor(exporter,
config?)`, including the environment fallbacks used here. Directly adopting
`sdk-trace`, SDK 3 or API 1.10 would be a separate behavioral migration. The
resolved lock has one entry per OTel package, without nested OTel duplicates.
Production tracing logic, source version `0.11.0`, the Node engine requirement
and semantic conventions requirement remain unchanged.

## Compatible protobuf security patch

The initial low-threshold audit reported two advisories against the existing
`protobufjs 7.6.5`: [Any conversion recursion](https://github.com/advisories/GHSA-vr58-973w-rrxh)
and [decoding across message boundaries](https://github.com/advisories/GHSA-85hq-9rm8-3w8q).
Select compatible `7.6.6` through the existing dependency ranges. Add no direct
dependency, manifest override, audit exception or weakened gate. The final
`npm audit --audit-level=low --json` reports zero findings at its recorded time.
This does not establish a demonstrated Runkite exploit or future advisory absence.

## Verification

Private copies use npm `12.2.2` on Node `26.11.0`, the public registry, distinct
empty task-local user/global npm configurations and task-local caches/temp.
Ambient credentials, proxies and OTel configuration are excluded. Node 22
consumer/build checks invoke their local tools directly because this npm client
requires a newer Node 22 patch than the runner's supported `22.19.0`.

| Local check | Result |
| --- | --- |
| Production build | Passed on Node 22.19.0 and Node 26.11.0 |
| Explicit typecheck including the new gRPC fixture | Passed on Node 22.19.0 |
| Focused tracing suites | Eight cases passed on each Node version |
| Full runner suites | 309 cases, 307 passed and two skipped on each version |
| Lint | Exit 0, no errors; one existing warning at `src/tenantCtx.ts:143` |
| Changed tracing-file formatting | Passed |
| Dependency audit at the LOW threshold | Zero reported findings |
| Private package creation and clean consumer installation | Passed |
| Installed-package default-gRPC wire case | Passed on both Node versions |

The full-suite skips require `RUNKITE_TEST_BINARY` and
`RUNKITE_TEST_WORKLOAD_BINARY`. These runs do not establish real-plane AI SDK
or packaged strict-mTLS integration acceptance. Hosted qualification remains
separate for this exact committed candidate.

The new fixture uses fresh SDK globals, the real exporter, absent protocol
variables and an owned loopback receiver at the canonical OTLP TraceService
RPC. It asserts three completed run/LLM/tool spans, remote parent and callback
relationships, service/correlation metadata, a synthetic header, bounded RPC
deadlines and shutdown delivery. Its independent minimal protobuf descriptor
covers those wire fields, not complete OTLP conformance. It uses plaintext
loopback, not remote TLS, provider authentication or backend persistence.

The existing HTTP cases retain endpoint/header precedence, concurrent parent
relationships, shutdown delivery, ordinary callback-body omission and the
documented exception-export behavior. Representative commands are:

```sh
node node_modules/typescript/bin/tsc -p tsconfig.json
node --import tsx --test src/tracing.test.ts src/otelCallbacks.test.ts src/tracingOtlp.test.ts src/tracingGrpc.test.ts
node --import tsx --test src/*.test.ts
npm audit --audit-level=low --json
npm pack --ignore-scripts --json --pack-destination "$PACK_DIR"
```

Receipts retain exact expanded paths, arguments, input hashes and tool versions.

## Retained failures and negative control

The first npm command stopped before resolution because npm 12 rejected using
`/dev/null` as both user and global configuration. Resolution passed using two
distinct empty task files. The initial audit finding remains retained beside
the final clean report.

Initial HTTP child exits exposed only fixed diagnostic hints `EPERM` and `tsx`
through temporary bounded instrumentation. The fixture now retains `TMPDIR`
and disables the tsx disk cache. Both changes preceded the passing reruns;
this evidence does not isolate which resolved the failure. Diagnostic-only
instrumentation was removed. The first explicit fixture typecheck also caught
a required descriptor `IMethod.comment`, corrected before the final checks.

An owned private-copy control omitted emitter shutdown. The regression failed
at its missing decoded-request assertion, confirming that a successful child
exit alone cannot pass it. Exact source bytes were restored. A separate
default-to-HTTP control failed at the generic child error instead of reaching
that assertion; it does not satisfy the stronger decoded-capture control.
Neither mutation was applied to repository source or the packed artifact.

## Private artifact and publication limits

The unpublished qualification archive retains source version `0.11.0`:
91,597 compressed bytes, 302,451 unpacked bytes and 63 entries. Its SHA256 is:

```text
3a3eb991e69d5a04d69ef189afa5e02e50b86f02f54cb2beee2f9e96848e9054
```

The separate consumer imports `runkite-runner/dist/tracing.js` from the installed
archive. Its real gRPC capture passed on both Node versions. The harness adds
grpc-js, proto-loader and tsx, without installing a source checkout or an extra
OTel implementation. The installed SDK/API/exporter and patched protobuf
versions were checked separately from the source lock.

This private archive does not replace or revalidate the immutable public
v0.11.0 bytes. No new package was published and no fresh Langfuse or external
backend compatibility was established. Private evidence is retained under
`outputs/runkite-documentation-audit-20261215/ts-otel-preflight/` and
`ts-qualification/` in the maintainer workspace. Actual hosted CI, publication
and installed real-plane qualification remain their own gates.

## Hosted PR acceptance

[PR #162](https://github.com/getrunkite/runkite/pull/162), head `7cbf0a2cf1656f7df75a8c49a11fa59bbe5637d3`,
passed all 22 observed checks and merged as
`21fd2d72289cd6a9b414260ca0ab0c47e793e2b4`. A fresh pre-merge read found
no review comments or unresolved threads. Its [full CI](https://github.com/getrunkite/runkite/actions/runs/49629875697)
passed, including the installed real-plane and packaged strict-mTLS jobs that
local optional skips did not establish. The separate
[wire workflow](https://github.com/getrunkite/runkite/actions/runs/49629875388)
also passed. The local watcher had exited on a GitHub GraphQL read timeout;
that was not an observed CI failure, and no rerun was used to hide it.

Current-main [CI](https://github.com/getrunkite/runkite/actions/runs/49708787967),
[Review HA](https://github.com/getrunkite/runkite/actions/runs/49708787844),
[OTLP wire](https://github.com/getrunkite/runkite/actions/runs/49708788296) and
all nine observed source runs passed. Actual
[Pages source/deploy](https://github.com/getrunkite/runkite/actions/runs/49713157504)
also passed. A fresh read found the superseded #102 closed; this record does not
attribute who closed it. The local Admin branch
fast-forwarded to the merge after confirming the complete Git trees were equal
(`3eb5739dcd1254add6b1e9c3151f6063f747fde0`). That preserves source identity,
but does not substitute for separate main checks or new public artifacts.
