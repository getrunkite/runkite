# Admin Search focus restoration

Recorded December 16, 2026, under [#163](https://github.com/getrunkite/runkite/issues/163).
The [maintenance tracker](maintenance-tracker.md) owns sequencing and acceptance.
Baseline is Admin merge `0380a12ef916fafcac261b0ba3b4e042dcf76828`.

## Finding and decision

The earlier [Admin qualification](admin-dependency-refresh-dec2026.md) observed
Escape dismissal leaving focus on BODY. Header Search buttons opened a controlled
dialog through ordinary callbacks. They supplied no Radix DialogTrigger, while
Radix's default modal close handler expects its trigger reference. The unrelated
thread confirmation has a real trigger and correctly restored focus after Cancel.
Baseline source wiring and Radix Dialog were unchanged during dependency testing;
that record does not establish a dependency regression.

Keep restoration specific to the palette. Layout owns the opening record and
route identity. Header buttons pass their event currentTarget explicitly, while
keyboard opening captures the current focus owner. Capture only when opening;
Cmd/Ctrl+K still toggles, with repeated keydown events ignored. A quick reopen
from transient closing-dialog or BODY focus retains the original outside opener.

The typed close-autofocus callback reaches DialogContent, rather than Dialog.Root.
It prevents the default trigger lookup and restores in Radix's existing delayed
close event. Add no second timer, DOM observer, global manager or forced remount.
An opening sequence rejects stale callbacks before they can consume a newer
record. Each accepted close consumes its record once. Route changes, Layout
teardown, navigation, Docs and sign-out cancel restoration. Theme selection and
ordinary dismissal retain it. A new meaningful focus owner is preserved.

Immediately before focus, the Layout adapter requires an active document and a
connected, same-document, enabled, rendered, focusable target outside hidden,
inert or aria-hidden ancestors. Use the opener, then the explicitly marked visible
Search counterpart, then Layout's main tabIndex=-1 anchor. Use preventScroll.
Keep the generic lifecycle helper free of DOM types so the existing Node-only
test project can exercise it without broadening compiler settings.

## Verification

The unchanged locked dependency installation from the Admin qualification was
reused in a private source copy. No dependency version or compiler gate changed.
The nine new native lifecycle regressions cover ordinary restoration, one-shot
consumption, stale callbacks, quick reopen, route changes, cancellation, newer
focus, unavailable-target fallbacks and absent targets.

- Node 22.19.0 and 26.11.0 each passed all 292 native Admin tests, zero skips.
- Node 22 lint and both production builds passed. All 19 output files were
  byte-identical between the Node builds. The selected bundle is committed to
  the real Go embed directory.
- Go 1.26.12 on macOS arm64 built the production API/auth/session/SQLite/embed
  components into the owned loopback fixture. All 19 actual HTTP asset responses
  matched the candidate file hashes.
- Actual in-app browser checks used desktop 1280 by 720 and mobile 390 by 844.
  Escape, Close and outside dismissal returned to desktop Search. Tab then
  advanced to Toggle theme. Both keyboard shortcuts returned to an unchanged
  filter field. A quick Escape/reopen sequence kept the new palette focused and
  later returned to that field.
- Resizing an open desktop palette to mobile restored to visible mobile Search;
  mobile Close and the reverse mobile-to-desktop fallback also passed. Theme
  selection restored the opener. Navigation reached Threads without returning
  to Search; the explicit Docs item opened the support URL without restoring
  Search. Palette sign-out reached the credential input. Thread confirmation
  Cancel still retained the fixture thread and returned to Delete thread.
- The bounded console read reported zero warning/error entries. The temporary
  Docs tab was closed, theme and viewport restored, and the fixture stopped.
  A separate socket check confirmed its listener closed.

The browser checks do not enumerate every possible event schedule, removed or
disabled DOM element, inactive tab, browser or screen reader. Those conditions
have explicit source guards and lifecycle fixtures where applicable; only the
responsive hidden-opener case has the stated actual fallback observation.
No permanent deletion, agent execution, provider access or production mutation
was part of this check. Authentication used synthetic loopback fixture data.

## Failures retained and lessons

The initial production build caught DOM eligibility code imported by the
Node-only test project, despite passing native lifecycle tests. Moving that
adapter into Layout fixed the boundary; no DOM compiler library or gate was
added. Both initial failed builds remain retained. The first Go harness build
also failed because its owned TMPDIR had not been created; it passed after that
directory was created, without changing production code.

A first Docs test pressed Enter with a fuzzy match highlighted and reached
Recorded policy changes. It did not test Docs. The later check inspected the
filtered choices and explicitly activated Docs. Support guidance now tells
users to check the highlight. The browser's restricted read-only DOM evaluator
also omitted document.hasFocus; reading it there failed. Production focus
restoration itself passed, including the active-document guard.

Private logs, input hashes, per-Node results, complete bundle identities and
served bytes are under
`outputs/runkite-documentation-audit-20261215/search-focus/qualification/` in the
maintainer workspace. Hosted PR/main acceptance and release remain separate.
This source fix does not replace public v0.11.0 or promote a Cloudflare payload.
The completion record below covers merged-source acceptance.

## Hosted follow-up

[PR #165](https://github.com/getrunkite/runkite/pull/165), head
`a8ac0998199afe657448fbc113d1350c79315140`, passed all 19 checks and merged as
`b8b460346ef58a3c295d997ad2d38928c1bb7d39`. A fresh pre-merge read found
no review comments or unresolved threads. Its own
[full CI](https://github.com/getrunkite/runkite/actions/runs/49721051877) passed.

Main qualification is incomplete. The separate
[promptfoo job](https://github.com/getrunkite/runkite/actions/runs/49725972407)
failed the unchanged happy-path fixture after about 514 ms. The
[formatter/provider-fixture follow-up](formatter-refresh-dec2026.md#promptfoo-ordinary-fixture-budget)
retains that run and a controlled slow-fsync reproduction. Main CI is still
running at that snapshot. #163 remained open pending corrected merged-source
acceptance. The PR pass alone did not complete that acceptance.

The repaired fixture merged through [PR #166](https://github.com/getrunkite/runkite/pull/166)
as `380477e0` after all 23 PR checks passed. Its separate main
[promptfoo run](https://github.com/getrunkite/runkite/actions/runs/49733278131)
passed, including actual baseline/scoped receipts. Its full
[main CI](https://github.com/getrunkite/runkite/actions/runs/49733278124)
then passed, along with Review HA, wire, dependency audit, milestone and managed
AG-UI. Search source and embedded assets are unchanged between the two merges.
[#163 closed with completion evidence](https://github.com/getrunkite/runkite/issues/163#issuecomment-7762044073).
The next runtime release and Cloudflare support companion remain separate.
Later Pages run 49738741873 passed actual source/deploy jobs; earlier
49733637707 skipped deploy after a successful source guard. Neither is a new
browser acceptance claim.
