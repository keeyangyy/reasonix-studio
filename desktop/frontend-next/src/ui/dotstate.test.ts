import { describe, expect, it } from "vitest";
import { dotState } from "./dotstate";

describe("dotState", () => {
  it("keeps one state per conversation with the fixed priority", () => {
    expect(dotState({ waiting: true, running: true, unread: true, recent: true })).toBe("waiting");
    expect(dotState({ running: true, unread: true, recent: true })).toBe("running");
    expect(dotState({ unread: true, recent: true })).toBe("unread");
    expect(dotState({ recent: true })).toBe("recent");
    expect(dotState({})).toBe("read");
  });
});
