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
  assert.match(section, /Run succeeded/);
  assert.match(section, /Refund not sent/);
  assert.match(section, /cannot restart this finished run/);
  assert.match(section, /href="\.\/support\/try\.html#local-compose"/);
  assert.match(section, /id="refund-result" role="status" aria-atomic="true"/);
  for (const id of ["approve", "deny", "replay"]) {
    assert.match(section, new RegExp('<button type="button" id="refund-' + id + '"'));
  }
  assert.equal(openDemo("decision").choices.hidden, true);
  assert.equal(openDemo("replay").replay.hidden, true);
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
  assert.equal(d.choices.hidden, false);
  assert.equal(d.replay.hidden, true);
  assert.equal(d.focus(), undefined);
  d.approve.click();
  assert.equal(d.decision.textContent, "Approved");
  assert.equal(d.choices.hidden, true);
  assert.equal(d.replay.hidden, false);
  assert.equal(d.focus(), "replay");
  assert.match(d.result.textContent, /refund stays unsent/);
  d.deny.click();
  assert.equal(d.decision.textContent, "Approved");
  d.replay.click();
  assert.equal(d.focus(), "approve");
  assert.equal(d.demo.dataset.review, "pending");
  assert.equal(d.choices.hidden, false);
  assert.equal(d.replay.hidden, true);
  d.deny.click();
  assert.equal(d.decision.textContent, "Denied");
  assert.match(d.result.textContent, /stays blocked/);
  assert.equal(d.focus(), "replay");
  assert.equal(openDemo().decision.textContent, "On hold");
  d.replay.click();
  assert.equal(d.decision.textContent, "On hold");
  assert.match(d.result.textContent, /Would you approve/);
});
