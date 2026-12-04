import { useEffect, useRef, useState } from "react";
import { getCSRFToken } from "./client";
import { createPolicyPreviewController, emptyPolicyPreviewState } from "./policy-preview-controller";

export function usePolicyPreview() {
  const [state, setState] = useState(emptyPolicyPreviewState);
  const controller = useRef<ReturnType<typeof createPolicyPreviewController> | null>(null);
  useEffect(() => {
    controller.current = createPolicyPreviewController(setState, { csrf: getCSRFToken });
    return () => { controller.current?.stop(); controller.current = null; };
  }, []);
  return { ...state, loadSource: () => controller.current?.loadSource(), evaluate: () => controller.current?.evaluate(), editCandidate: (raw: string) => controller.current?.editCandidate(raw), editCases: (raw: string) => controller.current?.editCases(raw) };
}
