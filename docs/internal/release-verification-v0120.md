# Runkite v0.12.0 publication record

December 19, 2026 | [GitHub release 489158427](https://github.com/getrunkite/runkite/releases/tag/v0.12.0)
| [Source 7313425](https://github.com/getrunkite/runkite/commit/7313425f88c6c79ec6f8a3beda6efa6854937789)
| [Main CI](https://github.com/getrunkite/runkite/actions/runs/50495367142)

The [qualification record](release-candidate-v0120.md) covers five priorities.
The [distroless decision](distroless-control-plane.md) explains why we
replaced the Alpine runtime after the arm64 scan. Published binaries, packages
and images passed independent checks. Keep the original failed workflow and
its successful verification run together when reviewing this release.

## Why did the release workflow fail?

In [Release 50499049649](https://github.com/getrunkite/runkite/actions/runs/50499049649)
both npm uploads succeeded through GitHub Actions OIDC. The fallback steps
were skipped. [Runner verification](https://github.com/getrunkite/runkite/actions/runs/50499049649/job/155819344986)
then received HTTP 404. A separate public read found version 0.12.0 with the
expected integrity, but the tarball URL still returned 404. The same URL
later returned all 92,851 bytes with the original CI digest.

- SHA-256 for `runkite-runner-0.12.0.tgz` is
  `af3db1aaa3f33f8cdc4864d1adf5d1e3f9a8ba8a603c9c8090ba3067bb4d52fa`.
- Both public npm signature and provenance checks passed. PyPI runner used
  its project token and governance used the configured GitHub publisher.
- [Recovery 50501337388](https://github.com/getrunkite/runkite/actions/runs/50501337388)
  verified matching versions. Both npm jobs skipped all upload steps. The
  two PyPI jobs checked the original distributions. No tag, binary, image
  or package was replaced.

The [v0.11.1 record](release-verification-v0111.md) also reports a 404.
The observations do not identify its cause. The current checker waits for
missing version metadata. A 404 while reading an advertised file exits
immediately. On recurrence, inspect the upload outcome first. Preserve the
original manifests, compare the public bytes and provenance, and use the
[package recovery procedure](../releasing.md#recover-an-existing-release-without-moving-its-tag).
Keep a digest mismatch blocking. A file lookup failure alone gives no reason
to rotate a publisher or approve a second upload.

## What was verified?

- All eight [original release assets](../../site/downloads/v0.12.0/manifest.json)
  matched GitHub asset IDs, lengths and SHA-256 digests. We checked the
  checksums, OpenAPI files, legal notices, embedded Admin assets and archive
  metadata, and executed the version command from each archive. macOS arm64
  ran natively and macOS amd64 used Rosetta. Linux ran in an arm64 VM with
  emulated amd64 userspace.
- Public npm tarballs, Python wheels and source distributions matched all
  six retained files across four projects. Installed consumers passed for
  the npm runner on Node 22 and 26 including mutual TLS, npm governance
  with the AI SDK, and both Python projects from wheel and source.
- Each versioned GHCR index matched the Docker job output and its latest
  tag at verification time. We pulled all six Linux variants by digest.
  Both plane images passed the built-in readiness tests. All six runtime
  checks and Trivy 0.72.0 scans passed. The December 19 database reported
  no fixable HIGH or CRITICAL findings under the existing filter. The scan
  scope excludes lower severities and unfixed findings.

| GHCR image under getrunkite | Multi-platform index |
| --- | --- |
| runkite | `sha256:220895c62b0796b85a79175fb0071cd125a2e28315d5a5b60352b740c3db80e8` |
| runkite-runner | `sha256:c52a220c48f2cb0ce4b61fae18bff8c586e6e92d7b4e223c577462704393a2d6` |
| runkite-runner-ts | `sha256:7f6a5503e2d337fc31537e503767e4db6efc8a25d1596b6731a0f236e8d87f1e` |

## Upgrade and delivery

There is no new SQL migration from v0.11.1. Switch the plane image and
[Compose probe](../deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
together. Roll back both together. Kubernetes HTTP probes are unchanged.
Older upgrades still need the [coordinated upgrade](../ops-runbook.md#v0110-policy-authority-upgrade).

The [setup builder](setup-builder.md) pins the index digests above so Docker
can select the host architecture. An existing downloaded project keeps its
old configuration. Its echo checks dispatch. To exercise a held refund,
use the [local policy example](../../site/support/try.html#local-compose).
Keep the sample exercises separate from live operator evidence.

The website follows the tag because the mirror needs published asset IDs and
the builder needs published digests. Retain the three earlier releases.
Check both generated projects and [verify the sites independently](../site-hosting.md)
before recording delivery. A release workflow cannot certify live host content.
