# What can coding task counts tell us?

December 18, 2026 | Admin source after v0.11.1

## Decision

Keep a local, opt-in exercise in [Playground](../admin.md#coding-activity).
Defer automatic coding-tool reporting. We have a testable question for a
pilot, but no demonstrated need to collect developer activity.

Suppose a check fails and the next check completes. Reverse the order.
The two summaries are identical. The [regression test](../../admin-ui/src/lib/codingActivity.test.ts)
makes this ambiguity explicit. Counts can tell a developer to look up a
failure or missing result before handing off work. They cannot tell a
reviewer which change passed, whether a check was retried, or what to
approve. Zero failures could mean no checks ran.

## Why keep this separate?

| Option | Tradeoff |
| --- | --- |
| Read editor logs or install hooks | A raw event might already contain prompts, source, path names, arguments, output or credentials by the time a filter sees it. Avoid that input altogether. |
| Reuse [durable run usage](../../internal/api/run_usage.go) | That API requires a current run binding and an isolated workload. A manually counted edit has neither. Fabricated runs would make spend and operational history misleading. |
| Emit spans to an existing exporter | Operators choose the trace destination. That choice cannot authorize collecting a developer's work or forwarding it to the same recipient. |
| Count explicit selections in Admin | Users can inspect the exact fields before deciding if the information helps. Counts are voluntary, incomplete and easy to misclassify. Keep them out of Review, Audit, Spend and operation history. |

## Data lifetime and authority

The [screen](../../admin-ui/src/pages/CodingActivity.tsx) starts off even
when opened with query parameters. **View example** opens an immutable
six-task example. **Start local preview** starts a fresh manual tally.
Both require an explicit click. Stop before changing modes. Neither choice
grants permission to monitor a tool now or in a future release.

The [reducer](../../admin-ui/src/lib/codingActivity.ts) keeps three
activities (read, edit, check) crossed with three outcomes (completed,
failed, unknown). Each manual press adds one. Unknown keys cannot create
new counters. The 100-task ceiling applies across all cells. It gives
the exercise a stopping point without requiring an event list. The
visible JSON projects the mode and the nine counts from named fields.
There is no user, tenant, repository, model, tool or session identifier,
timestamp, free text, file import, clipboard operation or upload.

A 15-minute deadline bounds one walkthrough. It is local UI state and
never enters the report. Adding a task cannot extend it. A timer closes
the preview, with a second check on visibility changes and input because
a suspended browser may delay a timer. Leaving the route discards the
component. Page hide and persisted page restore also clear the preview.
No report is written to disk or browser storage. Clearing removes the
tally from the application. It cannot erase screenshots, browser memory
or copies someone made. Ordinary Admin authentication, static files and
intentional documentation navigation still use the network.

## How to evaluate it with a pilot

1. Show the example without requesting a real transcript. Ask which
   result someone would inspect before handing off a change, and why.
2. On a blank table enter one failed and one completed check. Clear and
   reverse them. Ask whether the same next step is still justified.
3. Ask what decision this changes compared with looking at the original
   results. Ask who, if anyone, should receive a summary. Capture feedback
   separately with consent. This screen collects no feedback.
4. Stop here if participants need code, identity or order to act, or if
   the counts add no value. Do not silently broaden the schema.

Before considering a live pilot, document a concrete decision and a
willing participant. Require separate revocable consent per tool and
workspace, a source that emits only allowed categories, and an exact
destination the participant can inspect. Restrict the receiver by tenant
and authorization. Bound bytes, rate, retries and retention, provide
deletion and test withdrawal during delivery. Reject unknown fields and
destinations without logging rejected payloads. Even small counts can
identify a person in a small group. Do not rank developers with them.
These are conditions for future design. There is no live adapter or
receiver in this change.

## Reproduce the checks

1. In `admin-ui` run `npm ci`, `npm run lint`, `npm test` and `npm run build`
   with npm 10.9.2. Rebuild the plane to embed the new assets. Use the
   [local Admin instructions](../../admin-ui/README.md) or the isolated
   [browser fixture](operator-timeline.md#reproduce-and-verify) alongside
   its required timeline observations.
2. Open `/admin/coding-activity?mode=manual&check=3`. Confirm the preview
   is off. After the Admin shell loads, watch network and storage. Open
   the example, inspect the fields, stop, and start manually. Expect
   nine zero counters. Enter a completed read and edit, a failed check
   and an unknown check. Confirm the exact four increments in JSON.
3. Reach 100 using the keyboard. Confirm that all nine inputs stop,
   focus moves to the limit message and clearing returns focus to the
   original launcher. Check reload, navigation away and Back, page
   transitions and expiry with focus both inside and outside the tally.
   Verify no traffic or storage changes while counting and inspecting.

Local qualification used Chromium on Linux arm64 with synthetic SQLite
records at widths from 320 to 1440 pixels. The example, manual counts,
limit, focus, navigation and browser-clock expiry passed. Simulated
persisted page transitions exercised the cache handlers. The session
observed zero additional requests and zero Web Storage writes during the
exercise. The JSON view uses a system font because a lazily loaded font
otherwise caused a request when opening the report. The embedded browser
fixture also confirmed unchanged investigation records. No live editor,
production data or participant study was involved.
