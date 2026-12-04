import { useState } from "react";
import { Link, useSearchParams } from "react-router";
import { Check, Loader2, ShieldAlert, X } from "lucide-react";
import { toast } from "sonner";
import type { ColumnDef } from "@tanstack/react-table";
import { api, ApiError } from "../api/client";
import { useApi } from "../api/useApi";
import type { AdminPendingAction } from "../api/types";
import { DocsLink, EmptyState, ErrorState, formatRelativeTime, formatTimestamp, PageHeader, StatusBadge, supportPage } from "../components/common";
import { DataTable } from "../components/data-table";
import { ListPager, adminListPath } from "../components/list-pager";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Input } from "../components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "../components/ui/select";
import { Tooltip, TooltipContent, TooltipTrigger } from "../components/ui/tooltip";
import { pendingApprovalBlockReason, pendingDecisionFeedback } from "../lib/pendingApproval";
import { ApprovalTargetRevision } from "../components/approval-target-revision";

import { ApprovalProgress } from "../components/approval-plan";
import { adminPendingActionHref } from "../lib/adminPaths";

const STATUS_OPTIONS = ["pending", "approved", "denied", "consumed", "all"];

export function PendingActions() {
  const [searchParams] = useSearchParams();
  const [tenantId, setTenantId] = useState(() => searchParams.get("tenant_id") ?? "");
  const [status, setStatus] = useState(() => {
    const requested = searchParams.get("status") ?? "pending";
    return STATUS_OPTIONS.includes(requested) ? requested : "pending";
  });
  const [connector, setConnector] = useState("");
  const [runId, setRunId] = useState(() => searchParams.get("run_id") ?? "");
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const cursor = cursorStack.length ? cursorStack[cursorStack.length - 1] : undefined;
  const [busyId, setBusyId] = useState<string | null>(null);

  const extra: Record<string, string> = {};
  const tenant = tenantId.trim();
  const conn = connector.trim();
  const run = runId.trim();
  if (tenant) extra.tenant_id = tenant;
  if (status !== "all") extra.status = status;
  if (conn) extra.connector = conn;
  if (run) extra.run_id = run;

  const path = adminListPath("/pending-actions", cursor, Object.keys(extra).length ? extra : undefined);
  const { data, error, loading, nextCursor, reload } = useApi<AdminPendingAction[]>(path, [
    tenant,
    status,
    conn,
    run,
    cursor,
  ]);
  const onFirstPage = cursorStack.length === 0;
  const hasFilter = tenant !== "" || status !== "pending" || conn !== "" || run !== "";

  const resolve = async (a: AdminPendingAction, verb: "approve" | "deny") => {
    const blocked = verb === "approve" ? pendingApprovalBlockReason(a) : null;
    if (blocked) {
      toast.error("Fresh review required", { description: blocked });
      return;
    }
    setBusyId(a.id);
    try {
      const updated = await api.post<AdminPendingAction>(`/pending-actions/${encodeURIComponent(a.id)}/${verb}`);
      const feedback = pendingDecisionFeedback(updated, verb);
      toast.success(feedback.title, { description: feedback.description });
      reload();
    } catch (err) {
      toast.error(verb === "approve" ? "Approve failed" : "Deny failed", {
        description: err instanceof ApiError ? err.message : "Request failed.",
      });
    } finally {
      setBusyId(null);
    }
  };

  const columns: ColumnDef<AdminPendingAction, unknown>[] = [
    {
      accessorKey: "id",
      header: "Approval ID",
      cell: ({ getValue }) => <Link className="block max-w-44 truncate font-mono text-xs text-primary hover:underline" to={adminPendingActionHref(getValue() as string)} title={getValue() as string}>{getValue() as string}</Link>,
    },
    {
      accessorKey: "created_at",
      header: "When",
      cell: ({ getValue }) => {
        const iso = getValue() as string;
        return (
          <Tooltip>
            <TooltipTrigger className="text-muted-foreground">{formatRelativeTime(iso)}</TooltipTrigger>
            <TooltipContent>{formatTimestamp(iso)}</TooltipContent>
          </Tooltip>
        );
      },
    },
    {
      accessorKey: "status",
      header: "Status",
      cell: ({ row }) => {
        const action = row.original;
        const blocked = ["pending", "approved"].includes(action.status) ? pendingApprovalBlockReason(action) : null;
        return (
          <div className="flex flex-wrap items-center gap-1">
            <StatusBadge status={action.status} />
            {blocked && <span className="text-xs text-amber-600 dark:text-amber-400" title={blocked}>Fresh review required</span>}
          </div>
        );
      },
    },
    { id: "reviews", header: "Reviews", cell: ({ row }) => <ApprovalProgress action={row.original} /> },
    { accessorKey: "requester_identity", header: "Requester", cell: ({ getValue }) => <span className="text-xs">{getValue() as string || "Not recorded"}</span> },
    {
      accessorKey: "tenant_id",
      header: "Tenant",
      cell: ({ getValue }) => <Badge variant="outline">{getValue() as string}</Badge>,
    },
    {
      accessorKey: "agent_id",
      header: "Agent",
      cell: ({ getValue }) => <span className="font-mono text-xs">{getValue() as string}</span>,
    },
    {
      accessorKey: "connector",
      header: "Connector",
      cell: ({ getValue }) => <span className="font-mono text-xs">{getValue() as string}</span>,
    },
    {
      accessorKey: "tool",
      header: "Tool",
      cell: ({ getValue }) => <span className="font-mono text-xs">{getValue() as string}</span>,
    },
    {
      id: "args",
      header: "Args",
      cell: ({ row }) => {
        const digest = row.original.args_digest ?? "";
        if (!digest) {
          return <span className="text-muted-foreground">Not recorded</span>;
        }
        const args = row.original.args;
        const tip =
          args !== undefined && args !== null && Object.keys(args).length > 0
            ? JSON.stringify(args)
            : digest;
        return (
          <Tooltip>
            <TooltipTrigger className="font-mono text-xs text-muted-foreground">
              {digest.slice(0, 8)}…
            </TooltipTrigger>
            <TooltipContent className="max-w-sm break-all text-xs">{tip}</TooltipContent>
          </Tooltip>
        );
      },
    },
    {
      id: "target_revision",
      header: "Stored target revision",
      cell: ({ row }) => <ApprovalTargetRevision revision={row.original.target_revision} standalone={row.original.expires_at != null} compact />,
    },
    {
      accessorKey: "run_id",
      header: "Run / operation",
      cell: ({ getValue }) => {
        const id = getValue() as string;
        return (
          <span className="font-mono text-xs" title="Correlation ID. An in-process tool decision does not create a managed run.">
            {id}
          </span>
        );
      },
    },
    {
      accessorKey: "reason_code",
      header: "Reason",
      cell: ({ row }) => {
        const code = row.original.reason_code;
        const reason = row.original.reason;
        const label = code || reason;
        if (!label) return <span className="text-muted-foreground">Not recorded</span>;
        return (
          <span className="max-w-[12rem] truncate font-mono text-xs text-muted-foreground" title={reason || code}>
            {label}
          </span>
        );
      },
    },
    {
      id: "actions",
      header: "",
      enableSorting: false,
      cell: ({ row }) => {
        const a = row.original;
        if (a.status !== "pending") return null;
        const busy = busyId === a.id;
        const blocked = pendingApprovalBlockReason(a);
        return (
          <div className="flex justify-end gap-1">
            <Button size="sm" variant="outline" disabled={busy || Boolean(blocked)} title={blocked ?? undefined} onClick={() => resolve(a, "approve")}>
              {busy ? <Loader2 className="size-3.5 animate-spin" /> : <Check className="size-3.5" />}
              Approve
            </Button>
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => resolve(a, "deny")}>
              <X className="size-3.5" />
              Deny
            </Button>
          </div>
        );
      },
    },
  ];

  const clearFilters = () => {
    setTenantId("");
    setStatus("pending");
    setConnector("");
    setRunId("");
    setCursorStack([]);
  };

  return (
    <div>
      <PageHeader
        title="Pending actions"
        subtitle="Connector and in-process tool approvals (SQL backends). Approval records a decision; the caller still executes the matching operation."
        actions={<>
          <DocsLink href={supportPage("admin-guide.html#11-pending-approval-queue")}>Docs: pending →</DocsLink>
          <DocsLink href={supportPage("sdk-integration.html")}>SDK integration →</DocsLink>
        </>}
      />

      <p className="mb-4 text-xs text-muted-foreground">Managed approvals record a connector configuration revision. A stored revision does not confirm the current configuration on any replica; the server checks it before approval and dispatch. A mismatch requires fresh submission and review. Optional schema pinning records the tool contract, but does not pin its implementation. Policy revision and reviewer requirements bind both managed and app-owned approvals. A stored revision does not confirm current local or fleet authority. App-owned callers must poll before continuation and obtain fresh review if policy changed; Admin does not retry their operation.</p>

      <div className="mb-4 flex flex-wrap items-center gap-3">
        <Select
          value={status}
          onValueChange={(v) => {
            setStatus(v);
            setCursorStack([]);
          }}
        >
          <SelectTrigger className="w-40">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {STATUS_OPTIONS.map((s) => (
              <SelectItem key={s} value={s}>
                {s === "all" ? "All statuses" : s}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Input
          className="w-40"
          placeholder="Tenant ID"
          value={tenantId}
          onChange={(e) => {
            setTenantId(e.target.value);
            setCursorStack([]);
          }}
        />
        <Input
          className="w-40"
          placeholder="Connector"
          value={connector}
          onChange={(e) => {
            setConnector(e.target.value);
            setCursorStack([]);
          }}
        />
        <Input
          className="w-44"
          placeholder="Run / operation ID"
          value={runId}
          onChange={(e) => {
            setRunId(e.target.value);
            setCursorStack([]);
          }}
        />
      </div>

      {error && !data && <ErrorState message={error} />}
      {data && data.length === 0 && onFirstPage && (
        <EmptyState
          icon={ShieldAlert}
          title={hasFilter ? "No matching actions" : "No pending actions"}
          message={
            hasFilter
              ? "No pending decisions match these filters. Clear them or inspect the caller's tenant, agent and operation ID."
              : "Rows appear when a matching mandatory HITL rule, argument predicate or policy webhook holds a tool call. Embedded approvals expire after 24 hours; connector rows do not."
          }
          learnMore={
            hasFilter
              ? undefined
              : { href: supportPage("hitl-ops.html"), label: "Docs: HITL ops →" }
          }
          action={
            hasFilter ? (
              <button type="button" className="text-sm font-medium text-primary hover:underline" onClick={clearFilters}>
                Clear filters
              </button>
            ) : undefined
          }
        />
      )}
      {(data === null || (data && data.length > 0) || !onFirstPage) && !(data && data.length === 0 && onFirstPage) && (
        <>
          <DataTable
            columns={columns}
            data={data ?? []}
            getRowId={(a) => a.id}
            loading={loading}
            initialSorting={[{ id: "created_at", desc: true }]}
          />
          <ListPager
            pageIndex={cursorStack.length}
            pageCount={data?.length ?? 0}
            hasNext={Boolean(nextCursor)}
            onPrev={() => setCursorStack((s) => s.slice(0, -1))}
            onNext={() => {
              if (nextCursor) setCursorStack((s) => [...s, nextCursor]);
            }}
          />
        </>
      )}
    </div>
  );
}
