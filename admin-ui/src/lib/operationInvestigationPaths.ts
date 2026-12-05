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
