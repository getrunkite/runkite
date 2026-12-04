import { overlayAuthorityPresentation, parseOverlayAuthority } from "../lib/overlayAuthority";
import { postureTime } from "../lib/securityPosture";
import { Badge } from "./ui/badge";

function Identity({ label, value }: { label: string; value: string }) {
  return <div className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="mt-1 break-all font-mono text-xs">{value}</dd></div>;
}
export function OverlayAuthority({ value, historical = false, baseline = false }: { value: unknown; historical?: boolean; baseline?: boolean }) {
  const state = overlayAuthorityPresentation(value), authority = parseOverlayAuthority(value);
  return <div className="space-y-3 rounded-sm border border-border p-3">
    <h3 className="text-sm font-medium">{baseline ? "Captured baseline overlay identity" : "Reported applied overlay identity"}</h3>
    <Badge variant={state === "unknown" ? "warning" : "outline"}>{historical ? "Last reported: " : ""}{state === "sql_publication" ? "SQL publication identity on this process" : state === "content_only" ? "Content-only identity" : state === "not_reported" ? "Not reported" : "Unknown authority metadata"}</Badge>
    {state === "not_reported" && <p className="text-xs text-muted-foreground">No overlay authority metadata was reported. Generation binding cannot be inferred from the policy revision format or an older server response.</p>}
    {state === "unknown" && <p className="text-xs text-muted-foreground">The reported authority shape is unsupported or incomplete. No binding mode or generation can be inferred.</p>}
    {authority?.mode === "content_only" && <p className="text-xs text-muted-foreground">No durable SQL publication identity is attached to this snapshot. This can be a legacy or uninitialized ledger; it does not mean an empty policy.</p>}
    {authority?.mode === "sql_publication" && <dl className="grid gap-3 sm:grid-cols-2"><Identity label="Applied database lineage" value={authority.head.lineage_id} /><Identity label="Applied generation (exact decimal)" value={authority.head.generation} /><Identity label="Applied publication record" value={authority.head.publication_id} /><Identity label="Applied overlay content digest" value={authority.head.content_digest} /><Identity label="Applied rows fingerprint" value={authority.head.rows_fingerprint} /><Identity label="Recorded SQL commit time (UTC)" value={postureTime(authority.head.committed_at)!} /></dl>}
    <p className="text-xs text-muted-foreground">{baseline ? "This is the source evaluator's captured identity. Candidate results are hypothetical and mint no publication record. " : "This describes the responding process's applied snapshot. "}Commit time, last apply, successful SQL check and report sample are separate observations. This does not prove the latest SQL head, a fresh check or fleet application.</p>
  </div>;
}
