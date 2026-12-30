import { test } from "node:test";
import assert from "node:assert/strict";
import { Metadata, type ClientWritableStream } from "@grpc/grpc-js";
import { Semaphore, pollLoop, handleJob, type CancelState } from "./worker.js";
import { LangGraphAdapter, type RunnableGraph } from "./adapter.js";
import type { RunnerServiceClient, GetJobResponse, StreamEventsResponse, ReportStatusResponse } from "./proto.js";

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

// -- Semaphore ----------------------------------------------------------

test("Semaphore: acquire() resolves immediately while slots are available", async () => {
  const sem = new Semaphore(2);
  const start = Date.now();
  await sem.acquire();
  await sem.acquire();
  assert.ok(Date.now() - start < 50, "both acquires within capacity should resolve near-instantly");
});

test("Semaphore: acquire() blocks at capacity until release()", async () => {
  const sem = new Semaphore(1);
  await sem.acquire();

  let acquired = false;
  const p = sem.acquire().then(() => {
    acquired = true;
  });

  await sleep(20);
  assert.equal(acquired, false, "second acquire() must not resolve before release()");

  sem.release();
  await p;
  assert.equal(acquired, true, "second acquire() must resolve once a slot is released");
});

test("Semaphore: releases are handed to waiters in FIFO order", async () => {
  const sem = new Semaphore(1);
  await sem.acquire(); // take the only slot

  const order: number[] = [];
  const p1 = sem.acquire().then(() => order.push(1));
  const p2 = sem.acquire().then(() => order.push(2));
  const p3 = sem.acquire().then(() => order.push(3));

  sem.release();
  await p1;
  sem.release();
  await p2;
  sem.release();
  await p3;

  assert.deepEqual(order, [1, 2, 3], "waiters must be released in the order they called acquire()");
});

test("Semaphore: a release with no waiters simply increments availability for the next acquire()", async () => {
  const sem = new Semaphore(1);
  await sem.acquire();
  sem.release(); // no one waiting
  // Should not throw, and the slot should be available again.
  const start = Date.now();
  await sem.acquire();
  assert.ok(Date.now() - start < 50);
});

test("Semaphore: throws on construction with concurrency < 1", () => {
  assert.throws(() => new Semaphore(0), /concurrency must be >= 1/);
  assert.throws(() => new Semaphore(-1), /concurrency must be >= 1/);
});

// -- pollLoop / handleJob dispatcher --------------------------------------

/** A graph whose stream() waits `delayMs` before yielding one "values"
 * event -- lets tests observe overlap (or lack of it) between
 * concurrently dispatched jobs by their timing. */
function fakeGraph(delayMs: number): RunnableGraph {
  return {
    async stream() {
      await sleep(delayMs);
      return (async function* () {
        yield ["values", { messages: [{ role: "ai", content: "done" }] }];
      })();
    },
  };
}

function fakeAdapter(graph: RunnableGraph): LangGraphAdapter {
  return {
    isFactory: () => false,
    getGraph: () => graph,
    execute: LangGraphAdapter.prototype.execute,
  } as unknown as LangGraphAdapter;
}

function makeAssignment(runId: string, graphId = "test_graph") {
  return {
    run_id: runId,
    run_incarnation_id: "record-" + runId,
    thread_id: `thread-${runId}`,
    graph_id: graphId,
    input: { messages: [{ role: "user", content: "hi" }] },
    stream_modes: ["values"],
  };
}

/** Fake gRPC client: getJob() dequeues from a fixed job list (then
 * blocks forever, never resolving -- matching a real idle long-poll,
 * so a test's dispatcher loop harmlessly parks instead of erroring or
 * spinning once every real job has been dispatched). streamEvents()
 * and reportStatus() just record what was sent, no real streaming. */
function makeFakeClient(jobs: GetJobResponse[]) {
  const queue = [...jobs];
  const allReported = Promise.withResolvers<void>();
  const reportedStatuses: Array<{ runId: string; status: string }> = [];
  const client = {
    getJob: (_req: unknown, _meta: unknown, cb: (err: Error | null, resp: GetJobResponse) => void) => {
      const job = queue.shift();
      if (job) {
        setImmediate(() => cb(null, job));
      }
      // else: never calls back -- simulates an idle long-poll parked
      // mid-flight, not an error or an instant "no job" retry storm.
    },
    streamEvents: (_meta: unknown, cb: (err: Error | null, resp: StreamEventsResponse) => void) => {
      const stream = {
        write: () => true,
        end: () => setImmediate(() => cb(null, { ok: true })),
      };
      return stream as unknown as ClientWritableStream<unknown>;
    },
    reportStatus: (
      req: { runId: string; status: string },
      _meta: unknown,
      cb: (err: Error | null, resp: ReportStatusResponse) => void,
    ) => {
      reportedStatuses.push({ runId: req.runId, status: req.status });
      if (reportedStatuses.length === jobs.length) allReported.resolve();
      setImmediate(() => cb(null, { ok: true }));
    },
  } as unknown as RunnerServiceClient;
  return { client, reportedStatuses, allReported: allReported.promise, remaining: () => queue.length };
}

function jobResponse(runId: string, graphId = "test_graph"): GetJobResponse {
  return { hasJob: true, assignmentJson: JSON.stringify(makeAssignment(runId, graphId)) };
}

for (const limit of [1, 2, 3]) {
  test(
    `pollLoop with concurrency=${limit} fills available slots and waits for a free slot`,
    { timeout: 5000 },
    async (t) => {
      const ids = ["run-1", "run-2", "run-3"];
      const { client, reportedStatuses, allReported, remaining } = makeFakeClient(ids.map((id) => jobResponse(id)));
      const starts = ids.map(() => Promise.withResolvers<void>());
      const finishes = ids.map(() => Promise.withResolvers<void>());
      t.after(() => finishes.forEach((gate) => gate.resolve()));
      let started = 0;
      let running = 0;
      let peak = 0;
      const graph: RunnableGraph = {
        async stream() {
          const index = started++;
          peak = Math.max(peak, ++running);
          starts[index].resolve();
          await finishes[index].promise;
          running--;
          return (async function* () {
            yield ["values", {}];
          })();
        },
      };

      void pollLoop(client, fakeAdapter(graph), "typescript-langgraphjs", new Metadata(), new Map(), limit);
      // Hold each job until the test releases it. The next job can start only
      // after a live slot is freed, regardless of how busy the event loop is.
      await starts[limit - 1].promise;
      assert.equal(remaining(), ids.length - limit, "the dispatcher must stop polling at capacity");
      for (let index = 0; index < ids.length; index++) {
        finishes[index].resolve();
        if (index + limit < ids.length) await starts[index + limit].promise;
      }
      await allReported;
      assert.equal(peak, limit);
      const completed = reportedStatuses.map((s) => s.runId);
      assert.deepEqual(limit === 1 ? completed : completed.sort(), ids);
      assert.ok(reportedStatuses.every((s) => s.status === "success"));
    },
  );
}

test("handleJob reports status=error and does not throw when the graph is missing (adapter.getGraph fails)", async () => {
  const adapter = {
    isFactory: () => false,
    execute: LangGraphAdapter.prototype.execute,
    getGraph: () => {
      throw new Error("Graph not found: nonexistent_graph");
    },
  } as unknown as LangGraphAdapter;

  const { client, reportedStatuses } = makeFakeClient([]);
  const pendingCancels = new Map<string, CancelState>();

  await assert.doesNotReject(() =>
    handleJob(client, adapter, jobResponse("run-bad", "nonexistent_graph"), new Metadata(), pendingCancels),
  );

  assert.equal(reportedStatuses.length, 1);
  assert.equal(reportedStatuses[0].runId, "run-bad");
  assert.equal(reportedStatuses[0].status, "error");
});

test("pollLoop: a failed job leaves the next slot available", { timeout: 5000 }, async () => {
  const goodGraph = fakeGraph(5);
  const adapter = {
    isFactory: () => false,
    execute: LangGraphAdapter.prototype.execute,
    getGraph: (graphId: string) => {
      if (graphId === "missing_graph") throw new Error(`Graph not found: ${graphId}`);
      return goodGraph;
    },
  } as unknown as LangGraphAdapter;

  const { client, reportedStatuses, allReported } = makeFakeClient([
    jobResponse("run-fail", "missing_graph"),
    jobResponse("run-ok", "test_graph"),
  ]);
  const pendingCancels = new Map<string, CancelState>();

  void pollLoop(client, adapter, "typescript-langgraphjs", new Metadata(), pendingCancels, 1);
  await allReported;

  assert.deepEqual(
    reportedStatuses.map((s) => ({ runId: s.runId, status: s.status })),
    [
      { runId: "run-fail", status: "error" },
      { runId: "run-ok", status: "success" },
    ],
    "the dispatcher must survive one job's failure and still process the next job normally",
  );
});

test(
  "pollLoop tracks dispatched jobs in the optional inFlight set, and untracks them on completion",
  { timeout: 5000 },
  async (t) => {
    const started = Promise.withResolvers<void>();
    const finish = Promise.withResolvers<void>();
    t.after(() => finish.resolve());
    let startedCount = 0;
    const adapter = {
      async execute() {
        if (++startedCount === 2) started.resolve();
        await finish.promise;
        return "success" as const;
      },
    };
    const { client, reportedStatuses } = makeFakeClient([jobResponse("run-1"), jobResponse("run-2")]);
    const pendingCancels = new Map<string, CancelState>();
    const inFlight = new Set<Promise<void>>();

    void pollLoop(client, adapter, "typescript-langgraphjs", new Metadata(), pendingCancels, 2, inFlight);
    await started.promise;
    assert.equal(inFlight.size, 2, "both dispatched jobs must be tracked while still running");

    const dispatched = [...inFlight];
    finish.resolve();
    await Promise.all(dispatched);
    assert.deepEqual(
      reportedStatuses.map(({ status }) => status),
      ["success", "success"],
    );
    assert.equal(inFlight.size, 0, "completed jobs must be untracked");
  },
);

test("runWorker-style shutdown drains a still-running job", { timeout: 5000 }, async (t) => {
  const started = Promise.withResolvers<void>();
  const finish = Promise.withResolvers<void>();
  t.after(() => finish.resolve());
  const graph: RunnableGraph = {
    async stream() {
      started.resolve();
      await finish.promise;
      return (async function* () {
        yield ["values", {}];
      })();
    },
  };
  const { client, reportedStatuses } = makeFakeClient([jobResponse("run-1")]);
  const inFlight = new Set<Promise<void>>();
  void pollLoop(client, fakeAdapter(graph), "typescript-langgraphjs", new Metadata(), new Map(), 1, inFlight);
  await started.promise;
  assert.equal(inFlight.size, 1);
  assert.equal(reportedStatuses.length, 0);
  const draining = Promise.allSettled([...inFlight]);
  finish.resolve();
  await draining;
  assert.deepEqual(reportedStatuses, [{ runId: "run-1", status: "success" }]);
  assert.equal(inFlight.size, 0);
});

test("handleJob clears its pendingCancels entry even when the job fails", async () => {
  const adapter = {
    isFactory: () => false,
    execute: LangGraphAdapter.prototype.execute,
    getGraph: () => {
      throw new Error("boom");
    },
  } as unknown as LangGraphAdapter;

  const { client } = makeFakeClient([]);
  const pendingCancels = new Map<string, CancelState>();

  await handleJob(client, adapter, jobResponse("run-1"), new Metadata(), pendingCancels);

  assert.equal(pendingCancels.has("run-1"), false, "a failed job must not leak its cancel-tracking entry");
});
