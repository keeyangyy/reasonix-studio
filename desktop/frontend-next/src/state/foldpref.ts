import { createContext, useRef, useSyncExternalStore } from "react";
import type { Item } from "./session_types";
import { foldModes, foldScope, onFoldModesChange, shortReplyWidth, showsThinkingPreview, type Fold, type FoldMode, type FoldModes, type FoldScope } from "./prefs";

export function useFoldModes(): FoldModes {
  return useSyncExternalStore(onFoldModesChange, foldModes, foldModes);
}

export function useThinkingPreview(): boolean {
  return useSyncExternalStore(onFoldModesChange, showsThinkingPreview, showsThinkingPreview);
}

export function useFoldScope(): FoldScope {
  return useSyncExternalStore(onFoldModesChange, foldScope, foldScope);
}

export function useShortReplyWidth(): number {
  return useSyncExternalStore(onFoldModesChange, shortReplyWidth, shortReplyWidth);
}

/** Whether a part starts open under its mode, given whether it is still being
 *  written, whether it failed and whether it changed a file. */
export function startsOpen(mode: FoldMode, live = false, failed = false, changed = false): boolean {
  return mode === "open" || (mode === "live" && live) || (mode === "failed" && failed) || (mode === "changed" && changed);
}

/** How a block of this kind starts, recomputed as the part's state changes. A
 *  block the reader has opened or closed keeps that answer instead. */
export function useStartsOpen(kind: Fold, live = false, failed = false, changed = false): boolean {
  return startsOpen(useFoldModes()[kind], live, failed, changed);
}

/** Whether an intermediate-step block starts open under its own mode. `live` is
 *  true while the step after it has not ended, `turnLive` while its turn is
 *  still running. */
export function startsOpenSteps(mode: FoldMode, live: boolean, turnLive: boolean): boolean {
  return mode === "open" || (mode === "live" && live) || (mode === "turn" && turnLive);
}

const NONE: ReadonlySet<string> = new Set();

/** Ids of the work items in the turn that is still running, which is what a
 *  "live" activity group reads: open for the whole turn, not only while one of
 *  its calls runs, so the pauses between calls do not fold it. */
export const LiveWork = createContext<ReadonlySet<string>>(NONE);

export function liveWork(items: readonly Item[], running: boolean): ReadonlySet<string> {
  if (!running) return NONE;
  const ids = new Set<string>();
  for (let i = items.length - 1; i >= 0; i--) {
    const it = items[i];
    if (it.t === "user" && !it.pending) break;
    if (it.t === "tool" || it.t === "reads") ids.add(it.id);
  }
  return ids;
}

/** liveWork held by identity while its members stay the same, so a streamed
 *  token does not hand every activity group a new set to re-render on. */
export function useLiveWork(items: readonly Item[], running: boolean): ReadonlySet<string> {
  const held = useRef<ReadonlySet<string>>(NONE);
  const next = liveWork(items, running);
  if (next.size !== held.current.size || [...next].some((id) => !held.current.has(id))) held.current = next;
  return held.current;
}
