# v0.11.1 maintenance release candidate

Current status, December 17, 2026 (India): v0.11.1 has been published from
`d65d7a39da87a72a323bff485c5cd6478868d5ed`. The
[publication record](release-verification-v0111.md) supersedes the candidate's
pending artifact and publisher gates below. The remaining website rollout is
tracked in [the ordered queue](maintenance-tracker.md#current-batch-boundary).
Keep the dated preparation observations and failed attempts as history.

December 16, 2026. Candidate preparation only. No v0.11.1 tag, registry upload,
image publication or website promotion is established by this record.
Public v0.11.0 remains the verified install target until actual publication
and consuming verification pass.

## Frozen scope and rationale

The runtime baseline is the #172 merge, `f19707d7d63b5791bcfdf34004213e188f14b586`.
That PR passed all 22 checks with no unresolved review threads before the
personal-account merge. Its separate main CI is
[49804241646](https://github.com/getrunkite/runkite/actions/runs/49804241646).
That full main CI and all observed companion source workflows passed, and
[#171 is closed with its acceptance record](https://github.com/getrunkite/runkite/issues/171#issuecomment-7772624272).
Qualification status belongs with the exact source it checked.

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
   The runner's npm Trusted Publisher was still Expired on December 16.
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

## Dated local artifact checkpoint

The December 16 local candidate checkpoint passed on source
b76297a9cc26f891a0b77fd6fa595cc3478a52a3, tree
dd728b65a8b4b0369d6d21e5bd12853544bd2c99. This later documentation-only delivery
record does not change the runtime, package metadata or image build policy that
was qualified. A new tag/publication still needs its exact-source checks and
actual public-payload verification.

- Coordinated version gate and seven version regressions passed. Documentation
  checks covered 79 HTML pages, local links and 60 literal Admin help targets;
  all 17 site tests and release-workflow Actionlint passed.
- Four fresh GoReleaser archives passed format, checksum, version/commit/build,
  legal and embedded Admin byte checks. All four archived binaries executed
  their version command. Darwin arm64 was native; Darwin amd64 used Rosetta.
  Linux used a local arm64 VM, with amd64 userspace emulation.
- Six npm/PyPI distributions passed build/member/hash checks. Python runner
  wheels rebuilt from the sdist matched members; both forms installed outside
  the checkout with correct import/version/CLI origin. The independent Python
  governance wheel/sdist contracts passed, including its optional SDK fixture.
- The installed npm governance helper passed HTTP/security and pinned AI SDK
  contracts. The actual runner tarball passed 32 scalar/module/factory/compiled
  CLI cases with zero skips on each of Node 22.19 and 26.11. Packaged strict mTLS
  passed on both against the candidate archive plane, including durable output,
  conversation restore and rejection of a different peer key. Its fresh
  installed dependency closure passed the LOW-threshold audit.
- All three image families for both Linux architectures were rebuilt with
  pulled bases and no layer cache. Actual identities, non-root runtime, legal
  content and existing offline probes passed. Trivy 0.72.0 with its December 16
  07:07 UTC database reported no fixed HIGH/CRITICAL findings in those six
  actual image archives under the existing policy. This is neither a claim of
  no vulnerabilities nor a production dispatch/provider attestation.

Build tools were Go 1.26.12, GoReleaser 2.20.2, Node 26.11.0, npm 12.2.2,
TypeScript 7.0.2 and Python 3.12.15 with build 1.6.1, setuptools 84.2.1 and
wheel 0.48.0. Node 22.19 is the tested consumer runtime floor, not the npm 12
build runtime. Original setup failures and the failed cached-image scan remain
separate from the selected passing receipts.

### Candidate package identities

These are private candidate hashes, not published registry evidence.

| Ecosystem | Distribution | SHA256 |
| --- | --- | --- |
| npm | runkite-runner-0.11.1.tgz | f7d607454059f278222e2f04bc33febadda6c7647e8a2bcc48603571884210b3 |
| npm | runkite-governance-0.11.1.tgz | 337e6303cd6b10c79ab3df1459ab842566bc31a1b51b245ccef1249cc0eae6ed |
| pypi | runkite_runner-0.11.1-py3-none-any.whl | 96fd2361e9a3b913c33b9cf80bf03fa771d373d57e2f6c613bd4a1ff5532dad8 |
| pypi | runkite_runner-0.11.1.tar.gz | 68867c572b1abcf16af839a4fc8a44b2067fd651814f153633931e610bce9cc6 |
| pypi | runkite_governance-0.11.1-py3-none-any.whl | 8e7b0beec559b134ff41468f1de5de3e1d228d0ddc4d9953cb6c89b793944a45 |
| pypi | runkite_governance-0.11.1.tar.gz | 54cb0cdc8cb0dddfb7ed91971fa763bd7e936f8550fd905125e9ca3d360d5576 |

## Browser and publisher checkpoint

PR [#173](https://github.com/getrunkite/runkite/pull/173) passed all 25 checks
with no unresolved review threads and merged normally through the personal
account as `3971406cf34968092603ed22d21a3260b6e13183`. Its separate
[main CI 49842679135](https://github.com/getrunkite/runkite/actions/runs/49842679135)
passed, as did all eight companion runtime workflows on that exact merge.
All 12 CI job conclusions were success. The API still labelled `helm-template`
in progress despite its success conclusion and completion timestamp; that
metadata inconsistency is retained in the private acceptance receipt.
Later [Pages 49850952449](https://github.com/getrunkite/runkite/actions/runs/49850952449)
passed its source and actual deploy jobs. Live-host acceptance and Cloudflare
promotion were not established by those jobs. The merge changes only
six documentation/HTML files relative to the qualified `b76297a9` source.
Runtime, package and image-build inputs are unchanged. This comparison does not
change the source identity embedded in the private artifacts.

The actual Linux arm64 archive's embedded Admin passed a bounded native-browser
check in personal-profile Chrome 158.0.8127.108, Official Build arm64. Desktop
1280 by 720 and responsive 390 by 844 viewports covered Search dismissal,
keyboard/filter focus, destination navigation and explicit Docs selection.
Closing a desktop palette after resizing restored the visible mobile Search
control. These are desktop Chrome viewports, not physical mobile-browser tests.
Opening the public Docs destination does not verify the whole website.

The browser prepared and actually saved an app-owned pending-action collection.
The new regular file contained 2,837 bytes and independently matched the exact
response delivered to that browser, SHA256
`602171e696d5c1ee1cb512d437b9b4cd7c69c4b1672388ff9c5ed15af643a485`.
Strict JSON/NDJSON, record identities, tenant/action scope, integer counts and
prefix integrity passed. Collection complete was true and history complete
remained false. This zero-attempt fixture does not qualify managed event
projection. Its pending action, zero approval count and zero matching attempts
were unchanged after the reads. Sign-out was observed; the viewport override,
DevTools, owned tabs, proxy, disposable container and network were cleaned up.
See the [browser record](browser-evidence-save-qualification.md#december-16-v0111-archive-checkpoint)
for artifact identities, collection counts and transport limits.

Fresh authenticated npm Settings observations on December 16 found:

| Project | Observed configuration | Boundary |
| --- | --- | --- |
| runkite-runner | `getrunkite/runkite`, `release.yml`, direct publish allowed; Status: Expired | Blocked. Card did not expose connection ID or environment; no replacement made |
| runkite-governance | Status: Valid; exact repo/workflow, empty environment, direct publish allowed, dist-tag permission off | Edit form read and cancelled without saving; upload authority untested |

Both projects showed personal-account write access. The expired npm CLI login
returned 401; no successful CLI authentication is claimed. GitHub metadata
confirmed `PYPI_API_TOKEN` exists, last updated August 6, but its encrypted value
was not read and presence cannot verify current validity or project scope.
Authenticated PyPI inspection then confirmed personal `sharanharsoor` sole
ownership of both projects. Governance lists publisher
`987b6153-49e1-47ed-87f2-6ef7c2fd1f96` for `getrunkite/runkite`, `release.yml`,
environment `(Any)`. That imposes no environment constraint and is compatible
with the current job's absent environment declaration. Its current OIDC
exchange was not exercised. Runner has no Trusted Publisher, matching its
token-based workflow.

The account listed an active `runkite-github-actions` token with All projects
scope, created August 6 and last used December 15. Those metadata do not prove
it is the encrypted GitHub secret. The release runbook requires a runner-only
token. A replacement form was prepared with name
`runkite-runner-release-20261216` and scope `Project: runkite-runner`. The user
created it and reported saving it to `PYPI_API_TOKEN`. A fresh PyPI metadata
read confirmed that project scope, creation at 2026-12-16T16:55:15Z and Never
used. GitHub independently reported the secret updated at
2026-12-16T16:56:58Z. No token value was inspected. These observations establish
configuration, not equality of secret bytes or working upload authority;
the genuine publication remains its consuming check. The older broad token's
other consumers were not assessed, so it was not revoked as part of this work.

All four public npm/PyPI project lookups still reported latest 0.11.0, and each
intended 0.11.1 metadata endpoint returned 404 at the preflight check. This
establishes version absence at that time, not upload authority. Keep runner
#153/#48 open. Renew its expired connection immediately before genuine
publication, then require the real OIDC upload, skipped fallback and verified
public bytes/provenance. Do not use a tag or dummy version as an authority probe.

### Remaining release gates

1. #173's exact merged main CI and bounded archive-served browser/actual Save
   checks passed. Keep this documentation follow-up's acceptance separate.
2. The user-entered runner-only PyPI replacement is configured. Renew the
   expired runner npm connection immediately before genuine release and
   recheck current publisher state. Only the real upload can verify authority.
   Keep #153/#48 open until actual runner OIDC upload, skipped fallback and
   matching public bytes/provenance pass.
3. Tag/publish only the reviewed source, verify public archives, registry
   payloads, installed contracts, image digests and latest pointers, then
   update reproducible onboarding pins and the real download catalog.
4. Test and promote the versioned Cloudflare bundle and independent Pages
   bundle separately, including full archives and an actual saved browser file.

Public v0.11.0 remains unchanged. The five deferred #53 groups and independent
assessment #52 are outside this candidate's completed local checkpoint.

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
