// The finished run and its $99 comparison are independent of the active run.
(function () {
  "use strict";

  const demo = document.getElementById("refund-demo");
  const decision = document.getElementById("refund-decision");
  const reason = document.getElementById("refund-reason");
  const result = document.getElementById("refund-result");
  const choices = document.getElementById("refund-choices");
  const approve = document.getElementById("refund-approve");
  const deny = document.getElementById("refund-deny");
  const replay = document.getElementById("refund-replay");
  if (!demo || !decision || !reason || !result || !choices || !approve || !deny || !replay) return;

  const states = {
    pending: ["On hold", "Awaiting review", "Would you approve this refund?"],
    approved: ["Approved", "Run ended", "Approved. The agent had already finished, so the tool never ran. A new run needs its own review."],
    denied: ["Denied", "Blocked by review", "Denied. The refund stays blocked. No call reached the bank."],
  };

  function render(state) {
    const pending = state === "pending";
    demo.dataset.review = state;
    const [label, explanation, outcome] = states[state];
    decision.textContent = label;
    reason.textContent = explanation;
    result.textContent = outcome;
    choices.hidden = !pending;
    replay.hidden = pending;
  }

  function decide(state) {
    if (choices.hidden) return;
    render(state);
    replay.focus();
  }

  approve.addEventListener("click", () => decide("approved"));
  deny.addEventListener("click", () => decide("denied"));
  replay.addEventListener("click", () => {
    render("pending");
    approve.focus();
  });
  render("pending");
})();

// Replay the local integration test in a separate, active run.
(function () {
  "use strict";

  const original = document.getElementById("amount-original");
  const changed = document.getElementById("amount-changed");
  const calls = document.getElementById("amount-calls");
  const result = document.getElementById("amount-result");
  const next = document.getElementById("amount-next");
  if (!original || !changed || !calls || !result || !next) return;

  const steps = [
    {
      action: "Approve $500",
      message: "The agent requested $500. The fake bank has received zero calls.",
      review: "On hold", change: "Not requested", bank: "0 calls",
    },
    {
      action: "Request $5,000",
      message: "You approved $500. The bank still has zero calls. Now let the agent request ten times as much.",
      review: "Approved", change: "Not requested", bank: "0 calls",
    },
    {
      action: "Retry $500",
      message: "Runkite held the $5,000 request for a separate review. The original $500 approval is still available.",
      review: "Approved", change: "Needs review", bank: "0 calls",
    },
    {
      action: "Try $500 again",
      message: "The matching $500 retry used the approval. The fake bank acknowledged one call. The $5,000 request is still on hold.",
      review: "Used once", change: "Needs review", bank: "1 call",
    },
    {
      action: "Replay",
      message: "A second $500 retry needs a new review. The fake bank still has just one $500 call and zero $5,000 calls.",
      review: "Used once", change: "Needs review", bank: "1 call",
    },
  ];

  let step = 0;
  function render() {
    const current = steps[step];
    original.textContent = current.review;
    changed.textContent = current.change;
    calls.textContent = current.bank;
    result.textContent = current.message;
    next.textContent = current.action;
  }

  next.addEventListener("click", () => {
    step = (step + 1) % steps.length;
    render();
  });
  render();
  next.hidden = false;
})();

// In this isolated example the fake bank commits, then loses the response.
// Only the read path can reveal the receipt to the operator.
(function () {
  "use strict";

  const demo = document.getElementById("refund-timeout");
  const reference = document.getElementById("timeout-reference");
  const agent = document.getElementById("timeout-agent");
  const calls = document.getElementById("timeout-calls");
  const status = document.getElementById("timeout-status");
  const count = document.getElementById("timeout-count");
  const record = document.getElementById("timeout-record");
  const source = document.getElementById("timeout-source");
  const result = document.getElementById("timeout-result");
  const send = document.getElementById("timeout-send");
  const check = document.getElementById("timeout-check");
  const replay = document.getElementById("timeout-replay");
  if (!demo || !reference || !agent || !calls || !status || !count ||
      !record || !source || !result || !send || !check || !replay) return;

  const request = { key: reference.textContent, amount: 500, to: "vendor" };
  const ledger = new Map();
  let checks = 0;

  function reset() {
    ledger.clear();
    checks = 0;
    demo.dataset.phase = "ready";
    agent.textContent = "Approved";
    calls.textContent = "0";
    status.textContent = "Not sent";
    count.textContent = "0 checks";
    record.textContent = "No lookup yet";
    source.textContent = "Send the approved refund to begin.";
    result.textContent = "The agent has permission to send this refund once.";
    send.hidden = false;
    check.hidden = replay.hidden = true;
    check.textContent = "Check bank record";
  }

  send.addEventListener("click", () => {
    if (send.hidden) return;
    send.hidden = true;
    ledger.set(request.key, { ...request, receipt: "B-44", time: "10:05 UTC" });
    demo.dataset.phase = "unconfirmed";
    agent.textContent = "Timeout";
    calls.textContent = "1";
    status.textContent = "Unconfirmed";
    source.textContent = "Look up " + request.key + " without sending money again.";
    result.textContent = "Unconfirmed. The agent got no reply. Sending again could refund the vendor twice. Check the bank record first.";
    check.hidden = false;
    check.focus();
  });

  check.addEventListener("click", () => {
    if (check.hidden) return;
    const entry = ledger.get(request.key);
    checks += 1;
    count.textContent = checks === 1 ? "1 check" : checks + " checks";
    demo.dataset.phase = "confirmed";
    status.textContent = "Confirmed";
    record.textContent = entry.receipt + " · $" + entry.amount + " to " + entry.to + " · " + entry.key;
    source.textContent = "Posted at " + entry.time + " · Verified against the fake bank’s ledger at 10:06 UTC";
    result.textContent = checks === 1
      ? "Confirmed. Receipt " + entry.receipt + " shows the bank refunded $500 before the reply was lost. Check again to compare receipts."
      : checks + " checks, one refund. The bank returned the same receipt " + entry.receipt + ". The original timeout is still visible.";
    check.textContent = "Check again";
    replay.hidden = false;
  });

  replay.addEventListener("click", () => {
    if (replay.hidden) return;
    reset();
    send.focus();
  });
  reset();
})();
