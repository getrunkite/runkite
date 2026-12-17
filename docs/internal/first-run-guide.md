# From a reply to a recorded policy decision

December 17, 2026 | Admin source after v0.11.1

## Why extend Try agent

The [setup builder](setup-builder.md) gives someone without an agent an editable
Python or TypeScript project. Its echo demonstrates a trip through the plane
and runner. An operator with an agent already has a way to send a real message
in **Playground > Try agent**. The remaining question is what that run proved.
A successful chat turn can still leave an external action waiting for approval.

Keep the explanation beside the existing chat, protocol and usage panels.
A second playground would duplicate thread handling and could drift from
the real client path. A hosted demo would also require a place to run user
code and hold credentials. The static sites only explain the workflow.
The updated UI ships inside a newly built control plane. The v0.11.1
archives and starter images remain unchanged.

## Evidence and boundaries

| Observation | How to interpret it |
| --- | --- |
| Plane dependencies | Read `/readyz` without cookies and require the ready response and successful checks, including store and queue. Expire the result after 30 seconds. With a failure or an unexpected response, show a bounded state without backend details. A runner can still be disconnected or missing the graph. |
| Policy on this process | Reuse the security posture reader, including report age and overlay synchronization. A recent observation describes the responding process at that time. A different replica may have handled the run. |
| Stored outcome | Take the ID only from the opening stream metadata. Match the tenant, agent, thread and run when reading the stored record. Exclude simulated and cached results. Pin the first confirmed incarnation for refresh and detail links. A missing instance ID leaves tool attribution unconfirmed. |
| Tool decision | Read at most five connector actions and five approvals for this tenant and run. Require the same run instance, matching agent and, for actions, the same thread. Approval evidence also needs a recorded policy revision. Surface a single finding and mark incomplete reads, omitted rows and additional pages as partial. |
| Credential access | Follow at most one reference from the selected action. Check the lease identity and ownership before describing recorded lifecycle or replica registration. Access stays unverified. These reads do not exercise the provider or issue credentials. |

Unresolved dispatch takes priority over an open hold in the sampled rows.
Inspect the downstream operation before any retry. A historical approval
request can already have a decision. Open the decision or investigation
instead of assuming it is still waiting. An approval by itself does not
establish execution. Use the full investigation for other actions.

The guide issues reads only. **Send** still creates real work. Switching
agents, starting a new thread or beginning a new turn clears prior evidence.
Ambiguous agent links require a selection. Leaving during thread creation
prevents the late response from starting a run. Leaving after dispatch
cannot undo the request. Inspect Runs before sending again.

## Reproduce the operator checks

1. Build Admin with `npm run build` in `admin-ui`, then rebuild the plane
   so the Go embed contains that output. For separate Vite development,
   proxy both the Admin API and readiness to the same local plane.
2. In an isolated [local demo](../../site/support/try.html#local-compose)
   with the examples loaded in the plane and runner, send `hello` to
   `echo_agent`. Look for a successful stored run without a confirmed
   policy decision. Check **Inspect run** for the same tenant and instance.
3. Switch to `pending_agent`. Send `Refund $500 to the vendor` only in
   that demo. Expect a successful run with a hold. Refresh the checks and
   verify that no new run was submitted. **Review hold** should open the
   matching approval. Stop there.
4. If the plane is ready but the run fails, check the runner's loaded
   graph and its internal plane URL. In a container `localhost` points to
   that container. The runner needs the reachable plane service address.

## Local qualification

Chromium exercised the embedded Admin on a local Linux arm64 plane with
the Python runner and disposable storage. Desktop echo and narrow-screen
hold checks passed. Omitting the runner's internal HTTP address in the
test fixture produced a run error even though readiness passed. Restoring
the address let the demo reach the hold. No approval or external refund
was issued.

Browser fixtures also covered a missing tenant selection, unavailable
readiness, denied posture reads, recovery on refresh, navigation during
delayed thread creation and a turn with only a graph-provided ID. See
[the focused tests](../../admin-ui/src/lib/firstRun.test.ts) for the
record-matching, stale sample, replay, pagination and decision cases.
These checks do not establish live provider access, multi-replica agreement
or interoperability with every runner.

## Small-screen regression check

After sending a message, a long, unbroken protocol event widened the implicit
grid column. At a 375 px viewport the document still measured 375 px,
but the inner `main` scrolled across 1,869 px and moved **Send** out of
view. Use an explicit single column below the desktop breakpoint, allow
both panels to shrink and wrap long chat tokens. Keep the original protocol
lines horizontally scrollable inside their own panel.

To reproduce, send a message, wait for the protocol log, then resize the
same session through 320, 375, 768, 1023, 1024 and 1440 px and back to 375.
Verify `main.scrollWidth === main.clientWidth`, the right edge of the form
button stays inside the viewport and long protocol lines can still scroll
inside the log. Checking the outer document alone missed the bug.

Chromium passed that sequence with the held demo and with both browser
starter ZIPs. For the starter checks, the Compose fixture mounted the new
Linux arm64 plane and changed the host port. It kept the starter graphs,
checks and pinned v0.11.1 runners. Both included checks returned the expected
echo. Each Admin turn also opened its run detail with the tenant and
instance guards. Policy read **Disabled** for those echo starters. The
separate policy-enabled Python demo produced the hold.

The next operator improvement is a chronological view connecting the
decision, effective policy revision, dispatch and reconciliation. Preserve
these identity and uncertainty rules when expanding beyond one finding.
