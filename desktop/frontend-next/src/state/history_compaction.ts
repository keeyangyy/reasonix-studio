import type { LatestCompaction } from "../port/session";
import type { AgentPort } from "../port/port";
import type { Item } from "./session_types";

// The live compaction card comes from compaction_started/done, which a reload
// does not replay. The host records the last finished fold beside the session,
// so a reopened transcript can rebuild the card after the message it covered.
export interface HistoryCompaction {
  anchorMsgIndex: number;
  card: Extract<Item, { t: "compaction" }>["c"];
  // at remembers where the anchor message ended in the rebuilt transcript.
  at(index: number, length: number): void;
  // insert places the finished card there; no anchor on the loaded page means no card.
  insert(out: Item[], allocate: () => string): void;
}

// The latest-compaction read is optional: it must never hold up history
// restore, so a stalled read falls back to null after a short wait.
export function latestCompactionWithin(port: Pick<AgentPort, "latestCompaction">, ms = 1500): Promise<LatestCompaction | null> {
  const read = port.latestCompaction?.().catch(() => null) ?? Promise.resolve(null);
  return new Promise((resolve) => {
    const timer = setTimeout(() => resolve(null), ms);
    read.then((record) => { clearTimeout(timer); resolve(record ?? null); });
  });
}

export function historyCompaction(record: LatestCompaction | null | undefined): HistoryCompaction | null {  if (!record || typeof record.anchorMsgIndex !== "number" || record.anchorMsgIndex < 0) return null;
  const anchorMsgIndex = record.anchorMsgIndex;
  const card: HistoryCompaction["card"] = {
    trigger: record.trigger, messages: record.messages, summary: record.summary,
    sourceTokens: record.sourceTokens, projectionTokens: record.projectionTokens,
  };
  let pos: number | null = null;
  return {
    anchorMsgIndex, card,
    at(index, length) { if (index === anchorMsgIndex) pos = length; },
    insert(out, allocate) {
      if (pos !== null) out.splice(pos, 0, { t: "compaction", id: allocate(), c: card, done: true });
    },
  };
}
