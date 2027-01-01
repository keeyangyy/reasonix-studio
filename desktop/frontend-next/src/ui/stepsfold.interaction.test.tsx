// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render } from "@testing-library/react";
import "./testkit";
import { Transcript } from "./Transcript";
import { FOLD_DEFAULTS, setFoldModes, type FoldScope } from "../state/prefs";
import type { Item } from "../state/session";

const reset = () => setFoldModes({ ...FOLD_DEFAULTS, midsteps: "open" });
afterEach(() => {
  cleanup();
  reset();
});
beforeEach(reset);

const noop = async () => undefined as never;
const same = { entering: [] as string[], onEntered: () => {}, waiting: {}, scroll: { current: null }, onExtInvoke: () => {}, checkpoints: new Map(), onOpenProject: () => {}, onKeepHere: () => {}, takeovers: {} };
const view = (items: Item[], extra: { turnRunning?: boolean; foldScope?: FoldScope; foldWidth?: number } = {}) => (
  <Transcript items={items} {...same} revision={items.length} hidden={false} focus={null} onApprove={noop} onFullAccess={noop} onPlan={noop} onAnswer={noop} onForget={noop}
    onExtSubmit={noop} onPrepareRewind={noop} onCommitRewind={noop} onPrepareFileRevert={noop} onCommitFileRevert={noop} needsProject={false} {...extra} />
);

const thought = (id: string, reasoning: string): Item => ({ t: "say", id, text: "", reasoning, done: true });
const ran = (id: string, err?: string, running = false): Item => ({ t: "tool", id, running, children: [], tool: { id, name: "bash", args: "{}", readOnly: false, ...(err ? { err } : {}) } as never });
const said = (id: string, text: string, done = true): Item => ({ t: "say", id, text, done, reasoning: "" });
const notice = (id: string, code: string, level = "info", text = "job note"): Item => ({ t: "notice", id, level, code, text });

const blocks = () => [...document.querySelectorAll<HTMLDetailsElement>("details.steps-fold")];
const turn: Item[] = [
  { t: "user", id: "u1", text: "fix it" },
  thought("a", "first thought"), ran("t1"),
  thought("b", "second thought"), ran("t2"),
  said("s1", "found it"),
];

describe("process rows under one block", () => {
  it("is open by default with the block header and its steps inside", () => {
    render(view(turn));
    expect(blocks()).toHaveLength(1);
    expect(blocks()[0].open).toBe(true);
    const summary = blocks()[0].querySelector("summary")!.textContent!;
    expect(summary).toContain("过程");
    expect(summary).toContain("2 项操作");
    expect(summary).toContain("2 段思考");
    for (const id of ["a", "t1", "b", "t2"]) expect(blocks()[0].querySelector(`[data-item="${id}"]`), id).not.toBeNull();
    expect(blocks()[0].querySelector('[data-item="s1"]')).toBeNull();
  });

  it("starts folded in the folded mode and opens on a click, keeping that choice", () => {
    setFoldModes({ midsteps: "folded" });
    const { rerender } = render(view(turn));
    expect(blocks()[0].open).toBe(false);
    const group = blocks()[0];
    fireEvent.click(group.querySelector("summary")!);
    group.open = true;
    fireEvent(group, new Event("toggle"));
    expect(blocks()[0].open).toBe(true);
    rerender(view(turn));
    expect(blocks()[0].open).toBe(true);
  });

  it("stays open by hand even after the mode folds it again", () => {
    const { rerender } = render(view(turn));
    expect(blocks()[0].open).toBe(true);
    const group = blocks()[0];
    fireEvent.click(group.querySelector("summary")!);
    group.open = false;
    fireEvent(group, new Event("toggle"));
    expect(blocks()[0].open).toBe(false);
    setFoldModes({ midsteps: "open" });
    rerender(view(turn));
    expect(blocks()[0].open).toBe(false);
  });

  it("does not keep a browser-driven expansion as the reader's own choice", () => {
    setFoldModes({ midsteps: "folded" });
    const { rerender } = render(view(turn));
    expect(blocks()[0].open).toBe(false);
    const group = blocks()[0];
    group.open = true;
    fireEvent(group, new Event("toggle"));
    setFoldModes({ midsteps: "open" });
    rerender(view(turn));
    expect(blocks()[0].open).toBe(true);
    setFoldModes({ midsteps: "folded" });
    rerender(view(turn));
    expect(blocks()[0].open).toBe(false);
  });

  it("keeps a manual close even when the closed state matches the mode", () => {
    setFoldModes({ midsteps: "folded" });
    const { rerender } = render(view(turn));
    expect(blocks()[0].open).toBe(false);
    const group = blocks()[0];
    // A programmatic expansion (find-in-page / landing) is not the reader's choice.
    group.open = true;
    fireEvent(group, new Event("toggle"));
    // The reader then closes it by clicking the summary.
    fireEvent.click(group.querySelector("summary")!);
    group.open = false;
    fireEvent(group, new Event("toggle"));
    setFoldModes({ midsteps: "open" });
    rerender(view(turn));
    expect(blocks()[0].open).toBe(false);
  });

  it("marks what failed on the block line", () => {
    setFoldModes({ midsteps: "folded" });
    render(view([{ t: "user", id: "u1", text: "fix it" }, thought("a", "try"), ran("bad", "exit 1")]));
    expect(blocks()[0].hasAttribute("data-failed")).toBe(true);
    expect(blocks()[0].querySelector("summary")!.textContent).toContain("1 项失败");
  });

  it("shows the running call on a folded block", () => {
    setFoldModes({ midsteps: "folded" });
    render(view([{ t: "user", id: "u1", text: "fix it" }, thought("a", "try"), ran("t1", undefined, true)], { turnRunning: true }));
    expect(blocks()[0].open).toBe(false);
    expect(blocks()[0].querySelector(".activity-now")).not.toBeNull();
  });

  it("folds short replies with their work into the block and counts the words", () => {
    setFoldModes({ ...FOLD_DEFAULTS, midsteps: "open" });
    render(view([
      { t: "user", id: "u1", text: "go" },
      said("s1", "继续：查一下"),
      ran("t1"),
      said("s2", "完成"),
    ], { foldScope: "short", foldWidth: 160 }));
    expect(blocks()).toHaveLength(1);
    const summary = blocks()[0].querySelector("summary")!.textContent!;
    expect(summary).toContain("1 项操作");
    expect(summary).toContain("文字 1");
    expect(blocks()[0].querySelector('[data-item="s1"]')).not.toBeNull();
    expect(blocks()[0].querySelector('[data-item="s2"]')).toBeNull();
  });

  it("starts closed under the default live mode once the turn has settled", () => {
    setFoldModes(FOLD_DEFAULTS);
    render(view(turn));
    expect(blocks()[0].open).toBe(false);
  });

  it("folds process notices into the block, counts them, and marks the header warning", () => {
    setFoldModes({ midsteps: "folded" });
    render(view([
      { t: "user", id: "u1", text: "go" },
      thought("a", "one"), ran("t1"),
      notice("n1", "job_started"),
      notice("n2", "job_failed", "warn"),
      notice("n3", "await_user"),
    ]));
    expect(blocks()).toHaveLength(1);
    const group = blocks()[0];
    expect(group.open).toBe(false);
    expect(group.querySelector("summary")!.textContent).toContain("2 条提示");
    expect(group.hasAttribute("data-warn")).toBe(true);
    expect(group.hasAttribute("data-failed")).toBe(false);
    expect(group.querySelectorAll(".steps-fold-body .notice-bar")).toHaveLength(2);
    const outside = [...document.querySelectorAll(".notice-bar")].filter((el) => !el.closest(".steps-fold-body"));
    expect(outside).toHaveLength(1);
  });
});

describe("the process-fold mode decides when a block is open", () => {
  it("进行中展开: open while the next row is streaming or still the turn's last, closed once more content follows or the turn ends", () => {
    setFoldModes({ midsteps: "live" });
    const streaming = [...turn.slice(0, 4), said("s1", "found it", false)];
    const { rerender } = render(view(streaming, { turnRunning: true }));
    expect(blocks()[0].open).toBe(true);
    rerender(view(turn, { turnRunning: true }));
    expect(blocks()[0].open).toBe(true); // the finished reply may still be the final answer
    rerender(view([...turn, thought("c", "more work")], { turnRunning: true }));
    expect(blocks()[0].open).toBe(false); // more content followed: confirmed mid-process
    rerender(view(turn, { turnRunning: false }));
    expect(blocks()[0].open).toBe(false);
  });

  it("本轮展开: open while the turn runs, closed once it ends", () => {
    setFoldModes({ midsteps: "turn" });
    const { rerender } = render(view(turn, { turnRunning: true }));
    expect(blocks()[0].open).toBe(true);
    rerender(view(turn, { turnRunning: false }));
    expect(blocks()[0].open).toBe(false);
  });

  it("折叠: stays closed while running and after the turn ends", () => {
    setFoldModes({ midsteps: "folded" });
    const { rerender } = render(view(turn, { turnRunning: true }));
    expect(blocks()[0].open).toBe(false);
    rerender(view(turn, { turnRunning: false }));
    expect(blocks()[0].open).toBe(false);
  });
});

describe("a process block keeps its identity when its rows grow at either end", () => {
  it("keeps the same element and the manual open state when an older page prepends rows into it", () => {
    setFoldModes({ midsteps: "folded" });
    const later: Item[] = [thought("b", "second thought"), ran("t2"), said("s1", "found it")];
    const { rerender } = render(view(later));
    expect(blocks()).toHaveLength(1);
    const first = blocks()[0];
    expect(first.open).toBe(false);
    fireEvent.click(first.querySelector("summary")!);
    first.open = true;
    fireEvent(first, new Event("toggle"));
    expect(blocks()[0].open).toBe(true);

    rerender(view([thought("a", "first thought"), ran("t1"), ...later]));
    expect(blocks()).toHaveLength(1);
    expect(blocks()[0]).toBe(first); // not remounted
    expect(blocks()[0].open).toBe(true); // the reader's choice survives
  });

  it("keeps the same element when streaming appends rows to its tail", () => {
    setFoldModes({ midsteps: "folded" });
    const { rerender } = render(view([thought("b", "second thought"), ran("t2"), said("s1", "found it")]));
    const first = blocks()[0];
    rerender(view([thought("b", "second thought"), ran("t2"), ran("t3"), said("s1", "found it")]));
    expect(blocks()[0]).toBe(first);
  });
});