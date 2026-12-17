// Local Playground exercise only. No event log, tool payloads or run bindings.
export const activities = ["read", "edit", "check"] as const;
export const outcomes = ["completed", "failed", "unknown"] as const;
export const activityLimit = 100;
export const previewMinutes = 15;

type Activity = typeof activities[number];
type Outcome = typeof outcomes[number];
type Counts = Record<Activity, Record<Outcome, number>>;

export type Preview = {
  mode: "example" | "manual";
  expires: number;
  counts: Counts;
} | null;

type Action =
  | { type: "example" | "manual"; now: number }
  | { type: "add"; activity: Activity; outcome: Outcome; now: number }
  | { type: "clear" };

export function outcomeTotal(counts: Counts, outcome: Outcome) {
  return activities.reduce((sum, activity) => sum + counts[activity][outcome], 0);
}

export function activityTotal(counts: Counts) {
  return outcomes.reduce((sum, outcome) => sum + outcomeTotal(counts, outcome), 0);
}

export function codingActivity(state: Preview, action: Action): Preview {
  if (action.type === "clear" || !Number.isFinite(action.now)) return null;
  if (state && action.now >= state.expires) return null;

  if (action.type === "manual" || action.type === "example") {
    if (state) return state;
    const example = action.type === "example";
    return {
      mode: action.type,
      expires: action.now + previewMinutes * 60_000,
      counts: {
        read: { completed: example ? 2 : 0, failed: 0, unknown: 0 },
        edit: { completed: example ? 1 : 0, failed: 0, unknown: 0 },
        check: { completed: example ? 1 : 0, failed: example ? 1 : 0, unknown: example ? 1 : 0 },
      },
    };
  }

  if (action.type !== "add" || state?.mode !== "manual") return state;
  const { activity, outcome } = action;
  if (!activities.includes(activity) || !outcomes.includes(outcome)
    || activityTotal(state.counts) >= activityLimit) return state;
  const row = state.counts[activity];
  return {
    ...state,
    counts: { ...state.counts, [activity]: { ...row, [outcome]: row[outcome] + 1 } },
  };
}

// Describe precisely what the preview exposes. Never serialize component state.
export function activityReport(state: NonNullable<Preview>) {
  return {
    preview: state.mode,
    counts: activities.map(activity => {
      const { completed, failed, unknown } = state.counts[activity];
      return { activity, completed, failed, unknown };
    }),
  };
}
