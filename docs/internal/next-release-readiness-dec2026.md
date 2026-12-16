# Next maintenance release readiness

December 16, 2026. This is an ordered release plan, not a publication record.
The [maintenance tracker](maintenance-tracker.md) and live
[#53 status](https://github.com/getrunkite/runkite/issues/53) retain ownership.
Public v0.11.0 remains the verified runtime release. This audit creates no
new runtime version or tag.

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

1. **Finish source acceptance and freeze scope.** #134 and #167 have main
   acceptance, and #170 has main acceptance with #168 closed. Accept the bounded
   [loader/declaration batch](runner-tooling-refresh-dec2026.md), then resolve or
   explicitly defer the
   residual #53 groups below. Recommend keeping the listed major migrations
   outside this maintenance release. A newly applicable advisory or compatibility
   failure can change that decision. No security gate or exception is relaxed.
   Stop automatically adding new maintenance after this batch. Nonblocking
   discoveries stay in the backlog for an explicit scope decision; exhausting
   every historical proposal is not required before choosing a release candidate.
2. **Choose a genuine next version.** VERSION, the two Python projects, two npm
   packages and Helm chart/appVersion still say 0.11.0. Update coordinated
   fields, owned lock entries and changelog together, then run the
   [version consistency gate](../releasing.md#version-consistency-gate) with
   the intended new tag. Private Admin/example versions and framework pins
   remain independent. Review package READMEs before building immutable packages.
3. **Qualify the final candidate.** Run current security and regression gates
   on the exact frozen source. Build and inspect four Darwin/Linux archives,
   both npm tarballs, both Python wheel/sdist pairs, four installed-consumer
   contracts and six image platform variants. Verify the actual embedded Admin
   bundle and Search behavior. Record native versus emulated execution.
   Old v0.11.0 artifacts and source-stage passes do not qualify rebuilt files.
4. **Complete publisher preflight when publication is ready.** Inspect runner
   and governance independently under the
   [publisher lifecycle preflight](../releasing.md#npm-publisher-lifecycle-preflight).
   The last visible runner observation, December 15, was Expired. No replacement
   or fresh Settings inspection was performed by this audit. Recheck the exact
   repository, workflow, environment, direct-publish permission and lifecycle;
   recreate an expired connection immediately before the genuine release.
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

## Residual dependency decisions under #53

These are source resolutions at the #134 merge versus the original November
backlog targets, not a claim that either column is today's latest release.
They were not accepted by the recent OTLP qualification. Keep #53 open until
each remaining scope has qualification or an explicit recorded deferral.

| Package | Current source | Original target |
| --- | --- | --- |
| Runner tsx | 4.23.1 | 4.23.13 |
| Runner @langchain/langgraph | 1.4.8 | 1.4.14 |
| Runner @types/node | 26.1.1 | 26.5.0 |
| Runner @langchain/langgraph-checkpoint | 1.1.3 | 1.1.5 |
| Admin @vitejs/plugin-react | 6.0.4 | 6.0.5 |
| Admin oxlint | 1.75.0 | 1.81.0 |
| Go keyfunc/v3 | 3.8.0 | 3.8.1 |
| Go prometheus/client_golang | 1.24.0 | 1.24.1 |
| Go modernc.org/sqlite | 1.54.0 | 1.57.0 |

The old Undici 8.10.2 proposal is superseded by current 8.12.2. The other
patch/minor groups above need a deliberate release-scope decision; their mere
existence is not evidence of a vulnerability or a release blocker.

The subsequent [LangGraph family candidate](langgraph-checkpoint-refresh-dec2026.md)
supersedes the table's historical graph/checkpoint targets with graph 1.4.21,
checkpoint 1.1.6 and Postgres saver 1.0.6, plus coherent core 1.3.7 and SDK
1.12.10. Its local source, installed-consumer, SQLite and disposable Postgres
checks passed on Node 22.19/26.11. #169 has merged-main acceptance. New artifacts
retain their separate gates. It does not repair scalar-false resume
limitation [#168](https://github.com/getrunkite/runkite/issues/168). Its separate
repair now has merged-main acceptance. The other table
entries remain unchanged by that dependency batch. The subsequent
[response repair](langgraph-scalar-resume.md) has its own regression and delivery
record; #168 is closed with its merged-main acceptance linked above.
The subsequent [tooling candidate](runner-tooling-refresh-dec2026.md) selects
tsx 4.23.16 and Node types 26.6.12, superseding those historical targets, and
repairs compiled-command loader registration under #171. Its PR/main gates
remain separate. Admin/Go groups above still need acceptance or explicit deferral;
they do not automatically expand this candidate.

Recommend separate compatibility work for foundation Actions and nested Pages
internals, OTel SDK 3/API 1.10, Helm 4, Admin TypeScript 7/npm 12, TanStack
Table 9 and Admin Node 26 types. Preserve the tested immutable Action pins,
Helm 3.16.4 and Admin TS 6/npm 10 contract meanwhile. The current runner's SDK
2.12.1 peers require API below 1.10, so its API bump cannot be an isolated edit.
These deferrals do not declare those migrations implemented or close #53.

## Separate external work

Independent assessment #52 still requires an actual independent reviewer.
Current maintainer tests and this audit do not supply that review or production
soak. It is not specified as a blanket pre-tag gate in the current maintainer
checklist, but support/security claims must preserve that limitation.

Foundation applications, upstream integration acceptance and formal GitHub
support clearance remain their own external follow-ups. None is proof of a
new runtime publication. Keep the existing dated evidence in the tracker.

## Documentation and UI boundary

This plan updates engineering rationale, the notebook/index, release guidance
and two stale support labels. Search's existing unreleased-source guidance
stays in place until actual new artifacts are verified. No Admin runtime logic,
package version or embedded asset is changed by this documentation follow-up.
Local link/copy checks and the follow-up PR's actual CI results remain separate
from runtime release and live-host acceptance.
