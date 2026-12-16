/**
 * HITL interrupt/resume agent -- TS mirror of examples/approval_agent/graph.py.
 * Proves VG-003 (interrupt -> human approval -> resume -> completion) for
 * the TypeScript runner, the same validation gate already proven for Python.
 */
import { Annotation, StateGraph, START, END, interrupt } from "@langchain/langgraph";

interface Message {
  role: string;
  content: string;
}

const State = Annotation.Root({
  approved: Annotation<boolean>(),
  preparations: Annotation<number>({ reducer: (a, b) => a + b, default: () => 0 }),
  messages: Annotation<Message[]>({
    reducer: (a, b) => a.concat(b),
    default: () => [],
  }),
});

function proposeAction(state: typeof State.State) {
  const approved = interrupt({ action: "send_email", to: "alice@example.com" });
  return { approved: approved === true, messages: [{ role: "ai", content: `Action approved: ${approved}` }] };
}

function executeAction(state: typeof State.State) {
  return { messages: [{ role: "ai", content: "Email sent to alice@example.com successfully!" }] };
}

const builder = new StateGraph(State)
  .addNode("prepare_action", () => ({ preparations: 1 }))
  .addNode("propose_action", proposeAction)
  .addNode("execute_action", executeAction)
  .addEdge(START, "prepare_action")
  .addEdge("prepare_action", "propose_action")
  .addConditionalEdges("propose_action", (state) => (state.approved ? "execute_action" : END))
  .addEdge("execute_action", END);

export const graph = builder.compile();
