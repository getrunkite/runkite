const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const test = require("node:test");
const vm = require("node:vm");

const source = fs.readFileSync(path.join(__dirname, "../site/landing.js"), "utf8");

function element(attributes = {}) {
  const events = new Map();
  return {
    hidden: false, disabled: false, events, attributes: { ...attributes },
    getAttribute(name) { return this.attributes[name] ?? null; },
    setAttribute(name, value) { this.attributes[name] = String(value); },
    addEventListener(name, listener) { events.set(name, listener); },
  };
}

function walkthrough(options = {}) {
  const toggle = element();
  toggle.hidden = true;
  const image = element({ src: "./assets/ui-runs.png", alt: "Original sample-data still" });
  image.src = image.getAttribute("src");
  image.alt = image.getAttribute("alt");
  const reduced = { ...element(), matches: Boolean(options.reduced) };
  const window = options.noMedia ? {} : { matchMedia: () => reduced };
  const document = { getElementById: id => options.missing ? null : id === "walkthrough-toggle" ? toggle : image };
  vm.runInNewContext(source, { window, document });
  return {
    toggle, image, reduced,
    click() { toggle.events.get("click")(); },
    error() { image.events.get("error")(); },
    preference(value) { reduced.matches = value; reduced.events.get("change")(); },
  };
}

function movie(fetch) {
  const source = fs.readFileSync(path.join(__dirname, "../site/tour.js"), "utf8");
  const button = element({ "aria-controls": "film" });
  button.hidden = true;
  button.removeAttribute = key => { delete button.attributes[key]; };
  const video = element();
  video.src = "https://example.org/runkite/assets/film.mp4";
  video.controls = true;
  video.paused = true;
  let focused;
  button.focus = () => { focused = button; };
  video.focus = () => { focused = video; };
  video.canPlayType = () => "probably";
  video.play = async () => { video.paused = false; };
  const document = {
    querySelectorAll: () => [button],
    getElementById: id => id === "film" ? video : null,
  };
  const URL = { createObjectURL: file => "blob:" + file.type };
  vm.runInNewContext(source, { document, fetch, URL });
  return { button, video, click: button.events.get("click"), focused: () => focused };
}

test("load the selected film once and reuse the local source for a gesture retry", async () => {
  const requests = [];
  const { button, video, click, focused } = movie(async (url, options) => {
    requests.push([url, options.mode]);
    return { ok: true, blob: async () => ({ type: "video/mp4" }) };
  });
  assert.deepEqual(requests, []);
  const original = video.src;
  assert.ok(!video.controls && !button.hidden);
  const play = video.play;
  video.play = async () => { throw new Error("blocked"); };
  const first = click();
  assert.equal(button.getAttribute("aria-busy"), "true");
  await Promise.all([first, click()]);
  assert.ok(!button.hidden && !video.controls && !button.disabled);
  assert.equal(focused(), button);
  video.play = play;
  await click();
  assert.deepEqual(requests, [[original, "same-origin"]]);
  assert.equal(video.src, "blob:video/mp4");
  assert.equal(focused(), video);
  assert.ok(button.hidden && video.controls && !video.paused);
});

test("keep the native source and controls when a local copy is unavailable", async () => {
  const plain = movie(undefined);
  assert.ok(plain.video.controls && plain.button.hidden);
  for (const fetch of [
    async () => { throw new Error("offline"); },
    async () => ({ ok: false }),
    async () => ({ ok: true, blob: async () => ({ type: "text/html" }) }),
  ]) {
    const { button, video, click } = movie(fetch);
    const original = video.src;
    await click();
    assert.equal(video.src, original);
    assert.ok(button.hidden && video.controls && !video.paused);
  }
});

test("walkthrough starts playing with a visible Pause control", () => {
  const page = walkthrough();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
  assert.equal(page.toggle.hidden, false);
  assert.equal(page.toggle.getAttribute("aria-pressed"), "true");
  assert.match(page.toggle.textContent, /^Pause walkthrough/);
  assert.match(page.image.alt, /sample data/);
});

test("Pause restores the original image and Play restarts the walkthrough", () => {
  const page = walkthrough();
  page.click();
  assert.equal(page.image.src, "./assets/ui-runs.png");
  assert.equal(page.image.alt, "Original sample-data still");
  assert.equal(page.toggle.getAttribute("aria-pressed"), "false");
  page.click();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
  assert.equal(page.toggle.getAttribute("aria-pressed"), "true");
});

test("reduced motion starts static and still allows an explicit Play", () => {
  const page = walkthrough({ reduced: true });
  assert.equal(page.image.src, "./assets/ui-runs.png");
  assert.equal(page.toggle.getAttribute("aria-pressed"), "false");
  page.click();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
});

test("enabling reduced motion pauses and disabling it preserves that pause", () => {
  const page = walkthrough();
  page.preference(true);
  assert.equal(page.image.src, "./assets/ui-runs.png");
  page.preference(false);
  assert.equal(page.toggle.getAttribute("aria-pressed"), "false");
  page.click();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
});

test("a failed animation restores the still and exposes an unavailable control", () => {
  const page = walkthrough();
  page.error();
  assert.equal(page.image.src, "./assets/ui-runs.png");
  assert.equal(page.image.alt, "Original sample-data still");
  assert.equal(page.toggle.getAttribute("aria-pressed"), "false");
  assert.equal(page.toggle.textContent, "Walkthrough unavailable");
  assert.equal(page.toggle.disabled, true);
  page.error();
  assert.equal(page.toggle.textContent, "Walkthrough unavailable");
  page.preference(true);
  page.preference(false);
  assert.equal(page.toggle.textContent, "Walkthrough unavailable");
  assert.equal(page.toggle.disabled, true);
});

test("an error from a paused image does not disable explicit playback", () => {
  const page = walkthrough({ reduced: true });
  page.error();
  assert.equal(page.toggle.disabled, false);
  page.click();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
});

test("recorded playback and its still stay local at the Pages project prefix", () => {
  for (const root of ["https://getrunkite.com/", "https://getrunkite.github.io/runkite/"]) {
    const page = walkthrough();
    for (const source of [page.image.src, (page.click(), page.image.src)]) {
      const target = new URL(source, root);
      assert.equal(target.origin, new URL(root).origin);
      assert.ok(target.pathname.startsWith(new URL(root).pathname));
      const relative = target.pathname.slice(new URL(root).pathname.length);
      assert.ok(fs.statSync(path.join(__dirname, "../site", relative)).isFile());
    }
  }
});

test("missing markup and missing media-query support retain readable stills", () => {
  assert.doesNotThrow(() => walkthrough({ missing: true }));
  const page = walkthrough({ noMedia: true });
  assert.equal(page.image.src, "./assets/ui-runs.png");
  assert.equal(page.toggle.getAttribute("aria-pressed"), "false");
  page.click();
  assert.equal(page.image.src, "./assets/admin-walkthrough.gif");
});
