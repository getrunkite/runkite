import type { ReactNode } from "react";
import { Link } from "react-router";
import { useSecurityPosture } from "../api/useSecurityPosture";
import { postureAuditResult, postureBoolean, postureOverlayState, posturePolicyState, postureReportAge, postureState, postureText, postureTime } from "../lib/securityPosture";
import { OverlayAuthority } from "../components/overlay-authority";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";

const policyStates = { active: "Active", disabled: "Disabled", unknown: "Unknown" };
const overlayStates = { recent: "Recent successful check", stale: "Stale", unavailable: "Unavailable", unknown: "Unknown", disabled: "Disabled", unsupported: "Unsupported" };
const outcomes = { never_observed: "Not observed", checking: "Checking", applied: "Applied", unchanged: "Unchanged", failed: "Failed", manual_applied: "Manual apply", disabled: "Disabled", unsupported: "Unsupported" };
const auditStates = { required: "Required", best_effort: "Best effort", disabled: "Disabled" };
const writes = { not_observed: "Not observed", succeeded: "Succeeded", failed: "Failed", unknown: "Unknown" };
const evidenceStates = { disabled: "Disabled", configured: "Configured", unavailable: "Unavailable" };
const access = { explicit_admin: "Explicit Admin permission", legacy_unrestricted: "Legacy unrestricted permissions", open: "Open access" };

function Field({ label, children }: { label: string; children: ReactNode }) {
  return <div className="min-w-0"><dt className="text-xs text-muted-foreground">{label}</dt><dd className="mt-1 break-words text-sm [overflow-wrap:anywhere]">{children}</dd></div>;
}
function Text({ value }: { value: unknown }) { return <>{postureText(value) ?? "Not reported"}</>; }
function Time({ value }: { value: unknown }) { const time = postureTime(value); return time ? <time dateTime={time} className="font-mono text-xs">{time} (UTC)</time> : <>Not reported</>; }
function State({ value, labels, historical }: { value: unknown; labels: Readonly<Record<string, string>>; historical?: boolean }) {
  const label = postureState(value, labels);
  return <Badge variant={value === "stale" || value === "unavailable" || value === "failed" ? "warning" : "outline"}>{historical ? "Last reported: " : ""}{label}</Badge>;
}
function Section({ title, note, children }: { title: string; note: string; children: ReactNode }) {
  return <Card><CardHeader><CardTitle className="text-base">{title}</CardTitle><p className="text-xs text-muted-foreground">{note}</p></CardHeader><CardContent><dl className="grid gap-4 sm:grid-cols-2">{children}</dl></CardContent></Card>;
}

export function SecurityPosture() {
  const read = useSecurityPosture();
  const report = read.report;
  const age = report ? postureReportAge(report, read.elapsedSeconds, read.failure !== null) : "unknown";
  const historical = age === "stale";
  const error = read.failure === "access_denied" ? "Admin access is not available. The previous global report has been cleared. Sign in with an authorized Admin credential."
    : read.failure === "unsupported" ? "No supported security posture report was returned. This server may be older or use an unfamiliar format. Previous report data has been cleared."
    : read.failure === "unavailable" ? report ? "Refresh failed. The retained report below is stale and is not a current observation." : "The security posture report is unavailable. No control state can be inferred from this request failure."
    : null;
  return <div className="space-y-4">
    <PageHeader title="Security posture" subtitle="Read-only observations from the responding HTTP process. This is not fleet health, worker attestation or a credential test." actions={<><DocsLink href={supportPage("admin-guide.html#security-posture")}>Docs: posture →</DocsLink><Button variant="outline" disabled={read.loading} onClick={read.refresh}>{read.loading ? "Reading report..." : "Refresh report"}</Button></>} />
    {error && <div role="alert" className="rounded-sm border border-warning/50 bg-warning/5 p-4 text-sm">{error}</div>}
    {report && <>
      {historical && !error && <p role="status" className="rounded-sm border border-warning/50 p-4 text-sm">This retained report is stale. Refresh it before treating the values as current observations.</p>}
      <Card><CardContent className="pt-5"><dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        <Field label="Responding process"><code className="text-xs">{report.instance_id}</code></Field>
        <Field label="Process started"><Time value={report.instance_started_at} /></Field>
        <Field label="Report sampled by server"><Time value={report.sampled_at} /></Field>
        <Field label="Received by this browser"><Time value={read.receivedAt} /></Field>
        <Field label="Time since receipt">{Math.floor(read.elapsedSeconds)} seconds</Field>
        <Field label="Report freshness"><Badge variant={historical ? "warning" : "outline"}>{historical ? "Stale retained report" : age === "recent" ? "Recently received" : "Freshness unknown"}</Badge></Field>
      </dl><p className="mt-4 text-xs text-muted-foreground">A recent HTTP response does not establish a recent policy check. Compare this process ID when reading through a load balancer. Complete reports replace each other; rows are not combined across processes.</p></CardContent></Card>
      <OverlayAuthority value={report.policy?.overlay_authority} historical={historical} />
      <div className="grid items-start gap-4 xl:grid-cols-2">
        <Section title="Policy engine" note="Configured intent and the local engine's active state are separate facts.">
          <Field label="Configured">{postureBoolean(report.policy?.configured, "Configured", "Not configured")}</Field>
          <Field label="Local engine state"><State value={posturePolicyState(report.policy)} labels={policyStates} historical={historical} /></Field>
          <Field label="Reported source"><Text value={report.policy?.source} /></Field>
          <Field label="Active policy revision"><code className="text-xs"><Text value={report.policy?.revision} /></code></Field>
          <Field label="Reason code"><Text value={report.policy?.reason_code} /></Field>
        </Section>
        <Section title="SQL policy synchronization" note="A successful unchanged check advances observation freshness without changing the last apply time. A failed refresh can leave the previous revision active.">
          <Field label="Backend snapshot interface">{postureBoolean(report.overlays?.supported, "Supported", "Unsupported")}</Field>
          <Field label="Local observation"><State value={postureOverlayState(report.overlays, report.policy, report.sampled_at)} labels={overlayStates} historical={historical} /></Field>
          <Field label="Reported source"><Text value={report.overlays?.source} /></Field>
          <Field label="Server freshness window">{typeof report.overlays?.freshness_window_seconds === "number" && report.overlays.freshness_window_seconds > 0 ? `${report.overlays.freshness_window_seconds} seconds` : "Unknown"}</Field>
          <Field label="Last successful check started"><Time value={report.overlays?.last_successful_check_started_at} /></Field>
          <Field label="Last successful check completed"><Time value={report.overlays?.last_successful_check_at} /></Field>
          <Field label="Last applied"><Time value={report.overlays?.last_applied_at} /></Field>
          <Field label="Last attempt"><State value={report.overlays?.last_attempt_outcome} labels={outcomes} historical={historical} /></Field>
          <Field label="Last attempt started"><Time value={report.overlays?.last_attempt_started_at} /></Field>
          <Field label="Last attempt completed"><Time value={report.overlays?.last_attempt_completed_at} /></Field>
          <Field label="Applied policy revision"><code className="text-xs"><Text value={report.overlays?.applied_policy_revision} /></code></Field>
          <Field label="Applied overlay fingerprint"><code className="text-xs"><Text value={report.overlays?.applied_fingerprint} /></code></Field>
          <Field label="Reason code"><Text value={report.overlays?.reason_code} /></Field>
        </Section>
        <Section title="Decision audit" note="Observes real audit attempts on this process. An attached auditor or a previous success is not a continuous storage probe.">
          <Field label="Required audit configured">{postureBoolean(report.audit?.required)}</Field>
          <Field label="Auditor attached">{postureBoolean(report.audit?.auditor_attached)}</Field>
          <Field label="Enforcement mode"><State value={report.audit?.enforcement} labels={auditStates} historical={historical} /></Field>
          <Field label="Last observed write"><State value={postureAuditResult(report.audit?.last_write, report.sampled_at)} labels={writes} historical={historical} /></Field>
          <Field label="Write started"><Time value={report.audit?.last_write?.started_at} /></Field>
          <Field label="Write observed"><Time value={report.audit?.last_write?.observed_at} /></Field>
          <Field label="Write policy revision"><code className="text-xs"><Text value={report.audit?.last_write?.policy_revision} /></code></Field>
          <Field label="Observation clock anomaly">{postureBoolean(report.audit?.last_write?.clock_anomaly)}</Field>
          <Field label="Last success"><Time value={report.audit?.last_write?.last_success_at} /></Field>
          <Field label="Last failure"><Time value={report.audit?.last_write?.last_failure_at} /></Field>
        </Section>
        <Section title="Protected action evidence" note="Configuration and storage interface support do not prove a captured action or a successful current write.">
          <Field label="Capture configured">{postureBoolean(report.action_evidence?.configured)}</Field>
          <Field label="Protected-action store interface">{postureBoolean(report.action_evidence?.store_supported, "Supported", "Unsupported")}</Field>
          <Field label="Local configuration state"><State value={report.action_evidence?.state} labels={evidenceStates} historical={historical} /></Field>
          <Field label="Reason code"><Text value={report.action_evidence?.reason_code} /></Field>
        </Section>
        <Section title="Backend interfaces" note="These are implementation capabilities, not connection or persistence health checks.">
          <Field label="Policy snapshots">{postureBoolean(report.backend?.overlay_snapshots, "Supported", "Unsupported")}</Field>
          <Field label="Decision audit">{postureBoolean(report.backend?.decision_audit, "Supported", "Unsupported")}</Field>
          <Field label="Protected actions">{postureBoolean(report.backend?.protected_actions, "Supported", "Unsupported")}</Field>
          <Field label="Evidence deliveries">{postureBoolean(report.backend?.action_deliveries, "Supported", "Unsupported")}</Field>
        </Section>
        <Section title="Access on this request" note="The server reports the caller's current access. This page does not grant permissions or change authentication.">
          <Field label="Authenticated caller">{postureBoolean(report.caller?.authenticated)}</Field>
          <Field label="Strict permissions configured">{postureBoolean(report.caller?.strict_permissions)}</Field>
          <Field label="Management access"><Text value={postureState(report.caller?.management_access, access)} /></Field>
          <Field label="Can manage governance">{postureBoolean(report.caller?.can_manage_governance)}</Field>
        </Section>
        <Section title="Workers and protocol" note="Configured framework descriptions and a required protocol version do not confirm a fresh worker, loaded code or isolation.">
          <Field label="Worker observation"><Badge variant="outline">Unknown</Badge></Field>
          <Field label="Required assignment identity version">{Number.isInteger(report.workers?.required_assignment_identity_version) && report.workers!.required_assignment_identity_version! > 0 ? report.workers!.required_assignment_identity_version : "Not reported"}</Field>
          <Field label="Reason code"><Text value={report.workers?.reason_code} /></Field>
          <Field label="Configured agent profiles"><Link className="text-primary underline underline-offset-4" to="/admin/agents">View advisory profiles →</Link></Field>
        </Section>
        <Section title="Qualification" note="This report does not attest to a tested deployment, runtime sandbox, external provider or fleet rollout.">
          <Field label="Recorded deployment qualification"><Badge variant="outline">Unknown</Badge></Field>
          <Field label="Reason code"><Text value={report.qualification?.reason_code} /></Field>
          <Field label="Connector routing configuration"><Link className="text-primary underline underline-offset-4" to="/admin/connectors">View configured connector profiles →</Link></Field>
          <Field label="Maintainer qualification scope"><DocsLink href={supportPage("security.html#milestone-qualification")}>Read tested boundaries and remaining checks →</DocsLink></Field>
        </Section>
      </div>
    </>}
    {!report && !error && <p role="status" className="text-sm text-muted-foreground">Reading the responding process&apos;s report. No posture has been established.</p>}
  </div>;
}
