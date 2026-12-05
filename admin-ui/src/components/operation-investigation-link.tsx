import { Link } from "react-router";
import { investigationIdentifier, investigationTenant, operationInvestigationHref, type InvestigationSubjectKind } from "../lib/operationInvestigationPaths";

export function OperationInvestigationLink({ kind, id, tenant, review = false }: { kind: InvestigationSubjectKind; id: string; tenant: string; review?: boolean }) {
  if (!investigationIdentifier(id) || !investigationTenant(tenant)) return <span className="text-xs text-muted-foreground">Investigation unavailable for this record identity.</span>;
  return <Link to={operationInvestigationHref({ kind, id, tenant }, review ? "review" : "admin")} className="text-sm text-primary hover:underline">Investigate operation →</Link>;
}
