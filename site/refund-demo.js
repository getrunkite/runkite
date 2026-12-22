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
