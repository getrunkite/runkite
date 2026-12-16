# Native interrupt response preservation

December 16, 2026. Fix candidate for [#168](https://github.com/getrunkite/runkite/issues/168).
Baseline is merged dependency source `68c46f37d98a0a20980ea8a306b8eb08a3e0f4a8`.
This is unreleased; public v0.11.0 is unchanged.

## Reproduction and causes

The new real StateGraph regression has 16 scalar/object cases. On the baseline,
eight cases using false, zero, empty string or null fail, with and without an
explicit target. Eight truthy cases pass. The original dependency qualification
also reproduced scalar false on its older graph/checkpoint baseline. This is
not a regression introduced by [#169](https://github.com/getrunkite/runkite/pull/169).

LangGraph 1.4.21's scalar resume path uses truthiness when creating and consuming
resume writes. Runkite passed the caller's response directly to that path.
The public [interrupt-ID map API](https://docs.langchain.com/oss/javascript/langgraph/interrupts)
retains the actual value without changing the graph's response schema.

A second entry point had an independent shape mismatch: input.respond marshalled
the response directly as ResumeCommand, while both existing workers expect an
envelope containing response. The existing command.resume SDK alias already
creates that envelope. Prior input.respond tests established enqueueing without
checking its consumed shape. Fixing only the TypeScript scalar path would leave
this route broken.

The stock approval example also advanced to its synthetic action without using
the decision to branch. It now proceeds only for literal true. Its new retained
preparation counter makes the restart regression detect repeated prior work.
The example sends no email and invokes no external provider.

## Decisions and compatibility

- Keep false, zero, empty string and null as distinct response values. Require
  an own response field; missing or JavaScript undefined is not an answer.
  An absent/null outer resume_command still means ordinary execution.
- For falsy scalars or an explicit interrupt_id, read the saved native interrupts
  with the assignment's existing config, including checkpoint_ref. Reuse that
  state for usage deduplication. A missing/failed lookup is an error for this
  path, even though an ordinary usage-only snapshot remains best effort.
- Use an actual saved interrupt ID, deduplicated across tasks. An explicit ID
  must match; otherwise infer only a single pending ID. Require the qualified
  version's native ID-map format. Never substitute a task ID or emitted fallback
  ID. Ambiguous, missing or unsupported state fails before graph.stream.
- Pass the selected response with public Command({resume: {[id]: value}}).
  This preserves graph data rather than introducing an approved wrapper.
  Ordinary truthy responses and existing native response maps keep their path
  when no explicit target is supplied. Explicit targets apply to truthy values too.
- Normalize input.respond to {response: value}, preserving optional interrupt_id
  and Go's lossless JSON number representation. Missing response fails before
  creating or claiming a replacement run. Existing concurrency/retry guards stay.
- Admin already sends literal true/false through command.resume. Keep its payload
  unchanged. Update the handbook to distinguish graph responses from connector
  approvals and explain that graph code decides whether an action proceeds.
  Try Agent has no parallel-interrupt selector; clients must select an ID or use
  a compatible native response map for that case.

This adds no new authorization grant, exactly-once guarantee or atomic
checkpoint-consumption transaction. Existing assignment/tenant/generation and
backend ownership rules remain necessary. Direct native history is not migrated.

## Qualification

Local checks use macOS arm64, Node 22.19.0/26.11.0, Go 1.26.12, synthetic data,
empty npm configuration and allowlisted child environments.

- All 27 real-graph regressions pass, including exact scalar values, saved state,
  fresh run/generation identity, missing response, unavailable state, stale IDs,
  parallel selection, existing false/null ID maps and sequential interrupts.
- Both supported Node versions pass ordinary runner tests and production builds.
  The corrected full native runner suites pass all 348 cases per Node with no
  skips, including the real-plane AI SDK and packaged strict-mTLS profiles.
  All 58 emitted files match across Nodes; only adapter.d.ts, executeRun.d.ts
  and executeRun.js differ from the baseline output. The new regression is
  explicitly typechecked because the production build excludes tests.
- A private npm tarball is installed outside the checkout. All 27 regressions
  pass against its actual dist bytes on each Node. No registry upload occurs.
- The native SQLite/proxy matrix passes its existing four scenarios plus a new
  real worker-kill/restart denial scenario on each Node. The result contains
  false, one completed preparation, retained input and no synthetic action message.
- Direct PostgresSaver save/load/resume passes for literal true and false through
  a fresh pool/saver on each Node against owned PostgreSQL 17.12. Its loopback-only,
  temporary-data container is removed and absence verified. This does not test a
  production TLS connection, old native schema migration or Postgres worker kill.
- HTTP and WebSocket response-envelope cases pass for false, true, zero, empty
  string, null, string, object and array values, with the target preserved. The
  missing-response case, existing retry/concurrency tests, exact-number cases and
  full internal/api suite pass. A current-source Go CLI build also passes.

An initial explicit test typecheck required correcting the fixture's unknown
config value types. A broader native run also found the isolated AI SDK bridge
example had not been installed. That attempt failed; its logs remain retained,
and the fixture's own locked dependencies are installed for the corrected run.
Do not turn those earlier attempts into passing evidence.

Private receipts, exact input hashes, baseline failures and final results live
under outputs/runkite-documentation-audit-20261215/false-resume in the maintainer
workspace. No new live Python continuation, model-provider access or production
soak is inferred from Go envelope tests or the TypeScript qualifications.

Local documentation checks passed: 79 HTML pages, 4,575 local references and
60 literal Admin help targets have no broken targets. All nine checker tests,
17 site interaction cases and the 188-file heuristic Markdown inventory passed.
The package README update was included in a fresh private tarball and its actual
installed consumer was tested again. Release metadata still matches 0.11.0.
Admin's existing payload is unchanged; updated UI handbook guidance needs no
embedded asset rebuild. External links and live hosts were not requalified.

## Delivery and closure

#169 passed all 22 PR checks with no unresolved threads and merged normally
through the personal account as `68c46f37`. Its separate main acceptance is
recorded in the [ordered tracker](maintenance-tracker.md).

The fix [PR #170](https://github.com/getrunkite/runkite/pull/170) passed all 21
checks with no unresolved review threads and merged as `119e6d64`. Its head
and merge have the same tree. Full main CI `49788091575` and all nine companion
runtime workflows passed on that merge source. [#168 is closed](https://github.com/getrunkite/runkite/issues/168#issuecomment-7770338914)
with the exact-source acceptance evidence.

Pages `49794540011` passed source and actual deploy jobs. Live HTTP/browser
checks and Cloudflare promotion were not performed by this acceptance review.

The package, server and example changes remain unreleased. Website source,
actual Pages deployment and Cloudflare promotion are separate. A source merge
does not repair an installed v0.11.0 runner or retry an uncertain prior action.
