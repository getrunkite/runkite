# Control plane milestone qualification

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: bounded local and uploaded hosted installed-consumer qualification passed under
[RFE #142](https://github.com/getrunkite/runkite/issues/142). This record
joins the eight [control plane hardening slices](control-plane-hardening-plan.md)
at their consuming-client boundary. [PR #143](https://github.com/getrunkite/runkite/pull/143)
merged as `20cb7949` after all 19 checks passed on head `6edcd6d`. Runtime release
remains pending. This is not release qualification or a claim that
published v0.10.0 artifacts contain the unreleased work.

CPH-08 [PR #141](https://github.com/getrunkite/runkite/pull/141) merged as
`5c56189d` on 5 December 2026 after all 19 checks passed on `cad61bf`. Its bounded
Go/race, API, UI/browser and static results remain the evidence for that slice.
That earlier in-app browser pass did not observe filesystem-save completion.
A separate [native Chrome follow-up](browser-evidence-save-qualification.md) under
RFE #144 later saved the actual local file and independently matched server bytes.
That proof belongs to its named browser/source fixture, not this worker milestone.

## The missing counterexample is between working components

Policy tests can pass with a direct API client while a packaged worker uses a
different helper, omits the run generation or caches an old credential. A native
MCP caller can discover a specialist successfully while the specialist's tool
call never crosses the configured connector policy gate. Testing each component
in isolation does not test that chain.

The milestone therefore uses one contract with three consumers: a managed Python
agent installed from a fresh wheel, a managed TypeScript agent installed from a
fresh npm tarball, and a separately installed native LFX MCP specialist caller.
The fixture uses the Supported profile's backend pair: owned PostgreSQL 17 and
Redis 7. Its loopback HTTP and gRPC paths use API-key and runner-token
authentication. PostgreSQL uses fixture trust authentication and Redis has no
authentication, on owned loopback ephemeral ports. Matching the backend pair
does not qualify production TLS, database authentication, RLS or network posture.
Exact source digests, package and database versions, executed cases and cleanup
are recorded below and in the final receipt.

The Python consumer uses its installed LangGraph adapter. The TypeScript consumer
uses its installed AI SDK adapter. Each connector call must use the public helper
inside the actual assigned worker. Importing a helper in the test supervisor or
reproducing its HTTP request would miss the packaging and assignment boundary.
Both consumers must preserve the actual run ID and generation assigned by the
plane. Source-built packages may still report `0.10.0`; their source and artifact
hashes distinguish them from the already published packages.

## One contract, five ordered cases

Each consumer keeps one managed run long enough to cross these transitions. The
fixture controls the policy update, an MCP recorder and the credential source.
Assertions must check returned structured results, retained action evidence and
the recorder's effects, rather than HTTP status alone.

1. **Denied connector:** the installed helper receives HTTP 403 with
   `policy_default_deny` at the connector session gate, before any upstream
   effect. This differs from tool-level pending, which can return a JSON-RPC
   error with HTTP 200 and reason `mandatory_hitl`.
2. **Changed policy:** use the conditional SQL publication API and require its
   `receipt_applied` result on the serving HTTP process before the next call.
   The next installed-helper call must succeed under the changed policy. A
   durable commit alone is not a local apply or fleet-wide reload assertion.
3. **Stale approval:** create a pending action under one policy identity, change
   authority and show that old approval evidence cannot authorize the later
   connector call. The prior pending action remains approved; the next call
   creates a separate pending action under the new revision without an upstream
   effect. A historical vote remains historical.
4. **Rotated credential:** change the fixture's connector credential and observe
   the subsequent accepted request at the exact local MCP recorder. A changed
   configuration value alone is insufficient. Do not expose credential bytes in
   the receipt. This tests the fixture credential path, not Vault or any external
   service's current access.
5. **Uncertain worker outcome:** observe the external fixture effect, kill the
   assigned worker with SIGKILL before completion is durably reported, then Nack
   that original queue lease through the trusted queue API and start a real
   replacement worker. Conservative recovery must retain the original run and
   last action as unknown without a second assignment or effect. This tests the
   recovery consumer after an explicitly triggered queue transition, not the
   timing of an autonomous lease reaper. Unknown does not establish failure,
   success or permission to retry.

The caller must retain its identity and resulting run evidence across these
cases. A fresh run for every step would fail to exercise policy and credential
changes while the same consumer is alive. One owned PostgreSQL/Redis container
pair is shared by the three sequential consumers in each attempt. Unique run
IDs isolate their evidence, and policy content is fully replaced between phases
and consumers. Each complete attempt starts with a fresh owned container pair.

## Langflow owns the surrounding workflow

The native LFX consumer calls the real public MCP boundary and delegates one
specialist to Runkite. That specialist uses the same installed Python worker
contract. The fixture distinguishes its native discovery and invocation from
the managed specialist's connector calls and records both boundaries. After the
uncertain outcome, a native same-ID retry must preserve the native error without
redispatching the specialist. Separate native caller markers record that retry;
the managed worker's markers alone cannot establish it.

Langflow retains its flow, conversation and other tools. Runkite does not gain
authority over every tool in that flow. App-owned loops likewise retain their
continuation, deadlines, idempotency and downstream reconciliation. A transport
disconnect or session deletion is not worker cancellation or rollback.

## Local qualification, 6 December 2026

The strict supervisor's fourth artifact-fresh attempt passed all three consumers
and all five cases. The Go package completed in 12.110 seconds: Python 4.81 seconds,
TypeScript 1.01 seconds and native LFX 5.90 seconds. Each consumer retained one
positive generation, one worker assignment and six original-attempt action rows.
Each recorder observed four effects, including the held final call; replacement
workers produced no further assignment or effect. The final run recovery was
`unknown` with `reconciliation_required`, and exactly one held action retained
an unknown outcome. Native LFX's same-ID retry retained the same terminal error
and independent caller markers without redispatch.

The pass used Go 1.26.11 on darwin/arm64 with CGO disabled, PostgreSQL 17.12 on
Linux arm64 and Redis 7.4.11. The Python consumer used Python 3.12.15 and native
LangGraph 1.2.25. The TypeScript consumer used Node 26.11.0 and AI SDK 7.0.155.
The separately installed native caller used LFX 1.13.2, MCP 1.30.0,
langchain-core 1.8.1 and Pydantic 2.13.5, negotiating MCP `2025-11-25` over
Streamable HTTP. No external model or provider was called.

The freshly built runner packages retained version 0.10.0 but came from the
unreleased working tree based on `5c56189d1f92f8a1224d5fd951ff5a2dae7a96c2`.
Their artifact SHA-256 values were:

- Python wheel: `89c2ae3f62f3546517340dbdd757dd537f6bab32947c3690deb9963989777ffd`.
  All 35 installed Python runtime files were checked against the fresh wheel.
- npm tarball: `6d70357d477a170553f177f013ad2213e91ccbe23e98de87b656931982a6a5a4`.
  All 59 packed TypeScript runtime files were checked against the built distribution.

The supervisor validated the complete receipt schema, case membership, unique
consumer/run identities, exact effect/assignment/action counts, native LFX pins
and unknown disposition. It also compared captured source and installed/copied
runtime bodies again after execution. The 1,195-input source snapshot SHA-256 is
`b4a32d14e678de1fc111e14041a02167a472471574e83feb760306918df54303`.
The native client and component hashes remain in the receipt. These checks bind
the result to the captured inputs, not a future build or a mutable version label.

Maintainer evidence is retained under
`outputs/runkite-milestone-20261205/attempt-4`. Its `report.json` records `pass`
and an empty cleanup-failure list. The supervisor confirmed removal of its owned
PostgreSQL and Redis containers. The SHA-256 of `milestone-receipt.json` is
`3ed6cee811937fdff90d97cf65cef41f2b3f8df526f71f8125c02953cc40f129`.
The package build/install and Go logs are retained beside those receipts. The
directory date is the UTC start date; local execution completed on 6 December.

Use a separate installed native caller environment and a new output directory:

```sh
python3 scripts/qualify-control-plane-milestone.py \
  --python /path/to/python3.12 \
  --node /path/to/node26 \
  --go /path/to/go1.26.11 \
  --langflow-python /path/to/pinned-lfx-environment/bin/python \
  --output-dir /path/to/new-owned-output
```

The supervisor builds and installs the runner artifacts, owns the local backend
containers, then invokes `go test -v ./test/e2e/milestone -run
'^TestControlPlaneMilestone$' -count=1 -timeout=8m`. It must validate the receipt,
unchanged inputs and cleanup before reporting success. Directly running that Go
test without its explicit fixture configuration skips the consuming contract.
The Ubuntu 24.04 workflow runs this supervisor with fresh artifacts and retains
the sanitized receipts. Its later verified hosted result is recorded below.

Ten supervisor regression tests and six native LFX guard tests also passed.
Scoped Go lint reported zero issues. The Admin help-only change passed all 283
UI tests, lint with zero errors and 16 inherited warnings, and TypeScript/Vite
build. The resulting embedded JavaScript is `index-rDE5jmh5.js`. Those UI checks
do not supply filesystem proof. The later
[CPH-08 native Chrome Save qualification](browser-evidence-save-qualification.md)
under RFE #144 records that separate actual-file observation.

## Uploaded hosted qualification and startup repair

The [hosted milestone job](https://github.com/getrunkite/runkite/actions/runs/47557214984/job/145790089348)
passed on PR #143 head `6edcd6d27bdb9aa66b22228584e1d12843722b29`.
GitHub tested synthetic merge commit
`f8ec26bccba09781f58babd46b1db6fb7b3c52fb`, not a completed main-branch merge.
The uploaded artifact `15948293071` was downloaded and independently checked,
rather than inferring the result from the job's green status.

Its strict receipt passed all three consumers and five cases. Each retained four
effects, one assignment, six connector actions, a positive generation and unknown
recovery. Owned-container cleanup had no failures. The test completed in 17.84
seconds (Go package 17.854 seconds): Python 5.56, TypeScript 1.99 and native LFX
10.29 seconds. The hosted environment used Go 1.26.11 linux/amd64, CGO disabled,
Python 3.12.16, Node 26.13.1, PostgreSQL 17.12 and Redis 7.4.12. Native LangGraph,
AI SDK, LFX and MCP remained 1.2.25, 7.0.155, 1.13.2 and 1.30.0 respectively.

The hosted source snapshot SHA-256 was
`4753a5e5206828c0fc5c60d8e4eb4b52329818ca7f847b88a3685fa156bdae06`.
The wheel SHA-256 was
`e28b434b5b2e55537bd717c5cf89c87b1da9d9924b57954ac61b3665ac977588`,
with 35 runtime files verified. The npm tarball SHA-256 was
`d7590d1237dd90fb631b2c32bbe79204657bcb0d8f17b8e6c9fd1f08c40c58cf`,
with 59 runtime files verified. Both source-built packages retained version
0.10.0. The uploaded receipt SHA-256 was
`4d9dce6ed623d3269af089383925e463a32cde33bd6cbac618c80625d8ccde31`.
Evidence and independent checks are in
`outputs/runkite-milestone-20261205/pr143-hosted-6edcd6d`.

The first hosted failure occurred at PostgreSQL version acquisition, before
consumer packaging or execution. A held-bootstrap reproduction showed the old
Unix-socket readiness probe could succeed while the final TCP SQL listener still
refused connections for five seconds. The original failing command's stderr was
not retained, so that exact historical mechanism remains an inference from the
reproduced bug. Commit `02e001a` replaced readiness/version acquisition with a
bounded actual TCP `SELECT version()` on the milestone database. Twelve
supervisor regression tests passed, including two startup regressions. A fresh
local three-consumer run then passed with cleanup complete; its source snapshot
was `f5e0014b0d6565c2d1943ab98f4b7c3ad507d9aa81a97e4fe16d92b4917f4719`.

The next hosted run on `02e001a` passed TCP startup and package checks, then hit
the unchanged eight-minute Go-command timeout without a consumer receipt. The
Go output was not uploaded, so compilation versus runtime cause remains
unresolved. Diagnostic commit `6edcd6d` retained the controlled Go log and
structured command/elapsed information. It did not increase deadlines, add a
test retry, prewarm the build or weaken a gate. The next hosted attempt passed
in two minutes fifteen seconds overall. Preserve both failures and this narrower
success; a later pass does not explain an unobserved earlier timeout.

The milestone job is verified. The separate Full CI API-package run on `6edcd6d`
subsequently reached Go's default ten-minute package deadline. Log review found
687 completed root-level passes, with reported durations summing to 599.57
seconds; the next `TestWebSocket_RunCancel` had about 0.196 seconds before the
global deadline. No earlier assertion failure was observed. These timings do not
establish a product cause. One same-commit rerun with the unchanged test set and
deadlines passed: [Full CI attempt 2](https://github.com/getrunkite/runkite/pull/143/checks),
job `145913395644`,
ran from `2026-12-06T02:02:24Z` to `2026-12-06T02:35:33Z`, and aggregate `test`
job `145922680228` passed. A fresh download of that successful log confirmed the
main API package passed in 467.414 seconds, with later API smoke runs of 6.534,
1.484 and 1.084 seconds and zero `--- FAIL` markers. Test sets and deadlines were
unchanged; no security gate was relaxed. The original timeout's throughput cause remains
unresolved. The browser Save result remains a separate qualification, not an
explanation of this CI failure.

All 19 checks passed on exact head
`6edcd6d27bdb9aa66b22228584e1d12843722b29`. PR #143 merged as
`20cb79493ad1aa1313174aef230ad2caabb39e1b` at `2026-12-06T06:01:53Z` through
personal account `sharanharsoor`. Runtime release remains separate.

## Failed attempts and lessons

Earlier attempts found fixture boundaries rather than a passing milestone. A
resolved venv-interpreter symlink discarded its environment identity, and an
inherited host CGO/toolchain mismatch prevented the Go test from starting.
Preserve the selected venv interpreter path and require the exact local Go
toolchain with CGO disabled for this profile.

Development runs also exposed a missing preview principal and canonical case
ordering, a missing TypeScript `runner_kind`, and a wrong expectation that a
mandatory approval would return the session-gate denial reason. Use the actual
conditional publication and installed consumer contracts instead of weakening
their validation. Finally, failed-run cleanup could wait on a deliberately held
operation; settle that owned failed run before closing the fixture. Keep the
failed logs and run the complete artifact-fresh supervisor again after repairs.

## Remaining gates and scope limits

Uploaded hosted milestone qualification passed on the exact source above;
PR #143 merged as `20cb7949` after all 19 checks passed. Runtime release remains
pending. The earlier development three-consumer pass is not
substituted for the strict artifact-fresh result above. CPH-08 filesystem-save
completion passed separately under RFE #144 in the named native Chrome fixture;
other browsers and environments retain their own qualification boundaries.

The supervisor selects Go 1.26.11 with `GOTOOLCHAIN=local` and `CGO_ENABLED=0`.
This native consuming profile does not run the race detector. Separate real
provider and race qualification retain their own source and environment bounds.

No live external model, provider or cloud service is part of this contract. It
does not qualify multi-replica rollout, another SQL backend, native Langflow UI
rendering, production secrets, filesystem power loss or continuous network
isolation, production TLS/database authentication/RLS or autonomous queue
lease-reaper timing. Keep per-process Security
posture qualification **Unknown** unless a
separate deployment observation supports another state. A maintainer fixture is
not independent assessment under RFE #52 or a comparative security ranking.

## Decisions to retain

Use a common contract with real installed consumers rather than duplicating
the policy evaluator in language-specific mocks. This is slower but can expose
an old packaged helper or stale assignment context that unit tests cannot see.
Keep upstream observation separate from the plane's response: the system can
lose the response after an effect, which is precisely why recovery must not
invent exactly-once business execution.

The qualification fixture intentionally owns policy writes and worker crashes.
It is a disposable test, not a support command to point at a live deployment.
Preserve failure evidence and rerun the complete contract after a repair. A
later passing attempt narrows the claim to its exact source and environment;
it does not erase the failed boundary or qualify a later build automatically.
