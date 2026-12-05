import { Link } from "react-router";
import type { PreviewOutcome, PreviewRowDiff } from "../api/types";
import { usePolicyPreview } from "../api/usePolicyPreview";
import { postureTime } from "../lib/securityPosture";
import { OverlayAuthority } from "../components/overlay-authority";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import { Label } from "../components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";

function Identity({ label, value }: { label: string; value: string }) {
  return <div className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="mt-1 break-all font-mono text-xs">{value}</dd></div>;
}
function RowDiff({ title, diff }: { title: string; diff: PreviewRowDiff }) {
  return <Card><CardHeader><CardTitle className="text-base">{title}</CardTitle></CardHeader><CardContent><dl className="grid gap-4 sm:grid-cols-3">{(["added", "removed", "changed"] as const).map((kind) => <div key={kind}><dt className="text-sm font-medium capitalize">{kind}: {diff[kind].length}</dt><dd className="mt-2 space-y-1 text-xs">{diff[kind].length === 0 ? "None" : diff[kind].map((id) => <code key={id} className="block break-all">{JSON.stringify(id)}</code>)}</dd></div>)}</dl></CardContent></Card>;
}
function Outcome({ value }: { value: PreviewOutcome }) {
  return <div className="space-y-1"><Badge variant={value.status === "indeterminate" ? "warning" : "outline"}>{value.status === "indeterminate" ? "Indeterminate" : `Logical ${value.effect}`}</Badge>
    {value.reason_code !== undefined && <p className="break-all text-xs">Reason: <code>{JSON.stringify(value.reason_code)}</code></p>}
    {value.rule_id !== undefined && <p className="break-all text-xs">Rule: <code>{JSON.stringify(value.rule_id)}</code></p>}
    <p className="text-xs text-muted-foreground">{value.remote_fixture ? "Declared remote fixture used" : "No remote fixture used"}</p>
  </div>;
}

export function PolicyPreview() {
  const preview = usePolicyPreview();
  const source = preview.source, result = preview.result, report = result?.preview;
  const error = preview.failure === "access" ? "Admin access or the session CSRF check was denied. Source, drafts and results have been cleared. Sign in again before loading a source."
    : preview.failure === "unsupported" ? "No supported preview contract was returned. Source, drafts and results have been cleared. Use a matching qualified server and load the source again."
    : preview.failure === "conflict" ? "The captured source changed or is unavailable. The result and source binding were cleared. Load source manually before evaluating again; no automatic retry was made."
    : preview.failure === "source_unavailable" ? "An enabled, supported and bounded active policy source is required. No source or result is available. Check the configured policy and preview source limits before manually loading again."
    : preview.failure === "invalid" ? preview.inputError ?? "The server rejected the preview input. Check the strict JSON shape, required IDs, limits and remote fixture revisions. No policy was applied by this preview."
    : preview.failure === "unavailable" ? "The preview request failed or exceeded its read limit/deadline. No result is available. This page does not retry automatically or apply policy."
    : null;
  const hasDraft = Boolean(source || preview.candidate || preview.cases);
  return <div className="space-y-4">
    <PageHeader title="Policy preview" subtitle="Compare the responding process's applied overlay pair with a proposed replacement. Preview only. Not published, not applied, and never execution authority." actions={<><DocsLink href={supportPage("policy.html#policy-preview")}>Docs: preview →</DocsLink><Button variant="outline" disabled={preview.busy !== null} onClick={preview.loadSource}>{preview.busy === "source" ? "Loading source..." : "Load source"}</Button></>} />
    <p className="text-sm text-muted-foreground">Load source replaces both editors and clears previous results. It reads the active process snapshot, not the latest SQL rows. Configuration baselines and predicates stay private and unchanged, bound by the source identity.</p>
    {error && <p role="alert" className="rounded-sm border border-warning/50 bg-warning/5 p-4 text-sm">{error}</p>}
    {!source && <p role="status" className="text-sm text-muted-foreground">No source is loaded. Evaluation is disabled until you explicitly load a source.{hasDraft ? " Draft text is kept for reference; copy it before Load source resets the editors." : ""}</p>}
    {source && <Card><CardHeader><CardTitle className="text-base">Captured source</CardTitle><p className="text-xs text-muted-foreground">A process-local snapshot as of the sample time. This is not a current SQL/fleet publication identity.</p></CardHeader><CardContent className="space-y-4">
      <dl className="grid gap-4 md:grid-cols-2">
        <Identity label="Source" value={source.source} /><Identity label="Capture process" value={source.instance_id} />
        <Identity label="Server sampled at (UTC)" value={postureTime(source.sampled_at)!} /><Identity label="Source digest" value={source.source_digest} />
        <Identity label="Active policy revision" value={source.policy_revision} /><Identity label="Applied overlay digest" value={source.overlay_digest} />
        <Identity label="Remote policy configured" value={source.remote_policy ? "Yes; reached calls need a declared fixture or remain indeterminate" : "No"} />
        <Identity label="Declared remote contract revision" value={source.remote_policy_revision || "No revision declared"} />
      </dl>
      <OverlayAuthority value={source.overlay_authority} baseline />
      <details><summary className="cursor-pointer text-sm text-muted-foreground">Read-only source projection JSON</summary><pre className="mt-2 max-h-72 overflow-auto rounded-sm bg-muted/50 p-3 font-mono text-xs">{JSON.stringify(source, null, 2)}</pre></details>
    </CardContent></Card>}
    {hasDraft && <Card><CardHeader><CardTitle className="text-base">Draft overlay replacement and fixture cases</CardTitle><p className="text-xs text-muted-foreground">Only grants and mandatory HITL change in this draft. Empty arrays remove that overlay layer, not the private configuration baseline. Editing either input invalidates the result and aborts its request.</p></CardHeader><CardContent className="space-y-4">
      <div className="grid gap-4 xl:grid-cols-2">
        <div className="space-y-2"><Label htmlFor="preview-candidate">Candidate overlay pair (raw JSON)</Label><textarea id="preview-candidate" aria-describedby="preview-input-help" className="min-h-80 w-full rounded-sm border border-input bg-background p-3 font-mono text-xs" spellCheck={false} autoComplete="off" maxLength={1 << 20} value={preview.candidate} onChange={(event) => preview.editCandidate(event.target.value)} /></div>
        <div className="space-y-2"><Label htmlFor="preview-cases">Declared fixture cases (raw JSON array)</Label><textarea id="preview-cases" aria-describedby="preview-input-help" className="min-h-80 w-full rounded-sm border border-input bg-background p-3 font-mono text-xs" spellCheck={false} autoComplete="off" maxLength={1 << 20} value={preview.cases} onChange={(event) => preview.editCases(event.target.value)} /></div>
      </div>
      <p id="preview-input-help" className="text-xs text-muted-foreground">The original JSON text is sent without numeric or identity normalization. The full request is limited to 1 MiB and 256 cases. Use synthetic arguments; case IDs and reason codes are reportable. Optional baseline_remote/candidate_remote objects declare a contract_revision and effect for that case. They do not contact or verify the remote PDP.</p>
      <Button disabled={!source || preview.busy !== null} onClick={preview.evaluate}>{preview.busy === "preview" ? "Evaluating preview..." : "Evaluate preview"}</Button>
    </CardContent></Card>}
    {result && report && <section aria-label="Policy preview result" className="space-y-4">
      <Card><CardHeader><CardTitle className="text-base">Preview result</CardTitle></CardHeader><CardContent className="space-y-4">
        <div className="flex flex-wrap gap-2"><Badge variant="outline">Preview only</Badge><Badge variant="outline">Not applied</Badge><Badge variant="outline">Does not authorize execution</Badge></div>
        <dl className="grid gap-4 md:grid-cols-2">
          <Identity label="Evaluation process" value={result.instance_id} /><Identity label="Server sampled at (UTC)" value={postureTime(result.sampled_at)!} />
          <Identity label="Bound source digest" value={report.source_digest} /><Identity label="Evaluation scope" value={report.evaluation_scope} />
          <Identity label="Baseline policy revision" value={report.baseline_policy_revision} /><Identity label="Candidate policy revision (hypothetical)" value={report.candidate_policy_revision} />
          <Identity label="Baseline overlay digest" value={report.baseline_overlay_digest} /><Identity label="Candidate overlay digest" value={report.candidate_overlay_digest} />
        </dl>
        <OverlayAuthority value={report.baseline_overlay_authority} baseline />
        <p className="text-xs text-muted-foreground">Candidate revision is hypothetical under this captured baseline. It is not the identity of a future durable publication.</p>
        <p className="text-xs text-muted-foreground">Omitted live gates: admission, audit persistence, credentials, tool execution and fleet rollout. These declared outcomes do not create runs, approvals or capabilities and do not prove future runtime authorization.</p>
      </CardContent></Card>
      <div className="grid gap-4 xl:grid-cols-2"><RowDiff title="Grant row diff" diff={report.diff.grants} /><RowDiff title="Mandatory HITL row diff" diff={report.diff.mandatory_hitl} /></div>
      <p className="text-xs text-muted-foreground">Row differences describe exact overlay content, not exhaustive security impact. {report.cases.length} declared case pairs are reported below. Indeterminate results are unresolved, not passes or allows.</p>
      <Table><TableHeader><TableRow><TableHead>Case ID</TableHead><TableHead>Baseline</TableHead><TableHead>Candidate</TableHead><TableHead>Comparison</TableHead></TableRow></TableHeader><TableBody>{report.cases.map((row) => <TableRow key={row.id}><TableCell className="max-w-52 break-all font-mono text-xs">{JSON.stringify(row.id)}</TableCell><TableCell><Outcome value={row.baseline} /></TableCell><TableCell><Outcome value={row.candidate} /></TableCell><TableCell className="text-xs">{row.baseline.status === "indeterminate" || row.candidate.status === "indeterminate" ? "Indeterminate comparison" : row.baseline.effect === row.candidate.effect ? "Same effect" : "Effect changed"}</TableCell></TableRow>)}</TableBody></Table>
    </section>}
    <p className="text-sm text-muted-foreground">Existing <Link to="/admin/grants" className="text-primary underline">Grants</Link> and <Link to="/admin/mandatory-hitl" className="text-primary underline">Mandatory HITL</Link> editors still save immediately. This detached preview does not gate those immediate writes. Use <Link to="/admin/policy-publication" className="text-primary underline">Policy publication</Link> for a separately confirmed conditional full-set publication or restore.</p>
  </div>;
}
