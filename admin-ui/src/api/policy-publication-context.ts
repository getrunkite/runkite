import { createContext, type RefObject } from "react";
import type { createPolicyPublicationController, PolicyPublicationState } from "./policy-publication-controller";
export const PublicationContext = createContext<{ state: PolicyPublicationState; controller: RefObject<ReturnType<typeof createPolicyPublicationController> | null> } | null>(null);
