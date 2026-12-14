# Dependency security requalification, December 14, 2026

Tracking: [RFE #146](https://github.com/getrunkite/runkite/issues/146).
Availability: unreleased source. This maintenance change does not replace any
published v0.10.0 archive, image, registry package or retained v0.11.0 candidate.

## Why the old green results no longer answer the question

The release candidate's December 6 qualification was interrupted by the GitHub
organization restriction. On December 14, public repository access returned,
and normal Actions jobs could execute again. That observation does not explain
the restriction's cause or establish that Support completed its appeal review.

The unchanged candidate CI rerun and the Cloudflare source PR both stopped at
the normal source vulnerability gate:

- [PR #147, attempt 2](https://github.com/getrunkite/runkite/actions/runs/47619635609/attempts/2),
  source `969695eb4146e26ce93225936b43449db0cfdfa2`.
- [PR #148, fresh CI](https://github.com/getrunkite/runkite/actions/runs/49276724220),
  source `9afbc4ed991f86d7df6cb63f3016bb453305a0c2`.

Both used Go 1.26.11 and selected `golang.org/x/net` v0.62.0. The reports were
published on December 8, after the earlier recorded qualification. Historical
passes remain history; they do not qualify today's advisory data. The full
suites stopped before completing the broader backend and managed-runner tests.
The aggregate `test` failures are consequences of the failed full suite.

## Upstream fixes and selected inputs

The five reported advisories are:

- [GO-2026-7052](https://pkg.go.dev/vuln/GO-2026-7052): excessive CPU use when
  forwarding many trailers through a reverse proxy.
- [GO-2026-7051](https://pkg.go.dev/vuln/GO-2026-7051): excessive CPU use during
  IDNA hostname conversion.
- [GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049): an HTTPS proxy connection
  could be pooled under a target authority.
- [GO-2026-7039](https://pkg.go.dev/vuln/GO-2026-7039): small multipart field
  names could retain large Content-Disposition headers in memory.
- [GO-2026-7037](https://pkg.go.dev/vuln/GO-2026-7037): excessive allocations
  when parsing media-type parameters.

Use Go 1.26.12 and `x/net` v0.64.0, including the module-graph updates required
by that upstream version. Changing only the compiler would leave the separate
`x/net` dependency below its patched version. Changing only `x/net` would leave
the affected standard library compiled into new control-plane binaries.

The root Go directive selects the minimum compiler and feeds CI/release setup.
The production builder and the disposable Vault qualification compiler must
agree with it. The Vault helper uses `GOTOOLCHAIN=local`, so raising the module
floor while keeping its old compiler image would break actual qualification.

The official Docker registry index bytes, digest headers, child manifests and
image configuration blobs were checked before selecting these inputs. Both
Linux amd64 and arm64 configurations report `GOLANG_VERSION=1.26.12`:

- Production builder: `golang:1.26.12-alpine` at
  `sha256:d8fb4fff81351d1107e8cf6e1e542e556dcb78bb55e70631c65813e4a4e685dd`.
- Vault qualification compiler: `golang:1.26.12` at
  `sha256:5f240956f965ebed294243ca174e775f8357e25d3a7bce8923d69c0909b08f7f`.

Registry metadata verifies the selected compiler identity, not a successful
container build, Vault run or production deployment. Those need execution.
The Vault server and final production Alpine runtime bases are separate inputs;
this fix does not change their pins.

## Additional promptfoo audit blocker observed on PR #149

The [first managed-provider job](https://github.com/getrunkite/runkite/actions/runs/49280257016/job/151620935611)
installed the locked example, then failed `npm audit --audit-level=low` before
provider tests or native qualification. It reported two moderate findings through
promptfoo's optional Natural dependency: Mongoose 9.12.2 selected MongoDB driver
7.8.0. The [OIDC callback advisory](https://github.com/advisories/GHSA-c5cf-gf4q-92vj)
was published upstream November 12 and added to the GitHub Advisory Database
December 10. It affects driver versions from 6.7.0 below 7.9.0.

Refresh the allowed Mongoose resolution to 9.13.4, which selects driver 7.9.1
through `~7.9`, plus that branch's dependency closure. Natural's existing
`^9.2.1` constraint allows this update. Keep promptfoo 0.125.1, the manifest,
existing overrides and strict audit threshold unchanged. This is a checkout
example lockfile repair, not a Runkite runtime MongoDB/OIDC change or a published
runner/governance package update. No exploit through the managed provider was
demonstrated by this audit.

After this failure, the remaining first-revision jobs were deliberately cancelled
to avoid spending runner time on a commit that needed replacement. Those
cancellations are not qualification passes. Wait for that run to stop before
pushing the batched repair, then qualify the corrected MR revision alone.

## Decisions and operational consequences

Keep the source vulnerability gate blocking. No audit exception, disabled scan,
ignored finding, downgrade or altered pass condition is part of the repair.
Use a focused maintenance PR before resuming the website and release-candidate
PRs. Run one MR's pipeline to completion before starting the next MR's pipeline.
Do not infer that earlier parallel CI caused GitHub's unexplained restriction.

Preserve original evidence and immutable artifacts. Do not replace observed
Go 1.26.11 versions in historical receipts, or rewrite published v0.10.0 bytes
to make them appear patched. The separate Runner Protocol module's Go 1.22
directive is a language/module minimum, not a Go 1.26.11 execution pin.

Operators need newly built and qualified control-plane binaries or images on
every serving replica to receive these fixes. A source merge, toolchain
installation, static website deployment or successful dependency resolution
does not update a running process. No schema or protocol migration is added.
Existing upgrade requirements for the starting release still apply.

The earlier v0.11.0 plane binaries and images were built from different compiler
and module inputs. Their hashes and tests must not be silently carried forward
as qualification of the repaired candidate. Rebuild affected artifacts and
repeat consuming qualification after integration. Keep PR #147 in draft until
clearance and its remaining promotion gates are established.

## Verification record

Local qualification on December 14 used Go 1.26.12 on macOS arm64 with
`CGO_ENABLED=0` and task-owned caches:

- `go mod verify` passed and `go mod tidy -diff` produced no changes.
- `govulncheck` v1.11.0 reported `No vulnerabilities found` for `./...`
  against the advisory database updated December 11 at 21:51:05 UTC.
- Existing tests passed for `internal/connector`, `internal/policy`,
  `internal/credentials`, `internal/customroutes`, `internal/hooks`,
  `internal/auth`, `internal/tracing`, `internal/secureheaders` and `cmd`,
  with `-count=1 -timeout=180s`.
- `go build ./cmd/` passed. Inspection of the resulting binary with
  `go version -m` confirmed Go 1.26.12 and the selected module graph.
- The owned Vault qualification runner contract tests and `make test-site`
  passed. These are offline failure/cleanup and website checks, not a live
  Vault execution or website deployment.
- A separate read-only patch review found no material issue. It checked the
  paired pins, cached upstream module requirements and unreleased wording.

The first local scanner invocation could not load packages because its child
`go list` selected the Mac's different compiler through PATH. The successful
run prepended the exact downloaded compiler's `bin` directory and set
`GOTOOLCHAIN=local`; recording only the parent `go version` was insufficient.
The failed invocation is retained separately from the passing scan.

The additional promptfoo lock repair passed a clean install, a separate strict
audit with zero findings at every severity, all 32 provider/loader/scheduler
tests and API fixture vet using Node 26.11.0/npm 10.9.3. The native baseline
failed locally at temporary-directory creation because the fixture deliberately
excludes TMPDIR from its child environment and this session cannot write the OS
`/tmp`. Both native profiles remain required in hosted CI; the local failure
is preserved in the [promptfoo engineering record](promptfoo-managed-provider.md#mongodb-driver-audit-repair-december-14-2026).
Do not change the fixture or audit gate to accommodate this local sandbox.

[PR #149](https://github.com/getrunkite/runkite/pull/149) subsequently passed all
21 source-head checks and merged as `4b21358a`. The hosted real TLS Vault receipt
confirmed Go 1.26.12/Linux amd64, race-enabled execution, 14 passing cases and
clean owned cleanup. Both native promptfoo profiles completed four distinct
managed runs and four pinned waits with zero model calls. The source tree of the
Vault-tested synthetic merge matched the qualified MR head exactly.
The first full-suite timeout, unchanged passing retry and later main-only
deadline-test failure are preserved in the
[qualification follow-up](promptfoo-deadline-qualification-20261214.md).
The unfinished main checks were intentionally cancelled after that known test
failure. A green PR and matching tree did not establish a repeatable subsequent
test run. None of these passes qualify old candidate artifacts or establish a
fixed runtime release.
Private receipts are retained under `outputs/runkite-go-security-20261214/`.

## Questions to revisit

- Does a failure mean the source regressed, the environment changed, or advisory
  information changed? Which dated evidence distinguishes those cases?
- Which compiler is actually used by every builder and qualification fixture?
  Does a fixed module graph leave a vulnerable standard library in the binary?
- Which artifacts have changed inputs, and which earlier results can honestly
  be reused? Can release labels accidentally hide that distinction?
