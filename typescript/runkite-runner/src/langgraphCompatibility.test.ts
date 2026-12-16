import assert from "node:assert/strict";
import test from "node:test";
import type { RunnableConfig } from "@langchain/core/runnables";
import { Annotation, END, interrupt, MemorySaver, START, StateGraph } from "@langchain/langgraph";
import { LangGraphAdapter, type RunnableGraph } from "./adapter.js";
import { CheckpointerManager } from "./checkpoint.js";
import type { RunAssignment, RunEvent } from "./executeRun.js";
import { checkpointThreadId } from "./tenantCtx.js";

for (const approved of [true, false]) {
  test(
    `real graph resumes a saved ${approved ? "approved" : "denied"} decision with fresh attempt identity`,
    { timeout: 10000 },
    async () => {
      const State = Annotation.Root({
        prepared: Annotation<string>(),
        approved: Annotation<boolean>(),
        answer: Annotation<string>(),
        observedRun: Annotation<string>(),
        observedGeneration: Annotation<number>(),
      });
      const saver = new MemorySaver();
      let preparations = 0;
      let completions = 0;
      const build = () =>
        new StateGraph(State)
          .addNode("prepare", () => {
            preparations++;
            return { prepared: "synthetic retained state" };
          })
          .addNode("approval", () => ({
            approved: (interrupt({ question: "continue?" }) as { approved: boolean }).approved,
          }))
          .addNode("complete", (_state, config: RunnableConfig) => {
            completions++;
            return {
              answer: "completed",
              observedRun: config.configurable?.run_id as string,
              observedGeneration: config.configurable?.generation as number,
            };
          })
          .addNode("denied", (_state, config: RunnableConfig) => ({
            answer: "denied",
            observedRun: config.configurable?.run_id as string,
            observedGeneration: config.configurable?.generation as number,
          }))
          .addEdge(START, "prepare")
          .addEdge("prepare", "approval")
          .addConditionalEdges("approval", (state) => (state.approved ? "complete" : "denied"))
          .addEdge("complete", END)
          .addEdge("denied", END)
          .compile({ checkpointer: saver });
      const adapterFor = (graph: ReturnType<typeof build>) => {
        const manager = new CheckpointerManager();
        manager.mode = "memory";
        manager.checkpointer = saver;
        const adapter = new LangGraphAdapter("unused.json");
        adapter.attachCheckpointer(manager);
        adapter.getGraph = () => graph as unknown as RunnableGraph;
        return adapter;
      };
      const assignment: RunAssignment = {
        run_id: "initial-attempt",
        run_incarnation_id: "initial-record",
        generation: 3,
        tenant_id: "default",
        thread_id: approved ? "compat-approved" : "compat-denied",
        graph_id: "real-graph",
        input: {},
      };
      const config = { configurable: { thread_id: checkpointThreadId("default", assignment.thread_id) } };
      const firstGraph = build();
      const firstEvents: RunEvent[] = [];
      assert.equal(
        await adapterFor(firstGraph).execute(
          assignment,
          async (event) => void firstEvents.push(event),
          () => false,
        ),
        "interrupted",
      );
      assert.equal(preparations, 1);
      assert.equal(completions, 0);
      const paused = await firstGraph.getState(config);
      assert.equal(paused.values.prepared, "synthetic retained state");
      assert.deepEqual(paused.next, ["approval"]);
      const interruptId = paused.tasks[0]?.interrupts?.[0]?.id;
      assert.equal(typeof interruptId, "string");
      assert.ok(interruptId);
      const request = firstEvents.find((event) => event.method === "input.requested");
      assert.ok(request);
      assert.deepEqual(request.data, { interrupt_id: interruptId, value: { question: "continue?" } });
      assert.deepEqual(firstEvents.at(-1)?.data, { status: "interrupted" });
      const tuple = await saver.getTuple(config);
      assert.ok(tuple?.config.configurable?.checkpoint_id);
      assert.equal(tuple.checkpoint.channel_values.prepared, "synthetic retained state");

      // A fresh graph and adapter share this saver, not a process-persistent backend.
      const resumedGraph = build();
      const resumedEvents: RunEvent[] = [];
      assert.equal(
        await adapterFor(resumedGraph).execute(
          {
            ...assignment,
            run_id: "resumed-attempt",
            run_incarnation_id: "resumed-record",
            generation: 8,
            input: undefined,
            resume_command: { response: { approved } },
          },
          async (event) => void resumedEvents.push(event),
          () => false,
        ),
        "success",
      );
      const finalState = await resumedGraph.getState(config);
      assert.equal(finalState.values.prepared, "synthetic retained state");
      assert.equal(finalState.values.approved, approved);
      assert.equal(finalState.values.answer, approved ? "completed" : "denied");
      assert.equal(preparations, 1);
      assert.equal(completions, approved ? 1 : 0);
      assert.deepEqual(finalState.next, []);
      assert.equal(resumedEvents.filter((event) => event.method === "input.requested").length, 0);
      assert.deepEqual(resumedEvents.at(-1)?.data, { status: "success" });
      assert.equal(finalState.values.observedRun, "resumed-attempt");
      assert.equal(finalState.values.observedGeneration, 8);
    },
  );
}
