import { type PendingWrite } from "@langchain/langgraph-checkpoint";
/**
 * LangGraph.js 1.8 writes one array per interrupt channel. Its reader
 * flattens the array, while 1.4 expects the interrupt object in each row.
 * Both can read a singleton object. Keep grouped interrupts intact because
 * Postgres reserves a single write index per task for this channel.
 */
export declare function persistentWrites(writes: PendingWrite[]): PendingWrite[];
