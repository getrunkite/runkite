# v0.11.1 maintenance release candidate

December 16, 2026. Candidate preparation only. No v0.11.1 tag, registry upload,
image publication or website promotion is established by this record.
Public v0.11.0 remains the verified install target until actual publication
and consuming verification pass.

## Frozen scope and rationale

The runtime baseline is the #172 merge, `f19707d7d63b5791bcfdf34004213e188f14b586`.
That PR passed all 22 checks with no unresolved review threads before the
personal-account merge. Its separate main CI is
[49804241646](https://github.com/getrunkite/runkite/actions/runs/49804241646).
Close [#171](https://github.com/getrunkite/runkite/issues/171) only after that
main acceptance. Qualification status belongs with the exact source it checked.

Choose a patch release because this scope repairs existing behavior and updates
bounded dependencies. It includes Admin Search focus, coordinated Go/TypeScript
telemetry, the LangGraph/checkpoint family, preserved native interrupt values
and the compiled TypeScript CLI loader. Detailed decisions and regression
limits remain in the [maintenance tracker](maintenance-tracker.md) and their
linked engineering records. No new Runkite-managed SQL migration, runner protocol version or
runtime minimum is introduced by this maintenance scope. The internal/state
tree is identical to v0.11.0 (bafee067c0cf028f32e8998ca79a14b4f62ad507).
That does not prove compatibility for every upstream native graph history;
retain the saver qualification and application-specific migration limits.

Freeze feature and dependency scope here. Explicitly defer Admin plugin-react,
Admin oxlint, Go keyfunc, Prometheus client and SQLite proposals in
[#53](https://github.com/getrunkite/runkite/issues/53), together with the already
separated major migrations. An inventory entry is not automatically a release
blocker. Record nonblocking discoveries in the backlog. A failed required gate
or newly applicable advisory needs a specific blocking decision and minimal
remediation, with the affected evidence repeated.

## Qualification order

1. Align coordinated versions, owned linked-package lock snapshots and package
   documentation. Verify the intended `v0.11.1` tag with the version gate.
   Private Admin/example and framework versions remain independent.
2. Run source CI/security gates. Build four Darwin/Linux archives, two npm
   tarballs and both Python wheel/sdist pairs from recorded candidate source.
   Bind source, tools, archive members, legal files and hashes in retained receipts.
3. Exercise actual installed packages, including bare compiled TypeScript CLI
   loading without inherited hooks on Node 22.19 and 26.11. Test matching plane
   behavior and the embedded Admin/Search bundle. Build and qualify all three
   container families for both Linux architectures, recording emulation.
4. When genuine publication is ready, inspect each npm/PyPI publisher separately.
   The runner's last visible npm Trusted Publisher was Expired on December 15.
   A saved setting or successful governance upload cannot verify runner authority.
   Do not create a dummy package version to exercise it.
5. After release approval, tag the reviewed source once, verify the actual public
   archives, registry distributions, installed contracts, image digests and
   latest pointers. Only then update reproducible onboarding pins and website
   availability/download catalogs. Test both Cloudflare and independent Pages
   with complete archives before promotion.

Source CI, local candidate artifacts, published artifacts and live deployment
are separate acceptance stages. A source image probe that starts `cli.ts`
under tsx cannot replace the installed tarball's bare compiled CLI test.
Keep #153/#48 open until a genuine runner OIDC upload, skipped fallback and
matching public bytes/provenance are observed. Keep independent assessment #52
separate from maintainer qualification. #53 retains the deferred backlog.

## Qualification finding: cached vendor updates

The first local image build used fresh base-image resolution with cached layers.
Its arm64 scan with the December 16 Trivy database passed the control plane but
reported HIGH CVE-2026-150246 in the Debian runner images. The Python image had
shadow packages 1:4.17.4-2+deb13u1; the TypeScript image had
1:4.13+dfsg1-1+deb12u2. Debian's
[security tracker](https://security-tracker.debian.org/tracker/CVE-2026-150246)
identifies fixed versions 1:4.17.5-0+deb13u1 and
1:4.13.1+dfsg1-0+deb12u1. A disposable Python-image apt-policy read confirmed
the fixed candidate in trixie-security. No exploit was run.

The existing Dockerfiles already upgrade vendor packages. Their upgrade layers
were cached, so pulling a base alone did not rerun that step. Release publishing
now explicitly disables layer cache for all three image families. Qualify fresh
builds, retain the failed image receipts and repeat runtime/scanner checks on
the new identities. This is a specific required-gate repair within the freeze,
not acceptance of the deferred #53 proposals. Fixed-version availability is not
proof that the rebuilt image contains it; inspect the actual inventory and scan.

## Upgrade sequence

For 0.11.0 to 0.11.1, use matching plane/runner versions and a normal reviewed
maintenance rollout. This release adds no SQL migration. Preserve backups,
approval evidence and uncertain external outcomes; inspect graph-owned decision
behavior before intentionally repeating work.

For an upgrade from 0.10.x or earlier, first follow the existing
[v0.11.0 coordinated upgrade sequence](release-candidate-v0110.md#upgrade-sequence)
and [operator runbook](../ops-runbook.md#v0110-policy-authority-upgrade).
The policy ledger, matching enforcing replicas and original-record requirements
still apply when skipping directly to this maintenance version. Automatic SQL
downgrade remains refused. A patch version does not remove those earlier
upgrade requirements.
