# v0.11.1 publication verification

Checkpoint December 17, 2026 (India). Tag `v0.11.1` identifies immutable source
`d65d7a39da87a72a323bff485c5cd6478868d5ed`. GitHub Release 485248367 and
[original Release 49868028948](https://github.com/getrunkite/runkite/actions/runs/49868028948)
retain the actual publication identity. That original run failed; later success
does not rewrite its outcome.

## Actual public-artifact acceptance

- Eight original GitHub files passed identity, size and checksum checks. All
  four executable archives passed static format, source/compiler/module,
  legal and 19 embedded Admin-asset checks and actual version execution.
  Darwin arm64 was native, Darwin amd64 used Rosetta, and Linux used an arm64
  VM with amd64 userspace emulation. These are version probes, not a live HA soak.
- Public downloads across four npm/PyPI projects matched all six retained
  distributions. Five installed-consumer profiles passed: npm runner on Node
  22.19 and 26.11 (32 cases each without skips, plus strict mTLS), npm governance
  with native AI SDK, Python runner wheel/sdist origin and CLI, and Python
  governance wheel/sdist with its optional framework contract.
- Three public image indexes and all six Linux variants passed digest-bound
  runtime, non-root, legal and fresh unchanged fixed HIGH/CRITICAL vulnerability
  gates. This does not establish no vulnerabilities at other severities,
  unfixed findings, production dispatch, live provider access or independent review.
- Original runner publication began missing, used OIDC successfully and skipped
  fallback. Its later download verification received HTTP 404 before the files
  became available; that observation does not establish the cause.
  [Recovery 49873041900](https://github.com/getrunkite/runkite/actions/runs/49873041900)
  passed with both npm projects already matching, so both OIDC and fallback
  uploads were skipped there. It rebuilt the original npm source for byte
  comparison and verified original retained PyPI files. Recovery is not a second
  OIDC upload and did not replace any public payload.
- The runner Settings page subsequently showed Valid. A fresh unrestricted
  registry install, npm 12 signature checks and both explicit identity-constrained
  Sigstore provenance bundles passed without overrides. These complete the
  recorded runner OIDC/public-bytes acceptance rather than inferring authority
  from configuration or a green recovery job alone.

The [candidate record](release-candidate-v0111.md) retains its earlier private
b76297a9 artifacts and browser scope. It is not the public payload identity.
The [v0.11.1 download manifest](../../site/downloads/v0.11.1/manifest.json)
records actual original asset IDs, sizes and digests. Prior v0.11.0 and v0.10.0
files remain immutable.

## Website preview acceptance and rollout

Website source `94f10a90f4a4e351ec2ed7d1495b20c57fe5c6fa` was uploaded as
undeployed Worker version `45242150-6bdd-494a-a460-2f2e1fe15784`.
Its [immutable preview](https://45242150-runkite-website.sharanharsoor.workers.dev/)
passed 197 HTTP checks, including all twelve complete archives across v0.10.0,
v0.11.0 and v0.11.1. Both local host bundles passed link/help validation. The
site suite passed 154 cases; all 60 literal embedded Admin help targets passed.

Personal Sharan Chrome checked the final preview's desktop download catalog,
keyboard installation navigation and 400x850 responsive catalog/install pages.
It saved a new 16,147,585-byte Darwin arm64 archive whose SHA256 was
`6b0af704ea47960fda7c330f85055118174987383d84add8f1a5e2897038a69b`,
matching the original public release. Device emulation and DevTools were reset
and the owned test tabs were closed. This is a bounded browser check, not every
device or every site interaction.

The initial preview `98cec539-e230-47ae-8fc9-93974093fcd8` also passed HTTP
checks, then review corrected offline three-version preparation instructions
and premature delivery wording. It is superseded by the final version above.
Production remained on `60240ca7-d688-4da8-ab96-0d25128008f9` throughout preview
qualification. No DNS or route change was made.

At this checkpoint, exact-source PR/main acceptance, actual independent Pages
deployment and browser save, exact tested Cloudflare promotion and apex/www
acceptance remain gates. Their final observed results and closure state are
maintained in [#48](https://github.com/getrunkite/runkite/issues/48) and
[#153](https://github.com/getrunkite/runkite/issues/153), linked to this record.
Only Markdown outside the uploaded site changes after the final preview; the
promotion guard must compare all tracked website/config bytes against that
qualified bundle again before promotion.

The patch adds no Runkite-managed SQL migration. Upgrades from older lines retain
the existing coordinated migration, backup and matching-component requirements.
#53's five residual groups and major migrations remain deferred; #52's independent
assessment is separate from maintainer qualification.
