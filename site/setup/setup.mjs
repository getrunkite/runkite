import { project, validate, version } from "./project.mjs";
import { archive } from "./archive.mjs";

const byId = (name) => document.getElementById(name);
const agent = byId("agent");
const port = byId("port");
const picker = byId("file");
const download = byId("download");
const status = byId("status");
const radios = document.querySelectorAll('input[name="runtime"]');
const parts = document.querySelectorAll("[data-part]");
let current;

function partFile(part) {
  return part.dataset.part === "graph" ? current.graph : part.dataset.part;
}

for (const part of parts) {
  part.addEventListener("click", () => {
    picker.value = partFile(part);
    showFile();
  });
}

function showFile() {
  for (const part of parts) part.setAttribute("aria-pressed", String(partFile(part) === picker.value));
  byId("source").textContent = current.files[picker.value];
  byId("source").parentElement.scrollTo(0, 0);
}

function render() {
  status.textContent = "";
  const options = {
    runtime: document.querySelector('input[name="runtime"]:checked').value,
    id: agent.value,
    port: port.value,
  };
  const errors = validate(options);
  for (const [input, key] of [[agent, "id"], [port, "port"]]) {
    const error = byId(key + "-error");
    error.textContent = errors[key] || "";
    error.hidden = !errors[key];
    input.setAttribute("aria-invalid", String(Boolean(errors[key])));
  }
  const invalid = Object.keys(errors).length > 0;
  byId("project").hidden = byId("instructions").hidden = download.disabled = invalid;
  byId("invalid").hidden = !invalid;
  if (invalid) {
    current = null;
    byId("filename").textContent = "";
    byId("admin").removeAttribute("href");
    return;
  }

  current = project(options);
  const files = Object.keys(current.files);
  const selected = picker.selectedIndex;
  picker.replaceChildren(...files.map((path) => new Option(path, path)));
  picker.selectedIndex = Math.max(0, selected);
  showFile();
  byId("endpoint").textContent = "Port " + port.value;
  byId("runner").textContent = current.language;
  byId("framework").textContent = current.framework;
  byId("filename").textContent = current.folder + ".zip";
  byId("admin").href = current.admin;
  byId("graph").textContent = current.graph;
  for (const field of ["start", "check", "folder"]) byId(field).textContent = current[field];
}

for (const field of [agent, port, ...radios]) field.addEventListener("input", render);
picker.addEventListener("change", showFile);
byId("reset").addEventListener("click", () => {
  radios[0].checked = true;
  agent.value = agent.defaultValue;
  port.value = port.defaultValue;
  picker.selectedIndex = 0;
  render();
  status.textContent = "Python starter restored.";
});

for (const button of document.querySelectorAll("[data-copy]")) {
  button.addEventListener("click", async () => {
    const target = byId(button.dataset.copy);
    const label = button.textContent;
    button.disabled = true;
    try {
      await navigator.clipboard.writeText(target.textContent);
      button.textContent = "Copied";
    } catch {
      const selection = window.getSelection();
      selection.selectAllChildren(target);
      button.textContent = "Copy manually";
    }
    setTimeout(() => {
      button.textContent = label;
      button.disabled = false;
    }, 2000);
  });
}

download.addEventListener("click", () => {
  if (!current) return;
  try {
    const url = URL.createObjectURL(archive(current));
    const link = document.createElement("a");
    link.href = url;
    link.download = current.folder + ".zip";
    document.body.append(link);
    link.click();
    link.remove();
    // Give the browser time to start saving before releasing the object URL.
    setTimeout(() => URL.revokeObjectURL(url), 30000);
    status.textContent = "Download requested. Check your downloads, then follow the steps below.";
  } catch {
    status.textContent = "Download unavailable. You can copy each file from the preview.";
  }
});

byId("release").textContent = "Runkite v" + version;
render();
byId("fallback").hidden = true;
byId("builder").hidden = false;
