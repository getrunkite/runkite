import { INTERRUPT, type PendingWrite } from "@langchain/langgraph-checkpoint";

/**
 * LangGraph.js 1.8 writes one array per interrupt channel. Its reader
 * flattens the array, while 1.4 expects the interrupt object in each row.
 * Both can read a singleton object. Keep grouped interrupts intact because
 * Postgres reserves a single write index per task for this channel.
 */
export function persistentWrites(writes: PendingWrite[]): PendingWrite[] {
  return writes.map((write) => {
    const [channel, value] = write;
    if (channel === INTERRUPT && Array.isArray(value) && value.length === 1 && typeof value[0]?.id === "string") {
      return [channel, value[0]];
    }
    return write;
  });
}
