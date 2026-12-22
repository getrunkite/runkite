const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const site = path.join(__dirname, "../site");
const html = fs.readFileSync(path.join(site, "index.html"), "utf8");
const script = fs.readFileSync(path.join(site, "refund-demo.js"), "utf8");
const section = html.match(/<section id="refund-demo"[\s\S]*?<\/section>/)[0];
const active = html.match(/<section id="refund-amount"[\s\S]*?<\/section>/)[0];
const timeout = html.match(/<section id="refund-timeout"[\s\S]*?<\/section>/)[0];

test("the control plane and execution diagram introduce the product before the example", () => {
  const hero = html.match(/<section class="hero"[\s\S]*?<\/section>/)[0];
  assert.match(hero, /href="#execution"/);
  assert.match(hero, /href="#refund-demo"/);
  assert.doesNotMatch(hero, /\$500|bank\.refund/);
  assert.match(html.slice(html.indexOf(hero) + hero.length), /^\s*<section [^>]*id="execution"/);
  assert.ok(html.indexOf('id="execution"') < html.indexOf('id="guide-title"'));
  assert.ok(html.indexOf('id="guide-title"') < html.indexOf(section));
  assert.match(section, /Interactive example/);
  assert.match(section, /tabindex="-1"/);
  assert.ok(html.indexOf('id="approval-video"') > html.indexOf(section));
});

test("both films use local media, native controls and a readable transcript", () => {
  const films = [...html.matchAll(/<figure class="film [^>]+>[\s\S]*?<\/figure>/g)];
  assert.equal(films.length, 2);
  for (const [i, name] of ["runkite-tour", "refund-example"].entries()) {
    const film = films[i][0];
    const video = film.match(/<video\b[^>]*>/)[0];
    assert.match(video, /\bcontrols\b/);
    assert.match(video, /\bplaysinline\b/);
    assert.match(video, /preload="none"/);
    assert.doesNotMatch(video, /\bautoplay\b/);
    assert.ok(video.includes('src="./assets/' + name + '.mp4"'));
    assert.ok(video.includes('poster="./assets/' + name + '.jpg"'));
    assert.match(film, /<summary>[^<]*transcript<\/summary>/);
  }
  assert.match(films[1][0], /kind="captions" src="\.\/assets\/refund-example\.vtt"/);
});

function openDemo(missing) {
  const elements = {};
  let focus;
  for (const [, name, attrs, text] of (section + active + timeout).matchAll(/id="(?:refund-)?([a-z-]+)"([^>]*)>([^<]*)/g)) {
    elements[name] = {
      textContent: text,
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

test("the active-run experiment has a static outcome and a local reproduction path", () => {
  assert.ok(html.indexOf(active) > html.indexOf('id="approval-video"'));
  assert.match(active, /Active run 0043/);
  assert.match(active, /same vendor/);
  assert.match(active, /Browser simulation/);
  assert.match(active, /no receipt is issued/);
  assert.match(active, /id="amount-result" role="status" aria-atomic="true"/);
  assert.match(active, /id="amount-next" hidden/);
  assert.match(active, /href="\.\/support\/try\.html#refund-amount-test"/);
  assert.match(active, /\$500<\/th>.*Used once.*1 call/);
  assert.match(active, /\$5,000<\/th>.*Needs review.*0 calls/);
  assert.match(active, /matching \$500 retry reached the fake bank, once/);
  for (const id of ["amount-original", "amount-changed", "amount-calls", "amount-result"]) {
    const d = openDemo(id);
    assert.equal(d["amount-next"].hidden, true);
    assert.equal(d.choices.hidden, false);
  }
});

test("only the exact retry uses the approval, independently of the finished run", () => {
  const d = openDemo();
  const button = d["amount-next"];
  const expectStep = (label, original, changed, calls, explanation) => {
    assert.equal(button.hidden, false);
    assert.equal(button.textContent, label);
    assert.equal(d["amount-original"].textContent, original);
    assert.equal(d["amount-changed"].textContent, changed);
    assert.equal(d["amount-calls"].textContent, calls);
    assert.match(d["amount-result"].textContent, explanation);
    assert.equal(d.decision.textContent, "Denied");
  };
  d.deny.click();
  expectStep("Approve $500", "On hold", "Not requested", "0 calls", /requested \$500/);
  button.click();
  expectStep("Request $5,000", "Approved", "Not requested", "0 calls", /approved \$500/);
  button.click();
  expectStep("Retry $500", "Approved", "Needs review", "0 calls", /separate review/);
  button.click();
  expectStep("Try $500 again", "Used once", "Needs review", "1 call", /acknowledged one call/);
  button.click();
  expectStep("Replay", "Used once", "Needs review", "1 call", /needs a new review/);
  button.click();
  expectStep("Approve $500", "On hold", "Not requested", "0 calls", /requested \$500/);
  assert.equal(openDemo("approve")["amount-next"].hidden, false);
});

test("the lost reply has a readable fallback and a host-relative reproduction path", () => {
  assert.match(section, /href="#refund-timeout"/);
  assert.match(timeout, /Browser simulation/);
  assert.match(timeout, /id="timeout-reference">RF-0044/);
  assert.match(timeout, /id="timeout-result" role="status" aria-atomic="true"/);
  assert.match(timeout, /unconfirmed until a lookup found the receipt/);
  assert.match(timeout, /Two checks, one refund/);
  assert.match(timeout, /href="\.\/support\/try\.html#refund-timeout-test"/);
  for (const id of ["send", "check", "replay"]) {
    assert.ok(timeout.includes('<button type="button" id="timeout-' + id + '" hidden>'));
  }
  for (const id of ["reference", "record", "source", "check", "result", "replay"]) {
    const d = openDemo("timeout-" + id);
    assert.equal(d["timeout-send"].hidden, true);
    assert.equal(d["amount-next"].hidden, false);
    assert.equal(d.choices.hidden, false);
  }
});

test("two read-only checks reveal one receipt while preserving the timeout", () => {
  const d = openDemo();
  const send = d["timeout-send"], check = d["timeout-check"], replay = d["timeout-replay"];
  const view = () => ["agent", "calls", "status", "count", "record"].map(key => d["timeout-" + key].textContent);
  const initial = ["Approved", "0", "Not sent", "0 checks", "No lookup yet"];
  d.approve.click();
  d["amount-next"].click();
  assert.deepEqual(view(), initial);
  assert.equal(check.hidden, true);
  check.click();
  assert.deepEqual(view(), initial);
  send.click();
  assert.equal(send.hidden, true);
  assert.equal(replay.hidden, true);
  assert.equal(check.hidden, false);
  assert.equal(d.focus(), "timeout-check");
  assert.equal(check.textContent, "Check bank record");
  assert.match(d["timeout-result"].textContent, /^Unconfirmed.*twice/);
  replay.click();
  assert.deepEqual(view(), ["Timeout", "1", "Unconfirmed", "0 checks", "No lookup yet"]);
  check.click();
  const receipt = "B-44 · $500 to vendor · RF-0044";
  assert.deepEqual(view(), ["Timeout", "1", "Confirmed", "1 check", receipt]);
  assert.match(d["timeout-result"].textContent, /^Confirmed.*B-44/);
  assert.match(d["timeout-source"].textContent, /10:05 UTC.*fake bank.*10:06 UTC/);
  assert.equal(check.textContent, "Check again");
  assert.equal(replay.hidden, false);
  send.click();
  check.click();
  assert.deepEqual(view(), ["Timeout", "1", "Confirmed", "2 checks", receipt]);
  assert.match(d["timeout-result"].textContent, /2 checks, one refund/);
  replay.click();
  assert.deepEqual(view(), initial);
  assert.equal(d.focus(), "timeout-send");
  assert.equal(check.hidden, true);
  assert.equal(replay.hidden, true);
  assert.equal(d.decision.textContent, "Approved");
  assert.equal(d["amount-next"].textContent, "Request $5,000");
});
