export interface InvestigationReadState<T> {
  data: T | null;
  loading: boolean;
  error: string | null;
}

export function investigationReadFailure(error: unknown): string {
  const status = error && typeof error === "object" && "status" in error ? error.status : null;
  if (status === 401 || status === 403) return "Investigation access is unavailable. Previously loaded evidence has been cleared. Sign in with the required permission and tenant scope.";
  if (status === 400) return "The investigation reference is invalid. Open it from the original approval or connector action.";
  if (status === 404) return "The anchor record is unavailable in this tenant. This does not prove the operation never occurred.";
  if (status === 501) return "Operation investigation is unsupported by this state backend.";
  if (error instanceof Error && error.name === "TimeoutError") return "The bounded investigation read timed out. No records are displayed. Refresh explicitly to try another read.";
  return "Investigation evidence could not be loaded or is unsupported by this UI. No records are displayed. Refresh explicitly to try another read.";
}

/** One bounded read per load or manual refresh. No background probes or retries. */
export function readInvestigation<T>(load: (signal: AbortSignal) => Promise<unknown>, parse: (value: unknown) => T | null, emit: (state: InvestigationReadState<T>) => void): () => void {
  const controller = new AbortController();
  const signal = AbortSignal.any([controller.signal, AbortSignal.timeout(10_000)]);
  let stopped = false;
  emit({ data: null, loading: true, error: null });
  void (async () => {
    try {
      const value = await load(signal);
      signal.throwIfAborted();
      if (stopped) return;
      const data = parse(value);
      if (!data) throw new Error("Unsupported investigation evidence.");
      emit({ data, loading: false, error: null });
    } catch (error) {
      if (!stopped) emit({ data: null, loading: false, error: investigationReadFailure(error) });
    }
  })();
  return () => { stopped = true; controller.abort(); };
}
