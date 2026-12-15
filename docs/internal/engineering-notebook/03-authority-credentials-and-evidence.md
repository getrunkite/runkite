# 3. Authority, credentials and evidence

[Notebook home](README.md) · Previous: [recovery and original identity](02-recovery-and-original-identity.md) · Next: [integrations and operator truth](04-integrations-discovery-and-operator-truth.md)

A useful starting question is: what fact authorizes the next effect? An agent
name, an authenticated connection, a policy allow, a human vote, and a successful
HTTP response answer different questions. Treating them as interchangeable creates
authority that none of them actually granted.

Current synthesis, December 15, 2026: this chapter connects the authority,
policy and credential controls shipped in v0.11.0 to their earlier foundations.
The [publication record](../release-verification-v0110.md) binds final source to
actual public artifacts and installed-consumer checks. It does not attest to
your deployment or turn a source fixture into a current provider-access result.

Earlier [approval authority](../approval-authority-and-quorum.md) and
[delegation/correlation](../delegation-and-audit-correlation.md) records describe
v0.7.0 and v0.8.0; original-record boundaries were present in v0.10.0.
December 4-6 source qualifications retain their named revisions, toolchains and
scope. The explanation connects those boundaries retrospectively, without
reconstructing undocumented author intent.

<a id="unreleased-follow-up-investigate-without-creating-authority"></a>

## Investigate without creating authority (v0.11.0)

[CPH-07 / RFE #138](https://github.com/getrunkite/runkite/issues/138) joins bounded
approval, managed-attempt and original-run observations. Its
[engineering record](../operation-investigation.md) explains why a historical
`approval_required` attempt can coexist with an approval later consumed by a
new attempt, why an app correlation ID must not cause a managed run lookup, and
why a reused public run ID must fail closed. A local recorded-binding match is
not current authority; tool discovery stays out of this metadata read. Partial
sources and scan limits must be visible instead of looking like a complete
negative. Bounded local qualification passed, separately from the v0.10.0
account below. [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime publication was still pending
at that source milestone. The design exercise is to assign the next step to the app, managed caller
or operator without inventing a generic Resume operation.

<a id="unreleased-follow-up-completeness-must-survive-the-file-boundary"></a>

## Completeness must survive the file boundary (v0.11.0)

[CPH-08's evidence collection](../scoped-evidence-export.md) extends an authorized
investigation into a bounded Admin download. The new failure scenario is a
consumer accepting a valid manifest or HTTP 200 after the transfer disconnects.
A mandatory final completeness record and byte/count validation distinguish a
received collection from a valid-looking prefix. Even a validated collection
keeps `history_complete: false`: time windows, caps, late commits, pruning and
independent sources prevent a universal history claim.

The first slice buffers one small NDJSON batch and rejects cursors rather than
pretending an unbound position token captures scope. Every request needs verified
Admin and an exact tenant/anchor. Action versions and original bindings are
rechecked around event reads. The UI prepares and validates before Save; a
partial file remains partial. Saved metadata can outlive permission removal, so
online tenant Review is not silently granted offline export. SHA-256 detects
prefix changes against its unsigned terminal, not a malicious rewrite or an
external business effect. Ask which records supplied a fact, which bytes arrived
and which authority permits sharing the file. These are three separate proofs.
Bounded local qualification passed. PR #141 merged as `5c56189d` after all 19
hosted checks passed. The earlier in-app browser pass did not observe actual
filesystem completion. The later [RFE #144 native Chrome follow-up](../browser-evidence-save-qualification.md)
proved a saved local file matched the authenticated capture. This closes that
specific boundary for its named browser/source, not every download environment.
Release was still pending at that source milestone. This is not v0.10.0 behavior.

<a id="unreleased-follow-up-test-authority-at-its-consumer"></a>

## Test authority at its consumer (v0.11.0)

[The milestone qualification](../control-plane-milestone-qualification.md),
RFE #142, puts policy changes, stale approval, fixture credential rotation and
uncertain recovery through installed Python and TypeScript workers, plus a native
LFX specialist caller. The important boundary is where the actual worker supplies
its assigned run identity to the connector helper. A test supervisor making an
equivalent HTTP request would not establish that the installed consumer does so.

Separate three observations: the SQL change committed, this serving process
applied it, and the next consumer call was denied or forwarded under that
authority. An upstream effect followed by an unknown worker outcome stays
unknown, even if the fixture can independently count the effect. The surrounding
Langflow workflow and app-owned tools retain their own execution responsibility.
The bounded local artifact-fresh run passed all three consumers and five cases;
the uploaded hosted receipt also passed on head `6edcd6d`. PR #143 merged as
`20cb7949` after all 19 checks passed. Runtime publication was still pending at that source milestone. SIGKILL plus an explicit
trusted-queue Nack tested replacement recovery, not autonomous lease-reaper timing.
This does not qualify a live deployment.

## Identity has several jobs

The **caller** is the authenticated person or application asking for work. The
**agent** is the configured execution definition. The **workload** is the worker
process holding an assignment. A fleet credential authenticates a kind or pool of
workers; it does not identify an individual process, prove which person requested
a run, or authorize every agent that process can name.

For managed execution, the server binds authority to `(run_id, run_incarnation_id,
generation)`. The public run ID is a lookup address. The persisted incarnation
identifies its original physical record. Generation identifies an attempt within
that record. Reclaim changes generation; deleting and recreating the same public
ID changes incarnation. Neither a timestamp nor a public ID is sufficient to
distinguish all these cases.

[`bindInternalRun`](../../../internal/auth/runbind.go) requires the
original-record proof and exact generation, checks the live assignment, applies
kind and pool scope, and derives the tenant from that assignment. A
runner-provided tenant header cannot substitute a different tenant on those bound
paths. Missing proof, including a historical unbound assignment, is refused.
Generation zero is an exact value rather than a wildcard. The incarnation is still
not an independent bearer credential: authentication, assignment ownership, scope,
and liveness checks remain necessary.

Optional workload mTLS adds another fact.
[`AuthenticateWorkloadTLS`](../../../internal/auth/workload.go) uses the verified
TLS chain and an allowed URI identity, while ownership also binds the public-key
fingerprint. A different key with the same URI cannot borrow an assignment.
Forwarded certificate headers and a certificate merely present on the request are
insufficient. [`RequireWorkloadAuthority` and
`RequireWorkloadOwner`](../../../internal/auth/workload.go) also recheck
deployment policy and expiry. This limits what a shared fleet token alone can
prove without claiming hardware attestation or protection from a compromised
trusted worker.

The regressions make these distinctions concrete:
[`TestMiddleware_RunBindingRequiresExactOriginalRecord`](../../../internal/auth/runbind_test.go)
covers missing, duplicate, superseded, and exact proofs;
`TestMiddleware_RunBindingGenerationZeroIsNotWildcard` covers attempt identity.
Operationally, planes and workers must agree on this protocol. An old worker
cannot be made safe by accepting an empty proof, and replacing a run row is not a
way to continue an old assignment.

## Delegation must narrow a particular caller's authority

A user claim is not automatically a downstream credential. In the constrained
exchange profile, strict JWT identity and explicit token forwarding are both
required. The assertion comes from the authenticating bearer token, through a
typed private field.
[`bindConnectorDelegation`](../../../internal/api/connector_delegation.go) selects
it from the bound assignment rather than accepting a worker's replacement token, a
tool argument, or a convenient `Extra` claim.

The connector fixes audiences, resources, scopes, maximum TTL, and any
actor-secret reference. Exchange-response validation refuses widening and
ambiguous protected fields. This is attenuation relative to the registered
exchange contract. The issuer and resource server still enforce the token's actual
authority. An issuer-supplied actor chain records an assertion, not possession of
every actor's key. Explicit forwarding also means the trusted worker receives the
authenticating token; calling the design server-only would conceal that exposure.
These limits are documented in [delegation and audit
correlation](../delegation-and-audit-correlation.md) and exercised by
[`TestConstrainedExchangeSubjectCannotBeSubstitutedBeforeNetwork`](../../../internal/connector/token_exchange_response_test.go).

Exact identity matters inside policy too. Trimming an agent ID, lowercasing a
reviewer, or joining arbitrary fields with a delimiter can alias two distinct
authorities. Positive grants and cache keys therefore preserve exact scopes and
tuples. Restrictive matching retains conservative compatibility behavior where
normalization prevents a padded restriction from becoming ineffective. This is a
deliberate asymmetry, not a universal rule that every string receives identical
treatment. [`TestPositiveGrantScopesAreExact`,
`TestRestrictivePaddedPredicateAndReviewCoverageRemains`, and
`TestDecisionCacheExactTupleDoesNotAliasSeparators`](../../../internal/policy/exact_identity_test.go)
are useful counterexamples to an overly simple normalization rule.

Argument identity needs similar care. A rounded large number can change what a
reviewer approved. Strict binding preserves numeric distinctions and rejects
ambiguous JSON rather than constructing a convenient approximate digest.
[`TestBindArgsDistinctWideNumbers`](../../../internal/policy/numeric_security_test.go)
captures that consequence. Friendly display formatting must not become
authorization identity.

## A permitted operation still needs a permitted route

The [destination-policy work](../connector-destination-policy.md) under
[RFE #113](https://github.com/getrunkite/runkite/issues/113) adds a routing
question after caller authority: which network address will receive the
credential-bearing request? A configured URL and a successful preliminary DNS
lookup cannot answer that if the transport resolves again or a proxy chooses
another route. The guard must control the client and the literal IP passed to
the actual socket, preserving the original hostname for TLS verification.

That observation also changes ownership. A connection pool belongs to an
operation and its immutable profile, rather than a global client shared across
profiles. Every DNS answer must satisfy the rule; choosing one allowed answer
would conceal a forbidden half of the set. DNS cancellation has its own bound
because the selected Go transport can detach the dial context from the request
deadline. A dialer timeout applied after resolution would not bound the resolver.

The profile is included in target-v5 approval identity and token-cache identity.
Ordinary permitted DNS rotation is a different event from changing that
configured contract. Neither establishes that the remote implementation is
unchanged. Private RFC1918/ULA services remain useful through explicit ranges,
while loopback, link-local, metadata and special-purpose address exclusions
stay refused. Normal TLS trust is retained.

Admin shows configuration and scope, not a green connection probe. Missing
metadata means unreported, which matters when an older server may omit the
field. Global Vault KV/lease clients and arbitrary worker networking remain
separate boundaries. The candidate now has bounded local Go/race, synthetic
TLS/HTTP, API, Admin and documentation qualification in the
[implementation record](../connector-destination-policy.md#local-qualification-and-remaining-gates).
Those fixtures do not qualify a real VPC/provider or an extended fleet soak;
CPH-02 merged through [PR #114](https://github.com/getrunkite/runkite/pull/114)
as `0b8ae600`, with runtime release pending.
The earlier CPH-01 receipts do not validate this transport change.

## An observation needs an owner, source and time

CPH-03, tracked by [RFE #115](https://github.com/getrunkite/runkite/issues/115),
turns a different ambiguity into explicit data. A setting can be configured,
a revision active in one process and a database check stale at the same time.
An old apply time does not imply stale policy if successful unchanged checks
continue. Freshness starts when a check began, since a stalled read must not
refresh its apparent age merely by completing late.

The [posture record](../effective-security-posture.md) preserves those separate
facts, with process identity and server timestamps. Actual audit writes supply
their own completion and policy revision; a report read does not create a probe
write. Backend interfaces, configured framework profiles and a green process
health endpoint supply no worker attestation or fleet revision barrier. Worker
observations and deployment qualification therefore remain unknown.

The browser must preserve this reasoning under failure. A transient error can
leave one clearly stale historical report visible, but 401/403 must erase global
data. A new process report replaces the whole old report, rather than mixing
favorable rows from different replicas. This December 4 candidate had
bounded local qualification, not a claim of deployed security health.
[PR #116](https://github.com/getrunkite/runkite/pull/116) merged as `557657ef`
after all 18 checks passed; runtime publication was still pending at that source milestone. The implementation record preserves
the sequence: desktop browser flow checks preceded the final frontend
provenance guards, which passed new unit/build checks.

## Acknowledgement must follow policy application

The [policy synchronization correction](../policy-overlay-synchronization.md),
tracked by [RFE #111](https://github.com/getrunkite/runkite/issues/111),
adds a v0.11.0 authority lesson to the v0.10.0 foundations. The previous
poller could fingerprint new SQL rows, encounter a failure during its separate
reload read, then remember the new fingerprint anyway. A later healthy poll saw
unchanged rows and skipped them. The missing fact was that the active engine had
actually applied the observation.

The correction reads grants and mandatory-HITL overlays from one consistent SQL
snapshot and swaps the pair through the existing engine. Only that applied pair
can advance the acknowledged marker. Failed loads preserve the previous state
and marker so ordinary polling can recover without another Admin mutation.
The complete SQL-read/application path is serialized with Admin refreshes, and
its skip decision uses the server's actual installed fingerprint. Otherwise an
older refresh can replace B after a poll remembers B, then make unchanged B
look safe to skip. The engine's active identity must remain the source of that
acknowledgement. This is one local application boundary, not a transaction
across replicas or separate operator edits. The 15-second interval remains a
cadence, not a revocation deadline during database failures.

A reconstructed consequence of this implementation is availability under SQL
failure at the cost of unbounded delay before a newly committed restriction
applies. Reading SQL before every protected decision would make database latency
and availability part of that decision; a stale-policy deny mode would introduce
another operator contract. This correction preserves the existing last-good
evaluator and repairs acknowledgement ordering. A 15-second poll therefore
cannot serve as an emergency revocation guarantee.

Strict snapshot reads require a compatibility check too. Invalid JSON or a
wrong tools shape must refuse the snapshot, while schema-valid SQL/JSON NULL
and empty lists retain existing all-tools meanings. The live MySQL regression
uses the migrated nullable column types. A test schema that rejects valid NULL
before the loader reads it would not qualify that compatibility boundary.

The same distinction explains an awkward Admin result: SQL may commit before a
local refresh fails. The mutation keeps its normal HTTP success status and
reports `applied`, `pending` or `disabled` through
`X-Runkite-Policy-Reload`. A pending refresh cannot undo the completed transaction.
Operators must inspect persistence and then verify application, rather than
repeat a create on the assumption that nothing changed. Even an applied result
is one local observation, not a fleet barrier. A new history service or another
evaluator would not repair this acknowledgement ordering.

The UI must retain the same distinction. A successful response with pending
refresh produces a warning after saving or deleting a grant/rule, rather than
an unqualified enforcement success. Missing response metadata means unknown,
not applied. Existing data-only API callers keep their return shapes; the two
policy forms opt into response metadata explicitly. This avoids changing every
Admin mutation to fix the local policy contract.

The [implementation record](../policy-overlay-synchronization.md#qualification-and-remaining-release-gates)
records the original failing proofs and completed local qualification. Full
Go/vet, scoped Linux race, live Postgres 17.12/MySQL 8.4.13/SQLite snapshot tests and
independent HTTP-engine recovery checks passed. The last checks inject one
replica's read failure and recover unchanged rows on Postgres, Postgres RLS and
MySQL. They do not kill the database or dispatch a live-provider agent. Admin
133/133, OpenAPI and static docs also passed. PR #112 subsequently merged as
`69b374e1` after all 18 hosted checks passed on `2abbf81`, and fresh merged-main
smoke tests passed. Runtime release remains separate; published v0.10.0 artifacts
retain their original path. Those results do not qualify the later routing change.

## An approval is a constrained capability

A managed approval binds tenant, agent, public run ID, incarnation, generation,
connector, tool, argument digest, configured target revision, policy revision, and
an optional observed tool-schema revision. Empty schema revision means exactly
that no schema contract was bound. It never means any future schema is acceptable.
A target or schema digest identifies a contract observation; neither attests a
remote implementation or its business behavior.

[`approvePendingAction` and
`checkPendingRevisions`](../../../internal/api/admin_pending.go) recheck policy,
approval requirements, target, and optional tool contract before recording
approval. Review cannot turn a continuing policy denial into permission. Changing
a target or policy requires fresh review rather than silently expanding an old
vote. Consumption later matches the same authority tuple and remains one-shot.

Requester identity and the approval plan are immutable. For managed work,
requester identity comes from the durable run manifest, not submitted tool
arguments. Requester exclusion requires captured verified identity. A legacy
display name cannot be repaired into verified authority by editing metadata.
Standalone governance is different: it has no managed Thread or Run, uses
authenticated API identity, and leaves continuation to the application.

Quorum counts distinct exact reviewer identities, not repeated requests.
[`ApprovePendingAction`](../../../internal/state/sqlcompletion/pending_review.go)
locks current managed authority and the pending operation, inserts a unique vote,
and changes status only after the retained count reaches the immutable threshold.
A partial quorum grants no dispatch capability. Reviewer authorization is also
tenant-scoped; knowing an approval ID is insufficient. The [review-scope
note](../tenant-scoped-review.md) explains the authenticated scopes around these
decisions. Two accounts may still belong to one human. Stable identity-provider
subjects and account governance are prerequisites for a meaningful
separation-of-duties policy.

This rejects the simpler “approved run ID plus matching arguments” design. That
design cannot distinguish replacement records, reclaimed attempts, changed
destinations, or changed review requirements. The cost is explicit operational
friction: legacy approvals need fresh submission, identity-provider configuration
matters, and writers must be drained and upgraded together when authority-bearing
storage contracts change.

## Evidence stops at the boundary it observed

A decision audit says which decision the plane made. With required audit enabled,
an unavailable durable write prevents allow or pending authority from proceeding.
Default best-effort audit preserves a different availability tradeoff.
[`TestRequiredAudit_UnavailableBlocksEveryStage` and
`TestRequiredAudit_PendingCannotSurviveFailedWrite`](../../../internal/policy/audit_required_test.go)
document the stronger mode. An audit write that failed cannot supply its own
retained row explaining that failure, so operational logs and traces still matter.

Managed action evidence extends this without pretending to transact with the
external world. As [connector action evidence](../connector-action-evidence.md)
explains, SQL commits dispatch intent and approval consumption together
immediately before the protected tool call. A rollback sends no protected call. A
lost commit acknowledgement can leave committed intent even though the callback
refuses to send. Initialization, discovery, and credential preparation can already
have contacted the upstream before this protected-call boundary.

The SQL transaction ends before the external tool executes. If a write reaches the
tool and its reply is lost, the correct observation can be unknown. Replaying the
tool because evidence persistence failed risks duplicating the business effect. An
action UUID identifies an attempt, not a downstream idempotency contract. The
receiver or business system must provide that stronger contract when required.

The [delivery outbox](../action-delivery-outbox.md) solves a different problem.
Evidence transitions and delivery records commit together, then a background
sender delivers immutable events. A lost collector acknowledgement causes the same
delivery ID to be resent; the collector deduplicates it. It does not cause the
business tool to run again. Synchronous delivery inside the SQL transaction was
rejected because the collector could accept an event before SQL rolled back.
Best-effort post-commit delivery alone loses events after a crash. The outbox
trades those failures for retained queues, retries, receiver deduplication, and an
operator capacity obligation. It provides neither exactly-once network delivery
nor proof of external effect.

## Credentials have a separate lifecycle

Ordinary `vault:` secret resolution reads KV material. Dynamic database
credentials use a separately registered lease binding and a credential-aware
trusted consumer. [`Manager.Execute`](../../../internal/credentials/manager.go)
records issuance intent before contacting the provider and refuses automatic
reissuance after an uncertain outcome. The distinction matters because asking
again can create a second live credential while losing the first cleanup handle.

The database stores metadata and an encrypted protected handle, not the issued
username and password. [`protect.go`](../../../internal/credentials/protect.go)
binds encryption to owner, record, and binding identity. Cleanup keys and
historical provider configuration must remain available outside that database.
Losing a key does not prove revocation. The [credential lifecycle
note](../credential-lifecycle.md) explains the resulting backup, rotation, and
reconciliation duties.

Renewal requires current exact ownership. Cleanup can intentionally revoke a known
old owner's handle after reclaim, without gaining access to a replacement owner's
credential. A callback deadline reflects the actual granted TTL; a later manual
renewal does not extend an already supplied deadline. Trusted consumers must honor
cancellation and expiry. This is not automatic interruption of arbitrary code, and
secrets briefly exist in trusted process memory.

[`TestUnknownIssuanceSurvivesRestartWithoutRetry`,
`TestReclaimBetweenIssuanceAndUseCannotReleaseCredential`, and
`TestProtectedHandleCannotMoveAcrossOwnerAndTenant`](../../../internal/credentials/manager_test.go)
expose the essential failures.
[`TestVaultLookupNeverTreatsArbitrary404OrErrorsAsRevoked`](../../../internal/credentials/vault_test.go)
prevents an outage from masquerading as cleanup. If issuance succeeded but no
handle was observed, local bookkeeping cannot discover the credential by optimism.
Provider audit, the registered role's own TTL ceiling, and explicit reconciliation
remain necessary.

<a id="credential-evidence-has-more-than-one-clock-unreleased"></a>

## Credential evidence has more than one clock (v0.11.0)

[CPH-06A / RFE #129](../credential-health-evidence.md) separates a local
configuration observation, a historical lifecycle row and a real scoped access
check. The first slice projects metadata only. Access remains unverified; a page
read must not issue, renew, revoke, look up or decrypt a provider lease.

An active row can have a recent timestamp because reconciliation saved an
unchanged record to rotate its scan. Its CAS version is not a secret generation.
The provider binding hash can also stay constant while token contents rotate.
Those observations are accurate individually but cannot be combined into a
working-login claim. Likewise, a recorded TTL passing is not provider-confirmed
revocation, and a revocation intent can precede the actual network call.

Read the exact state/reason pair, keep historical configuration for old cleanup
and display absent/malformed evidence as unavailable. The separate shipped
[CPH-06B management-token snapshot](../vault-provider-verification.md) supplies
one explicit Vault inspection receipt, not a database-login result. An actual
database-access check still needs its own authorized harmless operation and
exact target, identity, grant/scopes, secret generation, time and expiry.
Neither that future check nor the token snapshot changes what the metadata-only
ledger can establish.

## Walking through an uncertain operation

Consider a hypothetical invoice-refund agent. Alice requests a refund, and a
worker receives record R, incarnation I, generation 7. The connector requires two
reviewers and excludes Alice. The pending operation captures Alice from the
durable manifest and binds the exact refund arguments and current destination.
Repeating one review request cannot supply two votes.

Before dispatch, the connector target changes. The old approval cannot follow the
new destination; the operator resubmits for fresh review. If generation 8 later
owns the assignment, generation 7 cannot recover authority by presenting the same
public run ID. Its original proof is necessary but no longer sufficient.

After valid review, suppose SQL commits intent and the external refund accepts the
request, but the reply disappears. The retained evidence must permit an unknown
outcome. An outbox retry can repair delivery of that observation, not safely
refund again. An operator needs the downstream system's reconciliation or
idempotency contract before creating another attempt. If a dynamic credential's
revoke also times out, that uncertainty remains separately visible. One green
policy decision cannot collapse all three outcomes into success.

These are layered controls. Cooperative SDK tool hooks govern supported invocation
paths; arbitrary in-process HTTP or SQL can bypass them. Execution pools route
authorized work to separately credentialed fleets, but workers within a fleet
remain trusted. The [external workload boundary](../constrained-execution.md)
separates generated code from worker credentials. Its OpenShell profile remains
experimental; the [effective-policy qualifier](../openshell-effective-policy.md)
observes loaded policy around fixture execution, not continuously enforced kernel
state or an atomic check-to-exec guarantee.

The architectural consequence is to reuse the existing policy decision point,
Vault issuer, and external isolation runtime rather than build another vault or
policy engine. That is a retrospective interpretation of the boundaries above,
supported by the design notes' explicit reuse choices. Stronger requirements would
change the integration contract: hostile code needs independently qualified
isolation; distinct-human quorum needs identity governance; exactly-once refunds
need business-system support. Adding another local allow boolean cannot supply
those guarantees.

## Study questions

1. Why can neither a fleet token nor an incarnation alone authorize checkpoint access? Trace [`bindInternalRun`](../../../internal/auth/runbind.go) and its exact-record regression.
2. Which changes invalidate a human approval, and why is an empty schema revision not a wildcard? Follow [`checkPendingRevisions`](../../../internal/api/admin_pending.go) and [approval authority](../approval-authority-and-quorum.md).
3. After a lost response, which retry repairs evidence delivery and which might duplicate a refund? Compare [action evidence](../connector-action-evidence.md) with the [outbox](../action-delivery-outbox.md).
4. Why can a known old lease be cleaned up while unknown issuance remains unresolved? Read [`Manager.Reconcile`](../../../internal/credentials/manager.go) alongside `TestUnknownIssuanceSurvivesRestartWithoutRetry`.
5. What can a policy synchronization fingerprint establish? Explain why failed application must not advance it, why a late older apply invalidates a poller's private marker, and why local ordering does not prove fleet-wide revocation. Which valid NULL/empty shapes must a strict snapshot reader preserve? Follow [RFE #111](https://github.com/getrunkite/runkite/issues/111) and [the synchronization record](../policy-overlay-synchronization.md).
6. Why is a preliminary DNS lookup insufficient for a credential-bearing request? Explain the socket, pool, proxy and cancellation boundaries, then distinguish a configured profile from verified reachability. Follow [RFE #113](https://github.com/getrunkite/runkite/issues/113) and [the destination-policy record](../connector-destination-policy.md).


<a id="preview-proves-a-comparison-not-publication-unreleased"></a>

## Preview proves a comparison, not publication (v0.11.0)

CPH-03 merged through [PR #116](https://github.com/getrunkite/runkite/pull/116) as
`557657ef`, after all 18 checks passed, with runtime release pending. The first
CPH-04 phase, [RFE #117](https://github.com/getrunkite/runkite/issues/117), compares
a frozen active HTTP-process evaluator with replacement grants/HITL overlays.
Its [record](../policy-change-preview.md) explains why the effective policy hash
is insufficient as the editing baseline: a hidden configured layer can change
underneath the same overriding row. A separate source digest binds those raw
layer boundaries; the overlay digest identifies editable content.

Raw JSON draft transport preserves exact strings and numbers. Reusing the live
evaluator avoids a second policy language, but external PDP behavior still needs
an explicit revision-bound fixture or remains indeterminate. The report omits
admission, persistence, credentials, execution and rollout, and grants no runtime
authority. Existing CRUD still saves immediately. Preview alone supplies neither
a publication transaction nor fresh publication identity; the separate
[CPH-04B4 workflow](../policy-publication-and-rollback.md) adds conditional
publication and content rollback with those prerequisites.

Recall: when can two identical effective hashes represent different editing
baselines? Why does a successful preview not fence the next Admin save, authenticate
a declared principal, or prove that a remote provider will accept credentials?


<a id="an-app-owned-approval-also-needs-a-policy-owner-unreleased"></a>

## An app-owned approval also needs a policy owner (v0.11.0)

The [CPH-04B1 record](../embedded-approval-policy-binding.md) closes a consumer
gap before adding bulk policy publication. Expiring app-owned rows previously
lost their policy revision in shared SQL handling; current-plan polling could
then keep returning approved after configured authority changed. The correction
retains the exact decision revision through persistence, pending identity, review
and active polling. It preserves exact proposal bytes and historical votes; it
does not retag old decisions with new authority.

App-owned execution still happens outside the plane. Polling checks the current
local revision without contacting the PDP, and cannot recall a response already
handed to the app. A-to-B protection is also not A-to-B-to-A protection: restoring
content can restore a content hash. B1 alone left that gap. The subsequent B2
durable head and B3 fresh-generation binding covered cooperating SQL writers and
approval/cache/action/dispatch consumers before B4 added Publish and Restore.
A successful SQL commit and an active local replica remain different observations.


<a id="durable-history-and-active-authority-are-different-clocks-unreleased"></a>

## Durable history and active authority are different clocks (v0.11.0)

The [CPH-04B2 record](../policy-history-foundation.md), tracked by
[RFE #121](https://github.com/getrunkite/runkite/issues/121), gives all four
immediate SQL overlay writers a shared head/history transaction and adds an
internal conditional replacement primitive. B2 added the read-only recorded
changes page; the later B4 workflow owns Publish and Restore. A storage generation
can identify a durable commit while a process still enforces earlier content;
generation was not part of B2 runtime authority. The subsequent B3 binding merged through
[PR #124](https://github.com/getrunkite/runkite/pull/124) as `ad78e032`, after all
18 checks passed; its runtime publication was still pending at that source milestone.

Bootstrap records what exists, not who created it. Reconciliation acknowledges
observed content, not its cause. Old binaries and direct SQL do not join the
cooperative head lock. Drift is therefore evidence to investigate and a block
for participating writers, not proof that every intermediate write was recorded
or a new runtime deny gate. History reads never initialize or repair the ledger.

Recall why the canonical content digest excludes row timestamps while the old
polling fingerprint includes them. Explain why a lost commit acknowledgement
needs the same operation ID, why replaying an old receipt must not reinstall old
content, and why a decimal generation must not become a rounded JS number.


<a id="an-epoch-belongs-inside-the-authority-hash-unreleased"></a>

## An epoch belongs inside the authority hash (v0.11.0)

The [CPH-04B3 record](../policy-authority-generation.md) under
[RFE #123](https://github.com/getrunkite/runkite/issues/123) closes the local SQL
A-to-B-to-A hole left by content-only revision identity. Applied lineage,
generation, publication ID and content/row fingerprints now contribute to the
existing `policy-v1` digest. Its format stays fixed for storage/client
compatibility; a prefix cannot prove which semantics a replica runs.

Rejecting a regressing snapshot does not replace a last-good engine with global
deny. Its older local enforcement and identity can remain active while SQL checks
are stale. Report those facts separately. The last audit/export callback can
also span a policy change; the final decision veto must follow it, even though
the observer may already have recorded the older captured evaluation. An audit
allow therefore need not mean the returned result allowed or a tool executed.

Recall why preview candidate identity is hypothetical under a captured baseline,
why historical SQL reads do not attest active application, and why config/PDP ABA,
a partitioned old replica or a full database restore/restart still require
separate controls. B3 alone adds no public mutation; the subsequent B4 workflow owns that boundary.

<a id="publish-conditionally-recover-the-operation-then-observe-application-unreleased"></a>

## Publish conditionally, recover the operation, then observe application (v0.11.0)

The [CPH-04B4 record](../policy-publication-and-rollback.md), tracked as
[RFE #125](https://github.com/getrunkite/runkite/issues/125), joins three distinct
questions: what evaluator was compared, which SQL head/rows a writer may replace,
and which immutable operation result survives a lost response. A source digest
is not a SQL lock; a storage receipt is not proof of local/fleet application.

The surprising ordering is deliberate. Reconcile an identical already-committed
operation before asking whether its old preview is still current, since its own
commit changed that source. But the replay lookup must be read-only: using the
ordinary commit path to look for a receipt can write on a miss before validating
the process source. The complete public intent and verified actor bind replay.
A different body or actor cannot reuse an operation UUID.

Rollback restores complete recorded After content through the same CAS path as a
new generation. It does not restore the earlier authority identity or approvals.
Metadata-only history is not empty policy, and current drift still blocks.
Publication normalizes no hidden representation: canonical row order/empty filter
handling must be explicit before a fresh preview, because even apparently equal
effects can report different rule provenance after reordering.

Recall: why can an old receipt be reconciled after a later policy applies? Why
must `receipt_applied`, `newer_applied` and pending reload remain separate? What
exact request material is needed after an uncertain POST, and what is lost when
a memory-only UI clears global data after access loss? B4 bounded local
qualification is recorded separately from the merged B3 results. PR #126 merged
as `64fccb15` after all 18 checks passed. All nine observed post-merge workflows
also succeeded. Runtime publication was still pending at that source milestone.

## Why provider inspection does not turn a lease green

The [CPH-06B decision record](../vault-provider-verification.md) separates an
explicit Vault management-token snapshot from ephemeral issued DB credentials.
Self lookup proves one authenticated inspection; path capabilities omit parameter
constraints. A token file can rotate after the check, and an audit write can fail
after external work. Preserve historical receipts, partial outcomes and unknown
current access. Do not overwrite lifecycle records or trigger provider work on a
page read.

The connector package already imports credentials for token exchange, so
importing its guarded transport back into credentials would create a cycle.
Trusted bootstrap injects the client factory instead, preserving one destination
guard without copying its rules. This inspection profile remains separate from
existing Vault lifecycle transports. Its receipt's age bounds an observation,
not the token's future validity.

The follow-up [real Vault qualification record](../vault-live-qualification.md)
under [RFE #133](https://github.com/getrunkite/runkite/issues/133) asks the next
question: does an actual pinned server emit the identity/type/use-count/TTL and
four-path capability shapes assumed by the fixture? Final local Linux arm64
14-case race and actual browser evidence now answers that for the recorded source,
Go 1.26.11 and Vault 2.2.2. The separate corrected hosted Linux amd64 race job
also passed all 14 cases; PR #137 merged as `4a952fd5` after all 18 checks passed.
A TLS
fixture can share the parser's incorrect assumption, so test a normally minted
token instead of relying only on a custom root token. Explicit inspection ACLs
are separate from the capabilities reported for database and lease operations.
The passing provider run establishes no database login or role/plugin
configuration. Those remain different evidence boundaries.
