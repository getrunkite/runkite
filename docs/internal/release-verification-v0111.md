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

## Website acceptance remains separate

The new catalog and documentation are prepared in source. Cloudflare's returned
immutable preview, actual browser download, exact-version promotion, apex and
www acceptance, and independent GitHub Pages deployment/browser checks remain
pending at this checkpoint. No production website upgrade is claimed here.
Record their final IDs, receipts and observed scope after each succeeds.

The patch adds no Runkite-managed SQL migration. Upgrades from older lines retain
the existing coordinated migration, backup and matching-component requirements.
#53's five residual groups and major migrations remain deferred; #52's independent
assessment is separate from maintainer qualification.
