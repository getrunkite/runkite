# Runkite Admin UI

The operational dashboard for a self-hosted Runkite plane. React, TypeScript and
Vite build static assets directly into `../internal/adminui/dist/`. Go embeds
those committed assets and serves the app at `/admin/`; end users do not need
Node.js or a separate frontend deployment.

## Develop

Use Node.js 22.12 or newer and npm 10.9.2. The locked Vite toolchain already
requires that Node floor; Node 22.0 is insufficient. The recorded checks use
22.19.0 and 26.11.0 separately. Keep the lockfile in npm 10 format. From this
directory:

```sh
npm ci
npm run dev
```

Open `http://localhost:5173/admin/`. Vite proxies `/admin-api/*` and `/readyz` to the plane at
`http://localhost:2026` without rewriting the prefix. Start that plane separately
with your intended configuration and runners. In local development,
`runkite dev --config examples/all_agents/langgraph.json` provides demo agents.

**Playground > Model gateway** replays local examples. Compare the same
reply with and without usage counts. Follow the [gateway pilot](../docs/internal/model-gateway.md)
to test the Python client, proxy and recorded usage independently.

**Playground > Approval evidence** verifies a public synthetic example.
It never requests a credential. See the [evaluation](../docs/internal/approval-evidence.md)
to reproduce the virtual authenticator fixture and check the expected
signature, key status and checkpoint results.

**Playground > Coding activity** is a local exercise. Try the example,
clear it, then count a check manually. Verify that the counters cause
no network or storage writes. The [evaluation](../docs/internal/coding-activity.md)
covers the consent boundary, expiry and browser procedure.

In **Investigate operation**, Admin and tenant Review share the
[operator timeline](../docs/internal/operator-timeline.md). See the
engineering notes for timestamp rules and the embedded browser fixture.

In **Try agent**, compare an echo with a held demo tool and refresh the
stored result without sending a second turn. See [Run checks](../docs/internal/first-run-guide.md)
for the evidence rules and a repeatable browser test.

The production shell is public, while `/admin-api/*` requires the configured
Admin credential. The login flow uses an HTTP-only session cookie; mutations
include CSRF protection. Pure local mode without configured auth skips login.
Do not persist Admin credentials in browser storage. Reuse the existing session
and CSRF client for new API calls.

## Verify and refresh the embedded bundle

```sh
npm run lint
npm test
npm run build
```

`npm run build` runs TypeScript checking and Vite, then replaces
`internal/adminui/dist/` directly. There is no copy step. Include the changed
source and rebuilt embedded files together when shipping UI changes; otherwise
the Go binary still serves the previous bundle. `go build ./cmd/` consumes the
embedded files without running npm. CI performs the install, lint, tests and
build before compiling Go.

Native Node tests cover message normalization, tenant-scoped API paths,
durable-run reconciliation and tool-authorization hop state. Copy-only edits normally need the
existing checks, not new snapshots of the same text. To inspect a production
bundle locally, use `npm run preview` or serve the rebuilt Go plane.

Search focus lifecycle regressions live in `src/lib/paletteFocus.test.ts`.
The DOM eligibility adapter stays in Layout, outside the Node-only test project.
The [focus engineering record](../docs/internal/admin-search-focus.md) explains
why actual Go-served browser checks are also needed for Radix close timing,
keyboard invocation and responsive trigger fallback.

## Dependency audits

The independent `Admin dependency audit` requires a complete, consistent npm
audit report without HIGH or CRITICAL findings. Lower-severity findings remain
visible in that report. The historical exception below has expired and is not
a current waiver. Keep failed commands and incomplete reports blocking.

The [December dependency qualification](../docs/internal/admin-dependency-refresh-dec2026.md)
records exact source/tool versions, current audit results, native tests and
the rebuilt embedded bundle's browser acceptance. A successful dependency
resolution alone does not establish that the consuming UI works.

### December 17 source tooling repair

Current main tooling uses Vite 8.2.6 and locked Rolldown 1.2.19 after
[GHSA-p4f5-76q4-ffq7](https://github.com/vitejs/vite/security/advisories/GHSA-p4f5-76q4-ffq7)
affected the prior Vite 8.2.4 development server. Keep development servers on
loopback. The [qualification and runtime boundary](../docs/internal/release-verification-v0111.md#later-source-gate-admin-build-dependency)
separate this source repair from immutable v0.11.1 artifacts. Users running
the published Go server consume embedded static assets, not a Vite server.

<a id="current-dependency-audit-blocker-november-18-2026"></a>

### Historical exception, November 18, 2026

On that date, the Admin build closure reported five propagated high findings for
[picomatch GHSA-fc5q-39xc-vjpf](https://github.com/advisories/GHSA-fc5q-39xc-vjpf).
The record then found no published patched version, including in newer Vite.
These packages ran in development/build tooling; the Go binary served static
assets without Node.js or Vite. This is a dated account, not the current graph.

The maintainer approved an exact, bounded exception after all 53 steps of the
[hosted full suite](https://github.com/getrunkite/runkite/actions/runs/44263244785/job/134661476644)
passed at `47534f3`. It covered only the reviewed dependency files and five
findings, and expired at `2026-11-25T00:00:00Z` without automatic renewal.
Its accepted-risk warning did not fix the vulnerability. Updating within an
affected range would not have been remediation.

The existing `test` summary requires the current full suite and audit to pass
on every commit. Dependency hashes do not establish production reachability. See
[the candidate security and release record](../docs/internal/release-candidate-v0100.md#current-upstream-audit-blocker-november-18-2026)
for the qualification, revocation conditions and separate promptfoo remediation.

## Operator semantics

- Threads, Runs and Try agent operate on runner-managed executions. A standalone
  `/governance/decide` call creates neither a thread nor a run.
- Pending and Audit also show in-process decisions. Their `run_id` can be an
  app-owned operation ID, so it is not always a managed-run link. Approval records
  an operator decision; the connector caller retries or the app continues the
  exact saved operation. Admin does not execute the app's tool.
- Kill switches, break-glass and managed-run spend controls do not apply to the
  standalone decision API. Estimated USD comes from recorded tokens and the
  configured pricebook or a reported gateway cost. Cancellation can finish before
  trailing usage arrives, and a cancel cannot undo an external write.
- Runner capability controls native interrupt/resume. The published v0.11.0
  managed AI SDK profile creates real managed records but does not support
  native approval resume. The app-owned governance helpers keep continuation
  in the app.

See the [Admin operator guide](../docs/admin.md),
[integration guide](../site/support/sdk-integration.html), and
[source capability limits](../docs/limitations.md). Shared support URLs live in
`src/components/common.tsx`; page links should use `supportPage(...)`.
