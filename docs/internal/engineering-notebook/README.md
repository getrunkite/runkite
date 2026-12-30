# Runkite engineering notebook

## v0.12.2 security update

Check the [publication record](../release-verification-v0122.md) for archive
checksums, image digests and package verification. Follow the [operator
runbook](../../ops-runbook.md#v0122-tracing-upgrade) to verify trace export.

## v0.12.1 release

Check the [publication record](../release-verification-v0121.md) for
artifact identities and the [runner guide](../../runners.md#typescript-interrupt-compatibility)
for resume and rollback behavior.

## December 22 dropped response experiment

[Did the bank issue the refund?](../homepage-refund-demo.md#did-the-bank-issue-the-refund)
explains why the application checks a receipt by reference after a lost
reply. A loopback test counts refund calls, ledger entries and lookups
separately. It also checks that the original connector evidence survives.

## December 22 refund amount experiment

[Can the agent change the amount after approval?](../homepage-refund-demo.md#can-the-agent-change-the-amount-after-approval)
compares $500 and $5,000 within one active run. The test checks the
decision records and counts calls at the fake bank, including a second
attempt after the original approval was used.

## December 22 homepage tour

[How to introduce the control plane](../product-presentation.md) records
why the managed path now comes before the vLLM guide and the approval
example. It distinguishes the recorded Admin samples from a single trace
and explains how the two sites serve the films independently.

## December 22 refund evidence

[Why can an approved refund stay unsent?](../homepage-refund-demo.md)
explains why the two $500 decisions both show zero calls, what the $99
control proves and why a fake bank reply cannot prove payment. It covers
the December 19 demo and the December 22 update.

## December 19 release verification

[How do we know the public files match the release?](../release-verification-v0120.md)
traces the tag to the archives, packages and multi-platform images. It also
explains why the setup builder changes its probe and image pins together.

## December 19 control-plane runtime

[Why did a passing arm64 echo still block publication?](../distroless-control-plane.md)
covers the base image decision, how to migrate a Compose probe, and which
checks catch missing runtime files or a misleadingly clean scan.

## December 18 release qualification

[What can a v0.12.0 operator rely on?](../release-candidate-v0120.md)
separates the public setup builder, live run records and local exercises.
It explains why a link must retain the tenant after a successful lookup
and why source qualification leaves published download pins unchanged.

## December 18 model gateway interoperability

[Why did a streamed reply leave no usable token counts?](../model-gateway.md)
follows the same text through a local LiteLLM proxy with two SDK settings.
It records which model ID reached SQLite, when the daily cap took effect
and why the gateway stays in the application's model client.

## December 18 approval signatures and evidence anchoring

[Who signed, and what evidence survived?](../approval-evidence.md)
examines a virtual authenticator vote, reviewer and key lifecycle,
and a separately signed checkpoint. It explains why a later edit can
preserve a valid vote and why an older receipt can still verify.
Live approvals and exports retain their existing contracts.

## December 18 coding activity without a collector

[What can task counts tell us?](../coding-activity.md) compares local
counters with tool hooks and existing run telemetry. It records why
collection is deferred, how to verify the browser boundary and which
pilot decisions would justify revisiting it.

## December 18 one operation across approvals and attempts

[Operator timeline](../operator-timeline.md) records the choice to reuse
the bounded investigation summary, preserve uncertain outcomes and keep
runtime policy revisions distinct from SQL publication IDs. It includes
the local browser procedure and scope checks for Admin and tenant Review.

## December 17 first-run evidence in Try agent

[From a reply to a recorded policy decision](../first-run-guide.md)
explains why Admin checks the stored run, what a hold proves and how to
diagnose a ready plane with a disconnected runner. It includes the local
browser checks and the limits of each observation.

## December 17 local starter projects

The [setup builder decision and qualification record](../setup-builder.md)
explains why the site generates files locally, how the two runners resolve
their graphs and why a ready control plane can still leave the first run
unverified. Reproduce with the actual saved ZIP and its included check.

## December 16 browser bytes and publisher lifecycle

The [v0.11.1 browser checkpoint](../browser-evidence-save-qualification.md#december-16-v0111-archive-checkpoint)
uses the actual archive's embedded Admin and independently checks a newly saved
file against the exact response delivered to the browser. Repeating the export
request would produce a different collection identity/time and cannot establish
that Save preserved the first response. Use the captured bytes, strict scope,
counts and prefix digest together. A desktop responsive viewport is not a
physical mobile-browser qualification. Preserve the older managed-event case
and this new zero-attempt app-owned case as different evidence.

The [publisher checkpoint](../release-candidate-v0111.md#browser-and-publisher-checkpoint)
also separates a Valid governance entry from an Expired runner entry. Matching
repo/workflow fields or success for another package cannot validate an expired
connection. Renew immediately before genuine publication, then verify the
actual OIDC upload and public bytes. A tag starts publication; it is not an
authentication dry-run. These observations require documentation updates, not
another dependency batch or a runtime code change.

## December 16 loader qualification and scope boundary

The [v0.11.1 candidate finding](../release-candidate-v0111.md#qualification-finding-cached-vendor-updates)
also explains why pulling a container base does not rerun a cached vendor update.
Record the failed image identity, verify vendor patch availability, then build
without cache and inspect the actual replacement. A green source job or a fixed
package in a repository cannot substitute for that replacement-image evidence.

The [bounded tooling record](../runner-tooling-refresh-dec2026.md) keeps two
dependency updates and the directly reproduced compiled-CLI registration gap
together. A parent loader can mask missing startup behavior in an installed
command. Test that actual command without inherited hooks, then separately
verify completed graph/factory execution and worker restart. Node declarations
do not establish runtime API availability on the oldest supported Node.

#172 passed its 22 PR checks and merged as f19707d7. Full main CI and
companion workflows passed, and [#171 closed](https://github.com/getrunkite/runkite/issues/171#issuecomment-7772624272). The [v0.11.1 candidate](../release-candidate-v0111.md)
now freezes scope and explicitly defers the five residual Admin/Go groups and
the major migrations in #53. Additional nonblocking discoveries belong in the
backlog. Qualify new artifacts instead of expanding the dependency inventory.
Keep candidate, public-package and website acceptance distinct.

#169's main CI passed, then #170 passed all 21 PR checks and merged as
`119e6d64`. Its full main CI and nine companion runtime workflows passed;
[#168 closed](https://github.com/getrunkite/runkite/issues/168#issuecomment-7770338914)
with the recorded source/consumer boundary. Publication still needs a genuine
new version and artifact acceptance. The later loader candidate retains its
own PR/main gates and does not expand the baseline repair's claims.

## December 16 response values and consuming boundaries

The [native response repair](../langgraph-scalar-resume.md) separates three
problems: a valid false value dropped by an upstream truthiness check, a server
command envelope not matching either worker's contract, and an example that
did not branch on its decision. Preserve the application value with the public
saved-interrupt map rather than replacing its schema with an approved wrapper.
Missing response and explicit null require separate treatment.

A successful command acknowledgement proves neither the queued shape nor native
continuation. Inspect the actual assignment, installed runner and restored
worker result. Completed preparation and the absence of the example's synthetic
action are checked separately from the terminal success status. UI Boolean
buttons provide graph data; arbitrary graph code still owns its decision branch.

## December 16 graph dependencies and real continuation

The [LangGraph/checkpoint record](../langgraph-checkpoint-refresh-dec2026.md)
explains why a nominal patch batch also needs a compatible core peer and a
bounded SDK/checkpoint closure. The graph application's own module resolution
matters, including the stock echo graph in the image. A matching runner lock
alone cannot qualify a separately installed graph.

Primary advisory ranges and npm audit's zero-finding reports are distinct
evidence; their disagreement has no established cause here. Actual normal-flow
continuation tests verify saved state, fresh attempt identity and denied-path
behavior. Memory continuity, process restart and fresh Postgres connections each
need their own fixture. A bare false response failed on both baseline and
candidate, so [#168](https://github.com/getrunkite/runkite/issues/168) retains
that pre-existing defect rather than attributing it to the dependency update.

## December 16 next-release boundary

The [release-readiness record](../next-release-readiness-dec2026.md) follows
the accepted OTLP proposal through its normal merge and separates remaining
main acceptance, release-scope decisions, exact artifacts, per-package authority
and each website host. An empty bot-PR list does not finish an older maintenance
issue: #53 also contains unqualified patch/minor groups and separate major
migrations. Keep that residual ledger visible instead of calling every old
proposal accepted after the last active bot branch merges.

## December 16 dependency consumers and evidence

The [OTLP 1.12 follow-up](../otlp-proto-112-qualification.md) illustrates a
proposal lifecycle trap: an older accepted dependency batch does not supersede
a bot branch after its target changes. Re-read the actual graph before closure,
retain the patched transport line, then qualify its real consumers. A wire
fixture using the same generated types on both ends also needs an independent
schema/contract comparison; neither observation proves remote persistence.

The [formatter follow-up](../formatter-refresh-dec2026.md) shows why a clean
format check, a supplemental diagnostic and compiled byte equality are different
observations. Its BigInt debug failure is retained for both tool versions.
The same follow-up reproduces an ordinary promptfoo test's short durability
budget failure and separates that fixture correction from production deadlines.

The focused [Action](../action-runtime-refresh-dec2026.md),
[Go transport](../go-telemetry-refresh-dec2026.md),
[TypeScript tracing](../typescript-telemetry-refresh-dec2026.md) and
[Admin](../admin-dependency-refresh-dec2026.md) records explain coordinated
family choices and preserved compatibility boundaries. A lockfile update is
only the first boundary: actual exported spans, installed-package behavior,
uploaded archives and the Go-served embedded UI require different consumers.
PR, main-source and future release acceptance remain separate. The Admin browser
pass also found a Search focus-restoration gap with unchanged baseline wiring,
tracked independently as [#163](https://github.com/getrunkite/runkite/issues/163).
This separates an observed defect from an unproved dependency-regression cause.
The [focused repair record](../admin-search-focus.md) explains opener ownership,
delayed Radix close callbacks and why helper tests and actual browser behavior
are separate evidence. Support instructions distinguish this unreleased UI from
the immutable public v0.11.0 bundle.

## December 15 independent website delivery

The [website portability decision](../website-portability.md) records one
content source, separate Cloudflare and Pages bundles, original-download
hydration and qualified-current-main publication authority. The
[dated rollout in chapter 6](06-publication-resilience.md#independent-pages-and-cloudflare-rollout-december-15)
connects that design to the completed bounded delivery checks on December 15.
The retained reports distinguish live browser navigation from the separate
local no-JavaScript recovery fixture. These static hosts do not run a backend,
and the result does not qualify a later polling enhancement or future deployment.

## December 15 publisher lifecycle and maintenance tracking

The [ordered maintenance tracker](../maintenance-tracker.md) is the current
queue for release follow-ups, independent website delivery, older acceptance
reviews and external dependencies. Keep its evidence and GitHub issue states
aligned. A merged implementation can leave live qualification or independent
review incomplete; close an issue only after its own acceptance is verified.

The runner's npm Settings page explicitly reported an expired Trusted Publisher
even though the official CLI still listed the expected repository, workflow and
publishing permissions. The CLI inspection established structure, not lifecycle
health. The [release preflight](../../releasing.md#npm-publisher-lifecycle-preflight)
now requires the visible status and either prior successful use of that same
connection or fresh first-use/deadline evidence. Unknown remains unverified.

npm requires a new connection's first successful publication within two days.
The v0.11.0 personal-account recovery did not use that connection and could not
validate it. Replace the expired grant just before a genuine release is ready,
then observe the new OIDC upload and verify public bytes/provenance. Recreating
it early or publishing a dummy version would not provide the intended release
evidence. Current expiry is confirmed; the original failure's exact exchange
response and expiry timestamp remain unavailable. Keep
[#153](https://github.com/getrunkite/runkite/issues/153) open until live acceptance.

## December 15 publication and README follow-up

The [v0.11.0 publication record](../release-verification-v0110.md) now binds
actual public artifacts and the separately verified Cloudflare deployment.
[PR #152](https://github.com/getrunkite/runkite/pull/152) merged after all 13 PR
checks passed; all post-merge CI and Review HA checks also passed. Older dated
candidate observations below retain their original scope.

The root README had grown into a release journal: 390 lines, with Quick start
at line 217. The follow-up makes it an entry point for a new user. Current value,
the two execution boundaries, component choices and a reproducible echo run
come first. Historical release detail remains in the changelog and focused
records; operator procedures remain in their handbooks. Critical upgrade and
governance limits stay beside the claims they qualify. Stable README anchors
are retained so existing links still reach useful context.

The setup example pins both source and runner to v0.11.0, uses a virtual
environment and explicit local ports, and checks a completed retained run.
The linked quickstart also replaces scattered partial production snippets with
complete authenticated deployment guides. A running process or ready endpoint
alone is insufficient evidence that the agent executed successfully.

The December 15 local smoke cloned the public v0.11.0 tag and built it with
Go 1.26.12 on macOS arm64. A fresh Python 3.14.8 environment installed the public
`runkite-runner==0.11.0`, ran the documented echo request, verified the retained
successful run and fetched local Admin HTML. Both owned processes exited after
the check. An earlier attempt selected macOS Python 3.9.6 and failed package
resolution, below the walkthrough's stated prerequisite. That failure is kept;
the visible Python-version check addresses this common setup trap. This is a
local onboarding check, separate from production HA and release qualification.
Published-example pins intentionally follow the verified release rather than a
future candidate `VERSION`; update source and runner together after publication.

Exercising the linked guide found two older instruction defects. Its curl
thread creation sent no JSON body, producing HTTP 400 and a missing-thread-ID
error. Sending `{}` with the JSON content type fixed the documented path.
The native interrupt example also assumed an unregistered agent and read a
run status from the wrong response level. The guide now switches both processes
to the approval config and reads `response["run"]["status"]`. Actual SDK
streaming, wait, curl and interrupted-to-success resume checks passed. The toy
approval graph sends no email; graph resume remains distinct from connector
Pending/Admin approval. Earlier failed attempts remain in maintainer evidence.

## December 14 security requalification follow-up

The [Go security refresh](../go-security-refresh-20261214.md), tracked under
[RFE #146](https://github.com/getrunkite/runkite/issues/146), explains why an
unchanged source candidate failed against newly published advisories, why both
compiler and module inputs must be updated, and why old artifact qualification
cannot be transferred to rebuilt binaries. It preserves historical results and
separates local checks, hosted acceptance and actual release availability.

The [promptfoo deadline qualification follow-up](../promptfoo-deadline-qualification-20261214.md) preserves the post-merge timing failures, controlled phase-specific regression repair and the distinction between an unchanged passing retry and a diagnosed defect.

The [API fixture qualification record](../api-fixture-qualification-20261214.md) explains measured schema setup costs, pristine independent file copies, retained cold-memory/migration coverage, CPU-quota-safe concurrency tests and explicit MCP client ownership.

## Why keep this notebook

The useful thing to remember about a system is often the reason a tempting
shortcut was rejected. A release list can say that generation fencing shipped.
It does not necessarily help reconstruct the race that required it, why a run
ID was insufficient, or what a successful checkpoint still cannot prove about
an external effect.

This notebook connects Runkite's later engineering decisions into a study path.
It is intended for the maintainer returning to the project, a contributor
trying to understand a boundary, or a system-design discussion grounded in
code. Read it to recover the problem and reasoning, then follow the source and
regression tests rather than memorizing a feature description.

The original [architecture walkthrough](../architecture-deep-dive.md) already
explains the v0.2/v0.3 foundation at length. Later focused records also exist.
The gap is the connected account of how those foundations changed. This
companion preserves the old walkthrough and links the narrower records; it
does not replace them with another giant, supposedly timeless architecture
document.

## Edition and evidence

The foundational edition was written on November 18, 2026 against the
implementation released as v0.10.0. Later sections explicitly identify the
v0.11.0 additions and dated qualification snapshots. Current release availability
comes from the publication record, not from an old source-stage status.
The foundational runtime tag identifies
[`33cf561`](https://github.com/getrunkite/runkite/commit/33cf561355e3b7284e1964de4b7f763d2925233b);
the existing publication/docs follow-up is
[`34f0421`](https://github.com/getrunkite/runkite/commit/34f0421923a8372be78745f1b46091640d2f2cb5).
The notebook itself is a later documentation addition, not part of those
immutable package payloads.

Three kinds of statement need different treatment:

- **Recorded history:** version introductions and observed failures are taken
  from the changelog and dated design/qualification records. A proposed feature
  in an old document is not proof that it shipped then.
- **Implementation fact:** code and tests show the current contract at the
  stated source. Test references identify evidence to inspect; this writing
  exercise does not claim to have rerun every linked test or a new production
  qualification.
- **Reconstructed rationale:** explanations of an alternative's consequences
  are architectural reasoning from those facts. Where an original record does
  not state a personal motive, the notebook does not invent what the founder
  thought or claim that a hypothetical production incident occurred.

Relative source links follow the checkout being read. For an exact historical
comparison, open the same path at the runtime tag above. For present operation,
use [Architecture](../../architecture.md), [Limitations](../../limitations.md),
[Trust and governance](../../trust-governance.md) and the
[operations runbook](../../ops-runbook.md). A study chapter should not silently
override a later supported contract.

## The v0.11.0 thread through the chapters

v0.11.0 tightens the authority carried between working components.
CPH-01 distinguishes saved SQL policy from policy installed in one process;
CPH-02 binds the credential-bearing network route; CPH-03 reports the source
and age of local observations. CPH-04 then separates a nonexecuting comparison,
app-owned approval binding, a durable SQL history head, applied authority
generation and conditional publication. A successful earlier layer cannot
supply the missing proof for a later one.

CPH-05 makes another execution attempt a trusted per-agent choice. CPH-06
separates lease metadata and a bounded provider inspection from database access.
CPH-07 joins retained records without creating authority; CPH-08 carries that
bounded evidence across a file boundary without claiming complete history.
Chapter 3 connects the policy and credential steps, chapter 2 explains recovery,
and chapter 4 follows the consequences for operator advice. Chapter 5 separates
those source contracts from actual v0.11.0 distribution and publication.

The v0.11.0 [operation investigation record](../operation-investigation.md)
under [RFE #138](https://github.com/getrunkite/runkite/issues/138) extends the
notebook's authority and original-identity reasoning. It keeps historical
approval, execution evidence, partial reads and advisory next-step ownership
separate. Its bounded local qualification passed; [PR #139](https://github.com/getrunkite/runkite/pull/139)
merged as `d2a7ad93` after all 19 hosted checks succeeded; runtime publication is verified separately in the record above. It is not part of the v0.10.0
runtime account.

The v0.11.0 [scoped evidence export record](../scoped-evidence-export.md)
adds the next file-boundary lesson: authenticated source reads, received bytes,
collection completeness and full history are separate claims. Its first slice
is Admin-only with bounded local qualification passed.
[PR #141](https://github.com/getrunkite/runkite/pull/141) merged as `5c56189d` after
all 19 hosted checks passed. Its earlier in-app browser pass did not observe
filesystem completion. The separate [native Chrome follow-up](../browser-evidence-save-qualification.md)
under RFE #144 later saved the actual file and independently matched server bytes.
Runtime publication is verified separately in the record above. The
[operator guide](../../../site/support/evidence-export.html) covers preparation,
partial collections and safe handling of saved metadata.

The v0.11.0 [installed-consumer milestone record](../control-plane-milestone-qualification.md)
under [RFE #142](https://github.com/getrunkite/runkite/issues/142) now joins Python,
TypeScript and native LFX against the same policy transition contract on
Postgres/Redis. Its bounded local artifact-fresh run passed all three consumers
and five cases on 6 December 2026. Exact versions, hashes, failed attempts and
trusted-queue recovery limits are recorded there. Its uploaded hosted receipt also
passed on head `6edcd6d`. PR #143 merged as `20cb7949` after all 19 checks
passed; runtime publication is verified separately in the record above. This maintainer result does not change deployed Security
posture from Unknown.

## The connected reading path

The [v0.11.0 candidate record](../release-candidate-v0110.md) preserves final
qualification history under [RFE #146](https://github.com/getrunkite/runkite/issues/146).
Actual publication is verified in the later record above, separately from the
notebook's v0.10.0 edition and each source slice's historical pass.
[Chapter 5](05-proving-and-shipping-the-system.md#unpublished-v0110-candidate-qualify-the-bytes-that-will-ship)
explains why final source, versioned artifacts, publication and website
availability need separate evidence. Its dated candidate section is historical.

The December 14 source refresh kept PR #147 draft and separated then-current CI
from the December 6 archive/image receipts. Go 1.26.12 and changed modules
required fresh affected-artifact qualification. The later publication record
contains that evidence; an old pass was not transferred by a merge or label.

1. **[Who owns the loop?](01-who-owns-the-loop.md)** Start with the original
   managed LangGraph path. Follow the application-owned SDK case that required
   a second decision door, and the separate managed adapters that preserve
   native SDK execution. Then separate browser chat, native history and durable
   completion. The question is which component owns which action, rather than
   how many frameworks can be named.
2. **[Recovery and original identity](02-recovery-and-original-identity.md)**
   Follow work after delivery becomes uncertain. Distinguish public run ID,
   record identity and attempt generation, then connect checkpoints, results,
   accounting, finalization and acknowledgement. The question is which fact
   makes a retry safe and which uncertainty must remain visible.
3. **[Authority, credentials and evidence](03-authority-credentials-and-evidence.md)**
   Derive authority from authenticated callers and assignments. Follow exact
   policy identities, review bindings, delegation, credential leases and
   evidence delivery. The question is where an operation can actually be
   refused, and what a recorded observation proves afterward.
4. **[Integrations, discovery and operator truth](04-integrations-discovery-and-operator-truth.md)**
   Connect external MCP callers, model routing, OTLP and application transports
   without importing their control planes. Then examine advisory discovery,
   registry metadata, cron history/preview and conservative UI output. The
   question is how useful information remains honest about its authority and
   freshness.
5. **[Proving and shipping the system](05-proving-and-shipping-the-system.md)**
   Follow the boundary from unit source to installed runtime, then from intended
   artifacts to actual public publication. The question is what evidence allows
   a claim, an upgrade or a recovery operation, rather than what a green badge
   appears to imply.
6. **[Publication resilience and website portability](06-publication-resilience.md)**
   Follow the dated Cloudflare recovery into the independent Pages copy. The
   question is which hosting and build inputs still share a failure boundary,
   and which observations establish that the intended public bytes arrived.

Use the [decision map and review prompts](decisions-and-review-prompts.md)
when returning after a break. It provides shorter retrieval paths and a worked
whiteboard outline; the chapters supply the explanations behind them.

## How the architecture reached this point

This is a chronology of recorded release contracts, not a reconstruction of
every development conversation. Verify individual introductions in
[CHANGELOG](../../../CHANGELOG.md).

**v0.1 established the distribution and managed-run foundation.** The public
preview shipped the Go plane, separate Python/TypeScript LangGraph runners,
container images, OpenAPI and Helm references. The important division was
already present: client-facing operations and framework execution belonged to
different processes.

**v0.2 and v0.3 made operations explicit.** SQL governance, connector approval,
admission and kill controls were followed by FinOps, opaque adapter checkpoints,
run manifests and additional Admin workflows. The historical walkthrough is
the best starting point for that foundation. Its older broad wording must be
read alongside the current contracts, especially for unsupported backends and
tools that bypass a gate.

**v0.4 through v0.5.3 exposed the difference between a tool name and an operation.**
Argument predicates and approval argument digests addressed what was actually
being approved. Live fixture replay and opt-in payload shrink introduced their
own execution and retention tradeoffs. v0.5.3 then let an application ask for
one tool decision while retaining its own loop. It did not create managed runs
or inherit run admission. [Chapter 3](03-authority-credentials-and-evidence.md)
explains why later approval bindings became stricter still.

**v0.5.6 through v0.6 changed both recovery and SDK reach.** Exact generation
fencing, persist-before-acknowledge behavior and strict MCP parsing closed
concrete failure cases. Managed AI SDK and Python SDK profiles made native
framework history, durable conversation commits and committed-turn replay
important operational contracts. Shared chat presentation and reconnect kept
application ownership separate. v0.6 also hardened SQL identities and other
runtime boundaries; [runtime-hardening.md](../runtime-hardening.md) preserves
those specific fixes. v0.6.1 changed licensing for new artifacts to Apache-2.0;
older tags retain their own shipped terms, as recorded in the
[transition note](../apache-2.0-transition.md).

**v0.7 and v0.8 expanded the evidence and authority model.** Managed action
evidence, tenant-scoped review, bound approvals, workload/delegation identity,
credential lifecycle, export and external execution controls added explicit
places to inspect and limit authority. The independent governance helpers
became published packages in v0.8.0. These releases did not make a cooperating
worker an unbypassable sandbox or constitute independent security assessment.
The [identity/distribution plan](../identity-and-distribution-plan.md) maps the
tracked RFEs to implementation and remaining qualification boundaries.

**v0.9 and v0.10 improved retry identity and the information around it.** Stable
public MCP operation IDs and clearer operator navigation were followed by
assignment identity protocol 1, original-record accounting/finalization,
scoped specialist observation, discovery and registry preservation, cron
visibility/preview and bounded ecosystem recipes. This required a coordinated
upgrade rather than silently treating missing identity as compatibility. The
[v0.10.0 publication record](../release-verification-v0100.md) distinguishes
actual public artifacts from source and fixture evidence.

## What to carry into a design discussion

The transferable ideas are relationships, not product names. A reusable public
ID is different from the identity of the stored record carrying it. A lease
does not establish that its holder is still authoritative. A checkpoint commit
does not atomically commit a remote payment. Approval of one configured action
does not authorize its changed neighbor. A schema helps a caller form input
without proving live readiness. A successful upload does not prove that users
can download the intended package.

The Go binary and embedded Admin make distribution convenient, but separate
runners and stateful backends remain part of the system. A design explanation
should include those operational costs. Likewise, discuss admission estimates
and reported usage without pretending to have a provider's invoice, or a
bounded fault rehearsal without presenting it as a production capacity result.

<a id="keep-the-notebook-useful"></a>

## Historical CPH source progression and later cross-references

The [control plane hardening plan](../control-plane-hardening-plan.md) records
the 4 December 2026 source review and subsequent work. CPH-01 merged in
[PR #112](https://github.com/getrunkite/runkite/pull/112) after its local and
hosted checks; the [destination-policy record](../connector-destination-policy.md)
tracks CPH-02 under [RFE #113](https://github.com/getrunkite/runkite/issues/113).
Its bounded candidate qualification is separate; it merged through
[PR #114](https://github.com/getrunkite/runkite/pull/114) as `0b8ae600`, with runtime
release still pending at that source milestone. The [posture observation record](../effective-security-posture.md)
tracks CPH-03 under [RFE #115](https://github.com/getrunkite/runkite/issues/115);
it merged through [PR #116](https://github.com/getrunkite/runkite/pull/116) as
`557657ef` after all 18 checks passed, with runtime release still pending at that source milestone. The record distinguishes the desktop fixture from the final unit/build
qualification of later display guards. The [policy preview record](../policy-change-preview.md)
tracks the first CPH-04 phase under [RFE #117](https://github.com/getrunkite/runkite/issues/117):
frozen raw-layer source identity, exact candidate transport and indeterminate
remote assumptions. It merged through [PR #118](https://github.com/getrunkite/runkite/pull/118)
as `78ee6c4a` after all 18 checks passed. The
[app-owned approval prerequisite](../embedded-approval-policy-binding.md) records
CPH-04B1 and the deferred durable-head/all-writer-history and fresh-generation
contracts. It merged through [PR #120](https://github.com/getrunkite/runkite/pull/120)
as `e80a2809` after all 18 checks passed. The
[durable-history record](../policy-history-foundation.md) tracks B2 under
[RFE #121](https://github.com/getrunkite/runkite/issues/121), merged through
[PR #122](https://github.com/getrunkite/runkite/pull/122) as `7a7f8f6b` after all
18 checks passed. [B3 applied authority](../policy-authority-generation.md) under
[RFE #123](https://github.com/getrunkite/runkite/issues/123) adds the local runtime
binding, merged through PR #124 after all 18 checks passed. The subsequent
publication/restore work merged through PR #126 after all 18 checks passed, with
its post-merge workflows successful. These were source-stage milestones.
CPH-05 through CPH-08 and final runtime publication have their own later
records; one slice's passing result does not qualify another.

For the next meaningful change, update the closest chapter's contract and add
the narrower design record when detail warrants it. Capture the triggering
caller or failure, the smallest counterexample, the invariant, rejected
alternatives, changed state/authority boundary, regression evidence, rollout
and conditions that would justify revisiting the decision.

Separate the date/source of an observation from the date the note was written.
Retain failed qualification outcomes when later work repairs them. Do not
retroactively turn a source-only example into a package, a reconstruction into
a personal memory, or a maintainer test into independent endorsement. Preserve
existing anchors when changing headings so earlier references keep working.

The then-unreleased [conditional publication and rollback record](../policy-publication-and-rollback.md)
([RFE #125](https://github.com/getrunkite/runkite/issues/125)) continues the authority
chapter with source/CAS separation, replay-before-freshness recovery, immutable
restore provenance and receipt-versus-application truth. It is separate from B3,
merged through [PR #124](https://github.com/getrunkite/runkite/pull/124) as `ad78e032`
after all 18 checks passed. B4 bounded local qualification passed, then merged
through [PR #126](https://github.com/getrunkite/runkite/pull/126) as `64fccb15` after
all 18 checks passed. All nine observed post-merge workflows succeeded. Runtime
release was pending at that source milestone.

The then-unreleased [per-agent crash recovery record](../crash-recovery-policy.md)
([RFE #127](https://github.com/getrunkite/runkite/issues/127)) continues chapter 2
with frozen trusted recovery intent, duplicate-attempt prevention and explicit
unknown outcomes. It distinguishes an adapter receipt from delivered terminal
proof and explains the availability cost of refusing uncertain execution.
All four actual installed/packed Python/TypeScript SQLite and Postgres/Redis
profiles passed, alongside bounded Go/SQL/race and Admin/browser checks. PR #128
merged as `0d930c0b` after all 20 checks passed on `91c696c`. Runtime release
was pending at that source milestone.


The then-unreleased [registered database lease evidence record](../credential-health-evidence.md)
([RFE #129](https://github.com/getrunkite/runkite/issues/129), CPH-06A) continues
chapter 3 with registration, row/CAS clocks, TTL and revocation interpretation.
It explains why access remains unverified and why page reads must not contact a
provider. Bounded local qualification passed, and PR #130 merged as `9797051d`
after all 18 hosted checks passed. Runtime release was pending at that source milestone; scoped
provider operations require their own evidence.

- [Vault provider snapshot decision record](../vault-provider-verification.md):
  exact token capture, inspection versus DB access, required audit, pinned
  destinations, limited-use tokens, historical receipts and rotation limits.
- [Real Vault qualification](../vault-live-qualification.md), RFE #133:
  isolated provider execution, local race/browser and hosted amd64 race results,
  private evidence ownership, pinned images/TLS, actual protocol shapes, separate
  inspection permissions and explicit database-access limits.

## Publication resilience follow-up

[Public availability needs its own recovery boundary](06-publication-resilience.md)
records the December 10, 2026 website recovery work, exact v0.10.0 download
identity, staging checks and DNS rollback boundary. Its December 15 follow-up
explains the separately verified v0.11.0 website and independent Pages rollout.
The dated recovery account does not diagnose GitHub's moderation decision.
