// Only R-42 changes. The $99 comparison is an independent, fixed example.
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
