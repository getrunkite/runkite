# Real Vault provider verification qualification

This opt-in suite qualifies the management-token metadata checker against a real
Vault process. It does not issue database credentials, connect to a database or
establish downstream access. The retained SQLite rows are explicitly synthetic
`not_issued` metadata.

Run it through the repository's isolated Linux qualification runner. The runner
provides a pinned official Vault binary and a fresh Docker internal network. Go
launches a normal TLS Vault server as an owned child process, initializes and
unseals it through the fixture API, and creates disposable restricted tokens.
There is no Docker socket access or Docker invocation inside this package.

Inside that prepared container, the test command is:

```sh
RUNKITE_TEST_VAULT_PROVIDER=1 \
RUNKITE_VAULT_TEST_HOST=vault-qualification \
RUNKITE_VAULT_EXPECTED_VERSION=2.2.2 \
RUNKITE_VAULT_EVIDENCE_DIR=/evidence \
go test ./test/e2e/vaultverification -run '^TestLiveVaultProviderQualification$' \
  -count=1 -v -timeout=5m
```

Without the opt-in, ordinary Go tests skip the live fixture. The opted-in test
requires Linux and refuses an alias that does not resolve to this container's
own private IPv4 address. It accepts no existing Vault URL or credential path.

`TestMain` generates a private disposable CA and server certificate, then sets
the Linux process trust inputs before production TLS initialization. The
production `connector.NewProviderVerificationClientFactory` resolves the real
Docker alias, validates its exact origin and private `/32` exception, pins the
destination and checks the certificate. The test does not substitute roots,
resolvers, dialers or HTTP responses in that factory. A transparent wrapper only
counts operations and places the rotation barrier while delegating to the real
transport.

The scenarios cover full and mixed capabilities, missing self-lookup permission,
missing capabilities-self permission, parameter constraints, rotation between
responses, revoked and expired tokens, four-use and final-use tokens, wrong TLS
identity, a second real Vault with an untrusted CA, denied private destinations,
and actual authenticated Admin/Review
metadata list/detail handlers. Page reads also run with the fixture token file
absent, proving they do not materialize that file.

Every check has a fresh Manager and SQLite ledger. This isolates cases without
waiting for the production cooldown. It does not qualify distributed rate limits
or claim that production restarts preserve an in-memory cooldown.

The parameter-constraint scenario separately submits invented lease IDs to
Vault's metadata lookup after capturing the checker window. The allowed
parameter must reach lookup and return HTTP 400 for an invalid lease; the
disallowed parameter must return HTTP 403. Both are harness-only read operations
and are excluded from the checker's two-request counts. No real cleanup handle is
guessed or issued. The final-use case records Vault's observed response rather than assuming
that its last-use token metadata has the unlimited-use representation.

Vault audit runs with normal hashing. The harness privately obtains the audit
HMAC for each synthetic token and exports only aggregate operation counts.
Valid tokens require exact HMAC correlation. Revoked and expired tokens have no
matching resolved audit identity in the pinned provider's observed behavior;
their separately labeled counts use the exclusive checker window before any
root audit-hash control call. TLS and subnet denials require an empty exclusive
request window. These are different evidence scopes, not substituted token
identity confirmations.
Bootstrap tokens, unseal shares, token files, raw audit entries, provider bodies,
certificate private keys and Vault startup logs never enter public evidence or
test diagnostics. Private files are removed with their owned temporary directory,
and the Vault child is stopped at cleanup.

If an evidence directory is supplied, `vault-provider-qualification.json`
contains the observed Vault/Go versions, OS/architecture, process UID/GID,
topology, case results, immutable redacted receipts, safe request counts and
lifecycle comparison results. The runner records image
digests separately. A passing receipt describes one historical serving-replica
snapshot. It does not qualify Enterprise namespaces, Vault HA, production
credentials, database authentication, CLI deployment or future access.

The container runs Go and its Vault child with the invoking host UID/GID. Public
sanitized sidecars retain mode `0600`; the writer checks regular-file mode and
current-UID ownership before writing them. It creates a new file exclusively,
preserving existing results and refusing links. The host artifact collector can
then read the file as its owner. Writable Go state belongs under the mounted
cache directories, with `GOENV=off` and an explicit `GOPATH`, `GOMODCACHE` and
`GOCACHE` so this unprivileged process does not depend on a home directory.

## Actual browser fixture

The isolated runner can also select `TestLiveVaultProviderBrowser` with
`RUNKITE_VAULT_BROWSER_FIXTURE=1`. It serves the actual embedded Admin/Review UI
and authenticated API on container port 8787. No Docker port is published and no
second container network is attached. The host Python runner provides a loopback
TCP relay to only the ownership/subnet-verified container private IPv4 and port
8787. Vault stays private. This browser mode requires a working host route into
the Docker network, such as a suitable OrbStack/Linux setup; Docker Desktop
without that route is unsupported. The relay retains no payload and has a
configured 90-second loop deadline, 15-second select wait and 5-second I/O
timeouts, not an exact 90-second hard wall-clock limit.

The disposable UI keys are `qualification-admin` and `qualification-reviewer`.
They authenticate only this owned fixture and are unrelated to the private Vault
tokens. Use `browser-ready.json` for the exact tenant, canonical lease reference
and Admin/Review list/detail paths. Inspect all four views, then explicitly run
one Admin management-token check. The real Vault policy reports issuance and
lease-lookup path capabilities present, with renewal missing and revocation
denied. Database access must remain unverified.

The browser test waits up to 15 minutes for a regular `/evidence/browser-stop`
file. It shuts down the API before inspecting the final row and native audit
counts. `vault-provider-browser.json` reports pass only after authenticated reads
of all four views and an actual audited mixed-capability receipt were observed.
Those HTTP observations support a separately recorded visual inspection; they do
not claim that the Go test itself rendered a browser or judged accessibility.

Both sidecars record observed `go_version`, `goos` and `goarch`. The
[qualification record](../../../docs/internal/vault-live-qualification.md)
distinguishes preliminary inputs from the final passing local race and actual
built-browser runs, and records the still-pending hosted amd64 gate. Local
qualification does not release a runtime or verify production credentials.
