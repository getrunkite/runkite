import { useEffect, useRef, useState } from "react";
import type { CredentialLease } from "../api/types";
import { sendProviderCheck } from "../api/provider-check";
import { useAuth } from "../auth/AuthContext";
import { parseProviderCheckAvailability, validProviderCheckScope } from "../lib/providerCheck";
import type { ProviderCheckScope } from "../lib/providerCheck";
import { ProviderCheckController, type ProviderCheckCooldown, type ProviderCheckState } from "../lib/providerCheckController";
import { DocsLink, supportPage } from "./common";
import { ProviderCheckReceipt } from "./provider-check-receipt";
import { Button } from "./ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "./ui/card";

const availabilityLabels = {
  disabled: "Provider checks are disabled for this binding. An operator must configure the verification profile and unlimited-use token policy.",
  unregistered: "The recorded binding revision is not registered on this replica. No current provider is substituted for it.",
  inconsistent: "The recorded binding and verification profile could not be matched safely.",
  available: "The provider check requires verified explicit Admin authorization. An open deployment or Review session cannot run it.",
} as const;

/** Admin detail only. Review never imports availability or provider-check actions. */
export function ProviderTokenCheck({ record, cooldown }: { record: CredentialLease; cooldown: ProviderCheckCooldown }) {
  const parsed = parseProviderCheckAvailability(record.provider_check);
  const candidate = { tenant: record.owner.tenant_id, leaseRef: record.lease_ref, bindingRevision: record.binding_revision, profileRevision: parsed?.profile_revision ?? "" };
  const availability = parsed && (parsed.profile_revision === null || validProviderCheckScope(candidate)) ? parsed : null;
  return <Card><CardHeader className="gap-2"><CardTitle>Registered Vault provider check</CardTitle><DocsLink href={supportPage("provider-verification.html")}>Docs: provider verification →</DocsLink></CardHeader><CardContent className="space-y-4">
    <p className="text-sm">Check the registered Vault management token and its reported permissions. Database access stays unverified.</p>
    {!availability || !availability.can_check || availability.profile_revision === null ? <p className="text-sm text-muted-foreground">{availability ? availabilityLabels[availability.state] : "Provider-check availability unavailable. No check is enabled from missing, malformed or unsupported metadata."}</p> : <ProviderCheckAction key={JSON.stringify([record.owner.tenant_id, record.lease_ref, record.binding_revision, availability.profile_revision])} scope={{ tenant: record.owner.tenant_id, leaseRef: record.lease_ref, bindingRevision: record.binding_revision, profileRevision: availability.profile_revision }} cooldown={cooldown} />}
  </CardContent></Card>;
}
function ProviderCheckAction({ scope, cooldown }: { scope: ProviderCheckScope; cooldown: ProviderCheckCooldown }) {
  const { status } = useAuth();
  const [state, setState] = useState<ProviderCheckState>({ phase: "idle", result: null, message: null, retryAt: null });
  const [confirmed, setConfirmed] = useState(false);
  const [now, setNow] = useState(Date.now);
  const controller = useRef<ProviderCheckController | null>(null);
  useEffect(() => {
    const current = new ProviderCheckController({ tenant: scope.tenant, leaseRef: scope.leaseRef, bindingRevision: scope.bindingRevision, profileRevision: scope.profileRevision }, sendProviderCheck, setState, cooldown);
    controller.current = current;
    setState(current.snapshot());
    return () => { current.dispose(); if (controller.current === current) controller.current = null; };
  }, [scope.tenant, scope.leaseRef, scope.bindingRevision, scope.profileRevision, cooldown]);
  useEffect(() => { if (status !== "authenticated") { controller.current?.clear(); setConfirmed(false); } }, [status]);
  useEffect(() => {
    if (!state.result && state.retryAt === null) return;
    setNow(Date.now());
    const timer = setInterval(() => setNow(Date.now()), 1_000);
    return () => clearInterval(timer);
  }, [state.result, state.retryAt]);
  const blocked = state.phase === "blocked" || state.phase === "rejected";
  const waiting = Math.max(state.retryAt ?? 0, cooldown.notBefore) > now;
  return <div className="space-y-4">
    <p className="text-xs text-muted-foreground">Requires operator opt-in for an unlimited-use management token. The explicit check reads the registered token file and uses one captured token for self-lookup and fixed capability queries. It does not request credential issuance, lease lookup, renewal, revocation or database execution. Provider audit and token-use accounting may still occur.</p>
    <label className="flex items-start gap-2 text-sm"><input type="checkbox" checked={confirmed} disabled={state.phase === "running" || blocked} onChange={(event) => setConfirmed(event.target.checked)} className="mt-1" /><span>I understand this checks the registered Vault management token, not a database credential or business operation.</span></label>
    <Button disabled={!confirmed || status !== "authenticated" || state.phase === "running" || blocked || waiting} onClick={() => { setConfirmed(false); void controller.current?.run(confirmed); }}>{state.phase === "running" ? "Checking registered provider..." : "Run provider check"}</Button>
    {state.phase === "running" && <p role="status" className="text-sm text-muted-foreground">One explicit check is in progress. No automatic retry or follow-up check will be made.</p>}
    {state.message && <p role="alert" className="rounded-sm border border-warning/60 bg-warning/5 p-3 text-sm">{state.message}</p>}
    {state.retryAt !== null && <p className="text-sm text-muted-foreground">{waiting ? `Do not run another check before ${new Date(state.retryAt).toLocaleString()}.` : "The Retry-After interval has elapsed. A new check still requires your explicit confirmation."}</p>}
    {state.result && <ProviderCheckReceipt result={state.result} now={now} />}
    <p className="text-xs text-muted-foreground">The receipt is retained only on this page. Refreshing metadata, changing lease, renewing/revoking or signing out clears it. Aborting a browser request does not prove a provider request was never sent.</p>
  </div>;
}
