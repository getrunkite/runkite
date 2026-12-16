import assert from "node:assert/strict";
import test from "node:test";
import { createPaletteFocusReturn } from "./paletteFocus.ts";

function fixture() {
  const focused: string[] = [];
  const unusable = new Set<string>();
  const state = { active: "dialog" as string | null, search: "search" as string | null, main: "main" as string | null };
  const focus = createPaletteFocusReturn<string>({
    activeElement: () => state.active,
    isTransientFocus: (target) => target === null || target === "body" || target === "dialog",
    isUsable: (target) => !unusable.has(target),
    searchFallback: () => state.search,
    mainFallback: () => state.main,
    focus: (target) => { focused.push(target); state.active = target; },
  });
  return { focus, focused, unusable, state };
}

test("dismissal restores the captured mouse or keyboard opener exactly once", () => {
  for (const opener of ["desktop-search", "mobile-search", "filter-input"]) {
    const f = fixture();
    const opening = f.focus.open(opener, "agents");
    f.focus.restore(opening, "agents");
    f.state.active = "body";
    f.focus.restore(opening, "agents");
    assert.deepEqual(f.focused, [opener]);
  }
});

test("a delayed close cannot consume or restore a newer opening", () => {
  const f = fixture();
  const old = f.focus.open("old-input", "agents");
  const current = f.focus.open("new-input", "agents");
  f.focus.restore(old, "agents");
  assert.deepEqual(f.focused, []);
  f.focus.restore(current, "agents");
  assert.deepEqual(f.focused, ["new-input"]);
});

test("rapid shortcut reopening retains the original field rather than the closing dialog input", () => {
  for (const transient of ["dialog", "body", null]) {
    const f = fixture();
    const old = f.focus.open("filter-input", "agents");
    const current = f.focus.open(transient, "agents");
    f.focus.restore(old, "agents");
    f.focus.restore(current, "agents");
    assert.deepEqual(f.focused, ["filter-input"]);
  }
});

test("navigation consumes the old intent even if its route later returns", () => {
  const f = fixture();
  const opening = f.focus.open("search", "agents");
  f.focus.restore(opening, "threads");
  f.focus.restore(opening, "agents");
  assert.deepEqual(f.focused, []);
});

test("leaving the palette or unmounting cancels restoration without poisoning its next use", () => {
  const f = fixture();
  const old = f.focus.open("old-search", "agents");
  f.focus.cancel();
  f.focus.restore(old, "agents");
  assert.deepEqual(f.focused, []);
  const next = f.focus.open("new-search", "agents");
  f.focus.restore(next, "agents");
  assert.deepEqual(f.focused, ["new-search"]);
});

test("another meaningful focus owner is preserved, including a later close callback", () => {
  const f = fixture();
  const opening = f.focus.open("search", "agents");
  f.state.active = "new-owner";
  f.focus.restore(opening, "agents");
  f.state.active = "body";
  f.focus.restore(opening, "agents");
  assert.deepEqual(f.focused, []);
});

test("the visible Search counterpart replaces an unavailable opener", () => {
  for (const active of ["dialog", "body", null]) {
    const f = fixture();
    f.unusable.add("hidden-or-removed-opener");
    const opening = f.focus.open("hidden-or-removed-opener", "agents");
    f.state.active = active;
    f.focus.restore(opening, "agents");
    assert.deepEqual(f.focused, ["search"]);
  }
});

test("the explicit main anchor is the final fallback, and unavailable targets are never focused", () => {
  const f = fixture();
  f.unusable.add("opener");
  f.unusable.add("search");
  let opening = f.focus.open("opener", "agents");
  f.focus.restore(opening, "agents");
  assert.deepEqual(f.focused, ["main"]);
  f.state.active = "body";
  f.unusable.add("main");
  opening = f.focus.open("opener", "agents");
  f.focus.restore(opening, "agents");
  assert.deepEqual(f.focused, ["main"]);
});

test("missing openers and fallbacks are safe", () => {
  const f = fixture();
  f.state.search = null;
  f.state.main = null;
  const opening = f.focus.open(null, "agents");
  f.focus.restore(opening, "agents");
  assert.deepEqual(f.focused, []);
});
