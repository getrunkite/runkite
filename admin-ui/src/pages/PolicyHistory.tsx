import { Link } from "react-router";
import type { PolicyHistoryHead, PolicyHistoryPair } from "../api/types";
import { usePolicyHistory } from "../api/usePolicyHistory";
import { policyHistoryActor } from "../lib/policyHistory";
import { postureTime } from "../lib/securityPosture";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../components/ui/table";

function Field({ name, value }: { name: string; value: string }) {
  return <div className="min-w-0"><dt className="text-xs text-muted-foreground">{name}</dt><dd className="mt-1 break-all font-mono text-xs">{value}</dd></div>;
}
function Head({ head }: { head: PolicyHistoryHead }) {
  return <dl className="grid gap-4 md:grid-cols-2"><Field name="Database lineage" value={head.lineage_id} /><Field name="Storage generation (exact decimal)" value={head.generation} /><Field name="Publication record ID" value={head.publication_id} /><Field name="Overlay content digest" value={head.content_digest} /><Field name="Rows fingerprint (includes row timestamps)" value={head.rows_fingerprint} /><Field name="Committed at (UTC)" value={postureTime(head.committed_at)!} /></dl>;
}
function Snapshot({ label, value }: { label: string; value: PolicyHistoryPair | null }) {
  return <div className="min-w-0"><h3 className="mb-2 text-sm font-medium">{label}</h3>{value === null ? <p className="text-sm text-muted-foreground">Not recorded. This does not mean an empty policy.</p> : <details><summary className="cursor-pointer text-sm text-muted-foreground">{value.grants.length} grants, {value.mandatory_hitl.length} mandatory HITL rows. View escaped JSON.</summary><pre className="mt-2 max-h-96 overflow-auto rounded-sm bg-muted/50 p-3 font-mono text-xs">{JSON.stringify(value, null, 2)}</pre></details>}</div>;
}

export function PolicyHistory() {
  const history = usePolicyHistory(), report = history.page, detail = history.detail;
  const error = history.failure === "access" ? "Admin access was denied. All global history, head and detail data have been cleared. Sign in again before loading history."
    : history.failure === "unsupported" ? "No supported history contract is available. Previous data has been cleared. Use a matching qualified server and supported SQL backend."
    : history.failure === "cursor" ? "The history cursor or database lineage is no longer valid. Load history manually from the first page. No automatic retry was made."
    : history.failure === "not_found" ? "That publication record was not found. No snapshot is available for this selection."
    : history.failure === "unavailable" ? "The bounded history read failed or timed out. Any retained list is a stale observation; selected detail has been cleared. No automatic retry or repair was made."
    : null;
  return <div className="space-y-4">
    <PageHeader title="Recorded policy changes" subtitle="Durable SQL overlay history. These durable records alone do not establish active runtime authority. A commit does not prove local or fleet application." actions={<><DocsLink href={supportPage("policy.html#recorded-policy-changes")}>Docs: history →</DocsLink><Button variant="outline" disabled={history.busy !== null} onClick={history.loadHistory}>{history.busy === "history" ? "Loading history..." : "Load history"}</Button></>} />
    <p className="text-sm text-muted-foreground">Explicit read-only requests. Loading does not initialize, repair or reload policy. History records cooperating upgraded writers; old binaries and direct SQL writes are not fenced by this page. Restore preparation is a separate explicit workflow; reading a record never restores it.</p>
    {error && <p role="alert" className="rounded-sm border border-warning/50 bg-warning/5 p-4 text-sm">{error}</p>}
    {history.stale && <p role="status" className="rounded-sm border border-warning/50 bg-warning/5 p-3 text-sm">Stale retained history. The latest durable head and current application state are unverified.</p>}
    {!report && <p className="text-sm text-muted-foreground">No supported history observation is loaded. Select Load history to read it.</p>}
    {report && <><Card><CardHeader><CardTitle className="text-base">Durable head at the server sample</CardTitle></CardHeader><CardContent className="space-y-4">
      <div className="flex flex-wrap gap-2"><Badge variant={report.state === "drift" ? "warning" : "outline"}>{report.state === "uninitialized" ? "Uninitialized" : report.state === "drift" ? "Drift detected" : "Recorded SQL history"}</Badge><Badge variant="outline">Storage observation only</Badge><Badge variant="outline">Does not authorize execution</Badge></div>
      <dl className="grid gap-4 md:grid-cols-2"><Field name="Source" value={report.source} /><Field name="Server sampled at (UTC)" value={postureTime(report.sampled_at)!} /><Field name="Page upper generation" value={report.page.upper_generation ?? "Not initialized"} /></dl>
      {report.head ? <Head head={report.head} /> : <p className="text-sm text-muted-foreground">No ledger baseline has been recorded. Existing policy rows or their authors cannot be inferred from an empty history.</p>}
      {report.state === "drift" && <p className="text-sm text-muted-foreground">Current SQL rows differ from the recorded head. Treat history coverage as incomplete and investigate untracked writes. This page performs no reconciliation.</p>}
      <p className="text-xs text-muted-foreground">The page upper generation stays fixed during cursor navigation even if the latest durable head advances. Commit time, sample time and active process observations answer different questions. Check <Link to="/admin/security-posture" className="text-primary underline">Security posture</Link> separately. This history read does not establish which generation a process applied.</p>
    </CardContent></Card>
    <Table><TableHeader><TableRow><TableHead>Generation</TableHead><TableHead>Recorded operation</TableHead><TableHead>Actor provenance</TableHead><TableHead>Committed at (UTC)</TableHead><TableHead>Archive</TableHead><TableHead>Detail</TableHead></TableRow></TableHeader><TableBody>{report.page.entries.map((entry) => <TableRow key={entry.head.publication_id}><TableCell className="font-mono text-xs">{entry.head.generation}</TableCell><TableCell><p className="text-sm">{entry.kind}</p><code className="break-all text-xs text-muted-foreground">{entry.head.publication_id}</code></TableCell><TableCell className="max-w-64 break-all text-xs">{policyHistoryActor(entry)}{entry.kind === "bootstrap" && <p className="text-muted-foreground">Baseline capture, not attribution of earlier rows.</p>}{entry.kind === "reconcile" && <p className="text-muted-foreground">Acknowledges observed content, not its original creator.</p>}</TableCell><TableCell className="text-xs">{postureTime(entry.head.committed_at)}</TableCell><TableCell className="text-xs">{entry.snapshot_state === "available" ? "Snapshot recorded" : "Metadata only"}</TableCell><TableCell><Button variant="outline" size="sm" disabled={history.busy === "history"} onClick={() => history.selectPublication(entry.head.publication_id)}>View record</Button></TableCell></TableRow>)}</TableBody></Table>
    {report.page.entries.length === 0 && report.state !== "uninitialized" && <p className="text-sm text-muted-foreground">No entries were returned for this bounded page. This is not proof that no policy changes occurred.</p>}
    <div className="flex gap-2"><Button variant="outline" disabled={!history.previousAvailable || history.busy !== null} onClick={history.previousPage}>Previous</Button><Button variant="outline" disabled={!report.page.next_cursor || history.busy !== null} onClick={history.nextPage}>Next</Button></div></>}
    {history.busy === "detail" && <p role="status" className="text-sm text-muted-foreground">Loading selected record...</p>}
    {detail && <Card><CardHeader><CardTitle className="text-base">Selected historical record</CardTitle><p className="text-xs text-muted-foreground">Historical SQL content only. Application-managed history is not tamper-proof evidence against a database administrator.</p></CardHeader><CardContent className="space-y-4"><Head head={detail.entry.head} /><dl className="grid gap-4 md:grid-cols-2"><Field name="Detail sampled at (UTC)" value={postureTime(detail.sampled_at)!} /><Field name="Operation" value={detail.entry.kind} /><Field name="Parent publication record" value={detail.entry.parent_publication_id ?? "Not recorded"} /><Field name="Operation ID" value={detail.entry.operation_id ?? "Not recorded"} /><Field name="Actor provenance" value={policyHistoryActor(detail.entry)} /><Field name="Authentication mode" value={detail.entry.actor.auth_mode === null ? "Not recorded" : JSON.stringify(detail.entry.actor.auth_mode)} /><Field name="Recorded reason" value={detail.entry.reason === null ? "Not recorded" : JSON.stringify(detail.entry.reason)} />{detail.entry.restore_from_publication_id && <Field name="Restored content source" value={detail.entry.restore_from_publication_id} />}</dl>
      {detail.entry.snapshot_state === "metadata_only" && <p className="text-sm text-muted-foreground">Metadata-only archive: {JSON.stringify(detail.entry.snapshot_reason)}. No before/after policy is inferred.</p>}
      <div className="grid gap-4 xl:grid-cols-2"><Snapshot label="Before" value={detail.before} /><Snapshot label="After" value={detail.after} /></div>
      <p className="text-xs text-muted-foreground">Legacy IDs, scopes and tools are shown as escaped strings without trimming or normalization. An absent snapshot is not an empty policy. Restore preparation validates the recorded After content against current limits and requires a fresh preview and conditional publication.</p>
      {detail.after !== null && detail.entry.snapshot_state === "available" && <Link to={`/admin/policy-publication?restore_from_publication_id=${encodeURIComponent(detail.entry.head.publication_id)}`} className="inline-flex rounded-sm border border-border px-3 py-2 text-sm text-primary underline">Prepare restore of this snapshot</Link>}
    </CardContent></Card>}
    <p className="text-sm text-muted-foreground">Use <Link to="/admin/policy-preview" className="text-primary underline">Policy preview</Link> for a separate detached comparison. Existing Grants/HITL forms still save immediately. Process-local generation binding is reported separately in Security posture. Use <Link to="/admin/policy-publication" className="text-primary underline">Policy publication</Link> for conditional full-set changes or a restore as a new generation. Fleet acknowledgements remain separate work.</p>
  </div>;
}
