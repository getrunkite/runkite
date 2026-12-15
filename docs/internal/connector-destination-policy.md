# Bind connector routing to the socket that sends the credential

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: merged CPH-02 source, runtime release pending, 4 December 2026.
Tracking: [RFE #113](https://github.com/getrunkite/runkite/issues/113) in the
[control plane hardening plan](control-plane-hardening-plan.md#cph-02-restrict-connector-destinations-at-the-actual-dial).
The local checks below qualify the exercised candidate and environments.
[PR #114](https://github.com/getrunkite/runkite/pull/114) merged as `0b8ae600` after
the candidate qualification. Published v0.10.0 artifacts do not contain this
profile; source merge does not update installed binaries.

## The missing fact was the destination of the actual connection

Runkite already binds managed connector calls to an authenticated assignment,
checks grants and arguments, withholds upstream MCP credentials from runners,
refuses redirects and binds approvals to configured target identity. Those
checks answer whether a caller may perform this configured operation. A URL
alone does not establish which IP address the transport will contact.

An operator-configured hostname can resolve to a private, link-local or other
unintended address. A validation lookup followed by an independent transport
lookup can observe different answers. A proxy can also choose the ultimate
destination independently of a local lookup. This source review motivates an
explicit routing boundary; it does not demonstrate an unauthenticated public
SSRF exploit or attribute a production incident to Runkite.

CPH-02 adds an opt-in `destination_policy` on a connector. The configured policy
must govern the same transport that sends its MCP and OAuth HTTP requests.
Existing connectors without it keep their previous behavior, including their
private-service and environment-proxy configuration. Opt-in preserves existing
deployments without presenting the legacy path as hardened routing.

## One operation owns a client and a policy

The profile fixes permitted schemes, exact hosts, effective ports and explicit
private ranges. Configuration validation performs no DNS or connection probe.
The request's URL and any explicit HTTP Host must agree with the policy before
the request is forwarded. Every new connection resolves the hostname, rejects
the whole answer set if any answer is forbidden, then dials a validated literal
IP. The transport retains the original hostname for TLS certificate validation
and HTTP Host. An ordinary permitted DNS rotation is not a change to configured
target identity and does not attest that the remote implementation is unchanged.

Each operation owns an isolated HTTP client and connection pool. MCP JSON,
Streamable HTTP negotiation/list/call/cleanup, pinned tool discovery and the
operation's token requests must share that guarded scope. Standalone session
acquisition creates its own scope. A pool from a different policy or operation
must not supply a connection that avoids the new dial check. An existing
connection remains attached to its previously validated remote address; this is
not a per-request DNS freshness guarantee.

The isolated lifetime can require more DNS, TCP and TLS setup across operations
than a process-wide pool. That is an explicit ownership cost, not a measured
throughput result. Within one Streamable operation the guarded client can reuse
its own connections. A later performance change must preserve that ownership
rather than quietly sharing connections across contracts.

The hardened transport connects directly and does not inherit environment HTTP
or SOCKS proxies. Alternative TLS dial hooks cannot bypass the guarded dialer.
Redirect refusal and response-size limits remain in place. Idle connections
are closed after response bodies and any Streamable session cleanup finish.
The change must not replay a protected tool after a transport failure.
A deployment whose only route requires a forwarding proxy cannot enable this
first direct-only profile without a routing change. Supporting a proxy later
requires a separate proof of who selects the ultimate remote address.

### A strict policy object does not protect its enclosing definition

Review found that a custom decoder on the policy pointer alone does not reject
an enclosing JSON object containing the same field twice. A valid profile
followed by `"destination_policy": null` can erase the profile before validation
sees it. A later duplicate connector name or `connectors` map can similarly
replace the entire restricted definition. A duplicate `config_ref` can replace
a guarded file with an unrestricted file, or erase the reference in favor of an
inline definition. A typo at the enclosing connector boundary can disappear
through the legacy ignored-field behavior. Unicode case-folding aliases matter
too: lowercasing alone does not cover every field spelling accepted by JSON's
case-insensitive struct-field matching.

The candidate now checks those enclosing boundaries before typed decoding. It
rejects duplicate destination fields, duplicate connector names and duplicate or
noncanonical root `connectors` fields. Connector keys beginning `destination` after
lowercasing and removing underscores, hyphens and spaces are reserved for exact
`destination_policy`; destination fields directly in `auth` or `mcp` are invalid.
They are also invalid at the LangGraph root, where this per-connector control
has no meaning. The protected field checks include Unicode case-folding aliases.
`config_ref` must use its canonical spelling once at most; duplicate references
and replacement by case or separator variants are refused before decoding.
A non-null inline profile beside `config_ref` is rejected because the referenced
file supplies the effective connector configuration. A YAML profile value
cannot arrive through an alias or a merge carrying destination fields.
The reference loader also requires EOF after exactly one YAML/JSON document.
Its former single unmarshal could silently ignore a later policy-bearing
document. Extra empty documents, concatenated values and trailing garbage now
fail; ordinary trailing comments and whitespace remain valid.

The scope is deliberate. A single explicit null still means no opt-in profile;
a single canonical empty/null reference retains its existing inline semantics.
Unrelated extension fields keep their historical ignored-field behavior, and
legacy YAML auth/MCP anchors and merges without destination fields remain
supported. Whole safely resolved connector aliases are allowed. Merge scanning
examines configuration structure rather than arbitrary error/extension-map
keys, so `errors.destination_denied`, `x_application.destination_policy`,
`desktop_ui` and `destroy_after` are not accidentally reserved controls.
This is scoped hardening around a new restriction, not universal
strict parsing or detection of every possible typo. The actual-loader cases in
[`connector_destination_test.go`](../../internal/config/connector_destination_test.go)
preserve both the refusal cases and those compatibility cases.

### Cancellation must reach the resolver too

The selected Go transport can detach a dial context from the request's deadline
while retaining its values. The pinned
[Go 1.26.11 transport](https://github.com/golang/go/blob/go1.26.11/src/net/http/transport.go#L1529)
uses `context.WithoutCancel` at that boundary. Applying `net.Dialer.Timeout`
only after a custom resolver returns would leave resolution outside that budget. The operation
therefore carries its own cancellation scope, with a single bounded budget for
resolution and all connection attempts. The candidate uses a 30-second HTTP
operation limit and a 10-second total resolve/connect limit, shortened by an
earlier operation cancellation or deadline. Creating a fresh timeout for every
address would incorrectly multiply the connection budget.

## Private service access is explicit; special addresses stay denied

Self-hosted MCP and identity services commonly use private addresses. An
unconditional ban on private networking would prevent an important supported
deployment pattern. The profile instead allows operator-listed prefixes wholly
inside RFC1918 IPv4 or IPv6 ULA. A containing public prefix cannot accidentally
authorize private space.

The public-address rule is deliberately conservative. `IsGlobalUnicast` alone
also accepts CGNAT, documentation, benchmarking and several transition ranges.
The candidate excludes special/reserved IPv4 ranges and limits ordinary public
IPv6 to `2000::/3` with explicit special-purpose exclusions. It rejects zones,
unspecified, loopback, link-local, multicast, NAT64, Teredo and 6to4 addresses.
IPv4-mapped IPv6 is classified as its underlying IPv4 address. The AWS IPv6
metadata address `fd00:ec2::254` is denied before a ULA allowance is considered.
Whole conservative exclusions can reject some special-purpose public exceptions;
operators should use ordinary public endpoints or explicitly permitted private
services rather than broadening the profile around those exclusions.

The address rules are static implementation policy informed by the
[IANA IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry.xhtml)
and [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/iana-ipv6-special-registry.xhtml)
special-purpose registries. The client does not query those registries at
runtime. A future classification change needs explicit review and an updated
enforcement-format identity when it changes authorization meaning.

Bounds apply to the complete DNS answer set. A forbidden tail entry must not
disappear because the implementation truncated answers. DNS failures, empty
answers, oversized sets and forbidden answers fail without choosing a more
convenient allowed subset.

## Routing policy participates in authority

A new `target-v5-` descriptor includes the normalized profile contents, its
name/revision and the enforcement format. Merely changing an operator label
without binding the actual rules would allow an approval to follow a different
routing contract. Existing connectors without a profile retain their complete
v1 through v4 encodings. Recognizing v5 does not reinterpret an older digest.

The token cache also includes profile and configured token-target identity.
An access token cached under the previous routing contract cannot silently
satisfy a new profile. This is a cache-isolation rule, not a guarantee that a
provider revoked an already issued credential or that every remote service
enforces token audience correctly.

Upgrade every HTTP replica before enabling the profile. An older binary may
ignore an unknown configuration field. Mixed versions are not a deployment
strategy for a new enforcement boundary. Separate operator edits and fleet
rollout remain separate events; CPH-02 adds no publication barrier or fleet
acknowledgement service.

## Why Admin reports configuration rather than a green health badge

The existing connector metadata adds only the nonsecret profile name, revision,
direct mode and `mcp_oauth_http` scope. It exposes no destination host allowlist,
resolved address, credential or successful-probe assertion. The Admin table
labels supported metadata **Configured**. Missing or unsupported metadata is
**Not reported**, since an older server's response does not establish absence
of enforcement. This view makes operator intent discoverable without creating
the effective-posture feature proposed by CPH-03.

The profile covers the control plane's connector MCP and OAuth HTTP path.
Global Vault KV secret resolution and the credential manager's Vault lease
clients keep their separate configuration and trust boundaries. The profile
does not sandbox runner code, govern arbitrary worker or provider networking,
scan model content, or independently verify the remote service. A connector
without MCP can still return a credential to a trusted runner; that runner's
subsequent network calls are outside this transport.

<a id="qualification-to-complete-on-the-candidate"></a>

## Local qualification and remaining gates

The candidate on `feat/connector-destination-policy`, based on merged CPH-01
`69b374e1`, passed the following local checks on 4 December 2026. These are
CPH-02 results, separate from the earlier CPH-01 qualification. They describe
the local qualification before PR #114 merged; they do not establish deployment
or release availability.

- The full `./internal/...` and `./cmd/...` Go suites passed on Darwin arm64
  with Go 1.26.11 and `CGO_ENABLED=0` after the final reference-loader EOF and
  unknown-CA regressions. Full-module vet passed, and final golangci-lint 2.12.2
  reported zero issues.
- The full `./internal/...` and `./cmd/...` suites passed under `-race` on Linux
  arm64. That broad run began before the final parser follow-ups. Final full
  package race runs for config, connector and models passed on the frozen source,
  in 1.121, 13.342 and 1.023 seconds respectively. The focused API metadata and
  managed-approval race checks passed separately. This sequencing qualifies the
  changed parser with the final targeted runs; it does not claim a second broad
  race run after those follow-ups. Optional external-service/provider tests
  without their configured prerequisites were skipped.
- Destination integration fixtures exercised real TLS and HTTP over `net.Pipe`
  with private resolver/dial dependencies and a synthetic trusted CA. They
  capture the validated literal address supplied to the dialer, retain the
  original hostname, reject a wrong hostname and an untrusted certificate,
  and cover both MCP transports, discovery, detached cleanup and OAuth grants.
  They are not requests to a real private VPC or identity provider and use no
  real provider credentials. The regression sources are
  [policy/address](../../internal/connector/destination_policy_test.go),
  [transport](../../internal/connector/destination_transport_test.go),
  [integration](../../internal/connector/destination_integration_test.go),
  [target identity](../../internal/connector/destination_revision_test.go),
  [actual configuration loading](../../internal/config/connector_destination_test.go)
  and [API metadata/approval](../../internal/api/connector_destination_test.go).
- The root module's network-enabled `govulncheck` completed with zero reachable
  vulnerabilities and zero imported-package vulnerabilities. It also reported
  one required-module advisory with no apparent call path in this scan. The
  first attempt could not resolve `vuln.go.dev`; that failed invocation is
  retained alongside the successful result. This is not a claim that every
  dependency is vulnerability-free. The promptfoo provider regressions passed
  32 tests; that does not verify a live model provider.
- Admin passed 137 tests, lint with no errors and 13 Fast Refresh warnings in
  unchanged files, and the production typecheck/build. The bundle-size warning
  remains. The build refreshed embedded assets, and all index asset references
  were checked. The existing shared dependency installation matched the exact
  lockfile; a fresh install was not performed for this local check.
- Python 3.12 OpenAPI checks passed 26 tests and covered all 170 Go routes.
  Static-site checks passed 52 tests, Pages artifact handling passed 19 tests,
  and the local-link scan checked 72 HTML pages and 4,034 references with zero
  broken links. API, configuration, support, Admin and engineering pages were
  updated together.

Workspace evidence is retained in `outputs/runkite-cph02-20261204`. Final
runtime logs include `go-release-candidate-final.log`, `go-vet-final.log`,
`golangci-qualified-final.log`, `govulncheck-qualified-final.log` and
`go-linux-qualified-final.log`. `go-linux-race.log` is the earlier broad Linux
run; `go-linux-race-final.log` records the focused API race coverage.
`admin-site-openapi-qualification.json` records the exact UI/site/OpenAPI
commands, versions and asset hashes. The original connector integration and
configuration-erasure red probes remain retained with their later green checks;
all three independently reproduced loader authority-loss probes passed after
the fixes. `qualification.json` consolidates the final results and log hashes.
The red probes are test counterexamples, not evidence of a production incident.

PR #114 subsequently merged as `0b8ae600`. New artifact builds and release
verification remain required.
No real VPC routing, live-provider credential combination, deployed Admin browser
session, coordinated production rollout, extended fleet soak or performance
benchmark was qualified by these checks. Global Vault clients and arbitrary
worker networking remain outside the profile. A successful fixture or Admin
metadata response cannot qualify those boundaries.

The regression contract remains:

1. Exact URL scheme/host/port matching and refusal of malformed, duplicate or
   unknown profile keys, ambiguous IP spellings and unsupported proxy modes.
   Enclosing definitions must not erase a restriction through duplicate fields,
   connector names, reserved name variants or destination-bearing YAML indirection.
2. Blocked loopback, metadata, special and mixed IPv4/IPv6 DNS answers produce
   no dial and no credential-bearing request to the blocked destination.
3. A changed DNS answer cannot cause a second hostname lookup inside the actual
   dial. Resolution and all connection attempts respect cancellation and the
   total budget, including a resolver that waits for cancellation.
4. An authorized private service works with a trusted fixture CA and the
   original hostname. A wrong hostname or untrusted certificate fails.
5. JSON MCP, Streamable initialization/list/call/cleanup, tool discovery,
   standalone client credentials and delegated exchange use the same boundary.
6. Environment proxy settings and alternative legacy TLS/transport hooks cannot
   redirect hardened requests. Existing no-profile tests and injection paths
   retain their previous behavior.
7. A profile change alters target identity, prevents reuse of prior approvals
   and cached tokens, and preserves old target-version golden vectors when the
   profile is absent. Cancellation, response bounds and no-replay tests pass.
8. Admin presentation tests retain unknown status for absent/newer metadata,
   and support/API/configuration docs match the implemented field names.

Sources to review together are the connector transport and registry, both MCP
forwarders, token requests, tool discovery and target revision code in
[`internal/connector`](../../internal/connector), plus configuration loading,
approval revision validation and the API connector metadata. The implementation
record must retain the regression sources and failed qualification outcomes
when later changes repair them.

## Questions for a later design review

- Which component resolves the hostname, and which component chooses the IP
  passed to the socket? Can a proxy or a reused pool bypass that agreement?
- Which cancellation scope bounds DNS when the HTTP transport detaches a dial?
- Why does a permitted private prefix not permit a metadata endpoint, and why
  is a mixed answer set refused instead of selecting its safe half?
- Which policy change invalidates a human approval or cached token? What does
  an unchanged configured target say about remote implementation identity?
- What would be required to extend this control to Vault clients or arbitrary
  worker networking? A connector badge is not that implementation.

Use [connector setup](../connectors.md#connector-destination-policy-unreleased),
the [trust boundary](../trust-governance.md#connector-destination-policy-unreleased)
and [rollout procedure](../ops-runbook.md#connector-destination-policy-unreleased)
for the operator contract.
