import { Navigate, Route, Routes, useLocation } from "react-router";
import { ReviewApp } from "./review/ReviewApp";
import { isReviewRoute } from "./review/contracts";
import { Loader2 } from "lucide-react";
import { AuthProvider, useAuth } from "./auth/AuthContext";
import { Layout } from "./components/Layout";
import { Login } from "./pages/Login";
import { Overview } from "./pages/Overview";
import { Agents } from "./pages/Agents";
import { AgentDetail } from "./pages/AgentDetail";
import { Registry } from "./pages/Registry";
import { RegistryEntry } from "./pages/RegistryEntry";
import { registryEntryRoutes } from "./lib/registryEntryRoutes";
import { Threads } from "./pages/Threads";
import { ThreadDetail } from "./pages/ThreadDetail";
import { Runs } from "./pages/Runs";
import { RunDetail } from "./pages/RunDetail";
import { Connectors } from "./pages/Connectors";
import { SecurityPosture } from "./pages/SecurityPosture";
import { PolicyPreview } from "./pages/PolicyPreview";
import { PolicyHistory } from "./pages/PolicyHistory";
import { PolicyPublication } from "./pages/PolicyPublication";
import { PolicyPublicationProvider } from "./api/PolicyPublicationProvider";
import { Cron } from "./pages/Cron";
import { Webhooks } from "./pages/Webhooks";
import { PolicyGrants } from "./pages/PolicyGrants";
import { CredentialLeases, CredentialLeaseDetail } from "./pages/CredentialLeases";
import { ActionDeliveries } from "./pages/ActionDeliveries";
import { PendingActionDetail } from "./pages/PendingActionDetail";
import { PendingActions } from "./pages/PendingActions";
import { KillSwitches } from "./pages/KillSwitches";
import { BreakGlass } from "./pages/BreakGlass";
import { MandatoryHITL } from "./pages/MandatoryHITL";
import { Audit } from "./pages/Audit";
import { ConnectorActions } from "./pages/ConnectorActions";
import { ConnectorActionDetail } from "./pages/ConnectorActionDetail";
import { OperationInvestigation } from "./pages/OperationInvestigation";
import { Spend } from "./pages/Spend";
import { ModelGateway } from "./pages/ModelGateway";
import { ApprovalEvidence } from "./pages/ApprovalEvidence";
import { CodingActivity } from "./pages/CodingActivity";
import { TryAgent } from "./pages/TryAgent";
import { ErrorBoundary } from "./components/ErrorBoundary";

function Gate() {
  const { status } = useAuth();

  if (status === "checking") {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3 bg-background text-foreground">
        <div className="flex size-11 items-center justify-center rounded-sm border border-primary bg-background font-mono text-xs font-bold tracking-wider text-primary">
          RK
        </div>
        <div className="flex items-center gap-2 text-sm text-muted-foreground">
          <Loader2 className="size-3.5 animate-spin" />
          Connecting to control plane...
        </div>
      </div>
    );
  }

  if (status === "unauthenticated") {
    return <Login />;
  }

  return (
    <PolicyPublicationProvider><Routes>
      <Route path="/admin" element={<Layout />}>
        <Route index element={<Overview />} />
        <Route path="agents" element={<Agents />} />
        <Route path="agents/:agentId" element={<AgentDetail />} />
        <Route path="registry" element={<Registry />} />
        {registryEntryRoutes.map(({ path, mode }) => (
          <Route key={path} path={path} element={<RegistryEntry mode={mode} />} />
        ))}
        <Route path="threads" element={<Threads />} />
        <Route path="threads/:threadId" element={<ThreadDetail />} />
        <Route path="runs" element={<Runs />} />
        <Route path="runs/:runId" element={<RunDetail />} />
        <Route path="connectors" element={<Connectors />} />
        <Route path="security-posture" element={<SecurityPosture />} />
        <Route path="policy-preview" element={<PolicyPreview />} />
        <Route path="policy-history" element={<PolicyHistory />} />
        <Route path="policy-publication" element={<PolicyPublication />} />
        <Route path="cron" element={<Cron />} />
        <Route path="webhooks" element={<Webhooks />} />
        <Route path="grants" element={<PolicyGrants />} />
        <Route path="mandatory-hitl" element={<MandatoryHITL />} />
        <Route path="pending" element={<PendingActions />} />
        <Route path="pending/:pendingId" element={<PendingActionDetail />} />
        <Route path="credential-leases" element={<CredentialLeases />} />
        <Route path="credential-leases/:leaseRef" element={<CredentialLeaseDetail />} />
        <Route path="action-deliveries" element={<ActionDeliveries />} />
        <Route path="kill" element={<KillSwitches />} />
        <Route path="break-glass" element={<BreakGlass />} />
        <Route path="audit" element={<Audit />} />
        <Route path="connector-actions" element={<ConnectorActions />} />
        <Route path="connector-actions/:actionId" element={<ConnectorActionDetail />} />
        <Route path="operation-investigations/:subjectKind/:subjectId" element={<OperationInvestigation />} />
        <Route path="spend" element={<Spend />} />
        <Route path="try" element={<TryAgent />} />
        <Route path="model-gateway" element={<ModelGateway />} />
        <Route path="approval-evidence" element={<ApprovalEvidence />} />
        <Route path="coding-activity" element={<CodingActivity />} />
      </Route>
      <Route path="*" element={<Navigate to="/admin" replace />} />
    </Routes></PolicyPublicationProvider>
  );
}

export default function App() {
  const location = useLocation();
  return (
    <ErrorBoundary>
      {isReviewRoute(location.pathname) ? <ReviewApp /> : <AuthProvider>
        <Gate />
      </AuthProvider>}
    </ErrorBoundary>
  );
}
