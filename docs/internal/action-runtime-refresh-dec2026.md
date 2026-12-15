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

## Local validation and pending qualification

The retained local `tools/bin/actionlint` from the v0.11.0 qualification tools
reports `v1.7.12`, built with Go1.27.2 for darwin/arm64. It ran against the
updated workflows with exit0 and no diagnostics. This is actual local workflow
validation, not evidence that an updated Action ran on GitHub.

Hosted PR checks must exercise the affected receipt uploads and the unchanged
Helm template jobs. Pages configuration/deployment and tag-only retained-package
upload/recovery paths need evidence from their normal authorized operations;
PR checks alone do not run every affected path. Keep those limits explicit,
retain failures, and do not create a throwaway release to manufacture coverage.
The source batch remains unqualified until its normal hosted checks pass.
