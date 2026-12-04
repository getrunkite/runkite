import { useEffect, useRef, useState } from "react";
import type { AdminPolicyHistoryDetail, AdminPolicyHistoryPage } from "./types";
import { createPolicyHistoryController } from "./policy-history-controller";
import type { PolicyHistoryReaderState } from "./policy-history-controller";
import { parsePolicyHistoryDetail, parsePolicyHistoryPage } from "../lib/policyHistory";

const emptyState: PolicyHistoryReaderState<AdminPolicyHistoryPage, AdminPolicyHistoryDetail> = { page: null, detail: null, selectedID: null, busy: null, failure: null, stale: false, previousAvailable: false };
export function usePolicyHistory() {
  const [state, setState] = useState(emptyState);
  const controller = useRef<ReturnType<typeof createPolicyHistoryController<AdminPolicyHistoryPage, AdminPolicyHistoryDetail>> | null>(null);
  useEffect(() => {
    controller.current = createPolicyHistoryController(setState, { parsePage: parsePolicyHistoryPage, parseDetail: (value, id, page) => parsePolicyHistoryDetail(value, id, page.page.entries.find((entry) => entry.head.publication_id === id)?.head), nextCursor: (page) => page.page.next_cursor ?? undefined });
    return () => { controller.current?.stop(); controller.current = null; };
  }, []);
  return { ...state, loadHistory: () => controller.current?.loadHistory(), nextPage: () => controller.current?.nextPage(), previousPage: () => controller.current?.previousPage(), selectPublication: (id: string) => controller.current?.selectPublication(id) };
}
