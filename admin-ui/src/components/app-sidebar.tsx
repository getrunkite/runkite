import { NavLink } from "react-router";
import {
  Ban,
  Eye,
  Bot,
  Clock,
  FileCheck,
  CodeXml,
  KeyRound,
  Send,
  LayoutDashboard,
  LogOut,
  MessagesSquare,
  Network,
  Package,
  Plug,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Unlock,
  DollarSign,
  FlaskConical,
  Webhook as WebhookIcon,
  Workflow,
} from "lucide-react";
import { cn } from "../lib/utils";
import { isPublicDemoHost, productHomeHref } from "./common";
import { useAuth } from "../auth/AuthContext";
import { Button } from "./ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "./ui/tooltip";

interface NavItem {
  to: string;
  label: string;
  icon: typeof LayoutDashboard;
  end?: boolean;
}

interface NavGroup {
  label: string;
  items: NavItem[];
}

export const NAV_GROUPS: NavGroup[] = [
  { label: "", items: [{ to: "/admin/", label: "Overview", icon: LayoutDashboard, end: true }] },
  {
    label: "Resources",
    items: [
      { to: "/admin/agents", label: "Agents", icon: Bot },
      { to: "/admin/registry", label: "Registry", icon: Package },
      { to: "/admin/threads", label: "Threads", icon: MessagesSquare },
      { to: "/admin/runs", label: "Runs", icon: Workflow },
    ],
  },
  {
    label: "Platform",
    items: [
      { to: "/admin/security-posture", label: "Security posture", icon: Shield },
      { to: "/admin/connectors", label: "Connectors", icon: Plug },
      { to: "/admin/cron", label: "Cron", icon: Clock },
      { to: "/admin/webhooks", label: "Webhooks", icon: WebhookIcon },
      { to: "/admin/policy-preview", label: "Policy preview", icon: FlaskConical },
      { to: "/admin/policy-publication", label: "Policy publication", icon: ShieldCheck },
      { to: "/admin/policy-history", label: "Recorded policy changes", icon: Clock },
      { to: "/admin/grants", label: "Grants", icon: KeyRound },
      { to: "/admin/mandatory-hitl", label: "Mandatory HITL", icon: ShieldCheck },
      { to: "/admin/pending", label: "Pending", icon: ShieldAlert },
      { to: "/admin/kill", label: "Kill", icon: Ban },
      { to: "/admin/break-glass", label: "Break-glass", icon: Unlock },
      { to: "/admin/audit", label: "Audit", icon: Shield },
      { to: "/admin/connector-actions", label: "Connector actions", icon: Eye },
      { to: "/admin/credential-leases", label: "Credential leases", icon: KeyRound },
      { to: "/admin/action-deliveries", label: "Evidence deliveries", icon: Send },
      { to: "/admin/spend", label: "Spend", icon: DollarSign },
    ],
  },
  {
    label: "Playground",
    items: [
      { to: "/admin/try", label: "Try agent", icon: FlaskConical },
      { to: "/admin/model-gateway", label: "Model gateway", icon: Network },
      { to: "/admin/approval-evidence", label: "Approval evidence", icon: FileCheck },
      { to: "/admin/coding-activity", label: "Coding activity", icon: CodeXml },
    ],
  },
];

export function NavLinks({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-3">
      {NAV_GROUPS.map((group) => (
        <div key={group.label || "root"}>
          {group.label && (
            <p className="mb-1.5 px-2.5 text-[11px] font-medium tracking-wide text-muted-foreground/70 uppercase">
              {group.label}
            </p>
          )}
          <div className="space-y-0.5">
            {group.items.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                onClick={onNavigate}
                className={({ isActive }) =>
                  cn(
                    "group flex items-center gap-2.5 rounded-sm px-2.5 py-1.5 text-sm font-medium transition-colors",
                    isActive
                      ? "bg-sidebar-accent text-sidebar-accent-foreground shadow-[inset_3px_0_0_0_var(--sidebar-primary)]"
                      : "text-sidebar-foreground/70 hover:bg-sidebar-accent/70 hover:text-sidebar-accent-foreground",
                  )
                }
              >
                <item.icon className="size-4 shrink-0" />
                {item.label}
              </NavLink>
            ))}
          </div>
        </div>
      ))}
    </nav>
  );
}

export function SidebarBrand() {
  return (
    <a
      href={productHomeHref()}
      className="flex h-14 items-center gap-2 border-b border-sidebar-border px-4 no-underline hover:bg-sidebar-accent/50"
      title={isPublicDemoHost() ? "Product home" : "Admin overview"}
    >
      <img
        src={`${import.meta.env.BASE_URL}logo.svg`}
        alt=""
        width={28}
        height={28}
        className="size-7 rounded-sm"
      />
      <span className="font-mono text-xs font-semibold tracking-widest uppercase text-sidebar-foreground">
        ~/ <span className="text-primary">runkite</span>
      </span>
      <span className="ml-auto rounded-sm border border-sidebar-border px-1.5 py-0.5 font-mono text-[10px] font-medium text-muted-foreground">
        Admin
      </span>
    </a>
  );
}

export function SignOutButton() {
  const { logout, authRequired } = useAuth();
  if (!authRequired) return null;

  return (
    <div className="border-t border-sidebar-border p-3">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            variant="ghost"
            className="w-full justify-start gap-2.5 text-sidebar-foreground/70 hover:text-sidebar-accent-foreground"
            onClick={logout}
          >
            <LogOut className="size-4" />
            Sign out
          </Button>
        </TooltipTrigger>
        <TooltipContent side="right">End the server session and return to the login screen</TooltipContent>
      </Tooltip>
    </div>
  );
}

export function AppSidebar() {
  return (
    <aside className="hidden h-full w-60 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground md:flex">
      <SidebarBrand />
      <NavLinks />
      <SignOutButton />
    </aside>
  );
}
