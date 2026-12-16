import assert from "node:assert/strict";
import { mkdtempSync, mkdirSync, writeFileSync, rmSync } from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";
import test from "node:test";
import { LangGraphAdapter } from "./adapter.js";
import type { RunEvent } from "./executeRun.js";

test("actual TypeScript modules load from a spaced config path and factories retain per-run config", async (context) => {
  const directory = mkdtempSync(path.join(tmpdir(), "runkite graph loading "));
  context.after(() => rmSync(directory, { recursive: true, force: true }));
  const parts = path.join(directory, "agent parts");
  mkdirSync(parts);
  writeFileSync(path.join(directory, "package.json"), JSON.stringify({ type: "module" }));
  writeFileSync(
    path.join(parts, "typed helper.ts"),
    `
export namespace Greeting {
  export enum State { Ready = "ready" }
}
export const message: string = Greeting.State.Ready;
`,
  );
  writeFileSync(path.join(directory, "legacy.cjs"), 'module.exports = { suffix: "commonjs" };');
  const langgraph = pathToFileURL(createRequire(import.meta.url).resolve("@langchain/langgraph")).href;
  writeFileSync(
    path.join(directory, "sample graph ü.ts"),
    `
import { Annotation, StateGraph, START, END } from ${JSON.stringify(langgraph)};
import * as helper from "./agent parts/typed helper.js";
import legacy from "./legacy.cjs";

const State = Annotation.Root({ answer: Annotation<string>() });
function build(tag: string) {
  return new StateGraph(State).addNode("produce", (_state: unknown, config: any) => ({
    answer: helper.message + ":" + legacy.suffix + ":" + tag + ":" + config.configurable.run_id,
  })).addEdge(START, "produce").addEdge("produce", END).compile();
}
export const graph = build("static");
export function factory(config: { configurable: { label: string } }) {
  return build(config.configurable.label);
}
`,
  );
  const configPath = path.join(directory, "langgraph config.json");
  writeFileSync(
    configPath,
    JSON.stringify({
      graphs: {
        static: "./sample graph ü.ts:graph",
        factory: "./sample graph ü.ts:factory",
      },
    }),
  );
  const adapter = new LangGraphAdapter(configPath);
  await adapter.load();
  assert.deepEqual(adapter.allGraphIds().sort(), ["factory", "static"]);
  assert.equal(adapter.isFactory("factory"), true);
  for (const [graphId, label, runId] of [
    ["static", "unused", "static-run"],
    ["factory", "first", "factory-run-1"],
    ["factory", "second", "factory-run-2"],
  ]) {
    const events: RunEvent[] = [];
    assert.equal(
      await adapter.execute(
        {
          graph_id: graphId,
          thread_id: runId,
          run_id: runId,
          input: {},
          config: { configurable: { label } },
        },
        async (event) => void events.push(event),
        () => false,
      ),
      "success",
    );
    const values = events.filter((event) => event.method === "values").at(-1)?.data as { answer: string };
    assert.equal(values.answer, `ready:commonjs:${graphId === "static" ? "static" : label}:${runId}`);
    assert.deepEqual(events.at(-1)?.data, { status: "success" });
  }
});
