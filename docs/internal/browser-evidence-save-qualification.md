# Browser evidence Save qualification

Current availability, December 15, 2026: these controls ship in v0.11.0.
The [publication record](release-verification-v0110.md) identifies the actual
public artifacts and final checks. The source/fixture observations below retain
their named versions, dates and limits; they do not attest to your deployment.

Status: bounded native Chrome Save and independent filesystem verification
passed under [RFE #144](https://github.com/getrunkite/runkite/issues/144) on
6 December 2026. This qualifies the named local browser, source and fixture.
This RFE #144 follow-up's review/merge and runtime release remain pending.
Published v0.10.0 does not
include CPH-08 export or the investigation view.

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
