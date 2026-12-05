import { useEffect, useRef, useState } from "react";
import { createEvidencePreparation, readEvidenceExport, type EvidencePreparation } from "../api/evidence-export";
import { evidenceReasonLabels, parseEvidenceExport, saveEvidenceExport, type PreparedEvidenceExport } from "../lib/evidenceExport";
import type { InvestigationReference } from "../lib/operationInvestigationPaths";
import { investigationTime } from "../lib/operationInvestigation";
import { Button } from "./ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "./ui/card";
import { DocsLink, supportPage } from "./common";

export function InvestigationEvidenceExport({ reference, onAccessLost }: { reference: InvestigationReference; onAccessLost: () => void }) {
  const [state, setState] = useState<EvidencePreparation<PreparedEvidenceExport>>({ loading: false, evidence: null, error: null });
  const preparation = useRef<ReturnType<typeof createEvidencePreparation<PreparedEvidenceExport>> | null>(null);
  useEffect(() => {
    const owner = createEvidencePreparation((signal) => readEvidenceExport(reference, signal), (bytes) => parseEvidenceExport(bytes, reference), setState, onAccessLost);
    preparation.current = owner;
    return () => { if (preparation.current === owner) preparation.current = null; owner.dispose(); };
    // The parent keys this component to its immutable reference and auth scope.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const evidence = state.evidence;
  const integrityAvailable = typeof globalThis.crypto?.subtle?.digest === "function";
  const save = () => {
    if (!evidence) return;
    saveEvidenceExport(evidence, {
      createURL: (blob) => URL.createObjectURL(blob), revokeURL: (url) => URL.revokeObjectURL(url),
      saveURL: (url, filename) => { const link = document.createElement("a"); link.href = url; link.download = filename; link.click(); },
      later: (action) => { setTimeout(action, 1000); },
    });
  };
  return <Card><CardHeader><CardTitle>Scoped evidence file</CardTitle></CardHeader><CardContent className="space-y-4">
    <p className="text-sm">Prepare a fresh, read-only collection for this tenant and exact investigation. This single batch includes the bounded investigation and allowed connector-event metadata. General audit, credential leases, conversations, provider receipts and delivery state are excluded.</p>
    <p className="break-all font-mono text-xs text-muted-foreground">Tenant: {reference.tenant} · {reference.kind} / {reference.id}</p>
    <div className="flex flex-wrap gap-2"><Button type="button" variant="outline" disabled={state.loading || !integrityAvailable} onClick={() => preparation.current?.prepare()}>{state.loading ? "Preparing evidence..." : "Prepare evidence"}</Button>{state.loading && <Button type="button" variant="outline" onClick={() => preparation.current?.clear()}>Cancel preparation</Button>}{evidence && <><Button type="button" onClick={save}>{evidence.terminal.collection_complete ? "Save checked collection" : "Save partial collection"}</Button><Button type="button" variant="outline" onClick={() => preparation.current?.clear()}>Clear prepared file</Button></>}</div>
    {!integrityAvailable && <p role="alert" className="rounded-sm border border-warning/60 p-3 text-sm">Byte-integrity checks require HTTPS or a local loopback origin. Open this Admin page in a secure browser context before preparing a file.</p>}
    {state.error && <p role="alert" className="rounded-sm border border-warning/60 p-3 text-sm">{state.error}</p>}
    {state.loading && <p role="status" className="text-sm text-muted-foreground">Reading one bounded batch. The file remains unavailable until its entire body and terminal record pass scope, format and byte-integrity checks.</p>}
    {evidence && <div className="space-y-3 rounded-sm border border-border p-4">
      <p role={evidence.terminal.collection_complete ? "status" : "alert"} className="text-sm font-medium">{evidence.terminal.collection_complete ? "Collection finished within its declared source bounds." : "Partial collection. Retained metadata is incomplete."} Complete historical evidence is not claimed.</p>
      <dl className="grid gap-3 text-sm sm:grid-cols-2"><div><dt className="text-muted-foreground">Event window</dt><dd>Retained beginning not specified; before {investigationTime(evidence.manifest.window_end)}</dd></div><div><dt className="text-muted-foreground">Collection finished (UTC)</dt><dd>{investigationTime(evidence.terminal.completed_at)}</dd></div><div><dt className="text-muted-foreground">Sources read completely</dt><dd>{evidence.terminal.sources_complete} / {evidence.terminal.sources_declared}</dd></div><div><dt className="text-muted-foreground">Events retained</dt><dd>{evidence.terminal.events_returned} / 1,000 maximum; 200 per action</dd></div><div><dt className="text-muted-foreground">File size</dt><dd>{evidence.bytes.byteLength.toLocaleString()} / 1,048,576 bytes maximum</dd></div><div><dt className="text-muted-foreground">Ordering</dt><dd>Investigation attempt order, then each action's sequence. No global chronology.</dd></div></dl>
      {evidence.terminal.reason_codes.length > 0 && <ul className="list-disc space-y-1 pl-5 text-sm">{evidence.terminal.reason_codes.map((code) => <li key={code}>{evidenceReasonLabels[code]}</li>)}</ul>}
      <p className="break-all font-mono text-xs text-muted-foreground">Prefix SHA-256: {evidence.terminal.prefix_sha256}</p>
      <p className="text-xs text-muted-foreground">The digest checks the exact bytes before the terminal record. It is not independent attestation, execution authority or proof of business success. Late commits and pruning can change another collection.</p>
    </div>}
    <p className="text-xs text-muted-foreground">Limits: 1 MiB, 1,000 events, 200 events per action, 20 action sources and the existing 100-candidate investigation scan. No cursor, time-filter override or automatic batch is supported. Prepare obtains fresh server authorization. A prepared file is an in-memory collection authorized at capture time, not proof of continuous permission. Prepared metadata clears on known access loss or navigation. A file you save remains on your device after sign-out and can contain sensitive identifiers.</p>
    <DocsLink href={supportPage("evidence-export.html")}>Docs: scoped evidence export →</DocsLink>
  </CardContent></Card>;
}

export function ReviewEvidenceExportAvailability() {
  return <p className="rounded-sm border border-border p-4 text-sm text-muted-foreground">Evidence file preparation is currently available only to verified deployment-wide administrators. This tenant Review view keeps its existing metadata access. Reviewer export requires a separately qualified field-level contract. <DocsLink href={supportPage("evidence-export.html")}>Export scope and limits →</DocsLink></p>;
}
