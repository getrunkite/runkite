// Both runners use the same graph registration as the control plane.
// Keep the multi-platform indexes paired with the qualified release.
export const version = "0.11.1";
const plane = "6a0d0a9da779cb9e3e5c5d6672a06ca69c8deb4a27c72d85fefd049287a12894";
const profiles = {
  python: {
    name: "Python", framework: "LangGraph", kind: "python-langgraph",
    image: "runkite-runner", digest: "d9f9c657ff64fbb13ad45cd4e87d34cb0877ac34bdc96cfe62b5459c16f0b84c",
    directory: "/app/starter", graph: "graph.py", check: "check.py", interpreter: "python",
    source: `from typing import Annotated, TypedDict
from operator import add

from langgraph.graph import END, START, StateGraph


class State(TypedDict):
    messages: Annotated[list[dict], add]


def echo(state: State) -> State:
    text = state["messages"][-1]["content"]
    return {"messages": [{"role": "ai", "content": f"Echo: {text}"}]}


builder = StateGraph(State)
builder.add_node("echo", echo)
builder.add_edge(START, "echo")
builder.add_edge("echo", END)
graph = builder.compile()
`,
    verify: (id) => `import json
from urllib.request import Request, urlopen

request = Request(
    "http://plane:2026/runs/wait",
    data=json.dumps({
        "agent_id": "${id}",
        "input": {"messages": [{"role": "user", "content": "Hello, Runkite!"}]},
    }).encode(),
    headers={"Content-Type": "application/json"},
)
with urlopen(request, timeout=60) as response:
    result = json.load(response)

run = result["run"]
if not isinstance(run.get("run_id"), str) or not run["run_id"]:
    raise SystemExit("No run ID returned. Check the control plane logs.")
if run["status"] != "success":
    raise SystemExit(f"Run did not succeed ({run['status']}). Check docker compose logs.")
reply = result["values"]["messages"][-1]
if reply["role"] != "ai" or reply["content"] != "Echo: Hello, Runkite!":
    raise SystemExit("Unexpected agent reply. Check graph.py and the runner logs.")
print(f"Run {run['run_id']} succeeded")
print(reply["content"])
`,
  },
  typescript: {
    name: "TypeScript", framework: "LangGraph.js", kind: "typescript-langgraphjs",
    image: "runkite-runner-ts", digest: "344e10b372c753790f7f18147f774334e00d16b64a492b8b262d8e74febff490",
    // Import from the image's installed dependencies without covering node_modules.
    directory: "/app/typescript/runkite-runner/starter", graph: "graph.ts", check: "check.mjs", interpreter: "node",
    source: `import { Annotation, END, START, StateGraph } from "@langchain/langgraph";

type Message = { role: string; content: string };
const State = Annotation.Root({
  messages: Annotation<Message[]>({
    reducer: (left, right) => left.concat(right),
    default: () => [],
  }),
});

function echo(state: typeof State.State) {
  const text = state.messages[state.messages.length - 1].content;
  return { messages: [{ role: "ai", content: "Echo: " + text }] };
}

export const graph = new StateGraph(State)
  .addNode("echo", echo)
  .addEdge(START, "echo")
  .addEdge("echo", END)
  .compile();
`,
    verify: (id) => `const response = await fetch("http://plane:2026/runs/wait", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({
    agent_id: "${id}",
    input: { messages: [{ role: "user", content: "Hello, Runkite!" }] },
  }),
  signal: AbortSignal.timeout(60000),
});
if (!response.ok) throw new Error("Run request failed with HTTP " + response.status);
const { run, values } = await response.json();
if (typeof run.run_id !== "string" || !run.run_id) {
  throw new Error("No run ID returned. Check the control plane logs.");
}
if (run.status !== "success") {
  throw new Error("Run ended with " + run.status + ". Check docker compose logs.");
}
const reply = values.messages.at(-1);
if (reply.role !== "ai" || reply.content !== "Echo: Hello, Runkite!") {
  throw new Error("Unexpected agent reply. Check graph.ts and the runner logs.");
}
console.log("Run " + run.run_id + " succeeded");
console.log(reply.content);
`,
  },
};

// Browser HTTP restrictions in the supported port range.
// https://fetch.spec.whatwg.org/#port-blocking
const blockedPorts = new Set([
  1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061, 6000, 6566,
  6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080,
]);

export function validate({ runtime, id, port }) {
  const errors = {};
  if (typeof runtime !== "string" || !Object.hasOwn(profiles, runtime)) errors.runtime = "Select Python or TypeScript.";
  if (typeof id !== "string" || !/^[a-z][a-z0-9_]{0,31}$/.test(id)) {
    errors.id = "Start with a lowercase letter. Use up to 32 lowercase letters, digits or underscores.";
  }
  if (typeof port !== "string" || !/^[1-9][0-9]{3,4}$/.test(port) || +port < 1024 || +port > 65535) {
    errors.port = "Enter a port from 1024 to 65535 without leading zeros.";
  } else if (blockedPorts.has(Number(port))) {
    errors.port = "Browsers block this port for HTTP. Choose another port to open Admin.";
  }
  return errors;
}

export function project(options) {
  if (Object.keys(validate(options)).length) throw new Error("Invalid starter settings");
  const { runtime, id, port } = options;
  const p = profiles[runtime];
  const folder = `runkite-${runtime}-${id}`;
  const admin = `http://127.0.0.1:${port}/admin/try?tenant_id=default&agent_id=${id}`;
  const start = "docker compose up -d --wait";
  const check = `docker compose exec -T runner ${p.interpreter} ${p.directory}/${p.check}`;
  const config = {
    graphs: { [id]: `./${p.graph}:graph` },
    dependencies: ["."],
    runner_kind: p.kind,
  };
  const compose = `# Runkite ${version} · local demo with no authentication
services:
  plane:
    image: ghcr.io/getrunkite/runkite:${version}@sha256:${plane}
    command: ["dev", "--config", "/app/starter/langgraph.json"]
    ports:
      - "127.0.0.1:${port}:2026"
    volumes:
      - ./agent:/app/starter:ro
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://127.0.0.1:2026/readyz"]
      interval: 3s
      timeout: 3s
      retries: 20
  runner:
    image: ghcr.io/getrunkite/${p.image}:${version}@sha256:${p.digest}
    command: ["--config", "${p.directory}/langgraph.json", "--grpc-address", "plane:50051", "--http-address", "http://plane:2026"]
    volumes:
      - ./agent:${p.directory}:ro
    depends_on:
      plane:
        condition: service_healthy
`;
  const readme = `# ${id} | ${p.name} with ${p.framework}

Run your local echo agent with Docker and Compose v2 (with --wait support).
The first start pulls Runkite ${version} images from ghcr.io. No model key,
source checkout or host language installation is needed.

1. In this directory, start a fresh demo on port ${port}.

    ${start}

2. Send a real test message. The check waits up to 60 seconds for a successful
   run and verifies the agent's exact reply.

    ${check}

   Expect a run ID and "Echo: Hello, Runkite!". If it fails, inspect
   docker compose ps and docker compose logs runner plane. Confirm the
   runner has connected before trying again. If access is denied, check
   that both containers can read the extracted agent directory and files.
   Each check creates a new run.

3. [Try ${id} in your local Admin](${admin}). Send a message, then open
   Runs to inspect the result. Change agent/${p.graph} to customize the
   reply and run docker compose restart runner. Adapt the check if needed.
   Both services read agent/langgraph.json. The image includes ${p.framework}.

4. Stop the demo and remove its containers with docker compose down.
   Removing or recreating the plane loses its SQLite history.

Use this on a trusted local machine only. Admin and HTTP share the loopback
port. Runner gRPC stays inside Compose. This demo uses no authentication,
tool approvals or model calls. Do not expose it publicly or add secrets.
`;
  return {
    folder, admin, start, check, framework: p.framework, language: p.name, graph: `agent/${p.graph}`,
    files: {
      "agent/langgraph.json": JSON.stringify(config, null, 2) + "\n",
      [`agent/${p.graph}`]: p.source,
      "compose.yaml": compose,
      [`agent/${p.check}`]: p.verify(id),
      "README.md": readme,
    },
  };
}
