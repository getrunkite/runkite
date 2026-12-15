# 5. A passing implementation is only one part of a release

[Notebook home](README.md) · Previous: [integrations and operator truth](04-integrations-discovery-and-operator-truth.md) · Next: [publication resilience](06-publication-resilience.md)

This chapter uses recorded failures to explain the qualification and release
design as of v0.10.0. It is an engineering account, not a current deployment
checklist. Follow [Releasing](../../releasing.md) and the
[operator runbook](../../ops-runbook.md) when performing those operations.

## Final v0.11.0 publication, December 15

The [publication record](../release-verification-v0110.md) binds final source
`836f9b51` to the actual public distributions. The December 6 candidate used
Go 1.26.11; newly published advisories made its earlier evidence insufficient
even before application source changed. Updating the compiler and `x/net`
required fresh affected archive/image qualification. Those local artifacts
established their own inputs and behavior. The release workflow rebuilt them,
so actual public files and image digests required separate verification.

Four executable archives, four registry projects and six image platform variants
passed their recorded public/runtime gates. macOS arm64 ran natively; macOS x86_64
used Rosetta, and Linux x86_64 used userspace emulation on the local arm64 Docker
VM. These results are not native hosted AMD64, production HA or independent
assessment. The final record retains the exact environments and installed-consumer
contracts rather than extending an earlier source fixture by assumption.

The original release failed npm verification. Personal publication of the retained
runner tarball repaired availability; subsequent package-only recovery verified
matching-existing bytes without another upload. Neither operation proved runner
OIDC publishing authority. Keeping the original failed controller and the narrower
successful recovery explains what changed without rewriting the authentication
path that failed.

<a id="unpublished-v0110-candidate-qualify-the-bytes-that-will-ship"></a>

## Historical v0.11.0 candidate qualification, December 6

The [v0.11.0 candidate record](../release-candidate-v0110.md), tracked under
[RFE #146](https://github.com/getrunkite/runkite/issues/146), begins final
qualification after the eight CPH source slices. Their individual results and
the connected worker/browser proofs answer concrete questions. They are not
automatically results for packages rebuilt with a new version or different
embedded assets. Even a version-only change alters distribution metadata and
the binary's reported identity. Freeze the final source, build the distributions,
then retain their hashes and actual installed/runtime checks.

The consequence is a separate candidate checklist, rather than rewriting a
historical success with a later commit. The Chrome proof stays bound to its
tested `e31a13ba` inputs and the explicit later file-input comparison. The hosted
milestone stays bound to `6edcd6d` and its retained artifact. If the next build's
relevant inputs change, compare them and rerun affected gates before making a
new claim. A documentation merge, embedded UI build and static-site deployment
also have different consumers; only some alter an installed control plane.

Two rollback questions must stay separate in release discussions. Conditional
policy rollback publishes old content with new authority, preserving the change
history. Rolling software back across the new SQL ledger requires an operator
maintenance/backup/reconciliation plan. Restoring an older approval's apparent
validity is not a safe substitute for either operation.

Finally, a candidate pass is not publication. Saved publishing configuration does
not prove a fresh upload, and an upload acknowledgement does not prove which
public bytes a user installs. Keep the v0.10.0 npm authentication failure as
history, record the next release's actual path, and promote the website's release
labels only after public artifacts pass verification. At this original candidate
snapshot v0.11.0 remained unpublished, with gates pending where no new receipt
existed. The December 15 publication account above supplies the later evidence.

### Candidate finding: durable completion and notification are separate

The first 0.11.0 candidate built valid archives and images, yet its native
Langflow milestone exposed a waiting bug. SQL could commit a terminal
reconciliation-required/unknown result before a cancelled producer context
interrupted usage-hold finalization and broker close. The initial waiter depended
on that signal; existing reference retries already polled durable state. A
committed result and delivery of its notification are different events.

The repair keeps the broker's immediate path and adds a 250 ms durable
fallback fenced to the original physical run, with an owned subscription context
cancelled when the waiter returns. Polling an arbitrary current row with the same
public ID would introduce a different identity bug. Repeating finalization or
the external effect would cross a different authority boundary. An observed
unknown result must remain an error requiring reconciliation, even when it can
now be returned promptly.

This trades additional bounded-frequency reads for recovery when the signal is
lost. It does not establish a bound on database query cost or production load.
The candidate record preserves the first failure separately. Repaired source
`7f1aa740` passed sixteen targeted Linux arm64 SQLite/in-process race tests and all
fifteen installed-consumer milestone cases, with fresh archives and images
rebuilt from that source. Retained package-input/member equivalence is recorded
explicitly rather than calling different wheel containers identical. Hosted CI
and publishing readiness were still separate gates at that candidate snapshot.

Cleanup claims also need their own boundary: the waiter cancels its owned
subscription context, and Redis honors it. The current in-process broker retains
its subscription until broker close. A passing caller-cancellation guard does
not independently establish resource removal in every backend.

The candidate's source scan supplies another useful distinction: the normal
symbol-level gate exited zero while reporting a module-only advisory, with no
package/function trace. Record both facts. A gate's success, its reported
findings and separately checked import/reachability evidence answer different
questions; none permits a blanket vulnerability-free claim.

<a id="unreleased-follow-up-qualify-the-chain-after-its-slices"></a>

## Historical consuming qualification, December 6

The eight CPH slices have separate bounded evidence and merged source.
[The cross-feature milestone](../control-plane-milestone-qualification.md),
RFE #142, asks a different question: do freshly installed workers and a native
LFX caller preserve the same policy contract while policy and credentials change
and an assigned worker crashes? The bounded local artifact-fresh run passed all
three consumers and five cases on the named Postgres/Redis fixture. Each consumer
retained four observed effects, one assignment and six original-attempt action
rows, including an unknown final action. SIGKILL plus an explicit trusted-queue
Nack drove replacement recovery. Autonomous lease-reaper timing was not tested.
Package creation and earlier green suites would not establish these observations.
The uploaded hosted receipt also passed on PR #143 head `6edcd6d`. The record
preserves a reproduced startup race, its bounded TCP SQL readiness repair and an
unexplained earlier Go timeout. No timeout or security gate was loosened.
PR #143 merged as `20cb7949` after all 19 checks passed, including the unchanged
Full CI rerun. Runtime release was still pending at that source milestone.

Record the exact artifact and executable-source hashes even while a source-built
package retains version 0.10.0. Preserve failures and cleanup receipts. This
maintainer qualification neither establishes independent assessment under RFE
#52 nor changes deployed Security posture from Unknown. CPH-08 needed a separate
file-boundary observation: its first in-app browser pass clicked Save but could
not observe a saved file. The later [RFE #144 native Chrome qualification](../browser-evidence-save-qualification.md)
observed the completed download and independently matched the actual file to the
authenticated server capture. Keep the browser interaction, filesystem bytes and
unchanged fixture evidence separate. Unit tests or a worker milestone could not
substitute for that observation.

## Begin with the claim, then choose the test

Suppose a worker test passes with a mocked model and mocked network. That can
show how the worker responds to the supplied messages and errors. It cannot
show that the published package contains the same code, that built-in Node
fetch accepts its TLS dispatcher, or that a second plane preserves authority
after another process dies.

Those are different claims with different observable boundaries. One useful
way to read Runkite's later development is as a sequence of discoveries that
the previous test boundary was smaller than the claim being made.

The consequence is not to replace unit tests with one enormous production
simulation. Unit tests provide fast, precise counterexamples. Installed-artifact
tests catch packaging and runtime boundaries. Real-plane fixtures exercise the
protocol and persistence together. Multi-process fault tests cover a bounded
failure topology. Each adds evidence without proving everything above it.

The [real Vault qualification follow-up](../vault-live-qualification.md) under
[RFE #133](https://github.com/getrunkite/runkite/issues/133) applies the same rule
to provider metadata. Synthetic bodies can validate a parser while sharing its
wrong assumption about token identity or response shape. An isolated real Vault
server adds one versioned compatibility boundary, not a database-login result.
The runner uses normal TLS and the production destination guard on an internal
Docker network. Final local 14-case race and actual Admin/Review browser runs
passed against matching frozen source snapshots. The corrected hosted Linux
amd64 race job then passed all 14 cases with matching input hashes, and PR #137
merged as `4a952fd5` after all 18 checks passed. Its first failed private-file
ownership boundary remains part of the record. Record negative controls, actual
case execution, evidence consumption and owned-resource cleanup before changing
status. Image download or container startup alone is insufficient.

The first real run illustrates why evidence helpers need scrutiny too: revoked
and expired tokens were correctly denied, but their audit records did not carry
the authenticated identity assumed by the fixture. Keep the suite red until the
assertion names its narrower request-window evidence. Valid-token cases retain
exact HMAC correlation. The new hosted race job targets Ubuntu amd64; a local
arm64 result and a stable before/after source snapshot establish different facts
from a hosted pass. The corrected hosted amd64 result subsequently passed all
14 race cases; PR #137 merged as `4a952fd5` after all 18 checks passed.

Runner delivery has independent failure modes. Real parallel attempts exposed a
shared image tag/attestation race, and Docker 29 did not provide the requested
browser mapping on an internal-only network. A built image and a running
container proved neither image selection nor browser reachability. The runner
now uses per-run tags plus immutable image IDs; the optional browser path uses
an ownership-checked loopback TCP relay to one internal container address, with
no published Docker port or second network. Hosts without a route to that private
address keep browser qualification unsupported, rather than receiving a weaker
network configuration and an unsupported success claim.
The recorded final race and browser runs used the same executable-input digest,
actual Go 1.26.11, Linux arm64 and Vault 2.2.2, with no skips or cleanup failures.
The new live job blocks the existing required CI aggregate; adding that gate is
still separate from observing its first hosted pass or cutting a runtime release.

This distinction also explains the backend support tiers in
[Architecture](../../architecture.md#backend-support-tiers). Postgres plus Redis
is the Supported HA composition. Merely implementing a storage or queue
interface does not establish identical governance, transaction or failover
semantics on every backend. Mongo's SQL-only feature limits and Kafka's
explicit weaker mode must remain visible even when other tests pass.

## A concrete failure: the TLS helper was correct at the wrong boundary

The [Node fetch compatibility record](../node-fetch-tls-compatibility.md)
documents a packaged TypeScript worker that could reach gRPC but failed HTTP
preflight under Node 22.19.0. The installed Undici dispatcher and the built-in
fetch expected different callback contracts. A mocked fetch did not exercise
that interface.

The worker's refusal was operationally expensive: the assignment could not
execute and became recoverable. Refusing was still preferable to running after
an unconfirmed ownership check. A transport problem must not become an
authorization bypass.

The repair in [tls.ts](../../../typescript/runkite-runner/src/tls.ts) uses
Undici's public `Dispatcher1Wrapper` from `httpDispatcher`. Runkite did not
implement another HTTP stack or disable certificate validation. Its
`HTTPSOnlyAgent` still refuses plaintext use of client credentials. The
dependency owns the translation between its supported dispatcher contracts.

This is a useful example of where integration effort belongs. The problem was
not solved by another abstract interface inside Runkite. It was solved at the
dependency's real compatibility boundary and then tested with the installed
package on both advertised Node test versions. Read
[workloadIdentity.e2e.test.ts](../../../typescript/runkite-runner/src/workloadIdentity.e2e.test.ts)
alongside the small TLS tests, rather than treating either as a replacement
for the other.

## Negative controls make a security test falsifiable

A security fixture that accepts the expected configuration can be broken in
the same way as the implementation. It needs cases that should fail. If an
incorrect peer, missing assignment identity or widened policy also passes,
the fixture has not demonstrated the intended distinction.

The external-runtime work adds another complication. A sandbox appearing
absent after a final force-cleanup does not show that ordinary worker
cancellation removed it. The observation must happen before the final sweep.
Similarly, an inner script returning success does not establish that its
supervisor observed the expected identity, cancellation and cleanup evidence.

The shared acceptance design in
[isolated_ha_evidence.py](../../../scripts/isolated_ha_evidence.py) and the
[constrained execution record](../constrained-execution.md) make those questions
explicit. Deliberate child environments from
[isolated_fixture_environment.py](../../../scripts/isolated_fixture_environment.py)
avoid accidentally inheriting a local credential or alternate backend.
Structured receipts distinguish an executed control from a missing, skipped or
merely requested one.

The separate [effective-policy checker](../../../scripts/isolated_policy_qualification.py)
and [OpenShell policy record](../openshell-effective-policy.md) address policy
snapshots. Even then, observed current/loaded policy plus a checker's containment result
does not atomically bind the next exec, prove continuous kernel enforcement or
discover every hidden provider credential. Repeating a bounded failover fixture
does not turn it into a long-running production soak. Independent assessment
remains a separate activity. The engineering decision is to make the evidence
more specific, not to inflate the name of the guarantee.

## Publication is a distributed workflow too

A release has several independently failing destinations: GitHub archives,
OpenAPI assets, npm packages, PyPI files and multi-architecture image indexes.
A Git tag identifies intended source. It does not prove that all those systems
accepted and now serve the intended artifacts.

```mermaid
flowchart LR
  S[Selected source and tag] --> B[Build intended artifacts]
  B --> U[Publish missing artifacts]
  U --> V[Download and verify public bytes]
  V --> I[Test installed artifacts]
  I --> D[Promote docs and site availability]
```

The arrows are reasoning and evidence requirements, not one atomic transaction.
Go publication can succeed while one registry fails. A registry can accept an
upload before its normal public endpoint serves it. A retry may encounter an
existing immutable version rather than an empty destination.

The first defense is identity. `check_release_versions` in
[check-release-version.py](../../../scripts/check-release-version.py) compares
the coordinated Go release, Python/npm metadata, linked package snapshots and
Helm versions. The tag must agree too. Protocol negotiation capabilities,
framework dependency pins and schema migrations have their own meanings;
incrementing every number to the application version would erase those meanings.

[GoReleaser](../../../.goreleaser.yaml) supplies binary version, commit and
build-time metadata and includes legal files and the embedded Admin assets.
The distinction between source and payload continues after compilation:
checking out the right Git commit does not show that an installed wheel, npm
tarball or architecture-specific image contains that commit's implementation.

## Why recovery keeps the original identity

[release_artifacts.py](../../../scripts/release_artifacts.py) builds intended
packages, records integrity and member manifests, and checks public registry
contents. It never publishes by itself. `archive_members` includes each regular
file's bytes and mode; a matching package name/version alone is insufficient.
For PyPI recovery, archive timestamps may differ while member bytes remain
identical, so container-byte identity and normalized member identity are
different checks. The v0.10.0 independent public verification additionally
compared the actual files to the original retained bytes.

The checker treats only an explicit metadata 404 as absence. Authentication
failures, uncertain network failures, malformed responses and content
mismatches are errors, not permission to upload again. Public reads are bounded
and restricted; registry-controlled download metadata cannot send the checker
to an arbitrary host.

Consider the dangerous simpler recovery rule: if any release job is red,
rebuild everything and publish again. Some destinations may already contain
the first attempt. Rebuilding can change archive bytes, dependencies or
metadata, while moving the tag destroys the link between the original attempt
and its evidence. Neither action explains what users already downloaded.

`prepare` in
[prepare_release_recovery.py](../../../scripts/prepare_release_recovery.py)
instead resolves the immutable tag, validates the original tag-push workflow
and source, requires successful original version/Go publication jobs and checks
the matching published GitHub Release. Recovery separates runtime source from
the controller performing repair. The documented PyPI recovery verifies the
original retained files without upload authority. npm recovery uses the
validated original source and verifies existing content or publishes a genuinely
missing package under its defined checks. Go and container publication stay
outside that package-only path.

The tests are worth reading as a specification. In
[test_release_artifacts.py](../../../scripts/test_release_artifacts.py), compare
`test_matching_metadata_does_not_hide_different_tarball`,
`test_existing_download_404_and_network_failure_are_not_absence` and
`test_changed_local_artifact_is_never_used_for_recovery`. In
[test_prepare_release_recovery.py](../../../scripts/test_prepare_release_recovery.py),
`test_rejects_wrong_run_provenance` and
`test_requires_both_successful_original_jobs` explain which evidence a caller
cannot substitute.

## An upload acknowledgement is not public availability

Publishing authority is specific to the path that actually succeeded.

The [v0.10.0 publication record](../release-verification-v0100.md) preserves an
instructive partial result. npm governance uploaded successfully through Trusted
Publishing, but its original short public-visibility check expired. npm runner's
automated authentication failed; the maintainer published the unchanged retained
tarball through the personal account and completed npm verification directly.
The PyPI helper used OIDC and the PyPI runner used its project token.

Those are four different observed authentication paths. A configured Trusted
Publisher is not proof of a successful live token exchange. A later
matching-existing check is not a new authenticated upload. A GitHub Actions
`continue-on-error` step can have a successful conclusion after its actual
attempt failed, so the workflow records step outcomes separately.

The post-tag controller waits up to 300 seconds for explicit missing npm
artifacts to become visible. It still refuses uncertain or mismatching results.
Increasing a bounded read wait addresses visibility lag; it does not repair
runner publishing authority or justify moving an immutable version.

## A release record must state the shape of its proof

For v0.10.0, the record distinguishes four downloaded binary executions,
registry-file verification and installed contracts, six image runtime checks
and remote vulnerability scans. Local amd64 execution used emulation, which
is not native hosted Linux qualification. Matching embedded Admin assets is
not a browser test on every architecture. The source/hosted HA evidence has
its own commit identities and scope.

The accepted Admin dependency exception is another example of precision. The
v0.10.0 record names the advisory, exact manifest/lock/report binding and
November 25, 2026, 00:00 UTC expiry. This historical description grants no future
exception and does not mean the vulnerability was fixed. Likewise, the image
scan policy's HIGH/CRITICAL and `--ignore-unfixed` scope does not establish that
an image contains no vulnerabilities.

An operator also needs to know how to deploy the change. Original-record
accounting and assignment identity require matching planes, workers and custom
integrations, migrations 23/24, stopped writers, backups and reconciliation of
ambiguous legacy evidence. A convenient mixed-version fallback would reintroduce
the missing-proof behavior the new protocol refuses. The upgrade sequence and
rollback limits are therefore part of the design, not release administration
added after the interesting engineering.

## Documentation and the public UI are operational outputs

A feature can be implemented and still be unavailable in a user's existing
package. Conversely, a published feature can remain effectively undiscoverable
behind an obsolete unreleased label. That is why availability promotion follows
actual artifact verification, while historical tag records remain intact.

The static product website and the embedded Admin are also different artifacts.
[site-hosting.md](../../site-hosting.md) explains the current Cloudflare custom
domain and separate Pages bundle. They serve documentation and recorded
illustrations; neither executes the Go plane, database or runners. Keeping an offline public Admin entry point preserves its
URL without pretending that an animation is live backend traffic. This mirrors
the wider design principle: presentation must describe observed authority and
state accurately.

## Practice the causal explanation

1. Why did the Node 22 failure survive a mocked fetch test? Point to the real
   dispatcher boundary and explain why disabling TLS checks would be a different,
   unacceptable change.
2. A publish command succeeds but a registry GET returns 404. What do you know,
   what remains uncertain and which operation should be retried? Read
   `public_get`, `check` and their negative tests.
3. Why can package recovery succeed while the original Release remains red?
   Explain original upload outcomes, immutable source and matching-existing
   verification as separate facts.
4. What does an amd64 image smoke on an arm64 laptop establish? Name the extra
   evidence needed for a native-runtime or HA claim.
5. Why does a coordinated upgrade belong in a system-design explanation?
   Describe the invariant an older writer would violate, then explain why
   preserving ambiguous legacy evidence is safer than guessing its owner.
