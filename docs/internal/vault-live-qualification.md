# Qualify the Vault protocol at the actual provider boundary

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: qualification follow-up for unreleased CPH-06B under
[RFE #133](https://github.com/getrunkite/runkite/issues/133). The implementation merged
through [PR #132](https://github.com/getrunkite/runkite/pull/132) as `e15f604a`
after all 18 hosted checks passed. Bounded local qualification passed on
5 December 2026: all 14 real-provider race cases and the actual built Admin/Review
browser exercise used the same frozen executable inputs. The first hosted job on
[PR #137](https://github.com/getrunkite/runkite/pull/137), head `8134e71`, failed
at private report-file ownership and artifact consumption. Its corrected local
cold-cache race run passed all 14 cases, and corrected actual browser qualification
also passed. The corrected hosted Ubuntu amd64 race job then passed all 14
cases on head `9e99326`, with the same 802 executable-input hashes. All 18 checks
passed and PR #137 merged as `4a952fd5d1c1ea748f41e4aa64c6daaa342a330b`.
The [hosted record](#hosted-amd64-qualification-and-merge) identifies the matching
job and artifact. This does not publish a runtime release or verify a production
credential.

## Why another test boundary is necessary

The [provider inspection record](vault-provider-verification.md) separates a
management-token observation from a database login. Its synthetic TLS fixtures
and failure tests establish useful behavior, but they supply the provider bodies
that the parser expects. A matching fixture cannot establish that an actual Vault
server emits the same token identity, type, integer TTL, use count and capability
envelope.

This follow-up exercises the production protocol and destination factory against
one isolated, version-pinned Vault installation. Its result must identify the
actual image digest, server version, source revision and operations observed.
The pulled image is
`hashicorp/vault:2.2.2@sha256:dfa48c2fa2b0099ccb47681ec5c4804bf5aec9d6879ecfee07ad4b92a5427ad6`.
The native and final race/browser runs observed Vault `2.2.2`.
The first run had executed 13 cases with two audit-evidence assertions red;
that earlier run is preserved separately below. Final qualification must match
the frozen executable inputs, not simply reuse the preliminary result.

Management-token inspection remains separate from the existing
[live database lifecycle fixture](credential-lifecycle.md#source-and-qualification).
This fixture neither mounts a database consumer nor obtains a database login to
manufacture a successful health result. A seeded lease row is a tenant-scoped
registration anchor, not proof that Vault issued that row's credential.

## Isolated setup and prerequisites

Use an available local Docker engine, Python 3 and the checked-in qualification
runner. Its image supplies the pinned Go toolchain. Image pulls and a separate
public dependency-download phase happen before starting the internal test
network, Vault or any credential fixtures. The runner and test package must be
inspected at the exact source revision being qualified; do not treat this
document as a completed run.

- Create only uniquely named, owned containers and a dedicated Docker `--internal`
  network. Publish no host ports by default. Do not restart an unrelated engine
  or remove unrelated containers, networks or volumes during cleanup.
- One Linux qualification container hosts a normal Vault child process, using
  in-memory storage and TLS instead of development mode. Its executable is copied
  from the pinned official image. The repository source is mounted read-only;
  the Docker daemon is not mounted into this container.
  Initialize and unseal this disposable server through its API. Keep bootstrap
  root material and unseal keys in process memory and out of arguments, output
  and retained evidence. A root token is setup authority, not the checked token.
- Give Vault the network alias `vault-qualification` and a certificate with that
  DNS name in its SAN. Trust the fixture CA through the Linux consumer's ordinary
  process certificate trust configuration. Do not disable certificate checks,
  inject test roots into the destination factory or weaken its production rules.
- Resolve the actual private Vault address and allow only its required port and
  narrow private `/32` in the registered destination policy. Use the production
  resolver, address validation and pinned dialer. The loopback host forwarding
  path is deliberately unsuitable because the production guard denies loopback.
- Use freshly minted, restricted service tokens for the checked cases. The
  production private-file reader needs an owned ephemeral token file with private
  permissions. These are disposable fixture credentials, never credentials copied
  from a deployed service. Remove only these owned files during cleanup.
- Leave namespace empty for this OSS fixture. Synthetic namespace headers do not
  qualify Vault Enterprise or HCP namespace behavior.

From the repository root, run the checked-in
[qualification runner](../../scripts/qualify-vault-provider.py):

```sh
python3 scripts/qualify-vault-provider.py --evidence-dir outputs/vault-provider-local
python3 scripts/qualify-vault-provider.py --race --evidence-dir outputs/vault-provider-race
```

These commands are for a new disposable fixture, not an existing Vault deployment.
Use a new evidence directory on each run; reusing a prior success directory is
refused. The runner warms its owned Go module cache before isolation in a
separately labelled preparation container with read-only source and a writable
cache. That phase starts no Vault process and creates no test secrets. Optional
`--module-cache` and `--build-cache` paths reuse suitable existing caches; they
are not required for a cold run when the public dependencies can be downloaded.
The subsequent qualification container remains on the internal network. Each
run has its own build tag, and an immutable built-image ID selects the container
bytes. A shared tag is not used as a concurrency boundary.

The [Dockerfile](../../test/e2e/vaultverification/Dockerfile) supplies Go 1.26.11.
The local run is Linux arm64; its result does not qualify amd64 or every image
architecture. The runner enables
`RUNKITE_TEST_VAULT_PROVIDER=1`, requires `RUNKITE_VAULT_TEST_HOST=vault-qualification`
to resolve to the container's own private address, and expects server version
`2.2.2`. The test package does not start Vault without its explicit opt-in.
Do not use those test settings to replace a deployed service's configuration.

Neither default nor browser mode publishes Docker ports or attaches a second
container network. Optional `--browser` mode starts a transparent Python TCP
relay on host `127.0.0.1` at an ephemeral port. Its single upstream is the exact
owned container's private IPv4 address and fixture Runkite port 8787, checked
against ownership labels and the internal network's subnet. It is not a
caller-configurable destination or a general proxy. Vault TLS is never exposed
through that relay. The relay retains no payload data. Its loop has a configured
90-second deadline, a 15-second select wait and 5-second connection/I/O timeouts;
these are not an exact 90-second hard wall-clock guarantee.

Browser mode requires a working host route into that private Docker network,
for example an OrbStack/Linux host that supplies the required route. Docker Desktop configurations without
such a route are unsupported for this browser fixture. Report unavailable or
failed browser qualification rather than changing the network isolation or
claiming success. Protocol qualification on the internal network is separate.
Do not infer browser acceptance from the package passing unless the actual built
browser was also exercised.

```sh
python3 scripts/qualify-vault-provider.py --browser --evidence-dir outputs/vault-provider-browser
```

This selects `TestLiveVaultProviderBrowser`. Wait for `browser-ready.json`, which
identifies the fixture's lease, tenant and routes, before exercising the built
Admin/Review pages. After the intended browser checks, create `browser-stop` in
that run's owned evidence directory to let the fixture finish its assertions and
cleanup. Do not create it as a substitute for exercising those pages.
`vault-provider-browser.json` records authenticated Admin and Review list/detail
requests and the audited mixed-capability result. Those HTTP observations are
separate from screenshots and actual browser interaction evidence. Both the
protocol and browser sidecars record observed `go_version`, `goos` and `goarch`.
The recorded final local runs below passed on Linux arm64 with Go 1.26.11.

## Automation and executable input identity

The new `Vault provider qualification (real TLS)` job in
[CI](../../.github/workflows/ci.yml) targets the standard Ubuntu 24.04 amd64
runner and invokes the same script with `--race`. Its Go test deadline is 900
seconds, within a 30-minute job bound. The corrected matching-head hosted run
passed on Linux amd64 as recorded [below](#hosted-amd64-qualification-and-merge).
That separate result, rather than the local arm64 run, qualifies the hosted
platform within the same bounded fixture. Runner failure/cleanup unit tests
also run in that job, the existing Python CI unit step and `make test`.
The existing required `test` aggregate depends on `test-suite`, `admin-audit`
and `vault-provider` and requires all three to succeed. The new real-Vault job
therefore blocks that aggregate; it is not an advisory result. Verify the
matching-head hosted result rather than inferring it from the local suite.
This job selects the protocol qualification test, not the optional interactive
browser fixture. Browser evidence needs its own explicitly recorded exercise.

Only `runner-result.json`, `vault-provider-qualification.json`, `go-test.jsonl`,
`image-build.log` and `dependency-preparation.log` are selected for the hosted
artifact. The two preparation logs cover public dependency/image work before
Vault or any fixture token/key exists, preserving actionable download/build
failures. Private Vault startup/audit logs, token files, bootstrap bodies, TLS
keys, configuration and source caches are not exported.
Setup failure can leave incomplete evidence; an uploaded artifact is not itself
a passing result. Inspect the recorded test status and cleanup result.

The runner records the Git commit and a separate `source_snapshot` with individual
file hashes and a combined digest. It covers `go.mod`, `go.sum`, the runner,
internal Go sources, embedded Admin assets, live-fixture Go sources and the
fixture Dockerfile/ignore file. This identifies executable inputs even before a
commit. The same snapshot must match after the run; a file change during testing
fails qualification. A matching snapshot proves input stability, not protocol
success. Record both that identity and the actual executed cases.

## Permission to inspect is separate from the permissions being reported

An explicitly restricted fixture policy must consider both inspection endpoints:

```hcl
path "auth/token/lookup-self" {
  capabilities = ["read"]
}
path "sys/capabilities-self" {
  capabilities = ["update"]
}
```

Those permissions allow the observations. They are separate from the four
capability paths derived from the registered binding: database issuance, lease
lookup, renewal and revocation. The fixture should use explicit policies without
silently inheriting a default policy when testing missing inspection authority.
Do not grant broad root authority to make the positive case pass.

Capability reporting does not establish that the named database role exists,
that its backend/plugin is configured, that its database is reachable or that a
request's parameters satisfy ACL constraints. No actual issuance, lease lookup,
renewal, revocation or SQL statement belongs to this check. A valid token denied
self lookup must not be described as an invalid token or a broken database.

## Acceptance cases and required boundaries

These are acceptance contracts; the initial partial results, preliminary native
run and final passing race/browser runs are recorded below. The Linux-only
package is `test/e2e/vaultverification`, with top-level test
`TestLiveVaultProviderQualification`. It creates fresh Manager/SQLite state per
case; that isolation does not qualify a fleet-wide rate limiter. Existing
synthetic cases remain separate evidence for faults that this run does not induce.

1. **Actual token response:** use a normally minted unlimited service token,
   including the server's default token representation. Check the returned token
   identity internally, the service type, zero use limit, integer TTL and nullable
   or timestamp expiry. Retain only sanitized shape/assertion results.
2. **Actual four-path capabilities:** report mixed allowed and denied operations
   from the real response. Check the `data[path]` envelope and preserve the
   difference between reported capability and executed operation.
3. **Partial or denied observations:** distinguish a denied self lookup from an
   accepted self lookup followed by a denied capability request. Do not erase the
   accepted observation when the second operation fails.
4. **Limited-use warning:** begin with more than one allowed use, then require the
   check to stop after the first response reports a limited token. If use counts
   are compared, inspect the target through separate setup authority so those
   measurements do not consume additional target-token uses. Record the actual
   first-request consumption rather than promising it cannot happen.
5. **Invalid or revoked token:** record the provider's denial as a historical
   observation without promoting it into a claim about the database or lease.
6. **Production network refusal:** require a missing private destination allowance
   or failed TLS identity/trust check to prevent an authenticated Vault request.
   Do not replace a failed negative control with an insecure option.
7. **Application and evidence boundaries:** core cases compare start/result
   audit evidence and preserve the immutable manager receipt. If the optional
   browser fixture is exercised, separately consume the typed authenticated
   Admin response and distinguish `serving_context` from receipt applicability.
   Inspect exact lifecycle rows before and after, and require database access
   to remain `unverified` throughout. Core success alone does not establish the
   browser path.
8. **No incidental work:** metadata page reads and rejected requests must not
   execute provider requests. Enforce the existing cooldown and explicit retry
   behavior instead of disabling them to make repeated cases convenient.

The named subcases are `normal_full_capabilities`, `mixed_capabilities`,
`self_lookup_denied`, `capabilities_self_denied`, `parameter_constraints`,
`token_rotation`, `revoked_token`, `expired_token`, `limited_four_uses`,
`limited_final_use`, `wrong_tls_identity`, `untrusted_ca`, `denied_subnet` and
`page_reads`. The untrusted-CA case was added after the initial 13-case run, so
the complete suite now has 14 subcases.
The completed receipt must distinguish executed cases from skips or missing
preconditions. A final-use token can be rejected as malformed or denied according
to the real response; do not rewrite that observation to match a synthetic body.

Harness setup creates fixture policies and tokens, and revokes a disposable
management token to prepare the revoked case. These are separate setup operations,
not requests made by `CheckProvider`. Capture its request window after setup and
keep setup/control operations separate from the two-request inspection count.
No database credential is issued by either boundary.

The `parameter_constraints` case has two separate harness-only controls after
capturing the check's request window. A `sys/leases/lookup` request with an allowed
invented ID expects 400 because that lease does not exist. A disallowed invented
ID expects 403. These controls are not part of `CheckProvider`, do not look up an
actual issued lease and are excluded from its two-request count. They make no
issuance, renewal or revocation request. Record both windows so that a reported
path capability cannot be mistaken for proof that parameter-constrained access
succeeds.

The `untrusted_ca` case starts another normal Vault child using the owned DNS
alias but a certificate signed by a separately generated CA. Its setup client
trusts that CA; the unchanged production trust configuration must reject it.
Require an empty actual HTTP audit window, rather than treating a failed TLS
handshake as a provider-denied authenticated request.

An HTTP 200 from Runkite can contain a successfully recorded provider denial.
It is not a generic green credential result. HTTP 429 requires waiting before
a later explicit attempt, HTTP 409 can indicate changed configuration or
concurrency, and HTTP 503 can preserve a receipt after an unconfirmed result audit.
Authentication failures are a separate application boundary. Never automatically
retry an uncertain provider request.

## First real run: audit identity is evidence with its own scope

The first local run executed all 13 planned subcases. Eleven passed. The revoked
and expired cases returned the expected denied self-lookup observation with one
provider request and no capability request, but their audit assertions expected
an authenticated token identity matching the token HMAC. Vault's rejected-token
audit record did not provide that matching identity. The suite correctly remained
red instead of treating the expected HTTP denial alone as complete qualification.

The fixture correction separates two evidence forms. Valid authenticated tokens
still require exact token-HMAC correlation. For rejected identities, capture
the exclusive check request window before any setup-authority audit-hash control
request, then require the expected path/count and absence of capabilities.
Name that correlation as a window observation, not authenticated identity proof.
The production provider behavior is unchanged by this test-evidence correction.
The corrected preliminary native run passed. Later source additions for browser
coverage and observed Go environment fields received the separate final
qualification recorded below.

## Runner corrections: image identity and local browser delivery

Actual parallel runner attempts found a shared-tag/attestation-index race. A tag
could change while another build was identifying the image, so matching version
strings alone were inadequate. Failed attempts stayed failed and cleaned up
their owned resources. The corrected runner uses a unique tag per run as well
as the immutable image ID.

Docker 29 also returned no usable published browser port for a container on the
internal-only network. Container startup therefore did not establish a browser
path. The corrected browser mode keeps that network isolated, publishes no
Docker ports and uses only the fixed local TCP relay described above. Its host
routing prerequisite must be tested, not inferred from a requested port mapping.
The final race/browser runs against these corrected inputs passed. They do not
replace the required hosted amd64 gate; its current result is tracked by
PR #137's matching-head checks and artifacts.

## Source review and compatibility questions

The earlier source review pinned Vault v1.21.1:

- [Token lookup implementation](https://github.com/hashicorp/vault/blob/v1.21.1/vault/token_store.go)
  emits identity, type, use count, integer TTL and nullable expiry. The public
  sample omits some fields, so its sample alone was insufficient parser evidence.
- [Request handling](https://github.com/hashicorp/vault/blob/v1.21.1/vault/request_handling.go)
  restores the incoming server-side consistent token representation for self
  lookup. Qualify a normally minted token, not only a custom development token.
- [Capability handling](https://github.com/hashicorp/vault/blob/v1.21.1/vault/logical_system.go)
  places multiple requested paths in response data. The legacy `capabilities`
  alias is added only for a single-path request; Runkite always asks four paths.

Those source observations are not execution evidence for the intended 2.2.2
image. The live test must resolve that compatibility boundary. Vault's
[capabilities contract](https://developer.hashicorp.com/vault/api-docs/system/capabilities-self)
also excludes parameter-level constraints. Linux Go's
[certificate-root loader](https://github.com/golang/go/blob/go1.26.11/src/crypto/x509/root_unix.go)
supports process certificate trust configuration without disabling verification.

## Qualification receipt and remaining limits

### Preliminary native result

The `native-2` run completed on 5 December 2026 in 15.62 seconds, with runner
status `passed`, 14 passing subcases, no skipped cases and no cleanup failures.
Its retained sanitized records are
`outputs/runkite-vault-live-20261205/native-2/runner-result.json` and
`vault-provider-qualification.json` in the maintainer workspace. The runner
observed Vault `v2.2.2`, build `c56e7e670bd8c79104c27b6c10138226538a6db2`, built
`2026-11-11T13:53:02Z`.

The source baseline was `e15f604af8e3f0d5a0f268127978f9ae210a23a3`; the run's
executable-input digest was
`ea58d9525ee29d98926cdbb35c8fedc67b49766c332030b5afd3672a920d6643`.
This was a Linux arm64 run without `--race` or `--browser`, not the final source
freeze. The pinned Go image targets 1.26.11; observed Go environment fields are
being added to the final receipt rather than inferred from the image tag.

- Full and mixed capability cases observed actual service-token acceptance and
  real four-path responses. Database access remained `unverified`, and every
  case's lifecycle comparison stayed unchanged.
- A four-use token returned `limited_use`; separate setup-authority inspection
  confirmed three remaining uses after the single self lookup. No capability
  request followed.
- The final-use token returned `self_lookup: malformed`; a separate setup-authority
  lookup then returned 403. This is characterization of that actual response,
  not a claim that the implementation prevented its last use being consumed.
- Revoked and expired tokens returned denied self lookup with one request and
  no capability request. The receipt labels the narrower audit correlation
  `exclusive_rejected_request_window`; valid-token cases retain `exact_token_hmac`.
- Parameter controls returned allowed-ID 400 and disallowed-ID 403 outside the
  check window. Wrong TLS identity, a denied subnet and an untrusted CA produced
  no authenticated Vault operation. The untrusted-CA audit window was empty.
- Authenticated Admin and Review metadata handlers succeeded with the management
  token file absent and zero Vault requests. This handler result is separate
  from an interactive browser exercise.

### Final frozen-source local results

The final `race-2` and `browser-3` runs both passed with executable-input digest
`18ae77eb24d65b80cbd2e13db2f5ac021eb56f8d9ffb99f918b7d983dfc507a2`.
Their before/after snapshots matched. Both sidecars observed `go1.26.11`,
`linux`, `arm64` and Vault `2.2.2`, using the pinned image above. The changed
snapshot distinguishes these final inputs from the preliminary `native-2` run;
the earlier pass is not reused as proof for the later source.

- `race-2` passed all 14 subcases with Go's race detector in 22.043 runner seconds,
  zero skips and no cleanup failures. It retained exact valid-token HMAC checks,
  separately labelled rejected-token windows, both parameter controls and the
  TLS identity, untrusted-CA and subnet negative controls.
- `browser-3` passed its fixture case in 123.248 runner seconds, with zero skips
  and no cleanup failures. The actual embedded `index-D4ftUHBu.js` was rendered
  in the in-app browser. Admin list/detail and separately signed-in Review
  list/detail were inspected. The explicit Admin check displayed a recorded
  report, accepted self lookup, issuance/lease-lookup capabilities reported
  present, renewal/revocation reported missing, audit recorded and database
  access unverified. Review displayed no provider action or management receipt.
- The real Vault audit corroborated exactly one self lookup and one capability
  request for that browser check, with exact token-HMAC matching and unchanged
  lifecycle rows. Its HTTP handler observations remain separate corroboration
  from the actual rendered/interactive inspection.
- Thirty runner unit tests passed and Ruff reported no issues. These exercise
  the runner's failure, ownership and cleanup contracts; the real Docker/Vault
  and browser runs supply their separate operational evidence.

Sanitized runner and provider sidecars are retained under
`outputs/runkite-vault-live-20261205/race-2` and `browser-3` in the maintainer
workspace. `browser-visual-qualification.json` separately records the rendered
views and screenshot hashes. Screenshots `admin-provider-receipt.jpg` and
`review-credential-evidence.jpg` substantiate the observed UI state. Individual
executable input hashes and immutable fixture image IDs remain in each runner
receipt; no production credential is part of that evidence.

Do not retain raw token lookup bodies, tokens, accessors, unseal material, database
credentials or full setup responses in logs, screenshots or qualification JSON.
The exact endpoint/token interaction can be checked internally without publishing
its secret material.

These final local results retain their exact source, version, topology and
operation limits. An isolated real Vault run does not establish a
production token, database login, backend plugin, Enterprise namespace, live IdP,
HA/fleet topology, extended outage, independent security assessment or released
artifact. The separate [hosted Ubuntu amd64 result](#hosted-amd64-qualification-and-merge)
passed on its recorded source and PR #137 merged after all 18 checks passed.
Neither platform's fixture result establishes a runtime release.

## Hosted correction: private evidence must reach its consumer

The first PR #137 hosted run passed all 30 runner unit tests, then failed while
the host runner consumed `vault-provider-qualification.json`. Docker's default
root process had written the sanitized sidecar with mode `0600` on a Linux bind
mount. The unprivileged host runner could not read it. The `finally` block tried
to hash that same unreadable file, raised another `PermissionError` and masked
the structured failure receipt. Artifact ZIP creation then failed with `EACCES`.
The terminal-safe job log is retained as
`outputs/runkite-vault-live-20261205/hosted-pr137-job.log` in the maintainer
workspace.

The file's presence was not evidence that its consuming process could open,
validate, hash or upload it. Earlier local arm64 results did not establish those
Linux host/container ownership semantics. This failed hosted run supplies no
complete passing amd64 qualification receipt; the report/ZIP errors do not
establish a provider-protocol regression either.

The correction keeps evidence private instead of widening its permissions:
run the qualification workload with the invoking host's numeric UID/GID, provide
writable Go cache/GOPATH locations as needed, and record the observed identity
alongside file ownership. Error reporting must also fail closed: an unreadable
report must remain a qualification failure, while still producing a sanitized
failure record rather than throwing again during final hashing. No raw provider
body, token or private Vault log is a substitute diagnostic.

These changes are a source follow-up on PR #137. The earlier local `18ae77eb...`
qualification remains historical evidence for its own executable inputs, not
proof for the modified runner.

### Corrected local ownership requalification

The cold-cache `uid-race-1` run passed all 14 cases in 51.004 runner seconds on
Linux arm64, actual Go `1.26.11` and Vault `2.2.2`. The workload observed UID/GID
`501:20`, matching this local host. Host inspection of the sidecar confirmed
owner `501:20`, mode `0600` and successful reading. Both `cleanup_failures` and
`evidence_hash_failures` were empty. Thirty-four runner unit regressions passed.
This keeps private evidence private while testing its consuming process.

The run's executable-input digest was
`2400be15a0379736830cf12238c893c9265e8006eba3c6e583c3109e0e7f4647`.
Sanitized records are under `outputs/runkite-vault-live-20261205/uid-race-1`.
The corrected `uid-browser-1` run passed in 116.333 runner seconds against the
same executable-input digest. Actual browser inspection covered all four
Admin/Review list/detail views and the explicit provider check. The native Vault
audit confirmed one self lookup and one capability request with exact token-HMAC
correlation, unchanged lifecycle rows and database access still unverified.
Its sidecar was host-readable, owned by `501:20`, mode `0600`, with no cleanup or
evidence-hash failures. The fresh screenshot is `admin-provider-receipt-uid.jpg`
in the same maintainer evidence root.

Independent inspection corroborated all 802 source hashes and four retained
artifact hashes for `uid-race-1`, its main test plus 14 passing subcase events,
zero skips/failures/race warnings, receipt scopes and unchanged rows. At pre-commit
validation the hosted Ubuntu amd64 retry result was not yet available. These
local UID/GID and bind-mount results did not establish that platform's result.
The subsequent matching-head hosted evidence below supplies that separate proof;
a runtime release remains pending.

## Hosted amd64 qualification and merge

On 5 December 2026, the corrected
[real-TLS job](https://github.com/getrunkite/runkite/actions/runs/47530988939/job/145707895475)
passed for PR #137 head `9e99326869af3d577109c1d72c5e12f3eaa6c892`.
Its checkout was GitHub's synthetic merge
`3856c2717ec96c55d109743aba219a5fafbe7c35`, whose parents were the expected
base `e15f604a` and that exact head. The downloaded artifact
`vault-provider-qualification-1`, ID `15936944740`, contains the five explicitly
allowlisted files. The maintainer validation receipt is
`outputs/runkite-vault-live-20261205/hosted-pr137-fixed-validation.json`.

The runtime observed Go `1.26.11`, Linux `amd64`, Vault `2.2.2` and race mode.
All 14 subcases passed, with no skips, failing events or race warnings. All 802
executable-input hashes match the PR head and aggregate
`2400be15a0379736830cf12238c893c9265e8006eba3c6e583c3109e0e7f4647`.
Four producer-recorded artifact hashes and all five downloaded file hashes were
validated. Cleanup and evidence-hash failure arrays were empty.

The process and configured container identity were `1001:1001`, matching the
hosted runner identity. The committed evidence writer checks regular-file
ownership and mode `0600` before writing, and the main test includes its cleanup
assertion. Ownership of the downloaded copy is not proof of the original hosted
filesystem's ownership; runtime identity, the checked writer and successful
host-side consumption supply those separate facts.

All 13 historical receipts retained their expected scopes and all lifecycle rows
were unchanged. Observed check windows contained only the expected self-lookup
and capability requests. Valid tokens retained exact token-HMAC correlation;
revoked/expired rejection windows remained separately labeled and did not claim
an authenticated token identity. Database access remained unverified. The
parameter-control requests are outside the check windows, as specified above.

The recorded PR status had all 18 checks successful on this head, including the
required aggregate. PR #137 then merged as
`4a952fd5d1c1ea748f41e4aa64c6daaa342a330b`. This closes the bounded hosted
qualification gate for RFE #133 and the report-consumption correction. The
optional actual browser exercise remains separately recorded local evidence,
not part of this hosted protocol job. No production credential, downstream SQL
login, Enterprise namespace, live IdP, HA/fleet, soak or released artifact is
qualified by this run.

## Recall when revisiting this work

Ask which boundary supplied each fact. A handwritten body establishes parser
behavior; a real Vault response establishes compatibility for one server/version;
a successful database read would establish a different operation. Explain why
inspection permissions differ from reported capabilities, why a single consumed
token use matters, and why a root-token-only fixture would miss important cases.
Then follow the evidence to its last consumer: who owns a mode-0600 file inside
the container, which identity opens it on the host, and what happens if reporting
itself fails after the workload finishes?
