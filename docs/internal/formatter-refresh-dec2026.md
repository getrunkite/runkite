# Runner formatter and provider fixture qualification

Recorded December 16, 2026, under [#53](https://github.com/getrunkite/runkite/issues/53).
Baseline is Search merge `b8b460346ef58a3c295d997ad2d38928c1bb7d39`.
The [maintenance tracker](maintenance-tracker.md) owns sequencing and closure.

## Formatter decision and scope

Pin exact Prettier 3.10.3 instead of the prior `^3.9.6`. Official
[registry metadata](https://registry.npmjs.org/prettier/3.10.3) was rechecked;
the published package requires Node >=14 and has no external dependencies or
peers. Upstream [installation guidance](https://prettier.io/docs/install)
recommends an exact pin because patch releases can change formatting.

Preserve the configuration and existing `src/**/*.ts` scope: 61 source files,
including 32 tests, with 120 columns, two spaces, semicolons, double quotes and
trailing commas. The runner lock changes only its root declaration and the
Prettier package entry. No parser, plugin, ignore rule or CI gate changes.

The linked managed AI SDK example also copies the runner manifest into its lock.
Reconcile its formatter declaration plus seven stale OTel declarations to the
already accepted runner manifest. This is metadata reconciliation, not another
telemetry upgrade. Every other example package record, including all external
resolved versions, remains identical. A clean install recreated the intended
file link; actual example typechecking and offline contracts passed afterward.

## Formatter verification and retained diagnostic failure

Private copies use empty npm configurations, the public registry, owned caches
and temp directories and an allowlisted environment. Candidate installation
uses npm 12.2.2 on Node 26.11.0; tool/build/test checks run directly on Node
22.19.0 and 26.11.0. Exact CLI invocations report Prettier 3.10.3 on both.

| Check | Observed result |
| --- | --- |
| Baseline 3.9.6 and candidate 3.10.3 normal formatting checks | Passed on both Nodes |
| Candidate write pass over the existing glob | All 61 source files retained identical bytes |
| Baseline/candidate production builds | All 58 emitted files byte-identical across both Nodes and tracked dist |
| Runner LOW-threshold audit | Complete report, zero findings at the recorded time |
| Runner suites on each Node | 309 cases, 307 passed, two skipped |
| Runner lint | Exit 0; one control-character-regex warning at tenantCtx.ts:143 |
| Linked example clean install | Passed; unrelated lock records unchanged |
| Linked example typecheck and offline tests | Passed on each Node; 116 tests, zero skips |
| Full supplemental debug-check | Failed on both Nodes for baseline and candidate |

The runner skips require `RUNKITE_TEST_BINARY` and
`RUNKITE_TEST_WORKLOAD_BINARY`; these local runs do not establish real-plane or
packaged strict-mTLS acceptance. Hosted qualification remains separate.

`--debug-check` exits 2 on `aiSdkState.test.ts` because its CLI AST diagnostic
calls plain JSON.stringify on BigInt. The same failure occurs with baseline
3.9.6 and candidate 3.10.3. Official [issue #20528](https://github.com/prettier/prettier/issues/20528)
matches it. A merged upstream [fix PR #20529](https://github.com/prettier/prettier/pull/20529)
does not prove release inclusion: the checked tags and installed candidate
still contain the plain serializer. The full AST-equivalence diagnostic did
not complete. No failing input was excluded, literal rewritten, package patched
or existing formatting gate weakened. Source and emitted byte equality are
separate observed evidence, not a claim that debug-check passed.

Representative commands, run from the private runner directory:

```sh
node node_modules/prettier/bin/prettier.cjs --check "src/**/*.ts"
node node_modules/prettier/bin/prettier.cjs --debug-check "src/**/*.ts"
node node_modules/prettier/bin/prettier.cjs --write "src/**/*.ts"
node node_modules/typescript/bin/tsc -p tsconfig.json
node --import tsx --test src/*.test.ts
```

## Promptfoo ordinary fixture budget

After Search merged, [main run 49725972407](https://github.com/getrunkite/runkite/actions/runs/49725972407)
failed the first provider happy-path case: output was undefined instead of
`fixture answer`, after about 514 ms. The fixture used a 500 ms total and 100 ms
request budget while performing actual private receipt and reference durability
barriers. Those source files were unchanged by the Search merge.

An isolated process delayed each actual FileHandle.sync by 100 ms. The old
happy-path test reproduced the same missing-output assertion at about 506 ms.
This demonstrates the short fixture budget's sensitivity to valid persistence
latency. It does not identify the hosted machine's CPU/disk behavior or the exact
fail-closed branch taken there; the old assertion did not retain that category.

Use 5000 ms total and 1000 ms request budgets for ordinary identity cases,
matching the existing native CLI qualification. Add a sanitized no-error
assertion before the expected output. The production provider still uses its
60000/10000 ms defaults. Explicit 60/20 ms deadline overrides, their controlled
expiry, the 500 ms post-expiry watchdogs, no-second-create, abort, identity,
secret-safety and durability assertions remain unchanged. No workflow timeout,
retry count or race gate is changed.

On Node 26.11.0 the repaired happy path passed with the same injected latency;
all three dedicated deadline cases also passed under it. All 33 provider and
pinned native loader/scheduler cases passed without injection. The private
injection is not repository source. Production provider/receipt and promptfoo
package/lock bytes remain unchanged. Real CLI baseline/scoped and hosted
acceptance remain separate gates for the committed follow-up.

## Delivery boundary

Contributor instructions, the package README's published crash-recovery label,
notebook and ledger are updated. Runtime source, tracked TypeScript output and
product UI assets have no changes in this tooling batch. No new public package,
binary, provider deployment or website promotion is claimed.

## Hosted follow-up

[PR #166](https://github.com/getrunkite/runkite/pull/166), head
`67ecc788f5133fdd8179aa90153114a5de0d82db`, passed all 23 checks and merged
normally as `380477e012956819ef370e9001218fb9d964cd65`. A fresh pre-merge
read found no review comments or unresolved threads. The
[PR promptfoo run](https://github.com/getrunkite/runkite/actions/runs/49728165734)
and separate [merged-main promptfoo run](https://github.com/getrunkite/runkite/actions/runs/49733278131)
passed. Both actually downloaded JSON receipts from each run were validated
against the expected baseline/scoped profiles and exact workflow source:
four managed runs per profile, zero boundary violations and model calls,
plus six scoped denial probes. This is a scripted SQLite/inprocess fixture.
It does not qualify an external model or production deployment.

Separate main [CI 49733278124](https://github.com/getrunkite/runkite/actions/runs/49733278124)
subsequently passed, along with Review HA, wire contracts, runtime audit,
milestone and managed AG-UI. [Issue #163 closed with completion evidence](https://github.com/getrunkite/runkite/issues/163#issuecomment-7762044073).
The earlier Pages run 49733637707 passed only its source guard and skipped
deployment. The later [Pages run 49738741873](https://github.com/getrunkite/runkite/actions/runs/49738741873)
passed both source and actual deploy jobs, including configure/upload/deploy
steps. That is deployment-job evidence, separate from a new live HTTP/browser
qualification or Cloudflare promotion.
A fresh read found older formatter proposal #107
closed, still targeting 3.10.1, below this accepted PR's 3.10.3. No closure actor
is attributed.

Private receipts, full failed diagnostics, input hashes and the controlled
promptfoo reproduction are retained under
`outputs/runkite-documentation-audit-20261215/formatter/` in the maintainer
workspace. Public v0.11.0 remains
immutable; the next real release and website companion need their own acceptance.
