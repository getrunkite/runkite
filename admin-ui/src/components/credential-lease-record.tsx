import { Link } from "react-router";
import type { CredentialLease } from "../api/types";
import { DocsLink, supportPage } from "./common";
import { CredentialHealthEvidence } from "./credential-health-evidence";
import { EvidenceField } from "./connector-action-record";
import { leaseStateLabel, leaseTime } from "../lib/securityRecords";
import { Badge } from "./ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "./ui/card";

export function CredentialLeaseRecord({ record, review = false }: { record: CredentialLease; review?: boolean }) {
  const actionHref = `${review ? "/admin/review" : "/admin"}/connector-actions/${encodeURIComponent(record.owner.action_id)}`;
  return <Card><CardHeader><CardTitle className="flex flex-wrap items-center gap-3">Credential lease <Badge variant="outline">Lifecycle: {leaseStateLabel(record.state)}</Badge></CardTitle><DocsLink href={supportPage("credential-health.html")}>Docs: credential evidence →</DocsLink></CardHeader><CardContent className="space-y-4">
    <p className="text-sm text-muted-foreground">Recorded lifecycle metadata, separate from provider access verification. Credential values and protected cleanup handles are not displayed. Unknown states require investigation and do not prove revocation or non-issuance.</p>
    <CredentialHealthEvidence health={record.health} />
    <dl className="space-y-3 text-sm">
      <EvidenceField label="Lease reference"><code className="text-xs">{record.lease_ref}</code></EvidenceField>
      {record.vault_issue_request_id && <EvidenceField label="Vault issuance request ID"><code className="text-xs">{record.vault_issue_request_id}</code></EvidenceField>}
      {record.vault_last_renew_request_id && <EvidenceField label="Vault latest renewal request ID"><code className="text-xs">{record.vault_last_renew_request_id}</code></EvidenceField>}
      <EvidenceField label="Tenant">{record.owner.tenant_id}</EvidenceField><EvidenceField label="Binding">{record.binding_id}</EvidenceField><EvidenceField label="Binding revision"><code className="text-xs">{record.binding_revision}</code></EvidenceField>
      <EvidenceField label="Action"><Link to={actionHref} className="font-mono text-xs text-primary hover:underline">{record.owner.action_id}</Link></EvidenceField>
      <EvidenceField label="Original run"><code className="text-xs">{record.owner.run_id}</code></EvidenceField><EvidenceField label="Run instance"><code className="text-xs">{record.owner.run_incarnation_id}</code></EvidenceField><EvidenceField label="Owner attempt generation">{record.owner.generation}</EvidenceField><EvidenceField label="Trusted consumer">{record.owner.consumer_id}</EvidenceField>
      <EvidenceField label="Recorded lease expiry">{leaseTime(record.expires_at)}</EvidenceField><EvidenceField label="Recorded granted TTL">{record.granted_ttl_seconds} seconds</EvidenceField><EvidenceField label="Recorded renewable flag">{record.renewable ? "Yes, subject to current owner authority and provider response" : "No"}</EvidenceField>
      <EvidenceField label="Cleanup requested">{record.cleanup_requested ? "Yes. A request does not prove provider revocation." : "No"}</EvidenceField><EvidenceField label="Consumer invocation intent recorded">{leaseTime(record.use_started_at)}</EvidenceField><EvidenceField label="Operation deadline">{leaseTime(record.operation_deadline)}</EvidenceField>
      <EvidenceField label="Reason code"><code className="text-xs">{record.reason_code || "Not recorded"}</code></EvidenceField><EvidenceField label="Metadata/CAS version">{record.version}</EvidenceField><EvidenceField label="Metadata created">{leaseTime(record.created_at)}</EvidenceField><EvidenceField label="Metadata updated">{leaseTime(record.updated_at)}</EvidenceField>
    </dl>
    <p className="text-xs text-muted-foreground">Metadata version is not a credential generation. Consumer invocation intent does not prove successful access, and metadata update time is not a provider check. This record remains tied to the original run instance and attempt. Revocation does not undo external effects or terminate every existing database session.</p>
  </CardContent></Card>;
}
