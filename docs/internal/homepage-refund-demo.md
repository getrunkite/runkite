# Why can an approved refund stay unsent?

December 19, 2026

A visitor can now try a decision before installing Runkite. The first
[homepage example](../../site/index.html#refund-demo) asks whether a $500
refund went through. A successful agent run, a human decision and a tool
call are three separate facts. Only the decision changes in this example.

## How the example works

The [Compose policy](../../examples/all_agents/langgraph.json) applies
`refund-over-99` to `pending_agent` calling `bank.refund` in the default
tenant. The amount test is inclusive. Even $100 requires review. The plane
holds the $500 call before it reaches the fake bank.

The [sample graph](../../examples/pending_agent/graph.py) reports the hold
and follows its edge to `END`. That is why **Run succeeded** and
**Refund not sent** both stay visible.

| Choice | Meaning in the sample | What the page does |
| --- | --- | --- |
| Approve | The reviewer grants permission for this request. The graph has ended and cannot retry. | Shows Approved and explains why the refund stays unsent. |
| Deny | The reviewer rejects the request. The bank never receives the call. | Shows Denied and leaves the refund blocked. |
| Replay | Starts the illustration again. | Restores the hold without retrying a call or undoing any real decision. |

An integration that needs to continue must retry the matching call within
the same active run and generation. A new run cannot consume this approval.
A graph interrupt has a different resume path. See the
[quickstart](../quickstart.md) for that distinction.

## Why put this on the homepage?

The setup builder produces a working echo project. Echo answers whether the
runner responds. The refund answers a different question visitors often have
before installing anything. What did the successful run actually do?
The [recorded Admin walkthrough](../../site/index.html#demo) remains available
below the example. See the [earlier presentation decisions](product-presentation.md).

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

- Run `make test-site`. The [regression tests](../../tests/site_refund_demo_test.cjs)
  compare the displayed rule with the sample policy, exercise both choices
  and check that an incomplete page keeps the controls hidden. If the graph
  gains a continuation, revisit the outcome copy as well as the tests.
- Open `/#refund-demo` and `/runkite/#refund-demo` on their respective hosts.
  Try each choice by keyboard and touch. The status text must explain the
  result without relying on color. Focus moves to Replay after a decision
  and to Approve on replay. Check the narrow layout and enlarged text.
- Disable JavaScript or block the controller. The hold, the outcome and
  the relative link to local setup must remain readable. Follow that link
  and return to the example without changing hosts.
- Check the recorded walkthrough, setup downloads and release archives
  separately. A successful browser simulation gives no evidence of a live
  connector call, a successful deployment or a working package installation.
