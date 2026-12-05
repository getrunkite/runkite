import { useContext } from "react";
import { PublicationContext } from "./policy-publication-context";

export function usePolicyPublication() {
  const context = useContext(PublicationContext);
  if (!context) throw new Error("Policy publication requires its authenticated Admin provider.");
  const { state, controller } = context;
  return { ...state,
    loadSource: (restoreID: string | null = null) => controller.current?.loadSource(restoreID),
    editCandidate: (value: string) => controller.current?.editCandidate(value),
    normalizeCandidate: () => controller.current?.normalizeCandidate(),
    editCases: (value: string) => controller.current?.editCases(value),
    editReason: (value: string) => controller.current?.editReason(value),
    confirm: (value: boolean) => controller.current?.confirm(value),
    evaluate: () => controller.current?.evaluate(), publish: () => controller.current?.publish(), retry: () => controller.current?.retry(),
    finishManualReconciliation: () => controller.current?.finishManualReconciliation(),
  };
}
