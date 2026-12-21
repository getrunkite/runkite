const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const site = path.join(__dirname, "../site");
const html = fs.readFileSync(path.join(site, "index.html"), "utf8");
const script = fs.readFileSync(path.join(site, "refund-demo.js"), "utf8");
const section = html.match(/<section id="refund-demo"[\s\S]*?<\/section>/)[0];

function openDemo(missing) {
  const elements = {};
  let focus;
  for (const [, name, attrs] of section.matchAll(/id="refund-([a-z]+)"([^>]*)>/g)) {
    elements[name] = {
      hidden: /\bhidden\b/.test(attrs),
      dataset: {},
      addEventListener(event, handler) {
        assert.equal(event, "click");
        this.click = handler;
      },
      focus() { focus = name; },
    };
  }
  const document = {
    getElementById(id) {
      const name = id.replace(/^refund-/, "");
      return name === missing ? null : elements[name];
    },
  };
  const forbidden = () => assert.fail("A simulated review must stay in the page");
  const storage = { setItem: forbidden, getItem: forbidden };
  vm.runInNewContext(script, {
    document, fetch: forbidden, XMLHttpRequest: forbidden, WebSocket: forbidden,
    localStorage: storage, sessionStorage: storage, navigator: { sendBeacon: forbidden },
  });
  return { ...elements, focus: () => focus };
}

test("the static refund example explains the hold and links to Compose on either host", () => {
  assert.match(html, /<script src="\.\/refund-demo\.js" defer><\/script>/);
  assert.match(section, /Browser simulation/);
  assert.match(section, /\$500 refund/);
  assert.match(section, /\$100 or more/);
  assert.match(section, /Agent finished/);
  assert.doesNotMatch(section, /Run succeeded/);
  assert.match(section, /Refund not sent/);
  assert.match(section, /cannot restart this finished run/);
  assert.match(section, /href="\.\/support\/try\.html#local-compose"/);
  assert.match(section, /id="refund-result" role="status" aria-atomic="true"/);
  for (const id of ["approve", "deny", "replay"]) {
    assert.match(section, new RegExp('<button type="button" id="refund-' + id + '"'));
  }
  for (const id of ["decision", "reason", "result", "approve", "deny", "replay"]) {
    assert.equal(openDemo(id).choices.hidden, true);
  }
  assert.equal(openDemo("replay").replay.hidden, true);
});

test("the $99 control has a separate request and call, with no payment receipt", () => {
  const [held, comparison] = section.split('<details class="refund-compare">');
  for (const row of [held, comparison]) {
    assert.deepEqual([...row.matchAll(/<dt>([^<]+)<\/dt>/g)].map(m => m[1]),
      ["Decision", "Tool call", "Bank receipt"]);
  }
  assert.match(held, /run 0042/);
  assert.match(held, /Request R-42/);
  assert.match(held, /<strong>0 calls<\/strong>/);
  assert.match(held, /<strong>None<\/strong>/);
  assert.doesNotMatch(held, /C-41|UTC|R-41/);
  assert.match(comparison, /<summary>Compare with a \$99 refund<\/summary>/);
  assert.match(comparison, /run 0041/);
  assert.match(comparison, /Request R-41/);
  assert.match(comparison, /<strong>1 call<\/strong><small>C-41 · 10:03 UTC<\/small>/);
  assert.match(comparison, /None issued/);
  assert.match(comparison, /acknowledged the call without issuing a receipt/);
  assert.match(comparison, /IDs and times are illustrative/);
  assert.doesNotMatch(comparison, /R-42|id="refund-(decision|reason)"/);
});

test("the demo matches the Compose agent and its inclusive approval threshold", () => {
  const { policy } = require("../examples/all_agents/langgraph.json");
  const rule = policy.predicates.find(p =>
    p.tenant_id === "default" && p.agent_id === "pending_agent" &&
    p.connector === "bank" && p.tool === "refund"
  );
  assert.ok(rule, "the sample must cover pending_agent calling bank.refund");
  assert.equal(rule.effect, "pending");
  assert.deepEqual(rule.when, { path: "amount", op: "gte", value: 100 });
  assert.ok(section.includes(rule.agent_id));
  assert.ok(section.includes(rule.connector + "." + rule.tool));
  assert.ok(section.includes("$" + rule.when.value + " or more"));
});

test("a decision is final for this simulation until replay", () => {
  const d = openDemo();
  assert.equal(d.decision.textContent, "On hold");
  assert.equal(d.reason.textContent, "Awaiting review");
  assert.equal(d.choices.hidden, false);
  assert.equal(d.replay.hidden, true);
  assert.equal(d.focus(), undefined);
  d.approve.click();
  assert.equal(d.decision.textContent, "Approved");
  assert.equal(d.choices.hidden, true);
  assert.equal(d.replay.hidden, false);
  assert.equal(d.focus(), "replay");
  assert.equal(d.reason.textContent, "Run ended");
  assert.match(d.result.textContent, /tool never ran/);
  d.deny.click();
  assert.equal(d.decision.textContent, "Approved");
  d.replay.click();
  assert.equal(d.focus(), "approve");
  assert.equal(d.demo.dataset.review, "pending");
  assert.equal(d.choices.hidden, false);
  assert.equal(d.replay.hidden, true);
  d.deny.click();
  assert.equal(d.decision.textContent, "Denied");
  assert.equal(d.reason.textContent, "Blocked by review");
  assert.match(d.result.textContent, /stays blocked/);
  d.approve.click();
  assert.equal(d.decision.textContent, "Denied");
  assert.equal(d.focus(), "replay");
  assert.equal(openDemo().decision.textContent, "On hold");
  d.replay.click();
  assert.equal(d.decision.textContent, "On hold");
  assert.equal(d.reason.textContent, "Awaiting review");
  assert.match(d.result.textContent, /Would you approve/);
});
