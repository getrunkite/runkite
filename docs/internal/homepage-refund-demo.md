# Why can an approved refund stay unsent?

First published December 19, 2026. Updated December 22, 2026.

The [homepage example](../../site/index.html#refund-demo) asks whether a
$500 refund went through. [Feedback on the experiment](https://discuss.huggingface.co/t/a-langgraph-run-succeeded-a-human-approved-the-refund-and-the-tool-never-ran/194315/2)
pointed out that a count of zero cannot distinguish a denial from an
approval that came too late. We replaced the general success label with
**Agent finished** and put three facts next to each other. What did the
reviewer decide? Did the tool run? Did the bank issue a receipt?

## How the example works

The [Compose policy](../../examples/all_agents/langgraph.json) applies
`refund-over-99` to `pending_agent` calling `bank.refund` in the default
tenant. The amount test is inclusive. Even $100 requires review. The plane
holds the $500 call before it reaches the fake bank.

The [sample graph](../../examples/pending_agent/graph.py) reports the hold
and follows its edge to `END`. The graph completed its job of reporting
the hold. It has no continuation to make a second call after review.

| Sample request | Decision | Calls at the fake bank | Bank evidence |
| --- | --- | --- | --- |
| $500, R-42 | Approved after the agent finished | 0 | No receipt |
| $500, R-42 | Denied by the reviewer | 0 | No receipt |
| $99, R-41 | Below the review threshold | 1 | Acknowledgment only |

The first two rows are alternative outcomes for the same illustration.
Replay clears the choice. It cannot reverse a real decision. The $99
comparison belongs to a separate run. Its job is to show what an observed
call looks like. Only that row shows a call ID and time. The identifiers
and time are illustrative, independent of the real run IDs and JSON-RPC
message IDs. They never come from a visitor's service.

The [fake bank](../../examples/pending_agent/mcp_server.py) returns text
and issues no durable payment receipt. We know the $500 refund stayed
unsent from the behavior of this graph and the observed call count. In a
live system, a missing receipt alone leaves the outcome unconfirmed.
Reconcile the matching request with the provider before retrying.

An integration that needs to continue must retry the matching call within
the same active run and generation. A new run cannot consume this approval.
A graph interrupt has a different resume path. See the
[quickstart](../quickstart.md) for that distinction.

## Can the agent change the amount after approval?

[Yaqin's question](https://x.com/yaqinhei/status/2135179183987060848)
suggested checking the receiving service before approval and verifying
which request actually reaches it afterward. A finished run cannot isolate
the effect of changing an argument. Every retry there would start with a
different run identity.

The [second simulation](../../site/index.html#refund-amount) keeps run
0043 active. The recipient stays `vendor`. Both $500 and $5,000 cross the
same $100 threshold. This removes the threshold as an explanation for
why only one request reached the fake bank.

| Step in the same active run | What the store records | Cumulative fake bank calls |
| --- | --- | --- |
| Request $500 | First request pending | 0 |
| Approve $500 | First request approved | 0 |
| Request $5,000 | New request pending, first still approved | 0 |
| Retry the original $500 | First approval consumed, $5,000 still pending | 1 for $500 |
| Try $500 again | Third request pending, both prior records unchanged | 1 for $500 |

The unchanged retry is the positive control. Without it, zero calls could
also mean that every request was blocked. The last attempt tests whether
one approval can authorize two calls. A changed request gets its own
policy decision. A different policy could allow or deny it outright.

### Reproduce the active run

The v0.12.2 checkout includes both refund tests. With Go installed,
run the following command from the repository root to exercise the
[integration test](../../internal/api/refund_approval_integration_test.go).

```sh
go test ./internal/api -run '^TestRefundApprovalAmountBinding$' -count=1 -v
```

The test uses an in-memory SQLite store, one live run generation,
the managed MCP handler and a loopback HTTP server. It approves through
the Admin HTTP handler and checks each stored request's ID, status,
amount and recipient. A hold and a tool response can both return HTTP 200,
so the test reads the JSON-RPC result and counts incoming `tools/call`
requests at the bank. It also checks the tool name, amount and recipient
at that boundary.

On December 22 the local test passed with the race detector in both modes.
We ran it with connector action evidence off and then on. This checks a
sequential retry under a fixed policy and target. The fake server's
acknowledgment cannot establish settlement or guarantee that a real
provider processes a payment exactly once. The browser only illustrates
these results. Replay clears the local illustration.

## Did the bank issue the refund?

[Val Morgan suggested reversing the original experiment](https://discuss.huggingface.co/t/a-langgraph-run-succeeded-a-human-approved-the-refund-and-the-tool-never-ran/194315/4).
Run 0042 ends with a decision and zero calls. In
[run 0044](../../site/index.html#refund-timeout) the fake bank records
$500 for the vendor, then loses the reply. The agent sees a timeout.
Calling that refund failed would invite a second payment.

The application assigns `RF-0044` when it requests review. The same value
travels in the reviewed arguments as the fake bank's idempotency key.
The approval ID identifies a decision, and the connector action ID
identifies an attempt. The bank knows the application's reference.
Keeping those IDs separate lets the operator find the right receipt
without guessing from the amount or creating a second action.

| Operator step | Agent sees | Refund status | Refund calls | Ledger reads |
| --- | --- | --- | ---: | ---: |
| Open the approved request | Approved | Not sent | 0 | 0 |
| Send $500 | Timeout | Unconfirmed | 1 | 0 |
| Check bank record | Timeout | Confirmed | 1 | 1 |
| Check again | Timeout | Confirmed | 1 | 2 |

The receipt shows that the fake bank posted the refund at 10:05 UTC.
The first lookup confirms it at 10:06 UTC in the illustration. Both times
are fixed sample data. The original timeout remains visible because it
describes what the agent observed. A separate ledger read supplies the
evidence for the refund status. Replay resets only the browser example.

### Reproduce the dropped response

Run the [integration test](../../internal/api/refund_dropped_response_test.go)
from a checkout containing the test, added after v0.12.0.

```sh
go test ./internal/api -run '^TestRefundDroppedResponseReconciliation$' -count=1 -v
```

The test uses the same managed connector policy as the amount experiment
with SQLite and action evidence enabled. Approval alone sends zero calls.
On the matching call the loopback bank stores receipt `B-44` and closes
the connection before sending response headers. This makes the lost reply
deterministic without waiting for a timer. The proxy returns HTTP 502, the
approval is consumed and the connector records `outcome_unknown`.

Two application-side GETs for `/refunds/RF-0044` must return the same
reference, recipient, amount, receipt and posting time. Counting incoming
refund calls separately from committed ledger entries catches an automatic
retry even if the provider would deduplicate it. The test also compares
the stored connector action before and after both lookups.

The lookup belongs to this fake provider. Runkite does not automatically
reconcile payments. If the provider cannot supply a matching record, keep
the outcome unconfirmed and investigate before retrying. A real integration
must follow its provider's idempotency rules, including any retention window.
See [unknown outcomes](../../site/support/connector-actions.html#unknown).

On December 22, 2026, the local test passed three consecutive runs with
the Go race detector. Each run observed one refund call, one ledger entry
and two reads of receipt `B-44`. Chromium and WebKit reproduced the same
sequence on local copies served at `/` and `/runkite/`. We also checked
keyboard and touch controls, large text and the static fallback.

## Why put this on the homepage?

The setup builder produces a working echo project. Echo answers whether the
runner responds. The refund answers a different question visitors often have
before installing anything. What did the successful run actually do?
The [product tour](../../site/index.html#product-video) and the
[managed path](../../site/index.html#execution) now introduce Runkite first.
The interactive example sits beside the [original short film](../../site/index.html#approval-video)
on wide screens. On phones, the decision comes first so existing
`#refund-demo` links land on the controls. The film shows the earlier
layout and a separate local test. The newer UI separates the tool call
and receipt so that a successful agent run cannot be read as proof of payment.
The [recorded Admin walkthrough](../../site/index.html#demo) remains available
below the example. See the [presentation decisions](product-presentation.md).

The page uses fixed sample data. Running a shared backend would introduce
real credentials, tenant isolation and cleanup work just to illustrate a
decision. The [controller](../../site/refund-demo.js) updates text and focus
in the current document. It sends no decision to a server, saves nothing
and creates no audit trail. It cannot evaluate a visitor's policy or tell
us how many people tried the example.

For actual records, follow the [Compose guide](../../site/support/try.html#local-compose).
In Admin, send `Refund $500 to the vendor` to `pending_agent`. Check the
tenant, run and amount in Pending, then compare the decision with the audit
record. The bank in that setup is a test service.

## Verification and maintenance

- On December 22 we reran the v0.12.0 Compose example locally, counting
  incoming `tools/call` requests at the fake bank. Separate $500 runs ended
  before approval and denial. A $100 run also required review. Only the
  $99 control reached the bank, exactly once. The test used a disposable
  internal network and no real payment service.
- Run `make test-site`. The [regression tests](../../tests/site_refund_demo_test.cjs)
  compare the displayed rule with the sample policy, exercise both choices
  and check that an incomplete page keeps the controls hidden. If the graph
  gains a continuation, revisit the outcome copy as well as the tests.
- Open `/#refund-demo` and `/runkite/#refund-demo` on their respective hosts.
  Try each choice by keyboard and touch. The status text must explain the
  result without relying on color. Focus moves to Replay after a decision
  and to Approve on replay. Expand the $99 comparison and leave it open
  through both decisions. Its call and acknowledgment must stay unchanged.
  Check that the three columns stack on narrow screens and at large text sizes.
- On both site paths, open `#refund-amount`. Walk through the table above.
  Check that replaying the active run leaves the finished run's decision
  untouched. With the script unavailable, the table should show the final
  counts and the local test link should still work.
- On both paths, open `#refund-timeout` and try the steps above. The
  live region should announce the uncertainty and then the receipt.
  Replay must leave the other runs alone. With scripts off, check that
  the receipt and reproduction instructions are still available.
- Disable JavaScript or block the controller. The hold, the outcome and
  the relative link to local setup must remain readable. A native HTML
  disclosure keeps the $99 comparison available. Follow the setup link
  and return to the example without changing hosts.
- Check the recorded walkthrough, setup downloads and release archives
  separately. A successful browser simulation gives no evidence of a live
  connector call, a successful deployment or a working package installation.
