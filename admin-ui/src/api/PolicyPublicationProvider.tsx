import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useLocation } from "react-router";
import { createPolicyPublicationController, emptyPolicyPublicationState } from "./policy-publication-controller";
import { getCSRFToken } from "./client";
import { PublicationContext } from "./policy-publication-context";

type Controller = ReturnType<typeof createPolicyPublicationController>;

/** Keeps an unresolved operation across Admin routes, but never across sign-out. */
export function PolicyPublicationProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState(emptyPolicyPublicationState);
  const controller = useRef<Controller | null>(null), location = useLocation();
  useEffect(() => {
    controller.current = createPolicyPublicationController(setState, { csrf: getCSRFToken });
    return () => { controller.current?.stop(); controller.current = null; };
  }, []);
  const unresolved = state.pending !== null || state.unresolvedOperationID !== null;
  useEffect(() => {
    if (!unresolved) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [unresolved]);
  return <PublicationContext.Provider value={{ state, controller }}>{children}
    {unresolved && location.pathname.replace(/\/+$/, "") !== "/admin/policy-publication" && <aside role="status" className="fixed right-4 bottom-4 z-50 max-w-md rounded-sm border border-warning bg-background p-4 text-sm shadow-lg">A policy publication still needs reconciliation. Its operation is retained only in this authenticated browser session. <Link to="/admin/policy-publication" className="text-primary underline">Return to publication recovery</Link> before creating another operation or signing out.</aside>}
  </PublicationContext.Provider>;
}
