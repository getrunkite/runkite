import { FirstRunGuide } from "../components/first-run-guide";
import { initialAgent, openingRunId } from "../lib/firstRun";
import { adminAgentPath } from "../lib/adminPaths";
import { investigationIdentifier, investigationTenant } from "../lib/operationInvestigationPaths";
import { eventPreview } from "../lib/eventPreview";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router";
import { FlaskConical } from "lucide-react";
import { api, ApiError } from "../api/client";
import { streamSSEPost, type SseEvent } from "../api/sse";
import type { AdminAgent } from "../api/types";
import { DocsLink, EmptyState, ErrorState, PageHeader, supportPage } from "../components/common";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { RunHop } from "../components/run-hop";
import {
  extractAssistantText,
  extractUsage,
  parseSseData,
  parseSseMethod,
} from "../lib/agentMessages";
import { parseToolAuth, pendingPageHref } from "../lib/runHop";
import { selectedAgentProfile } from "../lib/agentCapabilities";
import { AgentCapabilities } from "../components/agent-capabilities";

type ChatMsg = { role: "user" | "assistant" | "system"; text: string };
type RawLine = { ts: string; event: string; preview: string };

export function TryAgent() {
  const [searchParams] = useSearchParams();
  return <Playground key={searchParams.toString()} searchParams={searchParams} />;
}

function Playground({ searchParams }: { searchParams: URLSearchParams }) {
  const [attempted, setAttempted] = useState(false);
  const [agents, setAgents] = useState<AdminAgent[]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [tenantId, setTenantId] = useState("default");
  const [agentId, setAgentId] = useState("");
  const [prompt, setPrompt] = useState("");
  const [busy, setBusy] = useState(false);
  const [threadId, setThreadId] = useState<string | null>(null);
  const [runId, setRunId] = useState<string | null>(null);
  const [chat, setChat] = useState<ChatMsg[]>([]);
  const [raw, setRaw] = useState<RawLine[]>([]);
  const [usage, setUsage] = useState<Record<string, unknown> | null>(null);
  const [hitl, setHitl] = useState(false);
  const [connectorPending, setConnectorPending] = useState(false);
  const [authConnector, setAuthConnector] = useState<string | null>(null);
  const [authTool, setAuthTool] = useState<string | null>(null);
  const [authEffect, setAuthEffect] = useState<string | null>(null);
  const abortRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const { data, nextCursor } = await api.getWithMeta<AdminAgent[]>("/agents?limit=200");
        if (cancelled) return;
        const rows = data ?? [];
        let pick = initialAgent(rows, searchParams, !!nextCursor);
        const agent = searchParams.get("agent_id");
        const tenant = searchParams.get("tenant_id");
        if (!pick && nextCursor && investigationIdentifier(agent) && investigationTenant(tenant)) {
          const exact = await api.get<AdminAgent>(adminAgentPath(agent, tenant));
          if (cancelled) return;
          pick = initialAgent([exact], searchParams);
          if (pick) rows.push(exact);
        }
        setAgents(rows);
        if (pick) {
          setAgentId(pick.agent_id);
          setTenantId(pick.tenant_id);
        }
      } catch (e) {
        if (!cancelled) setLoadError(e instanceof ApiError ? e.message : String(e));
      }
    })();
    return () => {
      cancelled = true;
      abortRef.current?.();
    };
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  const agentOptions = useMemo(() => {
    return agents.map((a) => ({
      value: `${a.tenant_id}\t${a.agent_id}`,
      label: `${a.agent_id} (${a.tenant_id})`,
    }));
  }, [agents]);

  const appendRaw = (event: string, data: unknown) => {
    const preview = eventPreview(typeof data === "string" ? data : JSON.stringify(data) ?? String(data), 240);
    setRaw((prev) => [
      ...prev.slice(-200),
      { ts: new Date().toISOString().slice(11, 19), event, preview },
    ]);
  };

  const ensureThread = useCallback(async () => {
    if (threadId) return threadId;
    const t = await api.post<{ thread_id: string }>(`/threads?tenant_id=${encodeURIComponent(tenantId)}`, {});
    const id = t.thread_id;
    setThreadId(id);
    return id;
  }, [threadId, tenantId]);

  const runStream = useCallback(
    async (body: Record<string, unknown>) => {
      setBusy(true);
      setAttempted(true);
      setRunId(null);
      setUsage(null);
      setRaw([]);
      setHitl(false);
      setConnectorPending(false);
      setAuthConnector(null);
      setAuthTool(null);
      setAuthEffect(null);
      // A late thread creation must not start a run after leaving this page.
      let cancelled = false;
      abortRef.current = () => { cancelled = true; };
      let tid: string;
      try {
        tid = await ensureThread();
        if (cancelled) return;
      } catch (error) {
        setBusy(false);
        setChat((c) => [...c, { role: "system", text: error instanceof ApiError ? error.message : "Thread unavailable." }]);
        return;
      }
      let frame = 0;
      let lastAi = "";
      return new Promise<void>((resolve) => {
        abortRef.current = streamSSEPost(
          `/threads/${encodeURIComponent(tid)}/runs/stream?tenant_id=${encodeURIComponent(tenantId)}`,
          body,
          (ev: SseEvent) => {
            const index = frame++;
            let payload: Record<string, unknown> = {};
            try {
              payload = JSON.parse(ev.data) as Record<string, unknown>;
            } catch {
              appendRaw(ev.event, ev.data);
              return;
            }
            const method = parseSseMethod(ev.event, payload);
            const data = parseSseData(payload);
            const id = openingRunId(index, ev.event, payload);
            if (id) setRunId(id);
            appendRaw(method || ev.event, data);

            if (method === "values" || method === "messages/partial" || method === "messages/complete") {
              const text = extractAssistantText(data);
              if (text) lastAi = text;
              const u = extractUsage(data);
              if (u) setUsage(u);
            }
            if (method === "tool_auth") {
              const auth = parseToolAuth(data);
              if (auth) {
                setAuthConnector(auth.connector || null);
                setAuthTool(auth.tool || null);
                setAuthEffect(auth.effect || null);
                if (auth.effect === "pending") setConnectorPending(true);
              } else if ((data as { effect?: string } | null)?.effect === "pending") {
                setConnectorPending(true);
              }
            }
            if (method === "end") {
              if (lastAi) {
                // Snapshot into a const: the setChat updater is a closure
                // over `lastAi` and only runs on React's next flush, by
                // which point the `lastAi = ""` reset below would already
                // have landed, pushing an empty bubble instead of the reply.
                const text = lastAi;
                setChat((c) => [...c, { role: "assistant", text }]);
                lastAi = "";
              }
              const status = (data as { status?: string } | null)?.status;
              if (status === "interrupted") setHitl(true);
            }
            if (method === "error") {
              const msg =
                (data as { message?: string } | null)?.message || JSON.stringify(data);
              setChat((c) => [...c, { role: "system", text: `Error: ${msg}` }]);
            }
            if (method === "input.requested" || method === "lifecycle") {
              const d = data as { event?: string } | null;
              if (method === "input.requested" || d?.event === "interrupted") setHitl(true);
            }
          },
          (err) => {
            if (err) setChat((c) => [...c, { role: "system", text: err }]);
            if (lastAi) {
              const text = lastAi;
              setChat((c) => [...c, { role: "assistant", text }]);
            }
            setBusy(false);
            resolve();
          },
        );
      });
    },
    [ensureThread, tenantId],
  );

  const onSend = async () => {
    const text = prompt.trim();
    if (!text || !agentId || busy) return;
    setPrompt("");
    setChat((c) => [...c, { role: "user", text }]);
    try {
      await runStream({
        assistant_id: agentId,
        agent_id: agentId,
        input: { messages: [{ role: "user", content: text }] },
        stream_mode: ["values", "updates"],
      });
    } catch (e) {
      setChat((c) => [...c, { role: "system", text: e instanceof Error ? e.message : String(e) }]);
      setBusy(false);
    }
  };

  const onResume = async (ok: boolean) => {
    if (busy || !agentId) return;
    setChat((c) => [...c, { role: "system", text: ok ? "Resuming (approve)…" : "Resuming (deny)…" }]);
    await runStream({
      assistant_id: agentId,
      agent_id: agentId,
      command: { resume: ok },
      stream_mode: ["values", "updates"],
    });
  };

  const onNewThread = () => {
    abortRef.current?.();
    setThreadId(null);
    setAttempted(false);
    setPrompt("");
    setRunId(null);
    setChat([]);
    setRaw([]);
    setUsage(null);
    setHitl(false);
    setConnectorPending(false);
    setAuthConnector(null);
    setAuthTool(null);
    setAuthEffect(null);
  };

  if (loadError) return <ErrorState message={loadError} />;
  if (agents.length === 0 && !loadError) {
    return (
      <EmptyState
        icon={FlaskConical}
        title="No agents registered"
        message="Register agents in the control-plane configuration and start the matching runner, then try a prompt."
      />
    );
  }

  return (
    <div>
      <PageHeader
        title="Try agent"
        subtitle="Send a message through your runner and inspect the recorded result."
        actions={<>
          <DocsLink href={supportPage("admin-guide.html#3-try-agent")}>Docs: try agent →</DocsLink>
          <DocsLink href={supportPage("sdk-integration.html")}>SDK integration →</DocsLink>
        </>}
      />

      <div className="mb-4 flex flex-wrap items-end gap-3">
        <label className="text-sm">
          <span className="mb-1 block text-xs text-muted-foreground">Agent</span>
          <select
            className="h-9 w-full max-w-[min(28rem,70vw)] rounded-sm border border-border bg-background px-2 font-mono text-xs"
            value={agentId ? `${tenantId}\t${agentId}` : ""}
            onChange={(e) => {
              const [t, a] = e.target.value.split("\t");
              setTenantId(t || "default");
              setAgentId(a || "");
              onNewThread();
            }}
            disabled={busy}
          >
            {!agentId && <option value="" disabled>Choose a registered agent</option>}
            {agentOptions.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <Button type="button" variant="outline" size="sm" onClick={onNewThread} disabled={busy}>
          New thread
        </Button>
        <div className="text-xs text-muted-foreground">
          {threadId && <span>Thread <code>{threadId.slice(0, 8)}…</code></span>}
          {runId && <span> · Run <code>{runId.slice(0, 8)}…</code></span>}
        </div>
      </div>
      <FirstRunGuide key={JSON.stringify([tenantId, agentId, busy ? null : runId])}
        tenant={tenantId} agent={agentId} thread={threadId} runId={runId} busy={busy} attempted={attempted} />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <div className="flex min-h-[28rem] min-w-0 flex-col rounded-sm border border-border bg-card">
          <div className="flex-1 space-y-3 overflow-y-auto p-3">
            {chat.length === 0 && (
              <p className="text-sm text-muted-foreground">
                {agentId === "pending_agent"
                  ? 'Send "Refund $500 to the vendor". Inspect the held action in Pending and its decision in Audit. This demo does not continue the refund after approval.'
                  : "Send a prompt to exercise this agent end-to-end."}
              </p>
            )}
            {chat.map((m, i) => (
              <div key={i} className="text-sm">
                <p className="mb-0.5 font-mono text-[11px] uppercase tracking-wide text-muted-foreground">
                  {m.role}
                </p>
                <p className="whitespace-pre-wrap text-foreground [overflow-wrap:anywhere]">{m.text}</p>
              </div>
            ))}
          </div>
          {connectorPending && (
            <div className="flex flex-wrap items-center gap-2 border-t border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm">
              <span className="text-muted-foreground">The stream reported a hold. Check its current decision.</span>
              <Link className="font-medium text-primary hover:underline" to={pendingPageHref({ tenantId, runId })}>
                Open Pending →
              </Link>
            </div>
          )}
          {hitl && !connectorPending && (
            <div className="flex flex-wrap items-center gap-2 border-t border-amber-500/30 bg-amber-500/10 px-3 py-2 text-sm">
              <span className="text-muted-foreground">Framework interrupt (resume support depends on the runner)</span>
              <Button type="button" size="sm" onClick={() => void onResume(true)} disabled={busy}>
                Approve
              </Button>
              <Button type="button" size="sm" variant="outline" onClick={() => void onResume(false)} disabled={busy}>
                Deny
              </Button>
            </div>
          )}
          <form
            className="flex gap-2 border-t border-border p-3"
            onSubmit={(e) => {
              e.preventDefault();
              void onSend();
            }}
          >
            <Input
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              placeholder={agentId === "pending_agent" ? "Refund $500 to the vendor" : "Message…"}
              disabled={busy || !agentId}
            />
            <Button type="submit" disabled={busy || !agentId || !prompt.trim()}>
              {busy ? "Running…" : "Send"}
            </Button>
          </form>
        </div>

        <div className="flex min-h-[28rem] min-w-0 flex-col gap-3">
          <div className="rounded-sm border border-border bg-card px-3 py-3">
            <AgentCapabilities profile={selectedAgentProfile(agents, tenantId, agentId)} compact />
          </div>
          <RunHop
            agentId={agentId}
            tenantId={tenantId}
            runId={runId}
            busy={busy}
            connectorPending={connectorPending}
            connector={authConnector}
            tool={authTool}
            effect={authEffect}
          />
          <div className="rounded-sm border border-border bg-card px-3 py-2">
            <p className="text-xs font-medium uppercase tracking-wide text-muted-foreground">Usage (this turn)</p>
            <pre className="mt-1 max-h-24 overflow-auto font-mono text-xs text-foreground">
              {usage ? JSON.stringify(usage, null, 2) : "—"}
            </pre>
            <p className="mt-2 text-xs text-muted-foreground">
              Aggregates: <Link className="text-primary hover:underline" to="/admin/spend">Spend</Link>
            </p>
          </div>
          <div className="flex min-h-0 flex-1 flex-col rounded-sm border border-border bg-card">
            <p className="border-b border-border px-3 py-2 text-xs font-medium uppercase tracking-wide text-muted-foreground">
              Live protocol
            </p>
            <pre className="flex-1 overflow-auto p-3 font-mono text-[11px] leading-relaxed text-muted-foreground">
              {raw.length === 0 && "SSE events appear here as the run streams."}
              {raw.map((l, i) => (
                <div key={i}>
                  [{l.ts}] {l.event} {l.preview}
                </div>
              ))}
            </pre>
          </div>
        </div>
      </div>
    </div>
  );
}
