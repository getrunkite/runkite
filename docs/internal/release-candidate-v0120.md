# v0.12.0 release qualification

[Publication evidence](release-verification-v0120.md) supersedes the candidate checkpoints below.

December 19, 2026 | Candidate qualification | Previous release [v0.11.1](release-verification-v0111.md)

## Distroless runtime qualification

The new [control-plane build and probe](distroless-control-plane.md)
replace the runtime that failed the December 18 check. Repeat the checks
against both image IDs and the exact release commit. Keep v0.11.1 public
until the candidate passes and published artifacts are independently verified.

## Linux arm64 image recheck

**Decision on December 18 at 15:45 UTC.** Hold the coordinated release.
[Main CI](https://github.com/getrunkite/runkite/actions/runs/50311456049)
passed for [51fe381](https://github.com/getrunkite/runkite/commit/51fe381cdfd7a1c5b47c1a4b21e562958f24e0b3).
A separate local build of the same source failed the Linux arm64
control-plane image scan. A passing scan on one architecture cannot
qualify the other. Keep downloads and generated projects on v0.11.1.

We pulled the pinned bases and rebuilt all three arm64 images with no
layer cache. The plane's existing `apk upgrade` advanced the BusyBox
family from `1.37.0-r31` to `1.37.0-r32`. The Alpine 3.24 indexes we
checked offered r32 on aarch64 and r35 on x86_64. A simulated upgrade
inside a disposable arm64 container offered no newer version.

| Local Linux arm64 image ID | Runtime checks | Trivy result |
| --- | --- | --- |
| Control plane `e3a31073b9ac` | Passed | Six HIGH findings |
| Python runner `bc65d8d19a40` | Passed | Passed |
| TypeScript runner `7eb2d8b0f2c0` | Passed | Passed |

Trivy 0.72.0 used a freshly downloaded database dated December 18 at
13:11 UTC and the existing policy for fixable HIGH and CRITICAL findings.
Two advisories affected each of `busybox`, `busybox-binsh` and
`ssl_client`. The [Alpine v3.24 security database](https://secdb.alpinelinux.org/v3.24/main.json)
lists `1.37.0-r33` for CVE-2026-38754 and `1.37.0-r35` for
CVE-2026-124747. The database identifies fixes. The architecture's
package index determines what a build can install.

The rebuilt images completed Python and TypeScript echo runs on isolated
Docker networks. Try agent opened the held action under the original
tenant. These results cover function only. The scan applies to the
candidate images above and does not assess the published v0.11.1 images.

This is historical evidence for the Alpine candidate. The replacement
uses the [final commit gates](#gates-to-repeat-on-the-final-commit)
and keeps the same scanner thresholds.

## What belongs in this release

Use a minor version for the new operator workflows. The five priorities
started as product questions. Two now work on real projects or records.
Three remain local exercises. Shipping an exercise must never imply that
Runkite has started collecting activity, signing decisions or routing models.

| Priority | How to qualify it | What remains outside the claim |
| --- | --- | --- |
| 1. [Browser setup](setup-builder.md) and [first run](first-run-guide.md) | Save and unpack both starters. Run the exact README check, confirm a real echo and open the generated Admin link. Separately run the candidate plane with a held tool. Follow the hold and compare its tenant, run and action. | The public ZIPs use v0.11.1 images. A successful echo exercises no protected tool. |
| 2. [Operator timeline](operator-timeline.md) | Open a scoped investigation in Admin and tenant Review. Keep the uncertain first attempt visible after a later response. Check partial coverage, denied reads and replaced runs. | A recorded response alone cannot establish the remote effect or justify a retry. |
| 3. [Coding activity](coding-activity.md) | Start empty, count manually, reach the cap, clear and expire the sample. Watch for requests and persistent writes. | No editor integration, automatic reporting or employee metrics. |
| 4. [Approval evidence](approval-evidence.md) | Verify the synthetic WebAuthn vote and linked receipts. Try a changed record, older checkpoint and unavailable verification. Check reset. | No live device enrollment, production approval, independent witness or external anchoring. |
| 5. [Model gateway](model-gateway.md) | Compare all five UI examples with the managed Python pilot. Check metered, unmetered and unpriced streams, rejection at the budget and a missing route. | LiteLLM is real. The upstream, prices and tenants are test fixtures. A successful stream cannot establish an invoice. |

## Finding during qualification

Try agent checked the tenant before selecting an approval, then built the
Pending URL with the ID alone. The regression test reproduced the lost
query parameter for a tenant containing a space. The fix reuses the
investigation source link so pending, denied and approved records carry
the same encoded tenant. The server still authorizes each request. This
finding establishes a navigation mismatch only.

Run `node --experimental-strip-types --test admin-ui/src/lib/firstRun.test.ts`
with the project Node version. For an end-to-end check use the
[local demo](../../site/support/try.html#local-compose) with the candidate
plane. Send the sample request to `pending_agent`, open **Review hold**,
check for exactly one matching `tenant_id` and confirm the held action.
Leave it pending. Repeat with a delayed request and navigate away to check
that no new turn starts after leaving.

## Local checkpoint

The release metadata check for `v0.12.0` and its seven tests passed.
A clean Admin dependency install, audit, lint, 324 tests and the production
build passed. The embedded build ran in Chromium against a disposable
control plane and the investigation fixture. The hold opened under
`default` with its tenant intact. The timeline and all three exercises
passed the browser cases above. The separate local LiteLLM 1.109.5 pilot
ran with a freshly built v0.12.0 Python runner wheel.

All 61 site tests passed. Both mount paths passed link checks across
80 pages and 65 Admin help references. Chromium saved the Python and
TypeScript starters at the root and under `/runkite/`. For each language
the two ZIPs matched byte for byte. The extracted root projects ran
sequentially on local Docker with the pinned v0.11.1 images. Both README
checks produced a run ID and the expected echo. This is separate from
the candidate plane test.

These are local development results. Record the final commit, artifact
hashes, image IDs, database age and workflow IDs separately. Any payload
change invalidates the checks that consumed it.

## Gates to repeat on the final commit

1. Check the site at the root and under `/runkite/`, including saved
   starter ZIPs. Run release metadata, documentation and test gates.
2. From the exact clean commit, build four Darwin/Linux archives for
   arm64 and amd64. Check their checksums, contents and version output.
   Exercise both npm tarballs and both Python wheel and source pairs
   as installed consumers. Run packaged mutual TLS on both supported
   Node test versions. Keep all uploads disabled.
3. Build the plane and both runners without layer cache for both Linux
   architectures. Check the actual image identities, runtime user,
   legal files and existing scanner policy. Stop on a failing gate.
4. Require green main CI and verify the Pages deployment. Compare the
   preview to the source bundle before Cloudflare promotion. Check both
   live hostnames and Pages against their own link bases and the same
   verified downloads. Preserve the previous Worker version for rollback.
5. Before a release tag, repeat [publisher preflight](../releasing.md#npm-publisher-lifecycle-preflight)
   on the exact npm and PyPI projects and check release permissions.
   Confirm version availability and obtain the release decision. Do not
   validate a publisher by uploading a test version.
6. After authorized publication, independently download and exercise
   the public payloads, check provenance, platform digests and latest
   pointers. Only then move website links, starter digests and reproducible
   quickstarts together. Re-run both generated projects from both origins.

## Upgrade sequence

Relative to v0.11.1 the candidate adds no SQL migration or runner protocol
change. Keep the current plane and runners pinned while qualification is
open. Before v0.11.0, follow the [policy authority upgrade](../ops-runbook.md#v0110-policy-authority-upgrade)
including writer shutdown, verified backup and migration.

For custom Compose stacks, replace shell probes and wrappers with the
[native readiness check](../deployment.md#moving-a-custom-compose-service-to-the-v0120-control-plane)
when replacing the plane. Restore the original probe with the old image
on rollback. Kubernetes HTTP probes remain unchanged.

For a verified release, drain work, preserve state and configuration and
deploy matching plane and runner versions. Check readiness, a disposable
echo and an expected hold before reopening traffic. If a check fails,
stop new work and restore the previous verified set. Restore a tested
backup if reverting a migration. Reconcile uncertain dispatches against
the target before allowing a retry. A website rollback changes only the
site assets. It cannot roll back a running plane or published packages.
