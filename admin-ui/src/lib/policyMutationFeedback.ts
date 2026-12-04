import type { PolicyReloadStatus } from "../api/client.ts";

/** A successful SQL mutation is separate from local and fleet enforcement. */
export function policyMutationFeedback(title: string, reload: PolicyReloadStatus | null, id?: string) {
  const prefix = id ? `${id}. ` : "";
  if (reload === "pending") {
    return {
      kind: "warning" as const,
      title: `${title}; local refresh pending`,
      description: `${prefix}Change committed to SQL, but this replica could not reload policy. Its last applied snapshot remains in use. Background synchronization will retry. Other replicas are not acknowledged.`,
      duration: 15000,
    };
  }
  if (reload === "disabled") {
    return {
      kind: "warning" as const,
      title: `${title}; local policy engine disabled`,
      description: `${prefix}Change committed to SQL. This replica has no enabled policy engine to refresh. Other replicas are not acknowledged.`,
      duration: 15000,
    };
  }
  if (reload === "applied") {
    return {
      kind: "success" as const,
      title,
      description: `${prefix}Snapshot applied on this replica. Other replicas synchronize separately.`,
      duration: 6000,
    };
  }
  return {
    kind: "info" as const,
    title,
    description: `${prefix}Change committed to SQL. The server did not report a local policy reload status. Verify enforcement on the target replica.`,
    duration: 15000,
  };
}
