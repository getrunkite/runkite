// A fixed example. Only the review changes, because pending_agent has already ended.
(function () {
  "use strict";

  const demo = document.getElementById("refund-demo");
  const decision = document.getElementById("refund-decision");
  const result = document.getElementById("refund-result");
  const choices = document.getElementById("refund-choices");
  const approve = document.getElementById("refund-approve");
  const deny = document.getElementById("refund-deny");
  const replay = document.getElementById("refund-replay");
  if (!demo || !decision || !result || !choices || !approve || !deny || !replay) return;

  const states = {
    pending: ["On hold", "Would you approve this refund?"],
    approved: ["Approved", "Approval recorded. The run already ended, so the refund stays unsent. A new run needs its own review."],
    denied: ["Denied", "Request denied. The refund stays blocked. No call reached the bank."],
  };

  function render(state) {
    const pending = state === "pending";
    demo.dataset.review = state;
    decision.textContent = states[state][0];
    result.textContent = states[state][1];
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
