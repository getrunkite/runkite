# Browser evidence Save qualification

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Historical status, December 6: bounded native Chrome Save and independent filesystem verification
passed under [RFE #144](https://github.com/getrunkite/runkite/issues/144) on
6 December 2026. This qualifies the named local browser, source and fixture.
The review/merge and runtime release were pending at that observation; the
later v0.11.0 publication record above supersedes that availability status.
Published v0.10.0 does not
include CPH-08 export or the investigation view.

## December 16 v0.11.1 archive checkpoint

A separate bounded qualification passed using the actual private Linux arm64
archive built from `b76297a9cc26f891a0b77fd6fa595cc3478a52a3`:

- Archive `runkite_0.11.1_Linux_arm64.tar.gz`, SHA256
  `0715a4e5184867d15c35b647b9658a6f1d41a9df25c179d452ada423472beeee`.
- Executed archive binary SHA256
  `fd327e15f007b80800a7789193bd325a4ae007260b679eae5086c602c0328806`.
  Its version reported 0.11.1, commit b76297a and build time
  2026-12-16T13:28:08Z. All 19 served embedded Admin assets matched that source.
- Active browser version was read from `chrome://version`: Chrome
  158.0.8127.108, Official Build arm64, personal Sharan profile. Desktop and
  responsive viewports were 1280 by 720 and 390 by 844. Search Escape/Close,
  Cmd+K toggling, retained filter value/focus, navigation, explicit external Docs
  selection and desktop-to-mobile dismissal focus passed. This does not qualify
  a physical mobile browser, Safari or Firefox.

The production CLI ran with disposable SQLite, strict synthetic Admin/app
identities and required policy audit inside an owned internal Docker network.
It had no published host ports. A loopback HTTP recorder forwarded actual
requests through a Docker-exec byte bridge without replacing API responses.
The CLI's listener itself binds all interfaces inside that isolated container;
do not describe it as a loopback-bound server. There was no runner. One inert
graph declaration supplied registration metadata without loading graph code;
the normal decide API created a synthetic app-owned pending approval.

At 16:38 UTC, native pointer Prepare displayed complete collection, zero of zero
sources, zero events, 2,837 bytes and the explicit historical-completeness limit.
An initial AX action cleared the prepared state, so it was prepared again; that
intermediate action is not counted as a Save pass. Native pointer Save then
reported `runkite-evidence (1).ndjson`, 2,837 B, Done in Chrome downloads.

Independent filesystem verification read that distinct regular file and matched
the exact second Prepare response, rather than issuing a later collection GET
with fresh IDs/times. Whole-file SHA256 was
`602171e696d5c1ee1cb512d437b9b4cd7c69c4b1672388ff9c5ed15af643a485`.
Strict UTF-8 JSON rejected duplicate keys and nonfinite numbers. Exactly three
LF-terminated records appeared: manifest, investigation, completeness. They
shared export ID `46d44d4d-5059-46d9-b59e-09ce7005782f`, tenant `default` and
pending action `pending-v2-b545bd82f1cc85c0`. The app-owned investigation had
zero managed attempts. The terminal had collection complete true, history
complete false, source/event counts 0/0/0 and two preceding records. Its
2,338-byte prefix matched SHA256
`21530a2505151d6769a678395ce198a82e7bec388a5e0502f133c3d26a235f15`.
This case does not requalify the older managed-event fixture below.

The actual action response remained pending and identical before/after browser
reads. A fresh investigation still showed zero approvals and matching attempts.
Admin sign-out displayed the sign-in form. Temporary device emulation was
disabled, DevTools and owned test tabs were closed, and the exact owned proxy,
container and network were independently confirmed absent afterward.

Private receipts are retained in the December 15 documentation audit's
`release-0111-browser-publisher` output: fixture-start, browser-progress,
browser-captures, browser-save-validation, before/after state and browser-cleanup.
The [candidate checkpoint](release-candidate-v0111.md#browser-and-publisher-checkpoint)
keeps merge/main acceptance, publisher checks, public bytes and live-host
promotion separate. No runtime/UI behavior change or new public release is
established by this browser observation.

## Why another observation was necessary

[CPH-08's earlier qualification](scoped-evidence-export.md#qualification-and-remaining-gates)
proved server-produced NDJSON, the browser's preparation/validation and the
private-byte Save contract in unit tests. Its in-app browser download-event
control stalled. An enabled Save button, a click and an HTTP success did not
establish that a file existed with the intended bytes.

This follow-up observes three separate boundaries: native browser interaction,
a newly observed local download and an independent comparison with the exact
authenticated server capture. It changes no runtime or Admin behavior. A local
pass does not change **Recorded deployment qualification** from Unknown.

## Native browser and immutable fixture

The observed browser was Google Chrome 158.0.8127.37, Official Build arm64,
revision `b8c2be85`, on macOS 26.7.1, build 25G241, using the personal Sharan
profile. The version was read from Chrome's own version page. This is not a
Safari, Firefox, Linux-browser or mobile qualification.

The fixture used the actual embedded Admin and production authenticated handlers
with disposable SQLite, synthetic records and loopback HTTP/gzip transport. The
runtime source was based on `e31a13ba62b84f7fc92baa7d3a1386be67555e89`. A snapshot
captured 1,015 source/embedded-asset inputs after fixture startup and before
browser interaction. The final comparison found them unchanged, with SHA-256
`5d3c6371e68fdbacd1c6eadc0b474840e2de858b4af64352c021ebf119960bc0`.
This is a file-input comparison, not signed binary or deployment attestation.

After PR #143 merged as `20cb79493ad1aa1313174aef230ad2caabb39e1b`, a separate
comparison confirmed the same 1,015 runtime/UI file inputs and the same snapshot
digest. `post-merge-source-equivalence.json` records that pass against the tested
`e31a13ba` source. This carries forward only the unchanged captured file-input
scope. It is not a new browser run, a whole-repository equivalence claim or
independent build attestation.

Native controls and accessibility observations established:

- Tenant Review displayed the unknown outcome and had no export control. Review
  sign-out was observed, and the browser did not save the fixture credential.
- App-owned correlation matching a managed run ID displayed zero managed
  attempts, preserving the separation between correlation and execution evidence.
- Admin displayed the managed unknown outcome. Prepare accepted one complete
  source, four events and 5,456 decoded bytes. The user-visible action remained
  **Save checked collection**.
- Save was clicked. Chrome's recent download history reported
  `runkite-evidence.ndjson`, 5.3 KB, Done. The actual local file was then read
  independently; browser history alone is not the byte proof.

Admin sign-out was not observed in this pass. The final Admin session became
unusable when the owned fixture server was disposed. Do not describe server
cleanup as an observed UI logout. No screenshots were retained; native control
and accessibility observations are recorded in `browser-observation.json`.

## The saved file, rather than its download status

The independent checker read the actual `runkite-evidence.ndjson` in the browser's
download directory. It required a regular bounded file distinct from the server
capture, byte-for-byte equality with that capture, strict JSON/NDJSON parsing,
scope/original-attempt identity, record and event counts, exactly one terminal
record and the declared prefix digest.

The file contained eight records and four events, bound to fixture tenant
`acme`, run `run`, incarnation `c0cb707428dfc0c999fc28de6a9d23e2`, generation
`2`. Its size was 5,456 bytes and SHA-256 was
`3a70082775b5c578abbd7b2c00a041d092e4b7e83d48b96b8a4c594ca204739b`.
The terminal described a 4,952-byte prefix with SHA-256
`09ec4904eaccb83ed9cb418dd6becf7295c32b154d97155b2303628b701f0d59`.
`collection_complete` was true and `history_complete` remained false. A checked
bounded collection does not establish complete history, business success or
independent source attestation.

The Go fixture passed in 132.403 seconds. Its persisted action/events, pending,
run and app-owned records were unchanged. It retained one original synthetic
effect and recorded zero investigation mutations. Independent validation also
required those facts and the final export receipt, not only the downloaded file.

Evidence is retained under
`outputs/runkite-browser-save-20261206/browser-save-final`: `browser-ready.json`,
`browser-observation.json`, `browser-result.json`, `source-before.json`,
`filesystem-validation.json`, the final `filesystem-validation-strict.json` and
`go-browser.log`. The final checker SHA-256 was
`96fe91bc97984ee233070a3ab70e9cd3d78d9ac940df4f266e56948d5f8c4aeb`.
Its strict receipt SHA-256 is
`1e2d4893d1690d18f3a9bfeb5ea49c8a271530a0a87b14b8d0375910766c7137`.
That revalidation read the same actual Chrome-saved file and again recorded
`pass`, with unchanged file/server bytes and fixture result. The original
checker receipt remains historical evidence rather than the final strictness
claim.

## Repeating this maintainer qualification

The repository's `scripts/validate-browser-evidence-save.py` is a defensive
checker for this synthetic maintainer fixture. Its expected tenant, run and
generation are deliberately fixed. It is not an operator utility for arbitrary
production exports and should not be pointed at customer evidence.

For a future fixture run, create a snapshot before building/starting it, observe
the browser interaction and use a new validation output file:

```sh
python3 scripts/validate-browser-evidence-save.py snapshot \
  --source /path/to/qualified-source \
  --output /path/to/new-source-snapshot.json

python3 scripts/validate-browser-evidence-save.py validate \
  --download /path/to/browser-download/runkite-evidence.ndjson \
  --served /path/to/authenticated-server-capture.ndjson \
  --ready /path/to/browser-ready.json \
  --result /path/to/browser-result.json \
  --source /path/to/qualified-source \
  --snapshot /path/to/new-source-snapshot.json \
  --output /path/to/new-filesystem-validation.json
```

Chrome can add a collision suffix, such as `runkite-evidence (1).ndjson`.
Select the actual new download rather than a prior file with the base name.
The checker permits that filename form, but filename matching alone proves
nothing. Preserve the observed browser action and compare the exact bytes.

Seventeen offline checker regression tests passed. The separate CI guard runs those
defensive parser/filesystem tests; it does not launch Chrome or automate this
manual browser qualification. A green guard job is not another actual Save.

## Failed observations retained

Independent review found that Python equality could accept a Boolean where the
checker expected an integer, such as `schema_version: true` or a Boolean read
counter. Five added regression cases now require explicit integer types. The
real Go receipt already contained proper integers, so this was checker hardening,
not an observed product Save defect. The stricter checker passed again against
the original actual file and capture without another browser download.

The earlier in-app browser attempts did not observe filesystem completion. The
new Chrome pass closes that specific gap for this source and environment without
rewriting those attempts as passes. An initial follow-up preflight also waited
for the personal Chrome window, then was intentionally stopped after twelve
minutes without UI visits or downloads. Its false result reflects missing
observations, not an observed product failure.

This pass does not qualify every browser preference, OS download policy,
extension, filename collision, partial collection or permission-revocation race.
The existing unit and CPH-08 tests retain their separate scopes. Source merge,
public static-site publication and runtime release remain separate events.
