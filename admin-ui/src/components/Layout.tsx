import { useCallback, useEffect, useRef, useState } from "react";
import { Outlet, useLocation } from "react-router";
import { createPaletteFocusReturn } from "../lib/paletteFocus";
import { AppSidebar, NavLinks, SidebarBrand, SignOutButton } from "./app-sidebar";
import { AppHeader } from "./app-header";
import { CommandPalette } from "./command-palette";
import { isPublicDemoHost } from "./common";
import { Dialog, DialogContent, DialogTitle } from "./ui/dialog";

function isUsablePaletteTarget(target: HTMLElement): boolean {
  if (!document.hasFocus()) return false;
  if (!target.isConnected || target.ownerDocument !== document) return false;
  if (target.matches(':disabled, [aria-disabled="true"]')) return false;
  if (target.closest('[hidden], [inert], [aria-hidden="true"]')) return false;
  const style = window.getComputedStyle(target);
  if (style.visibility === "hidden" || style.visibility === "collapse") return false;
  if (target.getClientRects().length === 0) return false;
  return target.tabIndex >= 0 || target.hasAttribute("tabindex") || target.isContentEditable;
}

function DemoStrip() {
  if (!isPublicDemoHost()) return null;
  return (
    <div className="flex h-9 shrink-0 items-center justify-between gap-3 border-b border-border bg-muted/50 px-4 font-mono text-[11px] tracking-wide text-muted-foreground">
      <span className="flex min-w-0 items-center gap-2 truncate">
        <span className="inline-block size-1.5 shrink-0 rounded-full bg-primary" />
        Live sandbox plane · same binary as runkite serve · fake agents
      </span>
      <a href="/" className="shrink-0 text-primary no-underline hover:underline">
        Product
      </a>
    </div>
  );
}

export function Layout() {
  const location = useLocation();
  const route = useRef(location.key);
  route.current = location.key;
  const [paletteOpen, setPaletteOpen] = useState(false);
  const paletteOpenRef = useRef(false);
  const [paletteOpening, setPaletteOpening] = useState(0);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const main = useRef<HTMLElement>(null);
  const [focusReturn] = useState(() => createPaletteFocusReturn<HTMLElement>({
    activeElement: () => document.activeElement instanceof HTMLElement ? document.activeElement : null,
    isTransientFocus: (target) => !target || target === document.body || target === document.documentElement
      || Boolean(target.closest('[data-command-palette="true"]')),
    isUsable: isUsablePaletteTarget,
    searchFallback: () => Array.from(document.querySelectorAll<HTMLElement>("[data-palette-trigger]"))
      .find(isUsablePaletteTarget) ?? null,
    mainFallback: () => main.current,
    focus: (target) => target.focus({ preventScroll: true }),
  }));
  const openPalette = useCallback((opener: HTMLElement | null) => {
    if (paletteOpenRef.current) return;
    paletteOpenRef.current = true;
    setPaletteOpening(focusReturn.open(opener, route.current));
    setPaletteOpen(true);
  }, [focusReturn]);
  const changePaletteOpen = useCallback((open: boolean) => {
    if (open) {
      openPalette(document.activeElement instanceof HTMLElement ? document.activeElement : null);
    } else {
      paletteOpenRef.current = false;
      setPaletteOpen(false);
    }
  }, [openPalette]);

  useEffect(() => () => focusReturn.cancel(), [focusReturn]);

  useEffect(() => {
    function onKeyDown(e: KeyboardEvent) {
      if (e.key === "k" && (e.metaKey || e.ctrlKey)) {
        e.preventDefault();
        if (e.repeat) return;
        if (paletteOpenRef.current) changePaletteOpen(false);
        else openPalette(document.activeElement instanceof HTMLElement ? document.activeElement : null);
      }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [changePaletteOpen, openPalette]);

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-background text-foreground">
      <DemoStrip />
      <div className="flex min-h-0 flex-1 overflow-hidden">
        <AppSidebar />

        <Dialog open={mobileNavOpen} onOpenChange={setMobileNavOpen}>
          <DialogContent
            className="fixed inset-y-0 left-0 top-0 flex h-full w-72 max-w-[85vw] translate-x-0 translate-y-0 flex-col gap-0 rounded-none border-y-0 border-l-0 p-0 data-[state=closed]:slide-out-to-left data-[state=open]:slide-in-from-left data-[state=closed]:zoom-out-100 data-[state=open]:zoom-in-100 sm:max-w-72"
            aria-describedby={undefined}
          >
            <DialogTitle className="sr-only">Navigation</DialogTitle>
            <div className="flex h-full flex-col bg-sidebar text-sidebar-foreground">
              <SidebarBrand />
              <NavLinks onNavigate={() => setMobileNavOpen(false)} />
              <SignOutButton />
            </div>
          </DialogContent>
        </Dialog>

        <div className="flex min-w-0 flex-1 flex-col">
          <AppHeader
            onOpenCommandPalette={openPalette}
            onOpenMobileNav={() => setMobileNavOpen(true)}
          />
          <main ref={main} tabIndex={-1} className="flex-1 overflow-y-auto px-4 py-5 sm:px-6 sm:py-6 lg:px-8 lg:py-8">
            <div className="mx-auto max-w-7xl">
              <Outlet />
            </div>
          </main>
        </div>
        <CommandPalette
          open={paletteOpen}
          onOpenChange={changePaletteOpen}
          onLeave={() => focusReturn.cancel()}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (!paletteOpenRef.current) focusReturn.restore(paletteOpening, route.current);
          }}
        />
      </div>
    </div>
  );
}
