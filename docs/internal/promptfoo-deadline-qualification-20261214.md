# Promptfoo deadline qualification, December 14, 2026

Tracking: [RFE #146](https://github.com/getrunkite/runkite/issues/146).
Scope: test qualification only. The provider, receipt implementation, production
timeouts, dependency graph and security gates are unchanged.

## What happened after the security prerequisite

[PR #149](https://github.com/getrunkite/runkite/pull/149) passed all 21 checks
on head `e3e1706e9963a7cc79b68f17e43fc9b128dc6e94`, then merged through the
personal maintainer account as `4b21358adffe3ceba6afbf4b1f7349035b81925b`.
The merged tree `0e0724c51e5cfa03308a6588ab5bd2053a355de0` matched the qualified
head and synthetic merge candidate exactly.

The [first corrected full suite](https://github.com/getrunkite/runkite/actions/runs/49281226066/attempts/1)
reached the API package's default 600-second limit after 685 top-level passes
and seven skips. The named vector test had started only 52 milliseconds before
the alarm, while initializing its SQLite fixture. No earlier assertion failure
or race report established a vector-route defect or Go regression. The unchanged
[full-suite-only retry](https://github.com/getrunkite/runkite/actions/runs/49281226066/attempts/2)
passed in 33 minutes 36 seconds; the other 19 successful source-head checks were
retained. A narrow local vector check skipped without Postgres and was not
counted as a pass. The first timeout remains evidence of an intermittent
qualification limit, not a diagnosed and repaired runtime defect.

Main's automatic [promptfoo check](https://github.com/getrunkite/runkite/actions/runs/49292285161/job/151662541437)
then passed its dependency audit but failed two provider deadline tests.
Both configured a 60 ms total deadline and assumed durable receipt persistence
would finish before it expired. The observed response was
`Runkite intent could not be durably saved; no create was sent`.
That is the provider's intended safe behavior when the deadline expires during
receipt publication. The tests had not reached the stalled network stage.

The remaining unfinished main CI/race workflows were intentionally cancelled
after this known failure, before preparing the focused follow-up. Those
cancellations are not passes. PR #148 and the draft PR #147 remain queued.
Public repository access and Actions execution do not establish a Support
appeal decision or authorize release promotion.

## Repair the test phase, preserve the execution contract

Keep the total deadline before receipt persistence. Moving it after fsync
would change the production budget and weaken the existing boundary.

The tests instead substitute a controlled AbortSignal only for the configured
60 ms total timer, using a test-scoped mock of the existing native timer factory.
Other timer values, including the 20 ms request timers, still use Node's native
implementation. A recorded factory call confirms that the production provider
requested the total timer.

The stalled-fetch test waits for the actual POST fetch callback. The stalled-body
test waits for `ReadableStream.pull()` with `highWaterMark: 0`; stream construction
or an eager prefetch would not prove a read had started. Each test verifies that
the active request is unexpired, triggers total expiry, then requires the same
request signal to become aborted immediately. A ref'ed 500 ms watchdog bounds
settlement from that explicit expiry. A separate setup watchdog allows real
receipt I/O to finish before the intended network phase. Neither watchdog changes
the provider's configured deadline.

Both tests still require an unknown outcome, a recorded creation attempt and
exactly one POST. The body test also verifies reader cancellation. Finally
blocks abort and drain the invocation before fixture teardown. Static timer
mocks remain scoped to serial tests in this process; future same-process
concurrency must preserve that isolation.

An added predispatch regression saves a real intent first, then invokes execution
with an already expired total signal. It requires zero network calls, no creation
attempt and an unchanged receipt. It does not leave an asynchronous save running
after an immediate cancellation result.

## Verification and limits

Local checks on Node 26.11.0:

- The original two tests reproduced the hosted failure when real file syncs were
  delayed by 80 ms in a private diagnostic process.
- The repaired three deadline tests passed under the same injected I/O latency.
- All 33 provider and installed loader/scheduler tests passed without injection.
- Private mutation checks detected loss of total-to-request signal propagation,
  a body read that ignored abort, and removal of the predispatch deadline guard.
  These diagnostic mutations were isolated copies, never working-tree changes.
- Production provider/receipt files and the package manifest/lockfile are unchanged.

The real CLI baseline/scoped profiles and hosted acceptance must qualify the
follow-up commit separately. Earlier passing receipts bind their older source.
This test repair does not attest production deployment, live model behavior or
arbitrary promptfoo strategies. Private diagnostic logs are retained under
`outputs/runkite-go-security-20261214/`.

The [API fixture follow-up](api-fixture-qualification-20261214.md) records the repeated hosted package-budget failure, measured setup repair and client-transport race found during the broader local qualification. No timeout, assertion or race gate is relaxed.

## December 16 ordinary identity fixture follow-up

The controlled 60/20 ms deadline cases above remain unchanged. A later main
run failed the ordinary happy-path identity case, which still imposed a 500 ms
total budget on real durability barriers. The
[formatter/provider-fixture record](formatter-refresh-dec2026.md#promptfoo-ordinary-fixture-budget)
retains that failure, the same missing-output assertion reproduced under
controlled sync latency and the test-only budget correction matching native
qualification. The original deadline cases also passed under that latency.
This later result does not identify the hosted machine's exact latency source.

## Lessons to revisit

A matching source tree does not promise a repeatable wall-clock test result.
Tests should establish the phase they intend to exercise before injecting a
failure, while retaining separate coverage of earlier safe exits. Durable I/O
belongs inside the production deadline even when it is inconvenient for a test.
A retry can provide consuming evidence without explaining an earlier timeout;
preserve both results and keep that distinction explicit.
