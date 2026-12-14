# Dependency security refresh, December 2026

Later follow-up: the [December 14 Go security record](go-security-refresh-20261214.md)
updates the compiler and HTTP module inputs under RFE #146. The Go 1.26.11
results below remain the dated December 3 observations, not qualification of
that later source.

Recorded on 3 December 2026 while preparing CNCF Sandbox materials in
[PR #110](https://github.com/getrunkite/runkite/pull/110), based on `c60f41b2`.
Availability: unreleased source. This record does not change v0.10.0 artifacts,
claim a production incident or certify foundation license compliance.

## Why documentation work changed runtime dependencies

Hosted CI on documentation commit `c2698ef` stopped at two security gates.
The Admin npm audit identified React Router advisories; Go vulnerability
analysis identified GO-2026-6974 in OpenTelemetry. Both dependencies were
already present in the base revision. Passing earlier qualification did not
establish their status against newly published advisory data.

The dependency change triggered the broader runtime integration checks, which
also found new audit findings in the existing promptfoo example closure.

The chosen fix uses upstream patched packages and the existing checks. It
does not add an audit exclusion, extend an expired exception or replace the
router or tracing implementation.

## OpenTelemetry attribute limits

[GO-2026-6974](https://pkg.go.dev/vuln/GO-2026-6974) describes replacement
characters bypassing configured attribute-value length limits. The patch
aligns core, SDK, trace, metric and OTLP exporters at 1.47.0 and HTTP/gRPC
instrumentation at 0.70.0. `go.mod` and `go.sum` retain required transitive
updates; the Go directive remains 1.26.11.

The analyzer found paths through `internal/api/server.go` (`finishRun`) and
`internal/policy/policy.go` (`recordPolicySpanEvent`) into affected attribute
handling. A separate local probe configured a limit of five runes and passed
1,000 U+FFFD replacement characters. OpenTelemetry 1.45.0 retained 1,000;
1.47.0 retained five. This verifies the dependency's changed behavior. It is
not a demonstrated production denial of service, and this patch does not
introduce a new global Runkite attribute-length configuration.

## Admin routing and embedded assets

`admin-ui/package.json` now requires React Router `^8.5.3`, with the exact
resolution in `package-lock.json`. The production build regenerates
`internal/adminui/dist`, which the Go binary embeds. Updating only a manifest
would leave the shipped JavaScript unchanged.

The audit included [route-manifest expansion during SSR](https://github.com/advisories/GHSA-2rq8-3rm6-2w8f)
and [vendored deserialization](https://github.com/advisories/GHSA-qhgm-jj2j-75wj)
findings, fixed upstream starting at 8.5.1. The selected
[8.5.3 release](https://github.com/remix-run/react-router/releases/tag/react-router%408.5.3)
also includes subsequent fixes. Runkite uses `BrowserRouter` in
`admin-ui/src/main.tsx`. An affected dependency version does not establish
that the SSR-specific attack paths are reachable in this browser application.
The upgrade removes the audited affected resolution without asserting that
every reported exploit was possible here.

## Keep the promptfoo provider contract, repair its closure

The promptfoo example retains its exact 0.125.1 pin. It refreshes the existing
glob/minimatch overrides and adds upstream fixes within the selected
cross-spawn, Engine.IO and ws majors. Some dependency edges pin older versions,
so an ordinary lockfile refresh alone would retain affected nested copies.
The root overrides cover those copies; they do not waive the audit.

The [provider engineering record](promptfoo-managed-provider.md#evaluation-dependency-audit)
records versions, advisory links and the qualified CLI boundary. Do not use
`npm audit fix --force` to substitute a different promptfoo release for the
one the custom loader and retry contract were tested against. The provider
tests and both real-CLI profiles need to run against the new closure. They do
not establish Windows batch-spawn behavior or every optional promptfoo
provider's compatibility.

## Why historical dependency files remain in tests

The November Admin exception binds exact manifest and lockfile hashes. The
policy tests previously copied the current files, so a legitimate dependency
upgrade made those tests stop exercising the approved historical input.

`python/tests/fixtures/admin-audit-nov2026/` preserves those original bytes as
`.json.fixture` data. They are not npm installation or build inputs. Tests
verify their recorded hashes, exercise the old acceptance/rejection boundaries,
reject reuse of that approval with today's files and accept a genuinely clean
current audit after the old expiry. The production policy and
`scripts/admin-audit-exception.json` remain unchanged.

This keeps approval identity immutable while allowing real dependency repair.
Recomputing the approved hashes or relaxing expiry would silently grant a
different risk acceptance and was rejected.

## Executed local verification

- Admin: clean npm installation, 126 tests, TypeScript checking, Vite build
  and the actual `scripts/npm-audit-ci.sh` wrapper passed. Its current audit
  reported zero vulnerabilities. Vite retained its existing large-chunk warning.
- Audit policy: 35 Python tests passed, including the historical-input and
  current-input separation regressions.
- Promptfoo: clean installation with Node 26.11.0/npm 10.9.3, a separate
  audit at `--audit-level=low` and all 32 provider tests passed. Both native
  CLI profiles passed against SQLite and an in-process scripted worker, with
  four fresh runs and four successful evaluations per profile. No model was
  called. These checks do not qualify live models or every optional provider.
- Go 1.26.11 with `CGO_ENABLED=0`: tracing, policy, API, command and bridge
  package tests passed. External-service tests that require separately
  configured databases or queues were skipped, not qualified by this run.
- Module verification and `go mod tidy -diff` passed.
- `govulncheck` 1.10.0 over `./...` passed with zero reachable findings and
  zero findings in imported packages. Verbose output still identified existing
  GO-2026-5932 in unimported `golang.org/x/crypto/openpgp`. This is not an
  assertion that every required module is free of advisories.

Native CGO tests could not link against this host's MacOSX27 SDK. The successful
Go run used the project's static-build profile instead. Hosted Linux CI,
container scans, full service qualification and the eventual release remain
separate evidence. Inspect the current PR checks rather than treating this
dated local record as proof that a later revision passed.

<a id="typescript-echo-image-closure-december-6"></a>

## TypeScript echo image closure, December 6

The v0.11.0 candidate audit under [RFE #146](https://github.com/getrunkite/runkite/issues/146)
found one high Zod advisory in `examples/echo_agent_ts`. Its direct lockfile
resolution was 4.4.3. The primary [GHSA-mrhx-c7xc-m3w5 advisory](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5)
identifies versions below 4.6.6 as affected by excessive validation-issue
allocation and names 4.6.6 as the first patched version. The manifest and root
lock entry now require `^4.6.6`; npm resolved and verified 4.6.7. Other locked
package versions remain unchanged, including LangGraph 1.4.8. npm also refreshed
peer-dependency ownership metadata in the lockfile.

`Dockerfile.runner-ts` installs this example's separate production closure.
Updating the runner package's own lockfile alone would leave this copied input
unchanged. Audit each installed example closure and rebuild the candidate image
after repair. This package finding does not establish a reachable production
exploit or an observed production incident. No audit exception is renewed.

Local Node 26.11.0/npm 10.9.2 verification passed a fresh `npm ci --ignore-scripts`,
an audit at `--audit-level=low` with zero findings, two actual native echo cases
and two per-request factory graph cases. Those graph checks used the installed
example dependencies, with tracing disabled and no model provider. Evidence is
retained in `outputs/runkite-release-v0110-20261206/packages/logs/` as
`echo-zod-native-smoke.json` and
`npm-audit-echo-typescript-example-after-zod-repair-low.json`.
Candidate image build, runtime and vulnerability checks remain separate gates.

The separate `Runtime dependency audit` workflow now checks the committed
lockfiles for both npm packages and the echo, managed AI SDK, governance AI SDK
and promptfoo examples. It does not install or re-resolve dependencies before
auditing. A missing registry report blocks this qualification, and the existing
audit policy still rejects high or critical findings. These reports supplement
the image scans; neither report substitutes for the other.

## Operator and release consequences

No schema or Runner Protocol change is introduced by this refresh. Keep the
existing matching-artifact and upgrade requirements for the starting release.
New, qualified control-plane binaries or images are necessary to update both
the Go dependencies and embedded Admin. Every serving replica needs that build.
A static website deployment, source merge or unchanged v0.10.0 download does
not deliver the fixes. No tag is moved and no registry package is republished
under an existing version.

The promptfoo changes belong to the checkout example, not a published Runkite
npm package. Select a checkout containing the refreshed lockfile, run `npm ci`
with its declared npm client and repeat the example's audit and qualification
instructions before using a different dependency resolution.

The [operations runbook](../ops-runbook.md#dependency-security-refresh-unreleased-december-2026)
and [foundation dependency scope](../foundation/dependency-scope.md) link this
record. Security qualification and license review remain different tasks.
