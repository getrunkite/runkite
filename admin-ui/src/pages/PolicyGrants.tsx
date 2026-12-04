import { useState } from "react";
import { Link } from "react-router";
import { KeyRound, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { toast } from "sonner";
import type { ColumnDef } from "@tanstack/react-table";
import { api, ApiError } from "../api/client";
import { useApi } from "../api/useApi";
import type { AdminPolicyGrant } from "../api/types";
import { bodyFromForm, emptyForm, formFromGrant, type GrantForm } from "../lib/policyGrantForm";
import { policyMutationFeedback } from "../lib/policyMutationFeedback";
import { DocsLink, EmptyState, ErrorState, formatRelativeTime, formatTimestamp, PageHeader, supportPage } from "../components/common";
import { DataTable } from "../components/data-table";
import { ListPager, adminListPath } from "../components/list-pager";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "../components/ui/dialog";
import { Input } from "../components/ui/input";
import { Label } from "../components/ui/label";
import { Tooltip, TooltipContent, TooltipTrigger } from "../components/ui/tooltip";

function toolsSummary(g: AdminPolicyGrant): string {
  const allow = g.tools?.allow ?? [];
  const deny = g.tools?.deny ?? [];
  if (allow.length === 0 && deny.length === 0) return "all tools";
  const parts: string[] = [];
  if (allow.length) parts.push(`allow: ${JSON.stringify(allow)}`);
  if (deny.length) parts.push(`deny: ${JSON.stringify(deny)}`);
  return parts.join("; ");
}

export function PolicyGrants() {
  const [tenantId, setTenantId] = useState("");
  const [agentId, setAgentId] = useState("");
  const [connector, setConnector] = useState("");
  const [cursorStack, setCursorStack] = useState<string[]>([]);
  const cursor = cursorStack.length ? cursorStack[cursorStack.length - 1] : undefined;

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState(false);
  const [form, setForm] = useState<GrantForm>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [deleteTarget, setDeleteTarget] = useState<AdminPolicyGrant | null>(null);
  const [deleting, setDeleting] = useState(false);

  const extra: Record<string, string> = {};
  const tenant = tenantId;
  const agent = agentId;
  const conn = connector;
  if (tenant) extra.tenant_id = tenant;
  if (agent) extra.agent_id = agent;
  if (conn) extra.connector = conn;

  const path = adminListPath("/policy-grants", cursor, Object.keys(extra).length ? extra : undefined);
  const { data, error, loading, nextCursor, reload } = useApi<AdminPolicyGrant[]>(path, [
    tenant,
    agent,
    conn,
    cursor,
  ]);
  const onFirstPage = cursorStack.length === 0;
  const hasFilter = tenant !== "" || agent !== "" || conn !== "";

  const openCreate = () => {
    setEditing(false);
    setForm(emptyForm());
    setDialogOpen(true);
  };

  const openEdit = (g: AdminPolicyGrant) => {
    setEditing(true);
    setForm(formFromGrant(g));
    setDialogOpen(true);
  };

  const save = async () => {
    let body: AdminPolicyGrant;
    try { body = bodyFromForm(form); }
    catch (err) {
      toast.error("Invalid tool names", { description: err instanceof Error ? err.message : "Use a JSON string array." });
      return;
    }
    if (!body.tenant_id.trim() || !body.agent_id.trim() || !body.connector.trim()) {
      toast.error("Missing fields", { description: "tenant_id, agent_id, and connector are required." });
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        const result = await api.putWithMeta(`/policy-grants/${encodeURIComponent(body.id)}`, body);
        const { kind, title, ...options } = policyMutationFeedback("Grant updated", result.policyReload, body.id);
        toast[kind](title, options);
      } else {
        const payload: Record<string, unknown> = {
          tenant_id: body.tenant_id,
          agent_id: body.agent_id,
          connector: body.connector,
        };
        if (body.id) payload.id = body.id;
        if (body.tools) payload.tools = body.tools;
        const result = await api.postWithMeta<AdminPolicyGrant>("/policy-grants", payload);
        const { kind, title, ...options } = policyMutationFeedback("Grant created", result.policyReload, result.data.id);
        toast[kind](title, options);
      }
      setDialogOpen(false);
      setCursorStack([]);
      reload();
    } catch (err) {
      toast.error(editing ? "Update failed" : "Create failed", {
        description: err instanceof ApiError ? err.message : "Request failed.",
      });
    } finally {
      setSaving(false);
    }
  };

  const remove = async () => {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      const result = await api.delWithMeta(`/policy-grants/${encodeURIComponent(deleteTarget.id)}`);
      const { kind, title, ...options } = policyMutationFeedback("Grant deleted", result.policyReload, deleteTarget.id);
      toast[kind](title, options);
      setDeleteTarget(null);
      reload();
    } catch (err) {
      toast.error("Delete failed", {
        description: err instanceof ApiError ? err.message : "Request failed.",
      });
    } finally {
      setDeleting(false);
    }
  };

  const columns: ColumnDef<AdminPolicyGrant, unknown>[] = [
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
      id: "tools",
      header: "Tools",
      enableSorting: false,
      cell: ({ row }) => (
        <span className="max-w-[16rem] truncate text-xs text-muted-foreground" title={toolsSummary(row.original)}>
          {toolsSummary(row.original)}
        </span>
      ),
    },
    {
      accessorKey: "id",
      header: "ID",
      cell: ({ getValue }) => <span className="font-mono text-xs text-muted-foreground">{getValue() as string}</span>,
    },
    {
      accessorKey: "updated_at",
      header: "Updated",
      cell: ({ getValue }) => {
        const iso = getValue() as string | undefined;
        if (!iso) return <span className="text-muted-foreground">—</span>;
        return (
          <Tooltip>
            <TooltipTrigger className="text-muted-foreground">{formatRelativeTime(iso)}</TooltipTrigger>
            <TooltipContent>{formatTimestamp(iso)}</TooltipContent>
          </Tooltip>
        );
      },
    },
    {
      id: "actions",
      header: "",
      enableSorting: false,
      cell: ({ row }) => (
        <div className="flex justify-end gap-1">
          <Button variant="ghost" size="sm" onClick={() => openEdit(row.original)}>
            <Pencil className="size-3.5" />
          </Button>
          <Button variant="ghost" size="sm" onClick={() => setDeleteTarget(row.original)}>
            <Trash2 className="size-3.5" />
          </Button>
        </div>
      ),
    },
  ];

  return (
    <div>
      <PageHeader
        title="Policy grants"
        subtitle="Durable connector overlays (SQL backends). DB rows win over langgraph.json on the same tenant/agent/connector. Amount or destination gates are policy.predicates in langgraph.json — not this form."
        actions={
          <>
            <Button variant="outline" size="sm" asChild><Link to="/admin/policy-preview">Open policy preview</Link></Button>
            <DocsLink href={supportPage("grants.html#argument-predicates")}>Docs: argument predicates →</DocsLink>
            <DocsLink href={supportPage("admin-guide.html#9-grants-policy-grants")}>Docs: grants →</DocsLink>
            <Button size="sm" onClick={openCreate}>
              <Plus className="size-3.5" />
              New grant
            </Button>
          </>
        }
      />

      <div className="mb-4 flex flex-wrap items-center gap-3">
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
          placeholder="Agent ID"
          value={agentId}
          onChange={(e) => {
            setAgentId(e.target.value);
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
      </div>

      {error && !data && <ErrorState message={error} />}
      {data && data.length === 0 && onFirstPage && (
        <EmptyState
          icon={KeyRound}
          title={hasFilter ? "No matching grants" : "No durable grants yet"}
          message={
            hasFilter
              ? "No overlays match these filters."
              : "Create a grant here or seed policy.grants in langgraph.json. Requires a SQL state backend and an enabled policy section."
          }
          learnMore={
            hasFilter
              ? undefined
              : { href: supportPage("grants.html"), label: "Docs: grants & HITL →" }
          }
          action={
            hasFilter ? (
              <button
                type="button"
                className="text-sm font-medium text-primary hover:underline"
                onClick={() => {
                  setTenantId("");
                  setAgentId("");
                  setConnector("");
                  setCursorStack([]);
                }}
              >
                Clear filters
              </button>
            ) : (
              <Button size="sm" onClick={openCreate}>
                <Plus className="size-3.5" />
                New grant
              </Button>
            )
          }
        />
      )}
      {(data === null || (data && data.length > 0) || !onFirstPage) && !(data && data.length === 0 && onFirstPage) && (
        <>
          <DataTable columns={columns} data={data ?? []} getRowId={(g) => g.id} loading={loading} />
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

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{editing ? "Edit grant" : "New grant"}</DialogTitle>
            <DialogDescription>
              Saving requests a local policy refresh. Other replicas poll every 15 seconds; SQL errors can delay application. Names are exact, including whitespace. Empty allow lists impose no allow-list restriction; deny entries still win.
            </DialogDescription>
          </DialogHeader>
          <div className="grid gap-3">
            {!editing && (
              <div className="grid gap-1.5">
                <Label htmlFor="grant-id">ID (optional)</Label>
                <Input
                  id="grant-id"
                  value={form.id}
                  onChange={(e) => setForm((f) => ({ ...f, id: e.target.value }))}
                  placeholder="auto-allocated if empty"
                />
              </div>
            )}
            <div className="grid gap-1.5">
              <Label htmlFor="grant-tenant">Tenant ID</Label>
              <Input
                id="grant-tenant"
                value={form.tenant_id}
                onChange={(e) => setForm((f) => ({ ...f, tenant_id: e.target.value }))}
                disabled={editing}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="grant-agent">Agent ID</Label>
              <Input
                id="grant-agent"
                value={form.agent_id}
                onChange={(e) => setForm((f) => ({ ...f, agent_id: e.target.value }))}
                disabled={editing}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="grant-connector">Connector</Label>
              <Input
                id="grant-connector"
                value={form.connector}
                onChange={(e) => setForm((f) => ({ ...f, connector: e.target.value }))}
                disabled={editing}
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="grant-allow">Allow tools (JSON string array)</Label>
              <Input
                id="grant-allow"
                value={form.allow}
                onChange={(e) => setForm((f) => ({ ...f, allow: e.target.value }))}
                placeholder='["query", "getRecord"]'
              />
            </div>
            <div className="grid gap-1.5">
              <Label htmlFor="grant-deny">Deny tools (JSON string array)</Label>
              <Input
                id="grant-deny"
                value={form.deny}
                onChange={(e) => setForm((f) => ({ ...f, deny: e.target.value }))}
                placeholder='["updateRecord"]'
              />
            </div>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDialogOpen(false)} disabled={saving}>
              Cancel
            </Button>
            <Button onClick={save} disabled={saving}>
              {saving ? <Loader2 className="size-3.5 animate-spin" /> : null}
              {editing ? "Save" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog
        open={deleteTarget !== null}
        onOpenChange={(open) => {
          if (!open && !deleting) setDeleteTarget(null);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete this grant?</DialogTitle>
            <DialogDescription>
              This removes the durable overlay{" "}
              <code className="font-mono">{deleteTarget?.id}</code> for{" "}
              <code className="font-mono">
                {deleteTarget?.tenant_id}/{deleteTarget?.agent_id}/{deleteTarget?.connector}
              </code>
              . A local refresh is requested after the write; SQL errors can delay application. This cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setDeleteTarget(null)} disabled={deleting}>
              Cancel
            </Button>
            <Button variant="destructive" onClick={remove} disabled={deleting}>
              {deleting && <Loader2 className="size-3.5 animate-spin" />}
              Delete grant
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
