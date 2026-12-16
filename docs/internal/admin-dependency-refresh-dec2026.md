# Admin dependency refresh, December 2026

Recorded December 16, 2026 in India. Build/test receipts use December 15 UTC;
the retained browser record was written December 16 UTC.
The [maintenance tracker](maintenance-tracker.md) owns sequencing under
[#53](https://github.com/getrunkite/runkite/issues/53).

## Decision and compatibility boundary

Refresh coherent families against baseline `7cbf0a2cf1656f7df75a8c49a11fa59bbe5637d3`:

| Family | Resolved candidate |
| --- | --- |
| React and React DOM | 19.3.1, one runtime pair |
| React and React DOM types | 19.3.4 and 19.3.0 |
| Tailwind, Vite plugin, node compiler and oxide platform closure | 4.3.5 |
| Radix Separator | 1.2.3 |
| Sonner | 2.0.8 |

Keep Vite 8.2.4, TypeScript 6.0.3, oxlint 1.75.0, React Vite plugin
6.0.4 and npm 10.9.2. Correct the declared Node floor to 22.12.0 to match
the build toolchain. Actual execution here used 22.19.0 and 26.11.0, not
every supported patch or platform. Admin TypeScript 7 and npm 12 are separate
migrations. No application component source changes are included.

The Tailwind node compiler requires compatible lightningcss 1.33.0,
magic-string 1.5.0 and enhanced-resolve 5.27.3 in this resolved graph. The Vite
lightningcss duplicate disappears. Oxide's WASM closure remains nested where
required; listing a platform package is not proof that platform executed.
Separator retains its required nested primitive, slot and compose-refs versions.
Do not force unrelated Radix packages onto those versions just to flatten a lock.
The Separator wrapper is currently unused by product pages, so visible command
or dropdown dividers are not runtime qualification of that wrapper.

Official registry metadata and the resolved graph were retained. A compatible
React types patch resolved to 19.3.4 after the initial 19.3.3 preflight; its
metadata was checked separately before acceptance. No overrides, audit waivers
or weakened security gates were added. The README's November audit exception
is historical, expired evidence and supplies no current waiver.

## Local source, build and consumer checks

Private installation uses the public registry, npm 10.9.2, distinct empty
task-local npm configurations and owned cache/temp directories. Ambient
credentials, proxy and OTel settings are excluded. Lifecycle scripts are disabled
during dependency installation; the explicit production builds run normally.

| Check | Observed result |
| --- | --- |
| Complete dependency graph | `npm ls --all` exited 0 |
| LOW-threshold dependency audit | Zero reported findings at the recorded time |
| Native Admin tests | 45 files, 283 passed, zero skipped on each Node version |
| Lint | Passed |
| Production builds | Passed on Node 22.19.0 and 26.11.0 |
| Build comparison | All 19 output files byte-identical between those versions |
| Actual Go embed build | Passed with Go 1.26.12 on macOS arm64 |
| Actual fixture HTTP assets | All 19 served responses matched candidate SHA256s |

The candidate lock SHA256 is
`b28be757d841cf49dbfd5ac0fe0967d0f82d61887932783f554c774a66a33adb`.
The selected Node 22 bundle is committed to `internal/adminui/dist`. Its entry
JavaScript SHA256 is
`e71eed5cd2b4c021c724d1b6ce81b2445551a75d8c41d2e8a6a6c93cc9991ac5`,
and CSS SHA256 is
`211413c5cdfd5e656999b8fb07525033e5bba4853ec4ea1e087edaf86dafe9a7`.
All file hashes and the backed-up original bundle remain in private receipts.

The disposable Go fixture composes the production API, SQLite store, Admin and
Review session stores, strict permission middleware and embedded UI. It binds
only an owned loopback listener, seeds one synthetic agent and idle thread and
attaches no runner, provider, credential manager or policy evaluator. It uses
synthetic fixture authentication, not a personal account credential. This is a
real HTTP/API/UI consumer check, not qualification of CLI startup or production.

## Bounded browser observations

The actual Go-served bundle was exercised in an owned in-app browser:

- Synthetic Admin sign-in, authenticated reload and sign-out returned the
  expected views. The seeded overview reported one agent, one thread and no runs.
- At 1280 by 900 and 390 by 844, overview content stayed within the viewport.
  Mobile navigation opened and selecting Overview closed it. Theme toggling
  changed the document theme and was restored. Local fonts and charts rendered.
- Search opened, arrow navigation changed selection and Escape dismissed it.
  A thread confirmation focused Cancel; cancelling retained the thread and
  returned focus to Delete thread. Permanent deletion was not attempted.
- Empty registry Publish displayed Sonner's required-name notification. No
  catalog entry was published. Connectors correctly showed an empty configuration.
- Read-only policy source loading reported the unavailable matching evaluator.
  Credential history required an explicit tenant and then reported that lifecycle
  support was not configured. These are truthful unavailable-state observations,
  not successful policy publication or provider verification.
- The bounded console read reported no warning/error entries. It does not prove
  every page or interaction is free of browser errors.

The browser viewport was restored and the fixture was stopped. A separate socket
check confirmed its listener closed. The harness removes its owned temporary
SQLite directory on exit. No production state or released distribution changed.

### Follow-up: Search focus restoration

Escape dismissal left `document.activeElement` on BODY instead of the Search
button, including a later observation after the dialog became hidden. The
baseline and candidate Layout, Header, palette and dialog-wrapper source are
byte-identical, and Radix Dialog remains 1.1.23. The palette uses ordinary
button callbacks outside its controlled dialog, with neither a DialogTrigger
nor explicit close-focus restoration. The thread dialog supplies a real trigger.

This is observed in the candidate with unchanged baseline wiring. Baseline
browser behavior was not executed, so a dependency regression is not demonstrated.
[Issue #163](https://github.com/getrunkite/runkite/issues/163) tracks a separate accessibility repair covering desktop/mobile button invocation,
keyboard shortcuts, dismissal, navigation and safe handling of a removed opener.

## Acceptance still separate

Hosted PR and current-main checks remain pending at this local snapshot. A green
dependency audit or a matching bundle alone cannot replace those gates. Keep
superseded proposals #105, #108, #135 and #136 tied to the accepted replacement.
The immutable public v0.11.0 remains unchanged. Newly built runtime artifacts and
any website demo that consumes this bundle need their own next-release or
deployment acceptance before being described as updated.

Private records are under
`outputs/runkite-documentation-audit-20261215/admin-preflight/` and
`admin-qualification/` in the maintainer workspace. They include install, graph,
audit, both Node builds/test runs, full embedded-file hashes and served responses.

## Later hosted acceptance

[PR #164](https://github.com/getrunkite/runkite/pull/164), final head
`b8c55ebf81e3295526bfff3c5f50f2d881efe921`, passed all 19 observed checks,
including [full CI](https://github.com/getrunkite/runkite/actions/runs/49709676197),
and merged as `0380a12ef916fafcac261b0ba3b4e042dcf76828`. Fresh review and
thread reads found no comments or unresolved threads. Separate main
[CI](https://github.com/getrunkite/runkite/actions/runs/49719007874),
[Review HA](https://github.com/getrunkite/runkite/actions/runs/49719007929) and
all 14 observed source runs passed, including actual
[Pages source/deploy](https://github.com/getrunkite/runkite/actions/runs/49723024679).
A fresh lookup found #105, #108, #135 and #136 closed. This is an observed state,
not attribution of the closure actor. This later lookup completes the bounded
main-source acceptance; future runtime artifacts remain separate.

The [Search focus repair](admin-search-focus.md) now has its own source, nine
lifecycle regressions and bounded Go-served browser qualification. Its hosted
acceptance and next release remain separate from this dependency batch.
