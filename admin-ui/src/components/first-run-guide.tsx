import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { KeyRound, RefreshCw, Server, ShieldCheck } from "lucide-react";
import { api } from "../api/client";
import { useSecurityPosture } from "../api/useSecurityPosture";
import { policyObservation, readiness, readTurn, type Observation } from "../lib/firstRun";
import { Button } from "./ui/button";
import { supportPage } from "./common";

const link = "font-medium text-primary underline-offset-4 hover:underline";

function useReadiness(refresh: number) {
  const [state, setState] = useState("Checking");
  useEffect(() => {
    const controller = new AbortController();
    setState("Checking");
    let expiry: ReturnType<typeof setTimeout>;
    const report = (value: string) => {
      if (controller.signal.aborted) return;
      setState(value);
      if (value !== "Unknown") expiry = setTimeout(() => setState("Refresh needed"), 30000);
    };
    fetch("/readyz", { credentials: "omit", cache: "no-store", redirect: "error",
      signal: AbortSignal.any([controller.signal, AbortSignal.timeout(5000)]) })
      .then(async (response) => report(readiness(response.status, await response.json())))
      .catch(() => report("Unknown"));
    return () => { controller.abort(); clearTimeout(expiry); };
  }, [refresh]);
  return state;
}

type Props = { tenant: string; agent: string; thread: string | null; runId: string | null; busy: boolean; attempted: boolean };

// Mount a fresh guide for each selected agent and completed run. A refresh of the
// same turn must keep the first stored incarnation as its read guard.
export function FirstRunGuide({ tenant, agent, thread, runId, busy, attempted }: Props) {
  const [refresh, setRefresh] = useState(0);
  const plane = useReadiness(refresh);
  const posture = useSecurityPosture();
  const policy = policyObservation(posture.report, posture.elapsedSeconds, !!posture.failure);
  const [result, setResult] = useState<Observation | null>(null);
  const incarnation = useRef<string | undefined>(undefined);
  const checkRun = !!(agent && thread && runId && !busy);
  useEffect(() => {
    if (!checkRun || !thread || !runId) return;
    const controller = new AbortController();
    const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10000)]);
    readTurn({ tenant, agent, thread, runId }, api.getWithMeta, signal, incarnation.current)
      .then((value) => {
        if (controller.signal.aborted) return;
        incarnation.current ??= value.incarnation;
        setResult(value);
      })
      .catch(() => {
        if (!controller.signal.aborted) setResult({ status: "Run unavailable", message: "Inspect the original thread and Runs before retrying." });
      });
    return () => controller.abort();
  }, [tenant, agent, thread, runId, checkRun, refresh]);

  const next = !agent ? "Select an agent registered for the intended tenant."
    : busy ? "Waiting for the stream to finish. A reply alone cannot confirm a policy decision."
    : checkRun ? "Checking the stored run and tool decisions…"
    : attempted ? "No run ID confirmed. Check Runs for a cached result or a failed request before retrying."
    : plane === "Not ready" ? "Check the store, queue and broker connections before sending a message."
    : "Send a test message to a trusted agent. The guide checks the recorded outcome after the stream ends.";
  const leases = "/admin/credential-leases?" + new URLSearchParams({ tenant_id: tenant });
  return (
    <section aria-label="Run checks" className="mb-4 rounded-lg border bg-card text-sm">
      <div className="flex items-center justify-between gap-2 px-4 py-2">
        <h2 className="font-semibold">Run checks</h2>
        <Button type="button" size="sm" variant="ghost" disabled={busy || plane === "Checking" || (checkRun && !result)}
          onClick={() => { setResult(null); setRefresh((v) => v + 1); posture.refresh(); }}>
          <RefreshCw className="size-3.5" /> Refresh checks
        </Button>
      </div>
      <dl className="grid gap-3 px-4 pb-3 sm:grid-cols-3">
        <div>
          <dt className="flex items-center gap-1.5 text-xs text-muted-foreground"><Server className="size-3.5" /> Plane dependencies</dt>
          <dd className="mt-1 font-medium">{plane}</dd>
        </div>
        <div>
          <dt className="flex items-center gap-1.5 text-xs text-muted-foreground"><ShieldCheck className="size-3.5" /> Policy on this process</dt>
          <dd className="mt-1"><Link className={link} to="/admin/security-posture">{!posture.report && posture.loading ? "Checking" : policy} →</Link></dd>
        </div>
        <div>
          <dt className="flex items-center gap-1.5 text-xs text-muted-foreground"><KeyRound className="size-3.5" /> Credential access</dt>
          <dd className="mt-1">Unverified {agent && <Link className={link} to={result?.credential?.href ?? leases}>
            ·{" "}
            {result?.credential?.text ?? "Tenant leases"} →
          </Link>}</dd>
        </div>
      </dl>
      <div className="space-y-1 rounded-b-lg border-t bg-muted/30 px-4 py-3">
        <p role="status">
          {result && <strong className="mr-2">{result.status}.{" "}</strong>}
          {result?.message ?? next}{" "}
          {result?.link && <Link className={link} to={result.link.to}>{result.link.label} →</Link>}{" "}
          {result?.runHref && <Link className={link} to={result.runHref}>Inspect run →</Link>}
        </p>
        {result?.partial && <p className="text-xs text-muted-foreground">Evidence is partial. Some records were unavailable, outside this instance or beyond the first page.</p>}
        <details className="text-xs text-muted-foreground">
          <summary className="cursor-pointer py-1 font-medium">How to test a protected tool</summary>
          <p>Use the <a className={link} href={supportPage("try.html#local-compose")} target="_blank" rel="noreferrer">local Compose demo</a> and its pending_agent. Send “Refund $500 to the vendor” there. Look for a successful run with a recorded hold, then review Pending. This demo stops at the hold.</p>
          <p className="mt-2">Readiness checks dependencies only. Match the runner’s loaded graph to the selected agent. Keep model keys on the runner. <a className={link} href={supportPage("credentials.html")} target="_blank" rel="noreferrer">Credentials guide →</a></p>
          <p className="mt-2">Policy describes the responding process at sample time. Run checks show one finding from up to five actions and five approvals. Lease metadata cannot prove access to a target. Refreshing reads records without submitting another run.</p>
        </details>
      </div>
    </section>
  );
}
