# A Vault token observation is not a database login

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-06B under [RFE #131](https://github.com/getrunkite/runkite/issues/131).
CPH-06A merged in [PR #130](https://github.com/getrunkite/runkite/pull/130) as
`9797051d` after all 18 hosted checks passed. This follow-up has separate
qualification. Runtime release remains deferred.
CPH-06B merged through [PR #132](https://github.com/getrunkite/runkite/pull/132)
as `e15f604a` after all 18 hosted checks passed. The separate
[isolated real Vault qualification](vault-live-qualification.md) under
[RFE #133](https://github.com/getrunkite/runkite/issues/133) passed final frozen-source
14-case race and actual Admin/Review browser runs on Linux arm64, Go 1.26.11 and
Vault 2.2.2. The corrected hosted Linux amd64 race job also passed all 14 cases
with the matching executable-input digest. PR #137 merged as `4a952fd5` after all
18 checks passed. Runtime release remains pending.

## The missing evidence

A saved binding identifies configuration. An old lease describes lifecycle.
Neither tells an operator whether the management token currently mounted for
that registered Vault provider can perform even its inspection requests. The
issued database username/password are deliberately ephemeral and are not in the
lease ledger. Testing that old database login from its cleanup record is therefore
not an available operation.

This slice implements a narrower, explicit check of one captured management token.
It returns a historical receipt, while `health.access_verification` and the
receipt's `database_access` both remain `unverified`. No database credential is
issued or tested. No lease lookup, renewal or revocation is requested.

## Exact operation and authority

Only a verified identity with explicit Admin authority can POST
`/admin-api/credential-leases/{id}/check-provider?tenant_id=...`, including in
open or legacy compatibility deployments. Admin-cookie requests also need CSRF.
The bounded schema-1 body contains only `expected_binding_revision` and
`expected_profile_revision`. Duplicate, unknown, missing or oversized input is
rejected. The lease is an existing tenant-owned anchor to the exact retained
provider registration. A missing historical revision never falls back to a new
active provider with the same name. Review has no trigger and receives no
management-token availability or receipt projection.

Required durable audit intent precedes token resolution and network work. Missing
or failed audit refuses the check. A separate sanitized result event records the
outcome. If that write is unconfirmed, HTTP 503 preserves any receipt, because an
audit failure cannot undo the requests that already happened. A lost HTTP response
is not a reason to repeat the check automatically. Audit records are evidence of
this operator action, not authorization for a tool call.

The fixed protocol uses the same captured token and registered namespace for:

1. `GET /v1/auth/token/lookup-self`. Validate the returned identity against the
   captured token internally. Require a supported service token and reported
   unlimited uses before the second request. No token ID, accessor, policies,
   identity metadata or raw provider body leaves the check.
2. `POST /v1/sys/capabilities-self` with four server-derived paths: the registered
   issuance path and the supported lease lookup, renewal and revocation paths.
   Return only fixed operation names with `not_observed`, `reported_present` or
   `reported_missing` outcomes. Never return the paths or send a caller's paths.

Vault's [token self-lookup API](https://developer.hashicorp.com/vault/api-docs/auth/token#lookup-a-token-self)
returns information about its caller. Its
[capabilities API](https://developer.hashicorp.com/vault/api-docs/system/capabilities-self)
reports path capabilities but does not evaluate parameter-level constraints.
Thus token acceptance and reported capabilities do not prove that a real issuance,
renewal, revocation or database request would succeed. A denied self lookup is
not promoted into proof of an invalid token, missing lease or broken database.
Partial observations stay visible if the second request fails.

## Opt in without changing lifecycle behavior

Each registered credential binding may add:

```json
"provider_verification": {
  "token_use_policy": "unlimited",
  "destination_policy": {
    "name": "vault-inspection",
    "revision": "1",
    "schemes": ["https"],
    "allowed_hosts": ["vault.example.com"],
    "allowed_ports": [8200],
    "allowed_private_cidrs": ["10.20.30.40/32"],
    "proxy_mode": "direct"
  }
}
```

This is an explicit operator contract, not detection of the token's properties.
[Vault token use counts](https://developer.hashicorp.com/vault/docs/internals/token)
can decrement on authenticated requests. If the contract is wrong, even the first
self lookup can consume a limited use. Stop on a reported limited-use token, but
do not promise the check can prevent that initial consumption. Do not use a
separate checker token and claim it verified the runtime token.

Absence leaves verification disabled. Null, misspelled, duplicate and incomplete
verification configuration fails closed. HTTPS and an explicit destination policy
are required. No insecure public test switch is added. The separate verification
profile fingerprints its protocol, existing binding revision, destination policy
identity and token source reference. It does not change existing lifecycle binding
hashes or replace lifecycle transports.

The client reuses the destination guard through trusted bootstrap factory
injection. Credentials cannot import the connector package because the connector
already depends on credentials for token exchange. This avoids a package cycle
without weakening the established guard. Every request must retain the exact
registered HTTPS origin; DNS answers are all checked before a validated IP is
dialed. TLS still checks the hostname. Proxies, redirects, keepalive replay and
HTTP/2 retries are excluded. Loopback/link-local/metadata destinations stay denied;
private destinations require explicitly permitted narrow CIDRs. This protection
covers this verification client only, not all existing Vault lifecycle traffic.

## Snapshot and clocks

Capture one token after start audit, use it for both requests, then reread its
private source and compare bytes before finishing. Changes or unavailable
revalidation mark the receipt superseded. Recheck the immutable lease owner and
binding relationship as well. The HTTP server captures one atomically installed
manager. A different manager at response assembly is reported separately as
`serving_context: superseded`;
the immutable provider receipt remains identical to its result audit.
Pre-audit rejections report `audit_state: not_started`, rather than inventing
a recorded event.
Metadata/CAS updates alone do not invalidate the separate management-token check.

A random `snapshot_id` identifies this check's captured material. It is not a
durable secret generation, a reusable fingerprint or a claim that another check
used the same token. The receipt binds that snapshot to exact binding/profile
revisions and start/completion times. Evidence expires within 60 seconds and is
bounded by reported token expiry. The time limit bounds observation age, not
future validity. Remote ACL changes, rotation after completion and an A-to-B-to-A
file change between samples are not continuously observed.

There is no shared latest-result cache or lifecycle write. Each receipt is an
immutable historical event, so a slow old check cannot overwrite a newer health
result. Admin holds it only in route/request-bound component state. Navigation,
authentication loss, refresh or a lifecycle mutation clears it; late responses
cannot replace the new route's evidence. GET does not reread token files to label
a receipt current. Restart/fleet observations are not inferred from one process.

## Bounds and failure cases

Allow one check in flight per binding revision and four globally per manager.
The binding cooldown is 60 seconds, including failures; return 429 with
`Retry-After: 60`, with no queued or automatic retries. Network time is at most
10 seconds across both requests. Bodies are capped at 64 KiB each, and audit and
post-request revalidation have separate bounded cleanup contexts.

Secret-bearing, wrapped, duplicate-key or malformed provider responses are not
replayed or returned as diagnostics. A timeout means the requested observation
was not established; it does not undo a request Vault may have processed. A 403
capability query does not erase a previously accepted self lookup. Missing or
future UI schemas render provider evidence unavailable without hiding lifecycle
history. All downstream credential access stays unverified.

## Qualification and remaining gates

Bounded local qualification passed on 5 December 2026. Receipts, hashes and logs
are retained under `outputs/runkite-provider-verification-20261205` in the
maintainer workspace:

- Native macOS arm64 Go 1.26.11 with CGO disabled passed `./internal/... ./cmd/...`.
  Optional external backend fixtures do not establish live backend coverage.
- Linux arm64 Go 1.26.11 with CGO enabled passed scoped race tests across
  credentials, API, connector destinations, configuration and startup. Scoped
  Go lint reported zero issues across all five packages.
- Fourteen new core test groups cover the fixed protocol, exact registration,
  one captured token, private-file validation, rotation/expiry, partial/malformed
  responses, body/deadline limits, mandatory audit and concurrency/cooldown.
- Network/config/startup qualification passed twelve new top-level cases plus
  existing destination regressions: actual TLS over `net.Pipe`, complete DNS
  validation and pinned dialing, rebinding, private ranges, exact origins,
  proxies/redirects/reuse exclusion, strict configuration and token-free startup.
  Cancellation covers stalled headers and body reads even with a detached caller.
- Actual authenticated HTTP route tests passed strict Admin, cookie CSRF,
  Review rejection, foreign tenants, required start/result audit, typed preflight
  failures, no provider work on GET/HEAD, unchanged lifecycle rows and redaction.
  Manager replacement keeps the returned provider receipt equal to its result
  audit and reports the serving-context change separately.
- All 249 Admin tests passed, including 21 new provider parser/controller/
  transport/render regressions. Lint/build passed with the inherited 16 lint
  warnings and bundle-size warning. The actual embedded `index-6cWmKo6s.js`
  was exercised against a real local Go/SQLite server and a synthetic TLS Vault
  response fixture. Explicit consent/check returned token acceptance and mixed
  capability results, with database access unverified. Refresh cleared the
  receipt without another provider request. A second manual attempt returned
  429 without an automatic retry. Review made zero Admin API requests and had
  no provider control or receipt. Fixture shutdown confirmed two synthetic
  provider requests, two audit events and unchanged lifecycle metadata.
- All 80 OpenAPI contract tests and 178 registered routes passed. Static links,
  site interactions and Pages helper tests passed as recorded with the source.

Independent review caught three root API reporting defects before publication:
a late manager check rewrote an already-audited receipt, pre-audit rejection
incorrectly reported a recorded event, and early 503 responses did not match the
published envelope. Regression tests now compare receipt/audit data, require
`not_started` for rejected work and exercise the typed early failures. A network
self-review also found cleanup cancellation needed to cover a detached request's
full body lifetime. The new transport wrapper and stalled-header/body tests fix
that without changing existing connector transport behavior.

Initial route fixtures expected 403 for missing credentials and 405 for the
forbidden Review route. Existing middleware correctly returned 401 and 403;
the tests now require those existing boundaries. An early concurrent UI rebuild
removed an embedded asset while a Go command was compiling. Final qualification
ran against frozen source/assets. These setup failures are retained separately
from the final passing logs; no gate was disabled.

PR #132 merged as `e15f604a` after all 18 hosted checks passed. Runtime release
remains pending. This implementation qualification used no actual Vault
installation, database login, production token, provider/IdP, fleet rollout,
soak or independent security assessment. The separately tracked
[real Vault run](vault-live-qualification.md) has its own final local receipts and
version/operation limits.
The synthetic protocol does not establish that a deployed credential works.

The existing dynamic lease lifecycle, OAuth, KV, workload identities and model
provider credentials retain their own contracts. No other provider inherits this
check's result. Actual database-login checks, exact lease metadata inspection,
fleet health and independent security assessment remain separate work.

## Recall when revisiting this design

Start with a counterexample: Vault accepts self lookup and reports `update` on
renewal, but a real renewal fails because its parameters are constrained. The
right result is two narrow observations and unverified actual renewal, not one
green credential label. Then explain the audit and rotation races, and why an
immutable historical receipt is safer than overwriting a generic health flag.
