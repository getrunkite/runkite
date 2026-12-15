# Focused GitHub Actions runtime refresh

December 15, 2026. Preparation based on `781906e`, the documentation/readiness
head. This is a workflow-client maintenance batch, not a Runkite runtime release.
The reviewed proposals are [#101](https://github.com/getrunkite/runkite/pull/101),
[#103](https://github.com/getrunkite/runkite/pull/103) and
[#104](https://github.com/getrunkite/runkite/pull/104).
Hosted execution and merge qualification remain pending.

## Change and compatibility boundary

Three top-level Action clients move to reviewed immutable revisions whose
upstream manifests declare `node24`:

- `actions/configure-pages`: `45bfe0192ca1faeb007ade9deae92b16b8254a0d`
  (`v6.0.0`), replacing `v5.0.0`.
  [Pinned upstream manifest](https://github.com/actions/configure-pages/blob/45bfe0192ca1faeb007ade9deae92b16b8254a0d/action.yml).
- `actions/upload-artifact`: `cf430e030ddbb5b0abf93d22962f4752f3646cd9`
  (`v7.0.2`), replacing `v4.6.2`.
  [Pinned upstream manifest and input/output defaults](https://github.com/actions/upload-artifact/blob/cf430e030ddbb5b0abf93d22962f4752f3646cd9/action.yml).
- `azure/setup-helm`: `2f5e7bc67f1f9972ab16657bb795f36d8f04de0e`
  (`v5.1.0`), replacing `v4.3.1`.
  [Pinned upstream manifest](https://github.com/Azure/setup-helm/blob/2f5e7bc67f1f9972ab16657bb795f36d8f04de0e/action.yml).

These are 14 `uses:` substitutions across ten workflows: twelve direct artifact
uploads, one Pages configuration step and one Helm installer. All other workflow
content is retained. Node24 Actions require a compatible runner; upstream
[Node24 migration requirements](https://github.com/actions/upload-artifact/releases/tag/v6.0.0)
identify runner `v2.327.1` or later. Hosted setup logs must establish the runner
actually used; choosing an Action revision alone does not exercise that runtime.

## Preserve the artifact and installer contracts

The direct uploads use supported `name`, `path`, `if-no-files-found` and
`retention-days` inputs. Their exact names, path globs, missing-file policies,
retention, step IDs, outputs and permissions stay unchanged. No existing upload
sets `archive`, `overwrite` or `include-hidden-files`. The new client defaults
to `archive: true` and excludes hidden files, preserving the ZIP/name contract.

Choosing `archive: false` would be a different transport contract: it supports
one file and ignores the supplied artifact name. That would undermine consumers
which locate named retained packages and use `gh run download`. This batch
therefore keeps the archive default rather than treating a new major version
as permission to change artifact format or include additional files.

Pages' `upload-pages-artifact` composite remains at its existing revision.
Its underscored `artifact_id` output continues to feed the artifact visibility
guard; it is separate from the direct uploader's hyphenated output names.
Configure Pages receives no new inputs, retains its default `enablement: false`,
and keeps the existing qualified-source checks and job permissions.

The Helm Action is an installer. The installed Helm binary remains explicitly
`v3.16.4`, and both existing chart template renders remain intact. Updating the
installer does not justify a Helm4 chart/runtime migration.

## Alternatives and deferred scope

This focused batch separates Action-host runtime compatibility from application,
chart and release-recovery decision changes. Moving every foundation Action at once
would enlarge the qualification surface without being required for these three
reviewed clients. The checkout/setup Actions and the nested Pages upload chain
retain their current pins, so this is not a claim that every Action now runs
Node24. A composite upload migration needs its own review of nested Actions,
hidden-file behavior, outputs and actual Pages deployment.

There are no runtime dependency, package, Admin UI, static-site, Helm binary,
credential, OIDC grant or production routing changes here. A successful receipt
upload would not qualify runner npm publishing authority. Existing release
recovery and immutable-byte gates remain mandatory.

## Local validation and qualification history

The retained local `tools/bin/actionlint` from the v0.11.0 qualification tools
reports `v1.7.12`, built with Go1.27.2 for darwin/arm64. It ran against the
updated workflows with exit0 and no diagnostics. This is actual local workflow
validation, not evidence that an updated Action ran on GitHub.

Hosted PR checks must exercise the affected receipt uploads and the unchanged
Helm template jobs. Pages configuration/deployment and tag-only retained-package
upload/recovery paths need evidence from their normal authorized operations;
PR checks alone do not run every affected path. Keep those limits explicit,
retain failures, and do not create a throwaway release to manufacture coverage.
The initial preparation did not establish hosted execution. The later result
below records that separate boundary.

### December 16 follow-through (India)

[PR #160](https://github.com/getrunkite/runkite/pull/160), head `71ed08368673b8a8faab53ab3dc689614167ab1c`,
merged as `0953d02e02948c208ae25e98b5fcfd9b66b038ef` after 25 checks passed.
The combined-HA job was skipped by its manual-only condition, not passed by
this PR. There were no review comments or unresolved threads at the pre-merge
read. [CI](https://github.com/getrunkite/runkite/actions/runs/49614249072)
ran both Helm templates, the actual uploader, real-TLS Vault fixture and
packaged strict-mTLS qualification on Node22.19.0 and Node26.11.0.

Three uploaded archives, the Vault receipt and both packaged-mTLS reports,
were downloaded and matched against GitHub artifact SHA256 metadata. ZIP CRC,
member paths and structured passing receipts were checked. An actual
`gh run download` extraction of the Node22 archive also matched every retained
member byte. This establishes those CI ZIP/consumer paths, not tag-only upload
or npm OIDC publishing. Local receipts are retained under
`outputs/runkite-documentation-audit-20261215/action-artifacts/` in the
maintainer workspace.

The separate main [CI](https://github.com/getrunkite/runkite/actions/runs/49620874524)
and [Review HA](https://github.com/getrunkite/runkite/actions/runs/49620874851)
passed on `0953d02e`. All 14 observed main-source workflow runs completed
successfully, including the early guarded Pages run and the later actual
[Pages deployment](https://github.com/getrunkite/runkite/actions/runs/49628347150).
Its configure-Pages step used the new exact revision and succeeded on runner
`2.338.2`. The four inspected uploader/Helm jobs also report that runner
version, above the reviewed Node 24 floor. This is actual execution evidence,
separate from the upstream manifest review.

The newly deployed Pages site passed all 186 HTTP checks, including eight
complete archives. Its source website tree remains `39aa0dd4`, byte-unchanged
from the previously accepted two-host website. No Cloudflare promotion was
needed for this workflow-only batch, and no new browser-save check was claimed.
The fresh read found superseded #101, #103 and #104 closed. Their closure
timestamps are retained without attributing an actor or cause. #53 remains
open for the other dependency groups. Tag-only release paths and fresh runner
npm OIDC publishing still require their normal genuine-release acceptance.
