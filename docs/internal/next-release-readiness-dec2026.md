# Next maintenance release readiness

Current status, December 17, 2026 (India): v0.11.1 has been published from
`d65d7a39da87a72a323bff485c5cd6478868d5ed`. The
[publication record](release-verification-v0111.md) supersedes the candidate's
pending artifact and publisher gates below. The remaining website rollout is
tracked in [the ordered queue](maintenance-tracker.md#current-batch-boundary).
Keep the dated preparation observations and failed attempts as history.

December 16, 2026. This is an ordered release plan, not a publication record.
The [maintenance tracker](maintenance-tracker.md) and live
[#53 status](https://github.com/getrunkite/runkite/issues/53) retain ownership.
Public v0.11.0 remains the verified runtime release. The
[v0.11.1 candidate](release-candidate-v0111.md) freezes runtime scope through
#172 and updates coordinated metadata. No new tag or publication is implied.

## Accepted source and next candidate

[PR #134](https://github.com/getrunkite/runkite/pull/134), head
`378c4f2040ad8ea1f2fcdeaed82f13c7eb512ca1`, passed all 21 checks and merged
normally through the personal account as
`025da688d419087bc99701e18387b4c2f4a92a0e`. The fresh pre-merge read found a
clean merge state and no unresolved review threads. Head and merge have the
same Git tree, `ef1e5ca028e99234f425410fde5f286eded8b113`.

This accepts the OTLP proto 1.12.0/gRPC 1.85.1 proposal within its
[recorded qualification](otlp-proto-112-qualification.md). Separate
[main CI 49744757387](https://github.com/getrunkite/runkite/actions/runs/49744757387),
[Review HA 49744757423](https://github.com/getrunkite/runkite/actions/runs/49744757423)
and eight other observed runtime qualification runs passed. The documentation
follow-up [#167](https://github.com/getrunkite/runkite/pull/167) passed all 13
checks and merged as `e392ac01`. Its separate main CI `49752855965` and Review
HA `49752855768` passed. Later Pages `49758455369` passed source and actual
deployment; live-host acceptance remains separate. Later dependency/version
commits need their own appropriate source checks.

The preceding Action, Go, TypeScript, Admin, Search and formatter batches have
their own dated records in the tracker. Search #163 is closed after repaired
main acceptance; its new embedded UI still requires a new runtime release.

The [LangGraph family](langgraph-checkpoint-refresh-dec2026.md) then passed
all 22 PR checks and merged through [#169](https://github.com/getrunkite/runkite/pull/169)
as `68c46f37`. Separate full main CI `49768081543`, Review HA, audit, milestone,
wire and AG-UI runs passed. Pages `49774207799` passed its actual deploy job;
live-host checks and Cloudflare promotion remain separate.
The subsequent [#168 response repair](langgraph-scalar-resume.md) has local
source, installed-consumer, worker-restart, API and direct saver qualification.
Its [PR #170](https://github.com/getrunkite/runkite/pull/170) passed all 21 checks
and merged as `119e6d64`. Full main CI `49788091575` and all nine companion
runtime workflows passed on that source. [#168 is closed](https://github.com/getrunkite/runkite/issues/168#issuecomment-7770338914)
with bounded source acceptance; runtime publication remains separate.

## Work before tagging

1. **Accepted source is frozen.** #172 passed all 22 PR checks and merged as
   f19707d7. Full main CI 49804241646 and observed companions passed; #171
   is closed. Defer the five residual Admin/Go groups below and the separated
   major migrations. Nonblocking discoveries stay in the backlog. A concrete
   cached vendor-layer security gate failure was addressed within qualification
   without accepting another dependency group; no scanner rule was relaxed.
2. **v0.11.1 metadata and package documentation are prepared.** The coordinated
   version gate and its seven regressions pass. Private Admin/example, protocol
   and framework versions remain independent. Package READMEs describe actual
   contents; reproducible public install pins stay at verified v0.11.0.
3. **Local candidate artifact checkpoint passed.** The
   [dated record](release-candidate-v0111.md#dated-local-artifact-checkpoint)
   binds source b76297a9 to four executed archives, six distributions, installed
   consumer contracts and all six image variants. Fresh replacement images pass
   the existing vulnerability/runtime gates after the cached vendor-layer
   finding. #173 passed all 25 checks and merged as 3971406c; separate full main
   CI 49842679135 and all eight companion runtime workflows passed. Later Pages
   49850952449 passed source and actual deploy; live hosts remain separate. The
   [archive-served browser checkpoint](release-candidate-v0111.md#browser-and-publisher-checkpoint)
   passed desktop/responsive Search and actual Save with independently matching
   bytes. Local bytes do not qualify later public payloads or deployed hosts.
4. **Complete publisher preflight when publication is ready.** Inspect runner
   and governance independently under the
   [publisher lifecycle preflight](../releasing.md#npm-publisher-lifecycle-preflight).
   Fresh December 16 Settings reads found runner Expired and governance Valid.
   Governance's exact repo/workflow, empty environment and direct publishing
   permission match; the runner card does not expose environment or connection
   ID. Neither npm connection was changed. Authenticated PyPI inspection
   confirmed sole ownership and the governance binding. The listed Actions
   token had All projects scope. The user created a runner-only replacement and
   reported saving it; fresh PyPI scope and GitHub update metadata confirm the
   configuration, with secret-byte equality and upload authority untested.
   Recheck bindings when ready;
   recreate the expired runner connection immediately before genuine release.
   npm's [current expiry rule](https://docs.npmjs.com/trusted-publishers/#trusted-publisher-configuration-expiry)
   requires first successful use within two days. Check PyPI authority separately.
   Existing credentials and prior governance success do not prove runner access.
5. **Keep the final reviewed source fixed.** Record version, commit, toolchain,
   artifact hashes and passing gates. Tagging and uploading are subsequent
   release actions, not implied by this plan. Do not move or overwrite v0.11.0.

## Publication and website acceptance

After a new release is authorized, push its new immutable tag and watch the
actual Release outcomes. Verify the eight original GitHub files, all six
registry distributions across four projects, version/latest pointers, installed
behavior and six image variants by digest. Record the actual publisher path.
The runner needs a successful new OIDC upload, skipped fallback and matching
public bytes/provenance before #153 and #48 can close. Matching-existing
recovery, a personal upload or a saved publisher entry cannot supply that proof.

Only after public-artifact verification, update reproducible README/quickstart
pins, availability labels and the download catalog for the new version.
`scripts/prepare-release-mirror.py` currently supports only 0.10.0 and 0.11.0.
Add the new verified source/release/asset identities, sizes, digests and manifest,
extend the supported-version/catalog paths and integrity checks, and preserve
all older immutable files. Never invent future asset IDs or checksums.

Prepare both website bundles from the same accepted content. Pages hydrates
its own verified originals; Cloudflare needs a separate version preview,
acceptance and exact-version promotion. Verify both hosts, affected
desktop/mobile routes and an actual saved browser download against its hash.
Follow [website hosting](../site-hosting.md) and the
[deployment runbook](../../deployment/README.md). A green Pages source guard can
skip deployment, and a source push does not deploy Cloudflare.

The existing Cloudflare Search-support companion can be qualified separately
before a new runtime release. It updates the handbook, not installed Admin
code. Static website delivery also does not start a public control-plane backend.

<a id="residual-dependency-decisions-under-53"></a>

## Deferred dependency work under #53

These five groups are explicitly deferred for v0.11.1. Keep #53 open as their
backlog. Versions below are the frozen source versus the original November
targets, not today's latest registry claims or evidence of a vulnerability.

| Package | Frozen source | Original target | v0.11.1 decision |
| --- | --- | --- | --- |
| Admin @vitejs/plugin-react | 6.0.4 | 6.0.5 | Deferred |
| Admin oxlint | 1.75.0 | 1.81.0 | Deferred |
| Go keyfunc/v3 | 3.8.0 | 3.8.1 | Deferred |
| Go prometheus/client_golang | 1.24.0 | 1.24.1 | Deferred |
| Go modernc.org/sqlite | 1.54.0 | 1.57.0 | Deferred |

The accepted LangGraph/checkpoint and loader/declaration families supersede
their older inventory targets. Their source and consuming evidence remain in
the linked records above. Foundation Actions/Pages internals, SDK 3/API 1.10,
Helm 4, Admin TypeScript 7/npm 12, TanStack Table 9 and Admin Node 26 types retain
their separate compatibility decisions. None is silently added to this release.

## Separate external work

Independent assessment #52 still requires an actual independent reviewer.
Maintainer tests and candidate artifact checks do not supply that review or
production soak. It is not a blanket pre-tag gate in the current checklist;
support/security claims must retain the limitation.

Foundation applications, upstream integration acceptance and the dated GitHub
support/appeal follow-ups remain in the [maintenance tracker](maintenance-tracker.md).
Their current external status was not rechecked by this artifact qualification.
None proves a new runtime publication.

## Documentation and UI boundary

The candidate prepares coordinated 0.11.1 package/chart versions, immutable
package content guidance and release image cache policy. Engineering notes and
the support handbook record qualification separately from public availability.
The final delivery update changes documentation only; it does not rebuild Admin
logic or assets. Search guidance retains its source-versus-public-release
boundary until new published artifacts pass verification. Local links, exact
PR/main CI and both live-host deployments keep separate acceptance evidence.
