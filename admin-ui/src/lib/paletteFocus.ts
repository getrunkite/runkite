export interface PaletteFocusEnvironment<T> {
  activeElement(): T | null;
  isTransientFocus(target: T | null): boolean;
  isUsable(target: T): boolean;
  searchFallback(): T | null;
  mainFallback(): T | null;
  focus(target: T): void;
}

/** Keep delayed dialog cleanup bound to the opening that owns it. */
export function createPaletteFocusReturn<T>(environment: PaletteFocusEnvironment<T>) {
  let sequence = 0;
  let pending: { sequence: number; opener: T | null; route: string } | null = null;

  return {
    open(opener: T | null, route: string) {
      // A shortcut can reopen during the previous dialog's exit animation.
      const origin = pending?.route === route && environment.isTransientFocus(opener) ? pending.opener : opener;
      pending = { sequence: ++sequence, opener: origin, route };
      return sequence;
    },
    cancel() {
      pending = null;
    },
    restore(opening: number, route: string) {
      const record = pending;
      if (!record || record.sequence !== opening) return;
      pending = null;
      if (record.route !== route) return;

      const active = environment.activeElement();
      if (active !== record.opener && !environment.isTransientFocus(active)) return;

      for (const target of [record.opener, environment.searchFallback(), environment.mainFallback()]) {
        if (target && environment.isUsable(target)) {
          environment.focus(target);
          return;
        }
      }
    },
  };
}
