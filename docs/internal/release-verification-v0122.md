# Runkite v0.12.2 publication record

Verified December 30, 2026 (UTC). [Tag v0.12.2](https://github.com/getrunkite/runkite/tree/v0.12.2) resolves to
[`51a7cc80e39839e5e9ad6046911f02de5aa8d1da`](https://github.com/getrunkite/runkite/commit/51a7cc80e39839e5e9ad6046911f02de5aa8d1da).
[Main CI](https://github.com/getrunkite/runkite/actions/runs/52790210771) and
[Review HA](https://github.com/getrunkite/runkite/actions/runs/52790210786) passed before
[release run 52797327205](https://github.com/getrunkite/runkite/actions/runs/52797327205).

## What to upgrade

Replace each control-plane binary or image and follow the
[tracing checks](../ops-runbook.md#v0122-tracing-upgrade).
The OTLP exporters are part of the Go executable. Existing v0.12.1
installations retain their previous dependencies. The
[Gemini LangGraph.js example](../../examples/gemini/langgraphjs_agent)
also has a new lockfile. Run `npm ci` in that example directory.

## GitHub downloads

The [release](https://github.com/getrunkite/runkite/releases/tag/v0.12.2) contains four binary archives,
three OpenAPI documents and a checksum list. All eight files matched the
[manifest](../../site/downloads/v0.12.2/manifest.json) by asset ID, size and
SHA-256. The OpenAPI documents matched the tagged source. Both GitHub source
archives matched the files in the tag.

Each macOS and Linux archive passed the checksum, architecture, embedded
Admin asset and license checks. The four binaries reported version 0.12.2
and the tagged commit prefix. Inspection with `go version -m` confirmed
that `otlptrace`, `otlptracegrpc` and `otlptracehttp` use v1.48.0.
Tests ran on Apple silicon with translation for macOS Intel and containers
for Linux arm64 and amd64.

## Registry packages

Both npm and both PyPI projects returned 0.12.2 as the latest release at
verification time. All six public files matched the retained release
artifacts byte for byte. Both npm jobs published through GitHub Actions
OIDC and skipped the fallback steps. npm signatures and provenance matched
the repository, tag, commit, workflow and release run.

| Registry file | Bytes | SHA-256 |
| --- | ---: | --- |
| runkite-governance-0.12.2.tgz | 12881 | `e5f6bec431d8da70a198591454a812ee4ff0ba3e2ade04a44f56569d4fd00f14` |
| runkite-runner-0.12.2.tgz | 93682 | `56641f62daacebe0a00c11a0d3a2fbf7fbf883ae6d934601880ba8298f70262f` |
| runkite_governance-0.12.2-py3-none-any.whl | 16246 | `9bca440e8475ded333d02beb08062eec325c670bea468ce1e4c05a8a5b8f00fd` |
| runkite_governance-0.12.2.tar.gz | 17300 | `6201c63402e3f5f4a2a2ce06869723c20dbebf8decbfdb29ce60f5ad6fc7e5d3` |
| runkite_runner-0.12.2-py3-none-any.whl | 166723 | `1849eff65c4e56637351a7c05ee19c2fd2180a229d447e84a466fd832870e713` |
| runkite_runner-0.12.2.tar.gz | 293465 | `49695593cc8cf5c83f369323816d8e7d78b630a6f154bb35eb5cd4b507141168` |

The installed npm runner passed the mutual TLS tests with the published
control plane on Node 22.19.0 and 26.11.0. The npm governance helper passed
its AI SDK checks on both versions. Fresh installations of the Python runner
from the wheel and source distribution each completed a local echo run.
The Python governance tests covered the wheel and a rebuild from source.

## Container images and starter projects

For each image in `ghcr.io/getrunkite`, the `0.12.2` and `latest` tags
resolved to the same index when checked. Generated starters pin these
indexes so Docker can select the correct architecture.

| Image | OCI index digest |
| --- | --- |
| runkite | `sha256:cf6bf5355f638aafa00d378b1e3759291138b751b3da9bbdfb2bae22d9f8ee28` |
| runkite-runner | `sha256:4379f55b9cece2cf2aede2aa0589718c594fd0fc374149be03e93e778b907d69` |
| runkite-runner-ts | `sha256:7ec8acdfca4be437ca2147ea2ea5a4ff646dafca65a7a7775036f6e43e34e268` |

All six Linux images passed runtime checks after pulling by digest.
Trivy 0.72.0 reported no fixable High or Critical findings in this scan.
Lower severities and unfixed findings were outside its scope.

Both Python and TypeScript starter projects passed readiness, Admin and
echo checks on loopback with the pinned images. These checks used local
sample data. Cloudflare and GitHub Pages delivery are separate checks in the
[website deployment procedure](../site-hosting.md).
