import { useEffect, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router";
import { api } from "../api/client";
import { readInvestigation, type InvestigationReadState } from "../api/investigation-reader";
import type { InvestigationOriginalRun, OperationInvestigation as Report } from "../api/operation-investigation-types";
import { useAuth } from "../auth/AuthContext";
import { DocsLink, ErrorState, PageHeader, supportPage } from "../components/common";
import { EvidenceField } from "../components/connector-action-record";
import { InvestigationNextStep, InvestigationNotices } from "../components/operation-investigation-status";
import { Button } from "../components/ui/button";
import { InvestigationEvidenceExport, ReviewEvidenceExportAvailability } from "../components/evidence-export";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import { investigationReasons, investigationTime, parseOperationInvestigation } from "../lib/operationInvestigation";
import { investigationIdentifier, investigationKind, investigationSourceHref, investigationTenant, operationInvestigationPath, type InvestigationReference, type InvestigationWorkspace } from "../lib/operationInvestigationPaths";
import { investigationLabel as label, originalRunLink } from "../lib/operationTimeline";
import { OperatorTimeline } from "../components/operator-timeline";
import { reviewClient } from "../review/client";
import { useReview } from "../review/context";

const adminLoad = (path: string, signal: AbortSignal) => api.get<unknown>(path, signal);
const reviewLoad = async (path: string, signal: AbortSignal) => (await reviewClient.getWithMeta<unknown>(path, signal)).data;

export function OperationInvestigation() {
  const auth = useAuth();
  return <InvestigationPage workspace="admin" sessionScope={`${auth.status}:${auth.authRequired}`} tenant={null} />;
}
export function ReviewOperationInvestigation() {
  const { identity, revision } = useReview();
  return identity ? <InvestigationPage workspace="review" sessionScope={String(revision)} tenant={identity.tenant_id} /> : null;
}
function InvestigationPage({ workspace, sessionScope, tenant }: { workspace: InvestigationWorkspace; sessionScope: string; tenant: string | null }) {
  const { subjectKind, subjectId } = useParams<{ subjectKind: string; subjectId: string }>();
  const [params] = useSearchParams();
  const selected = params.getAll("tenant_id");
  const selectedTenant = workspace === "review" ? tenant : selected.length === 1 ? selected[0] : null;
  const reference = investigationKind(subjectKind) && investigationIdentifier(subjectId) && investigationTenant(selectedTenant)
    ? { kind: subjectKind, id: subjectId, tenant: selectedTenant } : null;
  const path = reference ? operationInvestigationPath(reference, workspace) : null;
  const scope = JSON.stringify([workspace, sessionScope, path, selectedTenant]);
  return <InvestigationRead key={scope} reference={reference} workspace={workspace} scope={scope} path={path} />;
}
function InvestigationRead({ reference, workspace, scope, path }: { reference: InvestigationReference | null; workspace: InvestigationWorkspace; scope: string; path: string | null }) {
  const [refresh, setRefresh] = useState(0);
  const [state, setState] = useState<InvestigationReadState<Report>>({ data: null, loading: Boolean(path), error: null });
  useEffect(() => {
    if (!path || !reference) return;
    const load = workspace === "review" ? reviewLoad : adminLoad;
    return readInvestigation((signal) => load(path, signal), (value) => parseOperationInvestigation(value, reference), setState);
    // The keyed scope contains the immutable reference and authentication revision.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [scope, refresh]);
  return <div className="space-y-4">
    {reference && <Link to={investigationSourceHref(reference, workspace)} className="text-sm text-primary hover:underline">← Original {reference.kind === "pending-actions" ? "approval" : "connector action"}</Link>}
    <PageHeader title="Operation investigation" subtitle={<><span>Follow one operation from review through its recorded attempts and recovery.</span>{reference && <span className="mt-1 block break-all font-mono text-xs">{reference.kind} / {reference.id}</span>}</>} actions={<><DocsLink href={supportPage("operation-investigation.html")}>Investigation guide →</DocsLink><Button variant="outline" disabled={!path || state.loading} onClick={() => { setState({ data: null, error: null, loading: true }); setRefresh((n) => n + 1); }}>Refresh</Button></>} />
    {!reference && <ErrorState message="A valid operation kind, record ID and tenant scope are required. Open investigation from an approval or connector-action detail. Admin requires exactly one explicit tenant; Review uses its verified session tenant." />}
    {state.error && <ErrorState message={state.error} />}
    {state.loading && <p role="status" className="text-sm text-muted-foreground">Reading bounded operation evidence...</p>}
    {state.data && <><InvestigationReport report={state.data} workspace={workspace} />{workspace === "admin" && reference ? <InvestigationEvidenceExport key={`${scope}:${refresh}`} reference={reference} onAccessLost={() => setState({ data: null, loading: false, error: "Investigation access is unavailable. Previously loaded evidence and prepared export bytes have been cleared. Sign in with the required permission and tenant scope." })} /> : <ReviewEvidenceExportAvailability />}</>}
    <p className="text-xs text-muted-foreground">Reads occur only when this view loads or you select Refresh. No provider check, policy evaluation, approval, dispatch or execution request is made.</p>
  </div>;
}

function RunObservation({ value, report, workspace }: { value: InvestigationOriginalRun; report: Report; workspace: InvestigationWorkspace }) {
  const href = originalRunLink(report, workspace, value);
  return <dl className="space-y-3 text-sm"><EvidenceField label="Original run">{label(value.state)}</EvidenceField><EvidenceField label="Recorded run status">{value.status ?? "Unavailable"}</EvidenceField><EvidenceField label="Current generation"><code>{value.current_generation ?? "Unavailable"}</code></EvidenceField><EvidenceField label="Attempt comparison">{label(value.attempt_state)}</EvidenceField><EvidenceField label="Recovery record">{label(value.recovery)}</EvidenceField>{href && <EvidenceField label="Verified run link"><Link to={href} className="text-primary hover:underline">Open original run instance →</Link></EvidenceField>}{workspace === "review" && <EvidenceField label="Conversation access">Conversation navigation is outside this Review workspace.</EvidenceField>}</dl>;
}

function InvestigationReport({ report, workspace }: { report: Report; workspace: InvestigationWorkspace }) {
  const op = report.operation;
  const source = (kind: InvestigationReference["kind"], id: string) => investigationSourceHref({ kind, id, tenant: report.tenant_id }, workspace);
  return <div className="space-y-4">
    <InvestigationNotices report={report} />
    <OperatorTimeline report={report} workspace={workspace} />
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
      <Card><CardHeader><CardTitle>Operation binding</CardTitle></CardHeader><CardContent><dl className="space-y-3 text-sm">
        <EvidenceField label="Tenant">{report.tenant_id}</EvidenceField><EvidenceField label="Ownership">{label(report.ownership)}</EvidenceField><EvidenceField label="Connector / tool">{op.connector}.{op.tool}</EvidenceField><EvidenceField label="Agent">{op.agent_id}</EvidenceField><EvidenceField label="Run / operation ID"><code>{op.run_id}</code></EvidenceField><EvidenceField label="Run instance"><code>{op.run_incarnation_id ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Recorded generation"><code>{op.generation}</code></EvidenceField><EvidenceField label="Argument digest"><code>{op.args_digest || "Not recorded"}</code></EvidenceField><EvidenceField label="Policy revision"><code>{op.policy_revision ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Target revision"><code>{op.target_revision ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Tool revision"><code>{op.tool_revision ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Evaluated at (UTC)">{investigationTime(report.evaluated_at)}</EvidenceField>
      </dl><p className="mt-4 text-xs text-muted-foreground">This safe tuple identifies recorded evidence. Arguments, free-text reasons, credentials, identities and conversation contents are excluded.</p></CardContent></Card>
      <Card><CardHeader><CardTitle>Original run observation</CardTitle></CardHeader><CardContent><RunObservation value={report.original_run} report={report} workspace={workspace} /></CardContent></Card>
    </div>
    <Card><CardHeader><CardTitle>Approval observation</CardTitle></CardHeader><CardContent className="space-y-4">
      {report.approval ? <><dl className="space-y-3 text-sm"><EvidenceField label="Approval record"><Link to={source("pending-actions", report.approval.id)} className="break-all font-mono text-xs text-primary hover:underline">{report.approval.id}</Link></EvidenceField><EvidenceField label="Recorded status">{label(report.approval.recorded_status)}</EvidenceField><EvidenceField label="Status at evaluation">{label(report.approval.effective_status)}</EvidenceField><EvidenceField label="Recorded reviews">{report.approval.approval_count} / {report.approval.required_approvals}</EvidenceField><EvidenceField label="Exclude requester">{report.approval.exclude_requester ? "Configured for this record" : "Not configured for this record"}</EvidenceField><EvidenceField label="Binding comparison">{label(report.approval.applicability.state)}</EvidenceField><EvidenceField label="Expiry observation">{label(report.approval.expiry)}</EvidenceField><EvidenceField label="Expires at (UTC)">{investigationTime(report.approval.expires_at)}</EvidenceField><EvidenceField label="Created at (UTC)">{investigationTime(report.approval.created_at)}</EvidenceField><EvidenceField label="Updated at (UTC)">{investigationTime(report.approval.updated_at)}</EvidenceField></dl>{report.approval.applicability.reason_codes.length > 0 && <ul className="list-disc space-y-1 pl-5 text-sm">{report.approval.applicability.reason_codes.map((reason) => <li key={reason}>{investigationReasons[reason]}</li>)}</ul>}</> : <p className="text-sm text-muted-foreground">No approval observation was returned. Check approval source coverage before drawing a conclusion.</p>}
      <p className="text-xs text-muted-foreground">Approval is separate from dispatch and response. An approved or consumed record does not prove a tool executed. Binding comparisons use local observations and do not grant current execution authority.</p>
    </CardContent></Card>
    <section className="space-y-4" aria-label="Independent connector attempts"><h2 className="text-lg font-medium">Independent connector attempts ({report.attempts.length})</h2>
      <p className="text-sm text-muted-foreground">Every attempt remains separate. The selected action appears first when it is the anchor. The timeline above orders the available timestamps across records.</p>
      {report.attempts.length === 0 && <p className="rounded-sm border border-border p-4 text-sm">No matching attempts were returned in this bounded read. This does not establish that no operation or external effect occurred.</p>}
      {report.attempts.map((attempt) => <Card key={attempt.action_id}><CardHeader><CardTitle>{label(attempt.evidence_state)}</CardTitle><Link to={source("connector-actions", attempt.action_id)} className="break-all font-mono text-xs text-primary hover:underline">{attempt.action_id} →</Link></CardHeader><CardContent className="space-y-4"><dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2"><EvidenceField label="Recorded state">{label(attempt.recorded_state)}</EvidenceField><EvidenceField label="Generation"><code>{attempt.generation}</code></EvidenceField><EvidenceField label="Record version"><code>{attempt.version}</code></EvidenceField><EvidenceField label="Dispatch ID"><code>{attempt.dispatch_id ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Response kind">{attempt.response_kind ?? "No response recorded"}</EvidenceField><EvidenceField label="HTTP status">{attempt.http_status ?? "Not recorded"}</EvidenceField><EvidenceField label="JSON-RPC code"><code>{attempt.rpc_error_code ?? "Not recorded"}</code></EvidenceField><EvidenceField label="Recorded at (UTC)">{investigationTime(attempt.created_at)}</EvidenceField><EvidenceField label="Updated at (UTC)">{investigationTime(attempt.updated_at)}</EvidenceField></dl><RunObservation value={attempt.original_run} report={report} workspace={workspace} /><InvestigationNextStep step={attempt.next_step} /><p className="text-xs text-muted-foreground">Record version is metadata versioning. A response, including HTTP 200, is not proof of a completed business effect.</p></CardContent></Card>)}
    </section>
    <Card><CardHeader><CardTitle>Source coverage and limits</CardTitle></CardHeader><CardContent><dl className="space-y-3 text-sm">{([['Approval record', report.coverage.approval], ['Related attempt scan', report.coverage.attempts], ['Original run read', report.coverage.original_run], ['Local policy snapshot', report.coverage.current_policy], ['Local target snapshot', report.coverage.current_target], ['Current tool schema', report.coverage.current_tool]] as const).map(([name, state]) => <EvidenceField key={name} label={name}>{label(state)}</EvidenceField>)}<EvidenceField label="Candidates observed">{report.coverage.candidates_observed} / {report.coverage.candidate_limit} maximum</EvidenceField><EvidenceField label="Attempts returned">{report.coverage.attempts_returned} / {report.coverage.attempt_limit} maximum</EvidenceField></dl><p className="mt-4 text-xs text-muted-foreground">Sources were read independently. A complete source read is not a complete history of every operation. The candidate and returned-attempt limits can omit retained evidence; Review never expands into another tenant or conversation contents.</p></CardContent></Card>
  </div>;
}
