# A credential record is evidence, not a working login

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: unreleased CPH-06A source work under
[RFE #129](https://github.com/getrunkite/runkite/issues/129).
Bounded local qualification passed as recorded below. PR #130 merged as
`9797051d` after all 18 hosted checks passed. Runtime release remains pending. This first slice adds metadata interpretation for
registered database credential leases. It does not add a verification probe,
change provider authority or qualify real providers and IdPs.

## The operator question

An operator opens an old lease and sees `active`, a recent `updated_at` and a
registered binding. It is tempting to combine those into "the credential works."
They establish different, narrower facts. The provider might have changed its
role policy, the token file might have rotated, the stored TTL might have elapsed
or the serving replica might not retain the old cleanup configuration.

The [existing lifecycle](credential-lifecycle.md) deliberately stores no database
username or password. A later page cannot authenticate that old credential from
the ledger alone. Vault lease lookup would establish lease metadata, not a
successful database login or the required operation's permissions.

The initial UI audit found the shared Admin/Review card calling every record
"Provider-confirmed lifecycle metadata," including local intents and unknown
outcomes. The corrected presentation keeps the recorded lifecycle badge separate
from **Scoped access: Unverified** and names metadata/CAS time, invocation intent
and recorded expiry explicitly. This fixes the interpretation of existing facts;
it does not add a stronger enforcement or verification mechanism.

## Three separate observations

The additive `health` projection has schema version 1 and is scoped to
`serving_replica`. It accompanies the existing tenant-scoped lease metadata; it is
not a new durable lifecycle state or a fleet acknowledgement.
`health.evaluated_at` is the time this metadata interpretation was constructed,
not a provider-check time or a promise of a simultaneous fleet snapshot.

- **Configuration:** which registered binding/revision and configured consumer
  relationship this responding process can describe now. Configuration hashes
  identify a local contract, not resolved secret values or a remote deployment.
- **Lifecycle:** what the stored lease state and its exact reason record about
  issuance, use intent, renewal and cleanup. Row timestamps describe persistence.
- **Access verification:** whether a documented scoped access check has actually
  been performed. In this slice it is always `unverified`, with reason
  `no_scoped_check_recorded` and null `checked_at` and `valid_until`.

No page read, refresh or automatic polling may issue, renew, revoke or look up a
provider lease. GET must not invoke the owner checker, resolve secret references,
read token/keyring files, decrypt a cleanup handle, repair a row or write a fresh
observation into storage. Existing explicit Admin renew/revoke operations keep
their own authorization and external effects.
The existing background reconciler remains a separate lifecycle actor. Its
scheduled provider calls can coincide with a page read, but the GET path does
not trigger or substitute for them.

## Registration is local and revision-aware

The projection distinguishes these registration observations:

- `current`: the exact recorded binding/revision/consumer matches an active
  nonretired registration.
- `superseded`: the exact old revision remains registered as retired for cleanup,
  while a different revision is active under that binding ID.
- `retired_only`: the recorded revision remains retired for cleanup, with no
  active registration under that binding ID.
- `unregistered`: this process does not have the recorded revision, even if a
  newer active revision has the same binding ID.
- `inconsistent`: the record and local registration cannot be matched safely.

`recorded_revision_registered` describes whether the historical relationship was
matched; nullable `active_revision` describes the current registered revision.
Neither field supplies a provider credential or grants cleanup authority.

This matches the manager's binding/revision/consumer registration only. It does
not reread the current connector target, evaluate policy or invoke the owner
checker. None of these registration states means the worker is live, an owner
is still authorized, the Vault token is usable or the database accepts the
credential. Missing historical configuration
must not fall back to a newer provider merely because its display ID matches.
Retain old binding revisions and decryption keys while old leases need cleanup.

The [Vault binding revision](../../internal/credentials/vault.go) includes its
configured origin, namespace, mount, role, consumer and TTL contract. It excludes
the token file path and its contents. Rotating that token can change actual
access without changing the revision. Likewise, the connector target fingerprint
describes configured routing/authentication references rather than the values
they resolve to. The metadata view returns bounded opaque references, not raw
provider addresses, role paths, token/keyring locations or arbitrary provider
diagnostics.
The provider kind is reported as `vault_database` only for the supported immutable
Vault registration; unsupported/custom registrations can report `unreported`
without pretending their provider or access was identified.

## The clocks do not mean the same thing

`updated_at` is a lifecycle row write time. `version` is its compare-and-swap
revision. The [reconciler](../../internal/credentials/manager.go) can save an
unchanged active row to rotate a bounded scan, or save one after a missing
binding/key or failed provider lookup. Both fields can therefore advance without
a successful provider check or a new credential. They must not be relabeled
"last verified" or used as the version of a resolved secret.

`use_started_at` is recorded before releasing the ephemeral credential to a
trusted callback. It is an invocation intent, not proof that the network request
was sent or the database operation succeeded. An observed connector response is
separate action evidence, not a general test of every required scope.

Recorded expiry has its own observation. A supported nonzero stored expiry is
compared with `evaluated_at`, yielding `within_recorded_ttl` or `elapsed`. Zero or
unsupported expiry is `not_established`. This classifies the stored timestamp;
it does not validate a grant's actual current TTL or resolve conflicting
lifecycle data. Passing that clock does not change the stored lifecycle to
revoked, prove remote absence or close existing database sessions.

## Read revocation evidence as a state and reason pair

Provider confirmation requires an exact supported pair, such as `revoked` with
`provider_confirmed_revoked` or `provider_confirmed_absent`. The former records
synchronous provider revocation success; the latter records the provider's
authenticated absence result for that exact handle. A similar-looking reason
attached to a different state is not promoted into confirmation.
`not_issued` with `issuance_not_sent` is local non-issuance evidence, not provider
revocation confirmation.

`revocation_intent` records local intent before the provider call. It does not
prove dispatch. `revocation_unknown` with `revocation_unconfirmed` retains
uncertainty. The same state with `issuance_commit_unconfirmed` instead records an
issuance persistence gap, so it must not be presented as proof of a revocation
attempt. `cleanup_requested` is a local request, not evidence of completion.

Removing a local file/configuration, losing a key, observing an expired TTL or
finding no handle in a redacted response proves neither provider revocation nor
credential nonexistence. The existing safe `Get`/`Search` responses deliberately
clear protected handles for every row. An empty returned field cannot distinguish
those cases. Provider-confirmed cleanup also does not undo completed effects or
guarantee termination of every pre-existing session.

## Authorization and presentation

Admin keeps explicit tenant selection and existing server-checked renew/revoke
controls. Review receives evidence only for its verified tenant's retained lease
rows and gains no lifecycle mutation or global provider inventory. Scope and
lease identity must match before a browser renders either existing fields or
the new projection. Authentication loss must clear retained data.

New servers supply the metadata interpretation on GET. Older deployments without
the field display evidence unavailable, rather than inventing a healthy or
verified state. Unsupported/malformed schema and unknown enums display evidence unavailable
in the UI. Lifecycle conflicts are not resolved into verified access. Displaying an observation never authorizes a
renewal, revocation or tool call.

## Alternatives and consequences

Putting transient evidence into the durable lease record would mix the row's
history with whichever replica answered most recently. The first slice instead
projects existing stored metadata and immutable local registration, adding no
migration or provider operation.

Calling `GET /v1/{mount}/creds/{role}` on page load would issue a new credential.
It is not a harmless health request. Calling lookup or running a database query
automatically would also change the page's authority and dependency boundary.
Provider-specific probes need a separately defined authorized harmless operation,
exact target/identity/grant/scopes, secret generation, time and expiry. Those
probes are later work; this slice does not manufacture a successful observation.

The view covers registered database leases only. Ordinary `vault:` KV references,
OAuth sessions, Admin/runner keys, IdP credentials and model-provider secrets
remain outside its verification scope. Reusing one provider's result for another
would make the same evidence error at a larger scale.

## Qualification and remaining gates

Local qualification on 5 December 2026 passed for this source and embedded UI.
Receipts and source hashes are retained in the maintainer workspace under
`outputs/runkite-cph06-20261205`:

- Go 1.26.11, native macOS arm64 with CGO disabled: `./internal/... ./cmd/...`
  passed. Optional external backend fixtures are not a live database qualification.
- Linux arm64 Go 1.26.11 with CGO enabled: the race detector passed the
  credential/health/Vault/lifecycle and API credential regression selection.
  Scoped Go lint reported zero issues.
- Actual authenticated Admin and Review GET/HEAD routes passed with all four
  provider operations, the active-owner checker and store writes trapped.
  Tenant override rejection, foreign IDs, ordinary-reader denial, redaction and
  unchanged durable versions/timestamps passed.
- Registration current/superseded/retired/missing/inconsistent, token-file
  independence, opaque provider references, defensive copies, zero/elapsed TTL
  and exact revocation reason pairs passed. Access stayed unverified throughout.
- All 228 Admin unit/render tests passed, including nine new evidence cases.
  Lint/build passed with the inherited 16 lint warnings and bundle-size warning.
  The actual embedded `index-B2jQI9xb.js` was checked against a local Go/SQLite
  fixture in Admin and Review list/detail views. Active, expired, unknown and
  historical provider-absence records remained distinct. Review made zero
  Admin API requests; no non-authentication mutations occurred, and fixture
  shutdown verified lifecycle versions/timestamps were unchanged.
- All 76 OpenAPI contract tests and coverage of 177 registered routes passed.
  The safe durable record and mutation response remain separate from read views.
- Static site and Pages helper tests passed, as did local HTML/Markdown links.

The first API test expected a Review query override to be ignored. The actual
server correctly rejected the foreign tenant with 403. The fixture was corrected
to require that existing rejection and separately test the own-tenant read.
The default local Python 3.9 cannot import the existing OpenAPI union annotations;
checks were run with Python 3.12 instead. Neither issue weakened a gate.

PR #130 merged as `9797051d` after all 18 hosted checks passed; runtime
publication remains pending for CPH-06A.
Provider-specific scoped verification remains a separate slice. No live provider,
credential/IdP, production fleet, soak or current downstream access result is
established by these checks. Configuration hashes and a green test suite are
not evidence that a deployed credential works.

Existing [manager tests](../../internal/credentials/manager_test.go),
[API lifecycle fixtures](../../internal/api/credential_leases_test.go) and
[Vault protocol tests](../../internal/credentials/vault_test.go) supply the
synthetic boundary cases. Historical live Vault/Postgres qualification belongs to
the lifecycle record; it does not verify this new view or any current credential.
No real-provider, IdP, fleet or independent security assessment is claimed here.

## Recall when revisiting this work

Start with one misleading combination: an old `active` record, a recent row
timestamp and an unchanged binding hash after token rotation. Explain why all
three can be accurate while actual access fails. Then identify which future
operation could supply the missing evidence without silently acquiring new
authority or issuing another credential.

The useful design distinction is between the history of an operation, the
configuration available to one process and a fresh successful access test.
Present all three honestly, even when the third has not been performed.

## Follow-up: provider inspection

Metadata-only CPH-06A merged through PR #130 as `9797051d` after all 18 checks
passed. CPH-06B is a separate [explicit Vault token snapshot check](vault-provider-verification.md),
under RFE #131. It keeps this health schema and database access unverified.
Management-token acceptance and reported path capabilities are narrower facts.
PR #132 merged that inspection as `e15f604a` after all 18 hosted checks passed.
The [real Vault qualification record](vault-live-qualification.md) under RFE #133
tracks a separate provider qualification boundary. Neither a synthetic response nor
a passing management-token check upgrades this metadata projection into
a database-login result.
