import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import test from "node:test";
import { archive } from "../site/setup/archive.mjs";
import { project, validate, version } from "../site/setup/project.mjs";

const defaults = { runtime: "python", id: "echo_agent", port: "2026" };

test("only recognized profiles, plain agent IDs and browser-safe loopback ports", () => {
  for (const [field, values] of Object.entries({
    runtime: ["", "ruby", "constructor", "__proto__", ["python"]],
    id: ["", "a".repeat(33), "a-b", "../etc", "<b>", "A", "4a", "_x", "a\nb", "a\n", "a$(x)", null],
    port: ["0", "1023", "02026", " 2026", "2026\n", "6000", "6667", "10080", "65536", "2e3", "8080:80", 2026],
  })) {
    for (const value of values) {
      const options = { ...defaults, [field]: value };
      assert.ok(validate(options)[field], JSON.stringify(options));
      assert.throws(() => project(options), /Invalid starter/);
    }
  }
  for (const port of ["1024", "2026", "65535"]) {
    assert.deepEqual(validate({ ...defaults, id: "a".repeat(32), port }), {});
  }
});

test("the Helm quickstart pins both starter images and uses a preconfigured Secret", () => {
  const page = readFileSync(new URL("../site/support/install.html", import.meta.url), "utf8");
  const command = page.match(/<pre[^>]*>(helm upgrade --install [^<]+)<\/pre>/)?.[1];
  assert.ok(command, "Helm command missing");
  const args = command.split(/\s+/);
  for (const tag of ["image.tag", "runner.image.tag"]) {
    assert.ok(args.includes(tag + "=" + version), tag + " must match the published starter");
  }
  assert.ok(args.includes("secrets.existingSecret=runkite-creds"));
});

for (const [runtime, kind, graph, check, image, directory] of [
  ["python", "python-langgraph", "graph.py", "python /app/starter/check.py", "runkite-runner", "/app/starter"],
  ["typescript", "typescript-langgraphjs", "graph.ts", "node /app/typescript/runkite-runner/starter/check.mjs", "runkite-runner-ts", "/app/typescript/runkite-runner/starter"],
]) {
  test(runtime + " archive matches preview and wires a local run through both services", async () => {
    const id = "sample_42";
    const result = project({ runtime, id, port: "12027" });
    const { files, folder, admin } = result;
    assert.equal(folder, "runkite-" + runtime + "-" + id);
    assert.equal(admin, "http://127.0.0.1:12027/admin/try?tenant_id=default&agent_id=sample_42");
    assert.equal(result.check, "docker compose exec -T runner " + check);
    assert.equal(result.start, "docker compose up -d --wait");
    assert.deepEqual(JSON.parse(files["agent/langgraph.json"]), {
      graphs: { sample_42: "./" + graph + ":graph" }, dependencies: ["."], runner_kind: kind,
    });
    const verify = "agent/" + check.split("/").at(-1);
    assert.deepEqual(Object.keys(files).sort(), ["README.md", "agent/" + graph, "agent/langgraph.json", verify, "compose.yaml"].sort());
    for (const text of [result.start, result.check, admin, "docker compose down"]) {
      assert.ok(files["README.md"].includes(text), text);
    }
    for (const text of [id, "/runs/wait", "run_id", "success", "Echo: Hello, Runkite!"]) {
      assert.ok(files[verify].includes(text), text);
    }

    const compose = files["compose.yaml"];
    assert.equal(version, "0.12.2");
    assert.ok(compose.includes('test: ["CMD", "/usr/local/bin/runkite", "healthcheck"]'));
    assert.ok(compose.includes("condition: service_healthy"));
    assert.doesNotMatch(compose, /CMD-SHELL|wget/);
    const images = compose.match(/image: .*/g);
    assert.equal(images.length, 2);
    for (const [index, name] of ["runkite", image].entries()) {
      assert.ok(images[index].startsWith("image: ghcr.io/getrunkite/" + name + ":" + version + "@"));
      assert.match(images[index], /@sha256:[a-f0-9]{64}$/);
    }
    assert.deepEqual(compose.match(/ports:\n(?: +-.+\n)+/g), ['ports:\n      - "127.0.0.1:12027:2026"\n']);
    assert.equal(compose.match(/- \.\/agent:.*:ro/g).length, 2);
    assert.ok(compose.includes("./agent:" + directory + ":ro"));
    assert.ok(compose.includes(directory + "/langgraph.json"));
    assert.ok(compose.includes("plane:50051"));

    const bytes = Buffer.from(await archive(result).arrayBuffer());
    assert.deepEqual(bytes, Buffer.from(await archive(result).arrayBuffer()));
    // Exercise the actual headers, offsets, UTF-8 contents and CRCs with an independent reader.
    const entries = JSON.parse(execFileSync("python3", ["-c", `
import io, json, sys, zipfile
with zipfile.ZipFile(io.BytesIO(sys.stdin.buffer.read())) as z:
    assert z.testzip() is None
    print(json.dumps([[n, z.read(n).decode("utf-8")] for n in z.namelist()]))
`], { input: bytes, encoding: "utf8" }));
    assert.deepEqual(entries, Object.entries(files).map(([path, body]) => [folder + "/" + path, body]));
  });
}

test("the builder loads local assets from either website mount and has a manual fallback", () => {
  const html = readFileSync(new URL("../site/setup/index.html", import.meta.url), "utf8");
  assert.match(html, /type="module" src="\.\/setup\.mjs"/);
  assert.match(html, /id="fallback".*href="\.\.\/support\/install\.html"/);
  assert.match(html, /id="builder" hidden/);
  assert.doesNotMatch(html, /(?:src|href)="\/(?!\/)/);
});
