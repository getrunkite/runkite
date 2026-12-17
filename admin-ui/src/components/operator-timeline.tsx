import { useRef, useState } from "react";
import { Link } from "react-router";
import { ArrowUpRight, Clock3, FileCheck2, Radio, TriangleAlert } from "lucide-react";
import type { OperationInvestigation } from "../api/operation-investigation-types";
import { investigationTime } from "../lib/operationInvestigation";
import { investigationSourceHref, type InvestigationWorkspace } from "../lib/operationInvestigationPaths";
import { investigationLabel as label, operationTimeline, originalRunLink, type TimelineEntry } from "../lib/operationTimeline";
import { InvestigationNextStep } from "./operation-investigation-status";
import { Button } from "./ui/button";

const link = "text-primary underline-offset-4 hover:underline";
const phases = { created: "Created", updated: "Last update", snapshot: "Recorded state" };

function RecordRow({ entry }: { entry: TimelineEntry }) {
  const approval = entry.kind === "pending-actions";
  const highlight = entry.unresolved && entry.phase !== "created";
  const Icon = highlight ? TriangleAlert : approval ? FileCheck2 : Radio;
  return (
    <li className="flex min-w-0 gap-2 py-2 text-sm">
      <Icon aria-hidden className={highlight ? "mt-0.5 size-4 shrink-0 text-warning" : "mt-0.5 size-4 shrink-0 text-muted-foreground"} />
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span className="font-medium">{approval ? "Approval" : "Attempt"} · {phases[entry.phase]}</span>
          {entry.anchor && <span className="rounded-sm bg-muted px-1.5 text-xs text-muted-foreground">Selected</span>}
        </div>
        {entry.phase !== "created" && <p className={highlight ? "font-medium text-warning" : ""}>{label(entry.recorded)}</p>}
        <Link to={entry.href} className={`${link} inline-block max-w-full break-all py-1 font-mono text-xs`}
          aria-label={`Open ${approval ? "approval" : "attempt"} ${entry.id}`}>
          {entry.id} <ArrowUpRight aria-hidden className="inline size-3" />
        </Link>
        {!approval && <p className="text-xs text-muted-foreground">Generation {entry.generation}</p>}
      </div>
    </li>
  );
}

type Props = { report: OperationInvestigation; workspace: InvestigationWorkspace };

function AtEvaluation({ report, workspace }: Props) {
  const { approval, operation, original_run: run } = report;
  const href = originalRunLink(report, workspace);
  const approvalHref = approval && investigationSourceHref({ kind: "pending-actions", tenant: report.tenant_id, id: approval.id }, workspace);
  return (
    <div className="min-w-0 space-y-3 text-sm [overflow-wrap:anywhere]">
      <h3 className="font-semibold">At evaluation</h3>
      <p className="font-mono text-xs text-muted-foreground">{investigationTime(report.evaluated_at)}</p>
      <InvestigationNextStep step={report.next_step} />
      <div className="space-y-1">
        <h4 className="font-medium">Approval</h4>
        {approval && approvalHref ? <>
          <Link className={link} to={approvalHref}>{label(approval.effective_status)} · {approval.approval_count}/{approval.required_approvals} {approval.required_approvals === 1 ? "review" : "reviews"} →</Link>
          <p className="text-xs text-muted-foreground">{label(approval.applicability.state)}</p>
        </> : <p className="text-muted-foreground">No approval returned</p>}
      </div>
      <div className="space-y-1 border-t pt-3">
        <h4 className="font-medium">{report.ownership === "app_owned" ? "Application operation" : "Original run and recovery"}</h4>
        <p className="break-all font-mono text-xs">{operation.run_id}</p>
        {report.ownership === "managed" ? <>
          <p className="break-all text-xs text-muted-foreground">Instance {operation.run_incarnation_id ?? "unavailable"} · Generation {operation.generation}</p>
          <p>{label(run.state)} · {label(run.attempt_state)}</p>
          <p className={run.recovery === "required" ? "font-medium text-warning" : "text-muted-foreground"}>
            {run.recovery === "unknown" ? "Recovery status unknown" : label(run.recovery)}
          </p>
          {href && <Link className={link} to={href}>Inspect run and recovery →</Link>}
        </> : <p>{label(report.ownership)}</p>}
      </div>
      <div className="space-y-1 border-t pt-3">
        <h4 className="font-medium">Recorded policy revision</h4>
        <p className="break-all font-mono text-xs">{operation.policy_revision ?? "Not recorded"}</p>
        {workspace === "admin" && <>
          <Link className={link} to="/admin/policy-history">Browse recorded changes →</Link>
          <p className="text-xs text-muted-foreground">The SQL history uses separate publication IDs. This link opens the full ledger.</p>
        </>}
      </div>
    </div>
  );
}

export function OperatorTimeline({ report, workspace }: Props) {
  const assessment = useRef<HTMLDivElement>(null);
  const [onlyUnresolved, setOnlyUnresolved] = useState(false);
  const { groups, unresolved, headline } = operationTimeline(report, workspace);
  const { operation } = report;
  return (
    <section aria-label="Operator timeline" className="min-w-0 rounded-sm border bg-card text-card-foreground">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
        <div className="min-w-0 [overflow-wrap:anywhere]">
          <h2 className="flex items-center gap-2 text-lg font-semibold"><Clock3 aria-hidden className="size-4 shrink-0" /> Operator timeline</h2>
          <p className="text-sm">{operation.connector}.{operation.tool} · {report.tenant_id} / {operation.agent_id}</p>
        </div>
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className={unresolved ? "text-sm font-medium text-warning" : "text-sm font-medium"}>{headline}</span>
          <Button variant="ghost" size="sm" className="xl:hidden" onClick={() => {
            assessment.current?.focus();
            assessment.current?.scrollIntoView({ block: "start" });
          }}>Next step ↓</Button>
          {unresolved > 0 && <Button variant="outline" size="sm" aria-pressed={onlyUnresolved}
            onClick={() => setOnlyUnresolved((v) => !v)}>
            {onlyUnresolved ? "Show all records" : `Unresolved only (${unresolved})`}
          </Button>}
        </div>
      </header>
      <div className="grid grid-cols-1 xl:grid-cols-[minmax(0,1fr)_minmax(18rem,35%)]">
        <div className="min-w-0 border-b p-4 xl:border-r xl:border-b-0">
          <p className="text-xs leading-relaxed text-muted-foreground">
            Oldest first in UTC. Creation and last update times describe records. Exact vote, dispatch and response times may differ.
          </p>
          {onlyUnresolved && <p role="status" className="mt-2 text-sm text-warning">Showing unresolved attempts only. The assessment covers all returned records.</p>}
          {!groups.length && <p className="mt-4 text-sm">No records returned. Check source coverage below.</p>}
          <ol className="mt-4 space-y-2">
            {groups.map(({ utc, entries }) => {
              const shown = onlyUnresolved ? entries.filter((e) => e.unresolved) : entries;
              if (!shown.length) return null;
              return (
                <li key={utc ?? "unplaced"} className="relative ml-1 border-l pl-4">
                  <span aria-hidden className="absolute top-1 -left-1 size-2 rounded-full bg-primary" />
                  {utc ? <div className="flex flex-wrap items-center gap-x-2 text-xs">
                    <time dateTime={utc} className="break-all font-mono text-muted-foreground">{utc.replace("T", " ")}</time>
                    {shown.length > 1 && <span>Same timestamp · order unknown</span>}
                  </div> : <p className="text-xs font-medium text-warning">Time missing or inconsistent · order unknown</p>}
                  <ul className="divide-y">{shown.map((entry) => <RecordRow key={JSON.stringify([entry.kind, entry.id, entry.phase])} entry={entry} />)}</ul>
                </li>
              );
            })}
          </ol>
        </div>
        <div ref={assessment} tabIndex={-1} role="region" aria-label="Next step and recovery" className="min-w-0 scroll-mt-3 bg-muted/20 p-4"><AtEvaluation report={report} workspace={workspace} /></div>
      </div>
    </section>
  );
}
