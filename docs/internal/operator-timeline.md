# A timeline for one operation

December 18, 2026 | Admin and tenant Review source after v0.11.1

## The operator's question

A reviewer approved a tool. The first caller recorded a dispatch but lost the
response. A second attempt later received HTTP 200. Which action, if any,
took effect? Showing only the latest result hides the first risk. Showing
every action in isolation makes operators reconstruct the sequence by hand.

The **Operator timeline** in **Investigate operation** puts the available
records in time order and keeps the unresolved attempt visible. Inspect its
dispatch ID and the target's receipts before deciding what to do next.
The view cannot establish an external business effect.

## Why build the view from the existing summary

The [investigation contract](operation-investigation.md) already selects one
tenant and an exact approval or connector action. It bounds the candidate
scan, checks the operation binding and describes coverage. Separate requests
for every approval vote, tool event and policy revision would mix different
observations, expand the data visible in Review and add work per attempt.

Instead, [the projection](../../admin-ui/src/lib/operationTimeline.ts) indexes
the validated response in memory. It reads no additional service. At most one
approval and 20 attempts produce at most 42 entries. Filtering is local.
The detail list retains the selected action first. The timeline uses a
separate index so sorting cannot move that anchor.

## Time and uncertainty

- A record can contribute its creation and last update. Show recorded state
  at the update, never as the initial decision. One timestamp shared by both
  fields produces a single snapshot. Open the source to inspect its own
  history. The summary does not timestamp each vote, dispatch or response.
- Normalize offsets and compare at Go nanosecond precision. Group equal
  instants without claiming an order. Keep missing values, inverted pairs
  and observations beyond a known evaluation time out of the ordered list.
  A late observation can reflect independent reads or clock differences.
- Effective expiry, binding applicability, recovery and next-step ownership
  belong to the evaluation. They cannot be backdated to the row update.
  A pending row can be expired at evaluation. An old attempt can still
  require approval when the approval itself has since been consumed.
- Dispatch intent and unknown outcome keep the uncertainty warning visible.
  **Unresolved only** shows both boundaries of the affected attempts. The
  count is per attempt. Neither filtering nor a later response changes the
  source coverage, evaluation or export.

## Navigation and authority

The same component renders Admin and Review. Source links use the workspace's
existing routes. Admin preserves the exact tenant selection and checks detail
identity before showing records, votes or events. Old unscoped list links
still work. These UI checks complement the API's authorization. They cannot
add a server-side precondition to an approval write.

Admin links to the original managed run only after an instance match. The
link carries the tenant and expected incarnation for another check at Run
detail. An application correlation ID cannot create this link. Review stays
in its verified tenant, without conversation or global policy navigation.

The operation's `policy-v1-` identifier describes the recorded runtime policy.
The durable SQL ledger identifies publications separately. **Browse recorded
changes** opens the ledger for investigation. It cannot identify a unique
historical publication from this runtime revision. Never substitute the latest
policy when the recorded value is absent.

Refresh discards the snapshot and its filter while reading again. A failed or
unauthorized refresh leaves no previous report on screen. No new approval,
retry, reconciliation write, recovery or export operation was added.

## Reproduce and verify

1. Run `npm test`, `npm run lint` and `npm run build` in `admin-ui`.
   Rebuild the plane or the Go test executable after the UI build to
   exercise the embedded files.
2. Run `go test ./internal/investigation`. For browser qualification, set
   `RUNKITE_INVESTIGATION_BROWSER_DIR` to an empty local directory and run
   `go test -count=1 -timeout 18m -run '^TestOperationInvestigationBrowserFixture$' ./internal/api`.
   Use the loopback paths in `browser-ready.json` and the synthetic identities
   in [the fixture](../../internal/api/operation_investigation_browser_test.go).
   Keep Admin and Review in separate browser contexts.
3. Inspect the unresolved attempt, filter and return to the full list, then
   follow the original record back to its timeline. Verify the Admin run and
   history links, the application-owned approval without a run link, and the
   tenant-only Review links. Check narrow layouts and keyboard focus on
   **Next step**. Create `browser-stop` and inspect `browser-result.json`.

Chromium on Linux arm64 exercised the embedded UI against synthetic SQLite
records at 320, 375, 768, 1023, 1024, 1280 and 1440 CSS pixels. The fixture
observed all three reads, unchanged source records, zero investigation writes
and one initial synthetic effect with no repeat. Controlled response fixtures
also exercised denial, a replaced run, partial history with a later response,
and clearing the report after access loss. See [timeline tests](../../admin-ui/src/lib/operationTimeline.test.ts)
for time, scope, bounds and status cases. These results cover neither a
production provider nor an end-to-end recovery or the older packaged Admin.
