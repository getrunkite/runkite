# API fixture qualification, December 14, 2026

Tracking: [RFE #146](https://github.com/getrunkite/runkite/issues/146).
Scope: test fixtures and qualification evidence. No production source, migration,
HTTP contract, dependency pin, race flag or CI timeout is changed.

## Repeated budget exhaustion needs a measured repair

The first corrected PR #149 full suite exhausted the API package's default
600-second budget after 685 top-level passes and seven skips. Its unchanged
retry passed. The first [PR #150 full suite](https://github.com/getrunkite/runkite/actions/runs/49294515858/job/151670261672)
then exhausted the same budget after 681 top-level passes and seven skips.
The named admission test had begun only 194 ms before the alarm, while
initializing its SQLite state. Neither report established an assertion failure,
a race, a defective vector/admission route or a Go compiler regression.

Keep the 600-second package budget, race instrumentation and all test assertions.
Do not spend further hosted runs guessing that the same source will be faster.

A local probe exercised the actual `newTestEnv` helper twenty times with the
race detector. It took 5.63 seconds; 73.36% of CPU samples were attributed
cumulatively to `SQLiteStore.Init`. This measured repeated fixture migration
work as a useful optimization target. It does not explain every second of the
hosted package runtime.

## Use independent real databases, not shared mutable state

The common API helper now builds one pristine file-backed SQLite database per
test process using the production `New` and `Init`. Before publication it checks
that agents, threads, runs, policy rows and policy identity are absent, checks
successful close, rejects a remaining nonempty WAL, and reads the complete main
database into an immutable Go string. Initialization errors are cached and
reported outside `sync.OnceValues`; a test cannot leave a half-initialized cache
through `Fatal` or `Goexit` inside the once closure.

Every fixture writes an exclusive mode-0600 copy inside its own `t.TempDir`,
opens a new real Store and calls production `Init` again. It owns its connection,
transactions, writes and cleanup. The store closes before directory removal.
There is no shared live database, driver hook, raw connection escape, mutable
seed slice, checked-in database or hardcoded migration stamp.

This changes the common API fixture from in-memory SQLite to file-backed WAL
SQLite. That tradeoff is explicit: ordinary API behavior tests reuse a known
empty current schema and exercise real file/WAL behavior instead of repeating
all cold DDL for every case. Dedicated SQLite cold migration, legacy healing,
downgrade, conformance and constructor-pragma tests are unchanged. A separate
cold in-memory HTTP smoke test retains the default backend path. Other API
fixtures that explicitly create their own store are unchanged.

The seed is generated afresh from this test binary's migrations, never from
production data or a historical artifact. Guards verify private copies, actual
Store foreign-key rejection, isolation when the same logical IDs are written
to different copies, fresh first policy lineages, no seed contamination after
writes, and parallel write/read isolation. Future migrations that introduce
application identities or seeded records require reconsidering these guards;
a copied schema must not silently become a shared authority source.

The concurrency guard uses explicit goroutines with buffered results, a bounded
context and a join before assertions/cleanup. Its first reviewed version used
parallel subtests waiting for four admitted siblings, which could deadlock with
`-parallel=1` or a small CPU quota. That uncommitted version was replaced before
publication. The corrected guards passed five repeats with
`GOMAXPROCS=1 -parallel=1` under the race detector.

## Own client work through teardown

The first broad local API race run reached 1,186 passing cases and 24 skips,
then reported a real fixture race. An MCP client's standalone SSE reconnect
worker was still reading `http.DefaultTransport` while the next policy-preview
test installed its intentional global no-network trap.

The MCP fixture had closed server connections but had not closed the SDK client
session. In the cached SDK, reconnect work uses a transport-owned context and
can outlive the caller's Connect context and server stream. The fix captures
the httptest server's owned base transport, closes the session after assertions
and before server teardown, and sends the tenant-b expiry probe through the
unwrapped owned client. Its caller header is not replaced with tenant-a.
The policy preview trap and security assertions are unchanged.

The two-test sequence reproduced the race before the fix. It passed ten
race-enabled repeats after the ownership repair. Closing the client alone is
not assumed to join every background worker; the immutable owned base also
removes the later global lookup.

## Local evidence and qualification limits

Measurements used Go 1.26.12 on macOS arm64, `-race`, an installed macOS 15.4
SDK selected only for the command, a direct compiler path, and
`-ldflags=-w` to avoid the local CLT/shim debug-symbol lookup failure.
Both before/after probes used the same setup. Default SDK27 linking and shim
cache attempts had failed before tests ran; those were local toolchain
environment failures, not application failures. No global SDK or compiler
configuration was changed.

- The identical twenty-fixture probe fell from 5.63 seconds to 0.57 seconds,
  including one full seed migration. This is a bounded local comparison, not
  a production speed claim or a prediction of hosted Linux runtime.
- All 381 SQLite cold migration/conformance test cases passed under the race
  detector, with zero skips. Counts include subtests.
- Five repeated fixture-guard sets passed under the race detector with one
  logical CPU and `-parallel=1`.
- The isolated MCP/policy pair passed ten race-enabled repeats after reproducing
  the original race.
- The final broad local API race run passed 1,183 test cases with 24 explicit
  skips in 197 seconds. Counts include subtests. External-service cases were
  skipped without their configured test services; this does not establish
  hosted Postgres/Redis or other backend qualification.
- Hosted Linux/backend acceptance must qualify the next committed batch
  separately. No earlier source-head result is silently transferred.

Private profiles, diagnostic source probes and logs are retained under
`outputs/runkite-go-security-20261214/`. The temporary profiling test was removed.
The [promptfoo deadline record](promptfoo-deadline-qualification-20261214.md)
preserves the other fixture repair in this qualification batch. Published
v0.10.0 bytes and old candidate receipts remain unchanged. PR #147 stays draft;
no tag, runtime publication or Cloudflare deployment is part of this work.

## Decisions to remember

A growing suite can exhaust a package budget while its individual tests still
pass. A stack trace names the test interrupted by the alarm, not necessarily the
cause. Profile the setup path before changing it, preserve cold coverage when
reusing a schema, and measure the backend change as a whole.

Database isolation includes data, identifiers, connection settings and file
lifetime. Client cleanup includes background work and the resources it reads.
A green focused test does not establish that the next test's global trap is
safe from a previous fixture's surviving worker.
