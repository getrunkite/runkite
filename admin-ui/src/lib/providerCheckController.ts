import type { CredentialProviderCheckResult } from "../api/types.ts";
import type { ProviderCheckHTTPResult } from "../api/provider-check.ts";
import { parseProviderCheckResult, providerCheckRequest, type ProviderCheckScope } from "./providerCheck.ts";

export interface ProviderCheckCooldown { notBefore: number }
export interface ProviderCheckState {
  phase: "idle" | "running" | "receipt" | "unknown" | "blocked" | "rejected" | "rate_limited";
  result: CredentialProviderCheckResult | null;
  message: string | null;
  retryAt: number | null;
}
const initial = (): ProviderCheckState => ({ phase: "idle", result: null, message: null, retryAt: null });
function retryTime(header: string | null, now: number): number {
  if (header && /^[0-9]{1,5}$/.test(header)) return now + Math.min(Number(header), 86_400) * 1_000;
  const date = header && header.length <= 64 ? Date.parse(header) : NaN;
  return Number.isFinite(date) && date >= now ? Math.min(date, now + 86_400_000) : now + 60_000;
}

/** A local request sequence is not a server idempotency key or a retry promise. */
export class ProviderCheckController {
  private state: ProviderCheckState = initial();
  private sequence = 0;
  private abort: AbortController | null = null;
  private disposed = false;
  private readonly scope: Readonly<ProviderCheckScope>;
  private readonly send: (scope: ProviderCheckScope, signal: AbortSignal) => Promise<ProviderCheckHTTPResult>;
  private readonly changed: (state: ProviderCheckState) => void;
  private readonly cooldown: ProviderCheckCooldown;
  private readonly now: () => number;
  constructor(scope: ProviderCheckScope, send: (scope: ProviderCheckScope, signal: AbortSignal) => Promise<ProviderCheckHTTPResult>, changed: (state: ProviderCheckState) => void, cooldown: ProviderCheckCooldown = { notBefore: 0 }, now: () => number = Date.now) {
    this.send = send; this.changed = changed; this.cooldown = cooldown; this.now = now;
    providerCheckRequest(scope);
    this.scope = Object.freeze({ ...scope });
    this.state = this.restingState();
  }
  snapshot(): ProviderCheckState { return this.state; }
  private restingState(): ProviderCheckState {
    return this.cooldown.notBefore > this.now() ? { phase: "rate_limited", result: null, message: "The server requested a pause before another explicit check.", retryAt: this.cooldown.notBefore } : initial();
  }
  private publish(state: ProviderCheckState) { this.state = Object.freeze(state); this.changed(this.state); }
  clear() { this.sequence++; this.abort?.abort(); this.abort = null; this.publish(this.restingState()); }
  dispose() { this.disposed = true; this.sequence++; this.abort?.abort(); this.abort = null; this.state = initial(); }
  async run(confirmed: boolean): Promise<void> {
    if (!confirmed || this.disposed || this.state.phase === "running" || this.state.phase === "blocked") return;
    if (this.cooldown.notBefore > this.now()) { this.publish({ phase: "rate_limited", result: null, message: "The server requested a pause before another explicit check.", retryAt: this.cooldown.notBefore }); return; }
    const sequence = ++this.sequence;
    const abort = new AbortController(); this.abort = abort;
    this.publish({ phase: "running", result: null, message: null, retryAt: null });
    try {
      const response = await this.send(this.scope, abort.signal);
      if (this.disposed || sequence !== this.sequence) return;
      if (response.status === 401 || response.status === 403) {
        this.publish({ phase: "blocked", result: null, message: "Provider-check authorization is unavailable. Retained check evidence was cleared. Refresh metadata after signing in with a verified explicit Admin identity.", retryAt: null });
        return;
      }
      if (response.status === 429) {
        this.cooldown.notBefore = retryTime(response.retryAfter, this.now());
        this.publish({ phase: "rate_limited", result: null, message: "The server rate limited this check. No automatic retry will occur.", retryAt: this.cooldown.notBefore });
        return;
      }
      const result = parseProviderCheckResult(response.body, this.scope);
      if (result?.receipt && (response.status === 200 && result.audit_state === "recorded" || response.status === 503 && result.audit_state === "unconfirmed")) {
        this.publish({ phase: "receipt", result, message: response.status === 503 || result.audit_state === "unconfirmed" ? "The provider check returned a receipt, but audit recording was not confirmed. Do not repeat it automatically." : null, retryAt: null });
      } else if (response.status >= 400 && result?.audit_state === "not_started" && result.receipt === null) {
        this.publish({ phase: "rejected", result: null, message: "The server reports that no provider check started. Refresh availability and inspect the registered binding and verification profile before another explicit attempt." + (result.serving_context === "superseded" ? " The serving configuration changed before the response." : ""), retryAt: null });
      } else if ([400, 409, 413, 415, 422, 501].includes(response.status)) {
        this.publish({ phase: "rejected", result: null, message: "The server could not admit this provider check using the selected metadata. Refresh availability and inspect the registered binding and verification profile before another explicit attempt.", retryAt: null });
      } else {
        this.publish({ phase: "unknown", result: null, message: "Provider check evidence unavailable. No usable check receipt was received. A provider request may have occurred. This does not establish that the check was never run. No automatic retry was made.", retryAt: null });
      }
    } catch {
      if (!this.disposed && sequence === this.sequence) this.publish({ phase: "unknown", result: null, message: "The response was lost or could not be read. The provider-check outcome is unknown. No automatic retry was made.", retryAt: null });
    } finally { if (sequence === this.sequence) this.abort = null; }
  }
}
