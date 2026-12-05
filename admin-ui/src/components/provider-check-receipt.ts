import { createElement } from "react";
import type { CredentialProviderCheckResult } from "../api/types.ts";
import { providerCheckOutcome, providerReceiptApplicability } from "../lib/providerCheck.ts";
import { postureTime } from "../lib/securityPosture.ts";

const selfLabels = {
  not_checked: "Not checked",
  accepted: "Captured token accepted for self-lookup",
  denied: "Self-lookup denied",
  unavailable: "Self-lookup unavailable",
  malformed: "Self-lookup response unsupported or malformed",
  limited_use: "Limited-use token reported; further checks withheld",
  unsupported_token: "Unsupported token type reported; further checks withheld",
} as const;
const capabilityLabels = { not_observed: "Not observed", reported_present: "Reported present", reported_missing: "Reported missing" } as const;
function field(label: string, value: string) {
  return createElement("div", { key: label, className: "min-w-0" }, createElement("dt", { className: "text-xs text-muted-foreground" }, label), createElement("dd", { className: "mt-1 break-all text-sm" }, value));
}

/** The receipt is historical provider-management evidence, never a database access result. */
export function ProviderCheckReceipt({ result, now = Date.now() }: { result: CredentialProviderCheckResult; now?: number }) {
  const receipt = result.receipt;
  if (!receipt) return null;
  const applicability = providerReceiptApplicability(receipt, now);
  const ageLabel = applicability === "expired" ? receipt.applicability === "expired" ? "Verifier marked evidence expired" : "Evidence age bound elapsed" : applicability === "superseded" ? "Snapshot superseded during the check" : applicability === "unknown" ? "Evidence age unavailable" : "Historical snapshot only";
  const rows = [
    field("Provider check outcome", providerCheckOutcome(receipt.reason_code)),
    field("Self-lookup", selfLabels[receipt.self_lookup]),
    field("Evidence applicability", ageLabel),
    field("Capability: issue credential (read)", capabilityLabels[receipt.capabilities.issue]),
    field("Capability: look up lease metadata (update)", capabilityLabels[receipt.capabilities.lease_lookup]),
    field("Capability: renew lease (update)", capabilityLabels[receipt.capabilities.renew]),
    field("Capability: revoke lease (update)", capabilityLabels[receipt.capabilities.revoke]),
    field("Audit recording", result.audit_state === "recorded" ? "Recorded" : result.audit_state === "not_started" ? "Not started" : "Unconfirmed; the provider check may have completed"),
    field("Scope", "Historical observation from the serving replica"),
    field("Serving context at response", result.serving_context === "superseded" ? "Serving manager changed" : "No serving-manager replacement observed"),
    field("Started at (UTC)", postureTime(receipt.started_at)!),
    field("Completed at (UTC)", postureTime(receipt.completed_at)!),
    field("Evidence age bound (UTC)", receipt.evidence_expires_at ? postureTime(receipt.evidence_expires_at)! : "No bound established"),
    field("Check receipt ID", receipt.check_id),
    field("Captured snapshot ID", receipt.snapshot_id),
    field("Recorded binding revision", receipt.binding_revision),
    field("Verification profile revision", receipt.profile_revision),
  ];
  return createElement("section", { "aria-label": "Provider check receipt", className: "space-y-3 rounded-sm border border-border p-4" },
    createElement("h3", { className: "text-sm font-medium" }, "Provider check receipt"),
    createElement("p", { className: "text-sm font-medium" }, "Database access: Unverified"),
    result.serving_context === "superseded" ? createElement("p", { role: "alert", className: "text-sm text-warning" }, "Serving configuration changed before this response. This immutable audited receipt describes the earlier captured configuration, not the current serving manager. Its recorded applicability and provider observations have not been rewritten.") : null,
    result.audit_state === "unconfirmed" ? createElement("p", { role: "alert", className: "text-sm text-warning" }, "Audit recording was not confirmed. This is not proof the provider check failed or was never run. No automatic retry was made.") : null,
    createElement("dl", { className: "grid gap-3 sm:grid-cols-2" }, rows),
    createElement("p", { className: "text-xs text-muted-foreground" }, "Capabilities are Vault-reported permissions for four fixed operations, not execution of those operations or proof of database access. Missing and unobserved permissions differ."),
    createElement("p", { className: "text-xs text-muted-foreground" }, "This immutable receipt describes the captured token and profile at check time. Its age bound is at most 60 seconds, not a promise that the current token still works. External token rotation or policy changes after completion are undetectable from this receipt."));
}
