export type InvestigationSubjectKind = "pending-actions" | "connector-actions";
export type InvestigationWorkspace = "admin" | "review";

export interface InvestigationReference {
  kind: InvestigationSubjectKind;
  id: string;
  tenant: string;
}

export function investigationKind(value: unknown): value is InvestigationSubjectKind {
  return value === "pending-actions" || value === "connector-actions";
}

export function investigationIdentifier(value: unknown): value is string {
  if (typeof value !== "string" || !value.trim() || value === "." || value === ".." || /[\\/\p{Cc}]/u.test(value)) return false;
  for (const scalar of value) if (scalar.length === 1 && scalar.charCodeAt(0) >= 0xd800 && scalar.charCodeAt(0) <= 0xdfff) return false;
  return new TextEncoder().encode(value).length <= 256;
}

export function investigationTenant(value: unknown): value is string {
  if (typeof value !== "string" || !value.trim() || new TextEncoder().encode(value).length > 255 || /\p{Cc}/u.test(value)) return false;
  for (const scalar of value) if (scalar.length === 1 && scalar.charCodeAt(0) >= 0xd800 && scalar.charCodeAt(0) <= 0xdfff) return false;
  return true;
}

export function operationInvestigationPath(reference: InvestigationReference, workspace: InvestigationWorkspace): string {
  if (!investigationKind(reference.kind) || !investigationIdentifier(reference.id) || !investigationTenant(reference.tenant)) throw new Error("Invalid investigation reference.");
  const path = `/operation-investigations/${reference.kind}/${encodeURIComponent(reference.id)}`;
  return workspace === "review" ? path : `${path}?${new URLSearchParams({ tenant_id: reference.tenant })}`;
}

export function operationInvestigationHref(reference: InvestigationReference, workspace: InvestigationWorkspace = "admin"): string {
  return `${workspace === "review" ? "/admin/review" : "/admin"}${operationInvestigationPath(reference, workspace)}`;
}

export function investigationSourceHref(reference: InvestigationReference, workspace: InvestigationWorkspace): string {
  operationInvestigationPath(reference, workspace);
  const base = workspace === "review" ? "/admin/review" : "/admin";
  const kind = reference.kind === "pending-actions" ? "pending" : "connector-actions";
  return `${base}/${kind}/${encodeURIComponent(reference.id)}${workspace === "admin" ? `?${new URLSearchParams({ tenant_id: reference.tenant })}` : ""}`;
}

export interface AdminRecordScope {
  id: string;
  tenant?: string;
}

// List links can omit tenant_id. An explicit tenant must be unambiguous.
export function adminRecordScope(id: string | undefined, params: URLSearchParams): AdminRecordScope | null {
  if (!investigationIdentifier(id)) return null;
  const tenants = params.getAll("tenant_id");
  if (!tenants.length) return { id };
  return tenants.length === 1 && investigationTenant(tenants[0]) ? { id, tenant: tenants[0] } : null;
}

export function adminApprovalMatches(scope: AdminRecordScope, approval: {
  id: string; tenant_id: string; approvals?: { pending_action_id: string }[];
}): boolean {
  return approval?.id === scope.id && investigationTenant(approval.tenant_id)
    && (scope.tenant === undefined || approval.tenant_id === scope.tenant)
    && (approval.approvals === undefined || (Array.isArray(approval.approvals)
      && approval.approvals.every((vote) => vote?.pending_action_id === scope.id)));
}

export function adminConnectorRecordMatches(scope: AdminRecordScope, record: {
  action: { action_id: string; tenant_id: string }; events: { action_id: string; tenant_id: string }[];
}): boolean {
  const action = record?.action;
  return action?.action_id === scope.id && investigationTenant(action.tenant_id)
    && (scope.tenant === undefined || action.tenant_id === scope.tenant)
    && Array.isArray(record.events)
    && record.events.every((event) => event?.action_id === scope.id && event.tenant_id === action.tenant_id);
}
