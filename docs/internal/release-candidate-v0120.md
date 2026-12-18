# v0.12.0 release qualification

December 18, 2026 | Candidate under test | Last verified release [v0.11.1](release-verification-v0111.md)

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

For a verified release, drain work, preserve state and configuration and
deploy matching plane and runner versions. Check readiness, a disposable
echo and an expected hold before reopening traffic. If a check fails,
stop new work and restore the previous verified set. Restore a tested
backup if reverting a migration. Reconcile uncertain dispatches against
the target before allowing a retry. A website rollback changes only the
site assets. It cannot roll back a running plane or published packages.
