import { describe, expect, it } from "vitest";
import { fromHistory, type Item } from "./session";

const history = [
  { role: "user" as const, content: "folded question", msgIndex: 0 },
  { role: "assistant" as const, content: "folded answer", msgIndex: 1 },
  { role: "user" as const, content: "recent question", msgIndex: 2 },
  { role: "assistant" as const, content: "recent answer", msgIndex: 3 },
];

// The live card comes from compaction_started/done, which a reload does not
// replay. The host records the last finished fold beside the session, so a
// reopened transcript can rebuild the card after the message it covered.
describe("the last compaction in a reopened session", () => {
  it("comes back as a finished card after the message the fold covered", () => {
    const { items } = fromHistory(history, {
      compaction: { trigger: "manual", messages: 2, summary: "## Goal\n- keep the API", sourceTokens: 900, projectionTokens: 120, anchorMsgIndex: 1 },
    });
    const at = items.findIndex((i) => i.t === "compaction");
    expect(at).toBeGreaterThan(-1);
    const card = items[at] as Extract<Item, { t: "compaction" }>;
    expect(card.done).toBe(true);
    expect(card.c).toMatchObject({ trigger: "manual", messages: 2, summary: "## Goal\n- keep the API" });
    expect(items[at - 1]).toMatchObject({ t: "say", text: "folded answer" });
    expect(items[at + 1]).toMatchObject({ t: "user", text: "recent question" });
  });

  it("is not drawn when the anchor message is not on the loaded page", () => {
    const { items } = fromHistory(history.slice(2), {
      compaction: { trigger: "manual", messages: 2, summary: "x", anchorMsgIndex: 1 },
    });
    expect(items.some((i) => i.t === "compaction")).toBe(false);
  });

  it("uses the snapshot-scoped id when rebuilding a paged history", () => {
    const { items } = fromHistory(history, {
      snapshot: "snap",
      compaction: { messages: 2, summary: "x", anchorMsgIndex: 1 },
    });
    const card = items.find((i) => i.t === "compaction") as Extract<Item, { t: "compaction" }> | undefined;
    expect(card?.id.startsWith("history:snap:")).toBe(true);
  });
});
