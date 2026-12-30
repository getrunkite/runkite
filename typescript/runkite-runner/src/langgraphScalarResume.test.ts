import assert from "node:assert/strict";
import test from "node:test";
import { Annotation, END, interrupt, MemorySaver, START, StateGraph } from "@langchain/langgraph";
import { LangGraphAdapter, type RunnableGraph } from "./adapter.js";
import { CheckpointerManager } from "./checkpoint.js";
import type { RunAssignment, RunEvent } from "./executeRun.js";

function fixture() {
  const State = Annotation.Root({
    prepared: Annotation<string>(),
    response: Annotation<unknown>(),
    outcome: Annotation<string>(),
    observedRun: Annotation<string>(),
    observedGeneration: Annotation<number>(),
  });
  const saver = new MemorySaver();
  let preparations = 0;
  let effects = 0;
  const build = () =>
    new StateGraph(State)
      .addNode("prepare", () => {
        preparations++;
        return { prepared: "retained" };
      })
      .addNode("question", () => ({ response: interrupt({ question: "continue?" }) }))
      .addNode("accepted", (_state, config) => {
        effects++;
        return {
          outcome: "accepted",
          observedRun: config.configurable?.run_id as string,
          observedGeneration: config.configurable?.generation as number,
        };
      })
      .addNode("declined", (_state, config) => ({
        outcome: "declined",
        observedRun: config.configurable?.run_id as string,
        observedGeneration: config.configurable?.generation as number,
      }))
      .addEdge(START, "prepare")
      .addEdge("prepare", "question")
      .addConditionalEdges("question", (state) => (state.response === true ? "accepted" : "declined"))
      .addEdge("accepted", END)
      .addEdge("declined", END)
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
    run_id: "initial",
    run_incarnation_id: "initial-record",
    generation: 2,
    tenant_id: "default",
    thread_id: "scalar-response",
    graph_id: "scalar-response",
    input: {},
  };
  const config = { configurable: { thread_id: assignment.thread_id } };
  return { build, adapterFor, assignment, config, preparations: () => preparations, effects: () => effects };
}

for (const response of [false, 0, "", null, true, "no", { approved: false }, []]) {
  for (const targeted of [false, true]) {
    test(`saved native interrupt preserves ${JSON.stringify(response)} with ${targeted ? "explicit" : "implicit"} target`, async () => {
      const f = fixture();
      const events: RunEvent[] = [];
      assert.equal(
        await f.adapterFor(f.build()).execute(
          f.assignment,
          async () => {},
          () => false,
        ),
        "interrupted",
      );
      const graph = f.build();
      const before = await graph.getState(f.config);
      const id = before.tasks[0]?.interrupts?.[0]?.id;
      assert.ok(id);
      assert.equal(f.preparations(), 1);
      const resume = { response, ...(targeted ? { interrupt_id: id } : {}) };
      assert.equal(
        await f.adapterFor(graph).execute(
          {
            ...f.assignment,
            run_id: "resumed",
            run_incarnation_id: "resumed-record",
            generation: 7,
            input: undefined,
            resume_command: resume,
          },
          async (event) => void events.push(event),
          () => false,
        ),
        "success",
      );
      const after = await graph.getState(f.config);
      assert.deepEqual(after.values.response, response);
      assert.equal(after.values.prepared, "retained");
      assert.equal(after.values.outcome, response === true ? "accepted" : "declined");
      assert.equal(after.values.observedRun, "resumed");
      assert.equal(after.values.observedGeneration, 7);
      assert.equal(f.preparations(), 1);
      assert.equal(f.effects(), response === true ? 1 : 0);
      assert.deepEqual(after.next, []);
      assert.equal(events.filter((event) => event.method === "input.requested").length, 0);
      assert.deepEqual(events.at(-1)?.data, { status: "success" });
    });
  }
}

for (const [label, command] of [
  ["missing response", {}],
  ["undefined response", { response: undefined }],
  ["stale target", { response: false, interrupt_id: "0".repeat(32) }],
  ["unsupported target", { response: false, interrupt_id: "fallback-id" }],
] as const) {
  test(`invalid resume leaves the saved interrupt unchanged: ${label}`, async () => {
    const f = fixture();
    assert.equal(
      await f.adapterFor(f.build()).execute(
        f.assignment,
        async () => {},
        () => false,
      ),
      "interrupted",
    );
    const graph = f.build();
    const before = await graph.getState(f.config);
    const events: RunEvent[] = [];
    assert.equal(
      await f.adapterFor(graph).execute(
        { ...f.assignment, run_id: "invalid", input: undefined, resume_command: command },
        async (event) => void events.push(event),
        () => false,
      ),
      "error",
    );
    assert.deepEqual((await graph.getState(f.config)).tasks, before.tasks);
    assert.equal(f.preparations(), 1);
    assert.equal(f.effects(), 0);
    assert.match(
      String((events.find((event) => event.method === "error")?.data as { message: string }).message),
      /response|interrupt_id/,
    );
  });
}

for (const mode of ["missing", "failed", "no interrupt", "unsupported ID"] as const) {
  test(`falsy resume requires readable native interrupt state: ${mode}`, async () => {
    const f = fixture();
    const graph = f.build();
    const runnable = graph as unknown as RunnableGraph;
    let streams = 0;
    runnable.stream = async () => {
      streams++;
      throw new Error("must not execute without a target");
    };
    if (mode === "missing") runnable.getState = undefined;
    if (mode === "failed")
      runnable.getState = async () => {
        throw new Error("fixture state unavailable");
      };
    if (mode === "unsupported ID")
      runnable.getState = async () => ({ values: {}, tasks: [{ interrupts: [{ id: "fallback-id" }] }] });
    const events: RunEvent[] = [];
    assert.equal(
      await f.adapterFor(graph).execute(
        { ...f.assignment, resume_command: { response: false } },
        async (event) => void events.push(event),
        () => false,
      ),
      "error",
    );
    assert.equal(streams, 0);
    assert.equal(f.preparations(), 0);
    assert.match(
      String((events.find((event) => event.method === "error")?.data as { message: string }).message),
      /Cannot resume/,
    );
  });
}

function parallelFixture() {
  const State = Annotation.Root({
    responses: Annotation<Record<string, unknown>>({ reducer: (a, b) => ({ ...a, ...b }), default: () => ({}) }),
    identities: Annotation<Record<string, unknown>>({ reducer: (a, b) => ({ ...a, ...b }), default: () => ({}) }),
  });
  const saver = new MemorySaver();
  const build = () =>
    new StateGraph(State)
      .addNode("left", (_state, config) => ({
        responses: { left: interrupt({ side: "left" }) },
        identities: { left: [config.configurable?.run_id, config.configurable?.generation] },
      }))
      .addNode("right", (_state, config) => ({
        responses: { right: interrupt({ side: "right" }) },
        identities: { right: [config.configurable?.run_id, config.configurable?.generation] },
      }))
      .addEdge(START, "left")
      .addEdge(START, "right")
      .addEdge("left", END)
      .addEdge("right", END)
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
    run_id: "parallel",
    run_incarnation_id: "parallel-record",
    generation: 1,
    thread_id: "parallel",
    graph_id: "parallel",
    input: {},
  };
  const config = { configurable: { thread_id: assignment.thread_id } };
  return { build, adapterFor, assignment, config };
}

test("parallel interrupts require a target and explicit targets preserve each scalar value", async () => {
  const f = parallelFixture();
  assert.equal(
    await f.adapterFor(f.build()).execute(
      f.assignment,
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  const graph = f.build();
  const paused = await graph.getState(f.config);
  assert.equal(paused.tasks.length, 2);
  const ids = Object.fromEntries(paused.tasks.map((task) => [task.name, task.interrupts?.[0]?.id]));
  assert.ok(ids.left && ids.right);
  for (const response of [false, true, { approved: true }, { [ids.left]: false, ["0".repeat(32)]: true }]) {
    assert.equal(
      await f.adapterFor(graph).execute(
        { ...f.assignment, run_id: "ambiguous", input: undefined, resume_command: { response } },
        async () => {},
        () => false,
      ),
      "error",
    );
    assert.deepEqual((await graph.getState(f.config)).tasks, paused.tasks);
  }
  assert.equal(
    await f.adapterFor(f.build()).execute(
      {
        ...f.assignment,
        run_id: "right-resume",
        generation: 4,
        input: undefined,
        resume_command: { interrupt_id: ids.right, response: false },
      },
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  const partial = await graph.getState(f.config);
  assert.deepEqual(partial.values.responses, { right: false });
  assert.deepEqual(partial.values.identities, { right: ["right-resume", 4] });
  for (const command of [{ interrupt_id: ids.right, response: true }, { response: { [ids.right]: true } }]) {
    assert.equal(
      await f.adapterFor(f.build()).execute(
        { ...f.assignment, run_id: "stale", input: undefined, resume_command: command },
        async () => {},
        () => false,
      ),
      "error",
    );
    assert.deepEqual((await graph.getState(f.config)).values.responses, { right: false });
  }
  assert.equal(
    await f.adapterFor(f.build()).execute(
      {
        ...f.assignment,
        run_id: "left-resume",
        generation: 5,
        input: undefined,
        resume_command: { response: true },
      },
      async () => {},
      () => false,
    ),
    "success",
  );
  const final = await graph.getState(f.config);
  assert.deepEqual(final.values.responses, { left: true, right: false });
  assert.deepEqual(final.values.identities, { left: ["left-resume", 5], right: ["right-resume", 4] });
});

test("one visible ID in an older snapshot cannot approve two waiting branches", async () => {
  const f = parallelFixture();
  const graph = f.build();
  const adapter = f.adapterFor(graph);
  assert.equal(
    await adapter.execute(
      f.assignment,
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  const read = graph.getState.bind(graph);
  const snapshot = await read(f.config);
  const left = snapshot.tasks.find((task) => task.name === "left");
  assert.ok(left?.interrupts?.[0]?.id);
  // Simulate an older parent exposing just the first child's interrupt.
  const runnable = graph as unknown as RunnableGraph;
  runnable.getState = async () => ({ values: snapshot.values, tasks: [left] });
  assert.equal(
    await adapter.execute(
      { ...f.assignment, run_id: "one-visible", input: undefined, resume_command: { response: true } },
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  assert.deepEqual((await read(f.config)).values.responses, { left: true });
});

test("existing native response maps preserve false and null across parallel interrupts", async () => {
  const f = parallelFixture();
  assert.equal(
    await f.adapterFor(f.build()).execute(
      f.assignment,
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  const graph = f.build();
  const paused = await graph.getState(f.config);
  const ids = Object.fromEntries(paused.tasks.map((task) => [task.name, task.interrupts?.[0]?.id]));
  assert.ok(ids.left && ids.right);
  assert.equal(
    await f.adapterFor(f.build()).execute(
      {
        ...f.assignment,
        run_id: "map-resume",
        input: undefined,
        resume_command: { response: { [ids.left]: false, [ids.right]: null } },
      },
      async () => {},
      () => false,
    ),
    "success",
  );
  assert.deepEqual((await graph.getState(f.config)).values.responses, { left: false, right: null });
});

test("sequential interrupts retain a prior false response when answering the next interrupt", async () => {
  const State = Annotation.Root({ answers: Annotation<unknown[]>() });
  const saver = new MemorySaver();
  const build = () =>
    new StateGraph(State)
      .addNode("questions", () => {
        const first = interrupt("first");
        const second = interrupt("second");
        return { answers: [first, second] };
      })
      .addEdge(START, "questions")
      .addEdge("questions", END)
      .compile({ checkpointer: saver });
  const manager = new CheckpointerManager();
  manager.mode = "memory";
  manager.checkpointer = saver;
  const adapter = new LangGraphAdapter("unused.json");
  adapter.attachCheckpointer(manager);
  adapter.getGraph = () => build() as unknown as RunnableGraph;
  const assignment: RunAssignment = { run_id: "first", thread_id: "sequential", graph_id: "sequential", input: {} };
  assert.equal(
    await adapter.execute(
      assignment,
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  assert.equal(
    await adapter.execute(
      { ...assignment, run_id: "second", input: undefined, resume_command: { response: false } },
      async () => {},
      () => false,
    ),
    "interrupted",
  );
  assert.equal(
    await adapter.execute(
      { ...assignment, run_id: "third", input: undefined, resume_command: { response: "" } },
      async () => {},
      () => false,
    ),
    "success",
  );
  assert.deepEqual((await build().getState({ configurable: { thread_id: assignment.thread_id } })).values.answers, [
    false,
    "",
  ]);
});
