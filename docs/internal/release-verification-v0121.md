# Runkite v0.12.1 publication record

Verified December 30, 2026. [Tag v0.12.1](https://github.com/getrunkite/runkite/tree/v0.12.1) resolves to
[`bc80df53fc9047b96b1c1f3aed3b7532e3bb9580`](https://github.com/getrunkite/runkite/commit/bc80df53fc9047b96b1c1f3aed3b7532e3bb9580).
[Main CI](https://github.com/getrunkite/runkite/actions/runs/52729409415) and [Review HA](https://github.com/getrunkite/runkite/actions/runs/52729409423)
passed before [Release 52734755255](https://github.com/getrunkite/runkite/actions/runs/52734755255) ran.

## Control plane

The [release](https://github.com/getrunkite/runkite/releases/tag/v0.12.1) contains four control-plane
archives, three OpenAPI files and the original checksums. All eight files
matched their [asset IDs, sizes and SHA-256 digests](../../site/downloads/v0.12.1/manifest.json).
The OpenAPI files matched the tagged source. Each archive passed checksum,
architecture, embedded Admin assets, README, license and notice checks.
Each binary reported version 0.12.1 and commit `bc80df53` when run on an
Apple silicon Mac, using translation for macOS Intel and containers for
Linux arm64 and amd64.

## Published packages

Both npm jobs used GitHub Actions OIDC. Both fallback upload steps were
skipped. The PyPI governance job used trusted publishing and the PyPI runner
used its project token. During propagation, some public reads returned
HTTP 404 or listed the previous version. Later reads returned 0.12.1
as latest for all four projects. The six files below matched the release
workflow's retained files byte for byte. npm signature and provenance checks
matched the tarballs, repository, source commit, tag, release workflow and run.

| Registry file | Bytes | SHA-256 |
| --- | ---: | --- |
| runkite-governance-0.12.1.tgz | 12881 | `5dd874efdb6c4cacc804a45a856f261800bbe001d5db9b73f71dc07b1762eee0` |
| runkite-runner-0.12.1.tgz | 93670 | `30618319ec88c91bfd2310246b28a2790485f0d706d3102a91547db98caa7993` |
| runkite_governance-0.12.1-py3-none-any.whl | 16245 | `15740bd5bf661369fdb01a082fdb99b375f50b2f4b1d40c428f4747ca369a000` |
| runkite_governance-0.12.1.tar.gz | 17293 | `c8a7bf0541a37bc9c230c3636f70357e5471f082c71ff9a82ac05d913e3571eb` |
| runkite_runner-0.12.1-py3-none-any.whl | 166725 | `1f70c47c948682aa18e50d319fbfcfb06d6a4af5bb43722c2159dabaa0cc2660` |
| runkite_runner-0.12.1.tar.gz | 293461 | `b11401a445ab92dff42dde7a24006f67eca45446774131c6793871df6c3b17f3` |

The public npm runner passed the packaged mutual TLS tests against the
published macOS arm64 binary on Node 22.19.0 and 26.11.0. The installed npm
governance helper passed its AI SDK integration on both versions. The Python
runner installed from the public wheel and source distribution. The wheel
completed a local echo run with the published control plane. Installed Python
governance tests exercised the wheel and a rebuild from the source distribution.
Package README contents matched the tagged sources.

The [FastMCP example](../../examples/governance_fastmcp/README.md) passed
nine tests using an in-process client and simulated policy decisions. Its
separate example dependency remains pinned to `runkite-governance==0.12.0`.

## Container images and starter projects

For each image in `ghcr.io/getrunkite`, tags `0.12.1` and `latest` returned
the same index at verification time. The setup builder pins the index so
Docker can select the right architecture.

| Image | OCI index digest |
| --- | --- |
| runkite | `sha256:8503c17c47a3a843ab47d97da4ccfaadab19bcacef8207715fb94e96fd1d86e6` |
| runkite-runner | `sha256:d09831c1a7087f42bf865004ebad7ceb9d72a2cd9227d8a3af1265976193f97d` |
| runkite-runner-ts | `sha256:093830ea0e381cbae02e4de6e177ab00b8908606f985b15af6bf4fd2eeca8f4f` |

All six published Linux variants were pulled by digest and exercised on
arm64 and emulated amd64. Trivy 0.72.0 with its December 30 database found
no fixable High or Critical vulnerabilities in the six images. This scan
excludes lower severities and unfixed findings. Both generated Docker Compose
projects passed local readiness, Admin and echo checks using the pinned
images. These examples run on loopback with sample data.

## Upgrade and delivery

Use matching control-plane and runner versions. There is no new Runkite-managed
SQL migration from v0.12.0. Complete grouped LangGraph.js interrupts on the
newer runner before rollback. See [checkpoint compatibility](../runners.md#typescript-interrupt-compatibility)
and [earlier upgrade requirements](../deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane).

The [deployment procedure](../site-hosting.md) checks GitHub Pages and
Cloudflare separately. A previous starter ZIP keeps its original image pins.
Download a fresh project to use these versions.
