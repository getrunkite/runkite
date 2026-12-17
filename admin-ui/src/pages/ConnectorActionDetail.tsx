import { adminConnectorRecordMatches, adminRecordScope, investigationIdentifier, investigationSourceHref, type AdminRecordScope } from "../lib/operationInvestigationPaths";
import { ConnectorActionRecord } from "../components/connector-action-record";
import { Link, useParams, useSearchParams } from "react-router";
import type { AdminConnectorActionDetail } from "../api/types";
import { useConnectorEvidence } from "../api/useConnectorEvidence";
import {
  connectorActionPath,
  connectorActionRunHref,
  connectorActionsHref,
  connectorApprovalQueueHref,
} from "../lib/connectorActions";
import { EvidenceRefresh } from "../components/connector-action-evidence";
import { DocsLink, ErrorState, PageHeader, supportPage } from "../components/common";
import { Skeleton } from "../components/ui/skeleton";
import { adminTenantQuery } from "../lib/adminPaths";
import { OperationInvestigationLink } from "../components/operation-investigation-link";

export function ConnectorActionDetail() {
  const { actionId } = useParams<{ actionId: string }>();
  const [params] = useSearchParams();
  const scope = adminRecordScope(actionId, params);
  return scope ? <ActionDetail key={JSON.stringify(scope)} scope={scope} /> : <ErrorState message="Invalid connector action ID or tenant selection." />;
}

function ActionDetail({ scope }: { scope: AdminRecordScope }) {
  const actionId = scope.id;
  const history = useConnectorEvidence<AdminConnectorActionDetail>(connectorActionPath(actionId) + adminTenantQuery(scope.tenant));
  if (history.loading && !history.data)
    return (
      <div className="space-y-4">
        <Skeleton className="h-16 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  const mismatch = history.data && !adminConnectorRecordMatches(scope, history.data);
  if (!history.data || mismatch || history.error)
    return (
      <div className="space-y-4">
        <Link to="/admin/connector-actions" className="text-primary hover:underline">
          ← Connector actions
        </Link>
        <ErrorState message={mismatch ? "The returned action does not match the selected record or tenant." : history.error || "No connector action was returned."} />
        <EvidenceRefresh refresh={history.reload} loading={history.loading} />
      </div>
    );
  const { action, run_available } = history.data;
  const runHref = connectorActionRunHref(action, run_available);
  const pendingQueueHref = connectorApprovalQueueHref(action.tenant_id, action.run_id);
  const pendingHref = investigationIdentifier(action.pending_action_id)
    ? investigationSourceHref({ kind: "pending-actions", id: action.pending_action_id, tenant: action.tenant_id }, "admin")
    : pendingQueueHref;
  return (
    <div className="space-y-4">
      <PageHeader
        title="Connector action"
        subtitle={
          <>
            <Link
              to={connectorActionsHref({ tenant_id: action.tenant_id, run_id: action.run_id })}
              className="text-primary hover:underline"
            >
              ← Retained history
            </Link>
            <span className="mx-2">·</span>
            <code className="break-all text-xs">{action.action_id}</code>
          </>
        }
        actions={
          <>
            <OperationInvestigationLink kind="connector-actions" id={action.action_id} tenant={action.tenant_id} />
            <DocsLink href={supportPage("connector-actions.html")}>Docs: connector actions →</DocsLink>
            <EvidenceRefresh refresh={history.reload} loading={history.loading} />
          </>
        }
      />
      {history.error && <ErrorState message={history.error} />}
      <ConnectorActionRecord data={history.data} runHref={runHref} pendingHref={pendingHref} pendingQueueHref={pendingQueueHref} />
    </div>
  );
}
