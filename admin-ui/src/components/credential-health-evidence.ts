import { createElement } from "react";
import { BINDING_REGISTRATION_LABELS, parseCredentialLeaseHealth, RECORDED_TTL_LABELS, REVOCATION_EVIDENCE_LABELS } from "../lib/credentialHealth.ts";
import { postureTime } from "../lib/securityPosture.ts";

function row(label: string, value: string) {
  return createElement("div", { key: label, className: "min-w-0" },
    createElement("dt", { className: "text-xs text-muted-foreground" }, label),
    createElement("dd", { className: "mt-1 break-all text-sm" }, value));
}

/** Read-only and shared by tenant-scoped Admin and Review. Never initiates a provider probe. */
export function CredentialHealthEvidence({ health: raw, compact = false }: { health: unknown; compact?: boolean }) {
  const health = parseCredentialLeaseHealth(raw);
  const access = createElement("p", { className: "text-sm font-medium" }, "Scoped access: Unverified");
  if (!health) return createElement("section", { "aria-label": "Credential health evidence", className: "mt-3 space-y-2 rounded-sm border border-border p-3" },
    access,
    createElement("p", { className: "text-sm text-muted-foreground" }, "Health evidence unavailable"),
    createElement("p", { className: "text-xs text-muted-foreground" }, "Lifecycle state, recorded TTL and metadata update time do not establish successful provider access."));
  const rows = [
    row("Binding registration", BINDING_REGISTRATION_LABELS[health.binding_registration.state]),
    row("Recorded TTL", RECORDED_TTL_LABELS[health.recorded_ttl.state]),
    row("Revocation evidence", REVOCATION_EVIDENCE_LABELS[health.revocation.state]),
  ];
  if (!compact) rows.push(
    row("Projection evaluated at (UTC)", postureTime(health.evaluated_at)!),
    row("Projection scope", "Serving replica only"),
    row("Recorded binding revision registered", health.binding_registration.recorded_revision_registered ? "Yes, on this replica" : "No, on this replica"),
    row("Active binding revision on this replica", health.binding_registration.active_revision ?? "Not reported"),
    row("Recorded provider kind", health.provider_reference.kind === "vault_database" ? "Vault database" : "Unreported"),
    row("Recorded provider revision", health.provider_reference.revision ?? "Not reported"),
    row("Scoped access checked at", "No scoped check recorded"),
    row("Scoped access valid until", "Not established"),
  );
  return createElement("section", { "aria-label": "Credential health evidence", className: "mt-3 space-y-3 rounded-sm border border-border p-3" },
    access,
    createElement("dl", { className: `grid gap-3 ${compact ? "sm:grid-cols-3" : "sm:grid-cols-2"}` }, rows),
    createElement("p", { className: "text-xs text-muted-foreground" }, compact
      ? "Metadata projection only. Registered configuration, recorded TTL and revocation history do not verify scoped access."
      : "This projection reads lifecycle records and configuration registered on the serving replica. Recorded TTL is historical lease metadata, not a provider lookup. Evaluation time is not a provider check. No scoped access check or fleet-wide configuration agreement is established."));
}
