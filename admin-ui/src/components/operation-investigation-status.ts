import { createElement } from "react";
import type { InvestigationNextStep as NextStep, OperationInvestigation } from "../api/operation-investigation-types.ts";
import { investigationHasPartialReads, investigationHasUnknownOutcome, investigationNextSteps } from "../lib/operationInvestigation.ts";

const ownerLabels: Record<string, string> = { application: "Application owner", managed_caller: "Managed caller", operator: "Operator or reviewer", none: "No automatic execution step identified", unknown: "Ownership unknown" };

export function InvestigationNextStep({ step }: { step: NextStep }) {
  return createElement("section", { className: "space-y-2 rounded-sm border border-border p-4", "aria-label": "Advisory next step" },
    createElement("h3", { className: "text-sm font-medium" }, `Advisory owner: ${ownerLabels[step.owner] ?? "Ownership unknown"}`),
    createElement("p", { className: "text-sm" }, investigationNextSteps[step.code] ?? "Continuation guidance is unavailable."),
    createElement("p", { className: "text-xs text-muted-foreground" }, "Advisory only. This view grants no authority, records no approval and executes nothing."));
}

export function InvestigationNotices({ report }: { report: OperationInvestigation }) {
  return createElement("div", { className: "space-y-3" },
    investigationHasUnknownOutcome(report) ? createElement("p", { role: "alert", className: "rounded-sm border border-warning/60 bg-warning/5 p-4 text-sm" }, "An attempt has an unknown external outcome or recorded dispatch intent. The operation may have had an external effect. A response on another attempt does not resolve this uncertainty. Investigate downstream receipts before considering another execution.") : null,
    investigationHasPartialReads(report) ? createElement("p", { role: "status", className: "rounded-sm border border-warning/60 p-4 text-sm" }, "Some source reads are partial, missing, unavailable or unsupported. Inspect source coverage below. Missing evidence is not proof that nothing ran.") : null,
    createElement("p", { className: "text-sm text-muted-foreground" }, "This is a bounded, nontransactional snapshot of recorded metadata and local configuration comparisons. Recorded bindings that match do not establish current execution authority. Tool schema and external business effects are not checked."));
}
