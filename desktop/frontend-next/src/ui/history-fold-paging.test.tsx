// @vitest-environment jsdom
// Regression for "往上加载时过程折叠展开": an older page arrives under a
// mid-turn boundary; useHistoryAnchor restores the scroll anchor through land().
// The restore must not open the folds around the anchor (land(reveal=false) ->
// boxOf, never landingBox): a process block the reader left folded stays
// folded, and an anchor with no layout box writes no scrollTop.
import { afterEach, beforeEach, expect, it } from "vitest";
import { cleanup, fireEvent, render } from "@testing-library/react";
import "./testkit";
import { Transcript } from "./Transcript";
import { FOLD_DEFAULTS, setFoldModes } from "../state/prefs";
import type { Item } from "../state/session";
import type { HistoryPaging } from "./useHistoryPages";

const noop = async () => undefined as never;
const same = {
  entering: [] as string[], onEntered: () => {}, waiting: {} as Record<string, never>, onExtInvoke: () => {},
  checkpoints: new Map(), onOpenProject: () => {}, onKeepHere: () => {}, takeovers: {},
};

const thought = (id: string, reasoning: string): Item => ({ t: "say", id, text: "", reasoning, done: true });
const ran = (id: string): Item => ({ t: "tool", id, running: false, children: [], tool: { id, name: "bash", args: "{}", readOnly: false } as never });
const said = (id: string, text: string): Item => ({ t: "say", id, text, reasoning: "", done: true });

const origRect = Element.prototype.getBoundingClientRect;

beforeEach(() => setFoldModes(FOLD_DEFAULTS));
afterEach(() => { Element.prototype.getBoundingClientRect = origRect; cleanup(); });

it("an older page restored under a mid-turn boundary leaves a folded 过程 block folded", () => {
  // page boundary cut inside a turn: first row is a thought, no user message
  const page: Item[] = [thought("a", "first thought"), ran("t1"), said("s1", "found it")];
  const scroll = { current: null as HTMLDivElement | null };
  const paging = (revision: number): HistoryPaging => ({
    snapshot: "s", revision, hasMore: true, busy: false, failed: false, earlier: 100,
    more: async () => {}, reload: async () => {},
  });
  const view = (revision: number) => (
    <Transcript items={page} {...same} scroll={scroll} historyPaging={paging(revision)} revision={revision} hidden={false} focus={null}
      onApprove={noop} onFullAccess={noop} onPlan={noop} onAnswer={noop} onForget={noop} onExtSubmit={noop}
      onPrepareRewind={noop} onCommitRewind={noop} onPrepareFileRevert={noop} onCommitFileRevert={noop} needsProject={false} />
  );
  const { rerender } = render(view(1));
  const details = document.querySelector<HTMLDetailsElement>("details.steps-fold")!;
  expect(details.open).toBe(false); // default live timing, idle session: folded

  // jsdom has no layout: stub only the rect measurement (getClientRects stays empty,
  // so the anchor has no layout box and the restore must not write a scroll top)
  const rect = { top: 100, bottom: 130, height: 30, width: 100, left: 0, right: 100, x: 0, y: 0, toJSON() {} } as DOMRect;
  Element.prototype.getBoundingClientRect = () => rect;

  // reader at the top scrolls up → requests an older page
  fireEvent.wheel(scroll.current!, { deltaY: -20 });
  // the page arrives → paging.revision bumps → anchor restore (land) runs
  rerender(view(2));

  expect(details.open).toBe(false);
});
