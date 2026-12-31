// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import "./testkit";
import { Transcript } from "./Transcript";
import { FOLD_DEFAULTS, setFoldModes, type FoldScope } from "../state/prefs";
import type { Item } from "../state/session";

afterEach(() => { cleanup(); setFoldModes(FOLD_DEFAULTS); });

const noop = async () => undefined as never;
const same = { entering: [] as string[], onEntered: () => {}, waiting: {}, scroll: { current: null }, onExtInvoke: () => {}, checkpoints: new Map(), onOpenProject: () => {}, onKeepHere: () => {}, takeovers: {} };
const view = (items: Item[], extra: { foldScope?: FoldScope; foldWidth?: number; turnRunning?: boolean } = {}) => (
  <Transcript items={items} {...same} revision={items.length} hidden={false} focus={null} onApprove={noop} onFullAccess={noop} onPlan={noop} onAnswer={noop} onForget={noop}
    onExtSubmit={noop} onPrepareRewind={noop} onCommitRewind={noop} onPrepareFileRevert={noop} onCommitFileRevert={noop} needsProject={false} {...extra} />
);
const tool = (id: string, err?: string): Item => ({ t: "tool", id, running: false, children: [], tool: { id, name: "bash", args: "{}", readOnly: false, ...(err ? { err } : {}) } as never });
const turn: Item[] = [
  { t: "user", id: "u1", text: "fix it", authoredTurn: 1, msgIndex: 0 },
  { t: "say", id: "s1", text: "looking", done: true },
  tool("t1"),
  { t: "say", id: "s2", text: "found the cause", done: true },
  tool("t2"),
  { t: "say", id: "s3", text: "all done", done: true },
];
const blocks = () => [...document.querySelectorAll<HTMLDetailsElement>("details.steps-fold")];
const inside = (id: string) => blocks().some((b) => b.querySelector(`[data-item="${id}"]`));
const shown = (id: string) => document.querySelector(`[data-item="${id}"]`) !== null;

describe("a turn's process block by scope and gate", () => {
  it("keeps every reply outside in the default steps scope", () => {
    render(view(turn));
    expect(blocks()).toHaveLength(0);
    for (const id of ["s1", "t1", "s2", "t2", "s3"]) expect(shown(id), id).toBe(true);
  });

  it("short folds short replies with their work and leaves the final reply outside", () => {
    render(view(turn, { foldScope: "short", foldWidth: 160 }));
    expect(blocks()).toHaveLength(1);
    for (const id of ["s1", "t1", "s2", "t2"]) expect(inside(id), id).toBe(true);
    expect(inside("s3")).toBe(false);
    expect(shown("s3")).toBe(true);
    expect(inside("u1")).toBe(false);
  });

  it("short uses the threshold: a longer reply stays with its work", () => {
    render(view(turn, { foldScope: "short", foldWidth: 10 }));
    expect(blocks()).toHaveLength(1);
    expect(inside("s1")).toBe(true);
    expect(inside("s2")).toBe(false);
    expect(inside("t2")).toBe(false);
    expect(shown("s2")).toBe(true);
  });

  it("all folds every reply before the final one", () => {
    render(view(turn, { foldScope: "all" }));
    expect(blocks()).toHaveLength(1);
    for (const id of ["s1", "t1", "s2", "t2"]) expect(inside(id), id).toBe(true);
    expect(inside("s3")).toBe(false);
  });

  it("keeps a segment's last reply outside when a gate splits the turn", () => {
    const gate: Item = { t: "approval", id: "p1", a: { id: "a1", tool: "exit_plan_mode", subject: "", kind: "plan" }, verdict: "start" };
    render(view([
      turn[0],
      { t: "say", id: "a", text: "plan first", done: true },
      gate,
      { t: "say", id: "b", text: "do it", done: true },
      tool("tt"),
      { t: "say", id: "c", text: "done", done: true },
    ], { foldScope: "all" }));
    expect(blocks()).toHaveLength(1);
    expect(inside("a")).toBe(false);
    expect(inside("b")).toBe(true);
    expect(inside("c")).toBe(false);
    expect(shown("a")).toBe(true);
    expect(shown("c")).toBe(true);
  });

  it("keeps per-message actions inside the block and the person's message outside", () => {
    render(view(turn, { foldScope: "short" }));
    const inner = document.querySelector('details.steps-fold [data-item="s2"]')!;
    expect(inner.querySelector(".acts, .copy")).not.toBeNull();
    expect(blocks()[0].contains(document.querySelector('[data-item="u1"]')!)).toBe(false);
  });

  it("keeps the final reply outside when the turn ends on thinking alone", () => {
    const ended: Item[] = [...turn, { t: "say", id: "th", text: "", reasoning: "weighing it", done: true }];
    render(view(ended, { foldScope: "all" }));
    expect(blocks()).toHaveLength(2);
    expect(inside("s3")).toBe(false);
    expect(blocks()[0].querySelector('[data-item="th"]')).toBeNull();
    expect(blocks()[1].querySelector('[data-item="th"]')).not.toBeNull();
  });

  it("marks the block when something inside failed", () => {
    render(view([
      turn[0],
      { t: "say", id: "a", text: "go", done: true },
      tool("bad", "exit 1"),
      { t: "say", id: "b", text: "all done", done: true },
    ], { foldScope: "all" }));
    expect(blocks()[0].hasAttribute("data-failed")).toBe(true);
  });
});
