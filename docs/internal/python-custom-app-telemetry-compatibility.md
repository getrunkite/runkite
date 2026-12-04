# A working ASGI listener can still fail inside framework telemetry

Recorded 5 December 2026. Status: unreleased checkout/CI compatibility repair;
local compatibility qualification passed; hosted follow-up remains pending.
This does not change published v0.10.0 packages or the runner's optional runtime
OpenTelemetry dependency range.

## The actual post-merge failure

After [PR #120](https://github.com/getrunkite/runkite/pull/120) merged,
[main CI run 47418942711, job 145342048992](https://github.com/getrunkite/runkite/actions/runs/47418942711/job/145342048992)
failed in the existing **Python runner unit tests** step. The resolver installed
FastAPI 0.165.1, Starlette 1.10.0 and OpenTelemetry API/SDK/exporter 1.46.0.
Uvicorn successfully bound loopback port 8765 and finished startup. `/ping` then
returned HTTP 500 before its handler ran. The decisive exception was:

```text
TypeError: get_logger() takes 1 positional argument but 3 positional arguments
(and 1 keyword-only argument) were given
```

`test_custom_app.py` correctly failed its real-HTTP 200 assertion. Its clean
cancellation check still passed. The failure was not a port collision or a
transient download failure; rerunning unchanged input would not repair this
incompatible resolved combination. Earlier PR checks did not qualify a later
unbounded dependency resolution.

FastAPI's native telemetry calls `opentelemetry._logs.get_logger` with the
module name, version and provider as positional arguments. The installed
OpenTelemetry 1.46.0 signature makes parameters after `name` keyword-only. This
was reproduced independently through the actual loaded example app using
HTTPX ASGI transport, and through Uvicorn/real loopback HTTP. The
[upstream FastAPI implementation](https://github.com/fastapi/fastapi/blob/0.165.1/fastapi/telemetry/_asgi.py)
is a primary source for the call boundary; actual installed source/signature
and failing request are the operational evidence.

## Keep the example's dependency contract explicit

`examples/custom_routes_agent/requirements.txt` records the qualified profile:
FastAPI 0.165.1 and a coherent OpenTelemetry API/SDK/OTLP exporter family
`>=1.45.2,<1.46`. CI consumes this file and runs `pip check`, replacing an
unbounded standalone `pip install fastapi`. Framework native telemetry and the
real HTTP test remain enabled. No expected response, assertion or test is
removed, and no runtime monkey patch is added.

FastAPI remains the application's framework choice. `runkite-runner` requires
Uvicorn to serve ASGI, not FastAPI. The example profile also describes its
co-installed telemetry compatibility; it is not a universal downgrade or upper
bound on the runner's optional `otel` extra for unrelated applications. Existing
users combining these framework/telemetry versions should resolve the full
example profile together and inspect `pip check`, rather than replacing one
package in an otherwise inconsistent environment.

With the same FastAPI 0.165.1 and OpenTelemetry family 1.45.2, actual `/ping` and
`/echo/hello` HTTP checks pass and Uvicorn stops on cancellation. Independent
ASGI requests also return the expected 200 bodies. The dependency consistency
check passes. These local observations use macOS arm64/Python 3.12.15; the
original failure was hosted Ubuntu x64/Python 3.12.16. They do not replace a
fresh hosted full-suite pass.

## Qualification and limits

Evidence is retained under `outputs/runkite-cph04b2-20261205` in the authoring
workspace: actual main job log, exact failing environment installation/signature,
ASGI and real-HTTP red/green logs, compatible family installation and `pip check`.
The tracked example requirements profile was then installed directly, followed
by a successful `pip check`; `python-ci-freeze.txt` records the resolved set.
A child process without loopback permission also retained its EPERM attempt;
that sandbox error is not claimed as reproduction of the hosted TypeError.

All 44 commands extracted from the actual CI Python unit step passed on the
qualified FastAPI/OpenTelemetry profile. The task-owned runner used a CI-like
allowlisted environment with live-service opt-ins unconfigured. It recorded each
command's exit code and duration in `python-ci-full-unit.json`, with full output
in `python-ci-full-unit.log`. Live Postgres/store/vector interoperability checks
and three SDK tests requiring a reachable control plane skipped explicitly.
Those paths are not counted as qualified service integrations. The real custom-
app HTTP/cancellation test ran successfully rather than skipping. This establishes
bounded local compatibility; the original hosted failure remains a failed run
until a new hosted full-suite check passes.
A documentation or Pages deployment cannot repair an already installed Python
environment or published binary.

Revisit the compatibility cap when a newer FastAPI/OpenTelemetry combination
supports the changed Logs API. Resolve the complete family, verify package
consistency, run the real custom-app HTTP/cancellation checks and the full
Python runner sequence, and record actual versions/platforms. A successful
installation alone is not the acceptance condition.
