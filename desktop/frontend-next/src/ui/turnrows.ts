import { visibleSurfaceOfTool } from "./surface/call";
import type { Item } from "../state/session";
import type { FoldScope } from "../state/prefs";
import { chartOfTool } from "./chart/spec";
import { isPlanGate } from "./planLive";

export type Row = { item: Item; activity?: Item[] } | { activity: Item[] };
export type StepsRow = { steps: Row[]; id: string; live: boolean; turnLive: boolean };
export type Shown = Row | StepsRow;

export interface TranscriptRowsOptions {
  /** The last turn of these items is still running. */
  running?: boolean;
  /** Which intermediate content joins the process block (default: steps only). */
  scope?: FoldScope;
  /** The widest reply, in display columns, that short scope still folds. */
  shortWidth?: number;
}

const DEFAULT_SCOPE: FoldScope = "steps";
const DEFAULT_SHORT_WIDTH = 160;

/** drawn reports whether a sentence has anything to show. One that does not
 *  draws nothing, so it cannot host work either. */
export function drawn(item: Item): boolean {
  return item.t === "say" && Boolean(item.text.trim() || item.reasoning?.trim());
}

/** hosts reports whether work after an item reads as its own. A started plan's
 *  card is what the work after it is doing, as a sentence is what its work did. */
function hosts(item: Item): boolean {
  return drawn(item) || (item.t === "approval" && item.verdict === "start" && isPlanGate(item.a));
}

const restatesPlan = (item: Item) => item.t === "tool" && item.tool.name === "todo_write" && !item.tool.parentId && !item.tool.err;

/** eachCall spreads a merged run of reads back into its calls: inside the
 *  execution group every call is its own row, as the boards draw them. */
export function eachCall(item: Item): Item[] {
  return item.t === "reads" ? item.tools.map((tool, i) => ({ t: "tool", id: `${item.id}:${i}`, tool, running: false, children: [] })) : [item];
}

/** repeatedSpeakers names the sentences that continue one the same model just
 *  said: the speaker is already on screen, so only a change of model is worth a
 *  header. A user message starts the speaker over. */
export function repeatedSpeakers(items: Item[]): Set<string> {
  const out = new Set<string>();
  let last: Extract<Item, { t: "say" }> | null = null;
  for (const item of items) {
    if (item.t === "user" && !item.pending) last = null;
    if (item.t !== "say" || !drawn(item)) continue;
    if (last && (!item.model || !last.model || item.model === last.model)) out.add(item.id);
    last = item;
  }
  return out;
}

/** sameMembers is whether two sets hold the same ids, so a caller can keep the
 *  reference it already handed out: a new Set on every streamed chunk would
 *  re-render every row that receives it. */
export function sameMembers(a: ReadonlySet<string>, b: ReadonlySet<string>): boolean {
  if (a.size !== b.size) return false;
  for (const id of a) if (!b.has(id)) return false;
  return true;
}

/** Display columns of a reply: CJK and full-width characters take two, the
 *  rest one. The short-reply threshold is measured in these so it does not
 *  depend on the window width. */
export function displayWidth(text: string): number {
  let width = 0;
  for (const ch of text) {
    const cp = ch.codePointAt(0)!;
    if (cp < 0x20 || cp === 0x7f) continue;
    width += isWide(cp) ? 2 : 1;
  }
  return width;
}

function isWide(cp: number): boolean {
  return (
    cp >= 0x1100 &&
    (cp <= 0x115f ||
      cp === 0x2329 || cp === 0x232a ||
      (cp >= 0x2e80 && cp <= 0xa4cf && cp !== 0x303f) ||
      (cp >= 0xac00 && cp <= 0xd7a3) ||
      (cp >= 0xf900 && cp <= 0xfaff) ||
      (cp >= 0xfe10 && cp <= 0xfe19) ||
      (cp >= 0xfe30 && cp <= 0xfe6f) ||
      (cp >= 0xff00 && cp <= 0xff60) ||
      (cp >= 0xffe0 && cp <= 0xffe6) ||
      (cp >= 0x1f300 && cp <= 0x1faff) ||
      (cp >= 0x20000 && cp <= 0x3fffd))
  );
}

/** transcriptRows arranges a transcript the way it reads: a turn is one user
 *  message and everything done about it, consecutive process rows fold into one
 *  disclosure, and each run of work sits under the sentence it followed — a turn
 *  that answers several times keeps each answer with its own work. */
export function transcriptRows(all: Item[], opts: TranscriptRowsOptions = {}): Shown[] {
  // A queued line has not happened yet, so it is the composer's to show and not
  // this list's. Leaving it here also split the running turn at the moment of
  // typing and handed its work to a line the model had not read.
  const items = all.filter((i) => !(i.t === "user" && i.pending));
  const scope = opts.scope ?? DEFAULT_SCOPE;
  const shortWidth = opts.shortWidth ?? DEFAULT_SHORT_WIDTH;
  const rows: Shown[] = [];
  for (let at = 0; at < items.length;) {
    let end = at + 1;
    while (end < items.length && items[end].t !== "user") end++;
    const turn: Row[] = [];
    for (const item of items.slice(at, end)) {
      const work = (item.t === "tool" && !chartOfTool(item.tool) && !visibleSurfaceOfTool(item.tool)) || item.t === "reads";
      const last = turn[turn.length - 1];
      if (work && last && "activity" in last && !("item" in last)) last.activity.push(item);
      else turn.push(work ? { activity: [item] } : { item });
    }
    for (let i = turn.length - 1; i >= 0; i--) {
      const row = turn[i];
      if ("item" in row) continue;
      // The sentence this work followed, else the one it was for. A message the
      // model sent with no words yet is the speaker only when neither exists.
      const host = nearest(turn, i, hosts) ?? nearest(turn, i, (item) => item.t === "say") ?? -1;
      if (host < 0) continue;
      const into = turn[host] as { item: Item; activity?: Item[] };
      // A plan's card already draws its list; the calls that rewrote it say so a second time.
      const work = into.item.t === "approval" ? row.activity.filter((it) => !restatesPlan(it)) : row.activity;
      if (work.length > 0) into.activity = [...work, ...(into.activity ?? [])];
      turn.splice(i, 1);
    }
    const turnLive = Boolean(opts.running) && !items.slice(end).some((item) => item.t === "user" && !item.steer);
    rows.push(...groupTurn(turn, turnLive, scope, shortWidth));
    at = end;
  }
  return rows;
}

/** A row that is only process — thinking with no visible text, or work with no
 *  host sentence. */
const isStepRow = (row: Row): boolean =>
  "item" in row
    ? row.item.t === "say" && row.item.text.trim() === "" && (Boolean(row.item.reasoning?.trim()) || (row.activity?.length ?? 0) > 0)
    : "activity" in row;

/** The notices that are process, not something a person has to answer. The
 *  agent or the host carries on by itself, so they belong inside the process
 *  block instead of splitting it; a new notice code stays a boundary until it
 *  is named here. */
export const STEP_NOTICES: ReadonlySet<string> = new Set([
  "job_started", "job_finished", "job_killed", "job_failed", "job_stalled",
  "workspace_lease", "workspace_lease_resumed", "workspace_lease_abandoned",
  "checkpoint_recording_failed", "empty_final", "executor_handoff",
  "permission_saved", "permission_covered", "permission_save_failed",
  "web_search_backend_fallback", "web_fetch_backend_fallback",
  "input_refused", "subagent_waiting",
]);

const isStepNotice = (row: Row): boolean =>
  "item" in row && row.item.t === "notice" && STEP_NOTICES.has(row.item.code ?? "");

/** A row that joins the process block no matter the scope: intermediate work or a process notice. */
export const joinsSteps = (row: Row): boolean => isStepRow(row) || isStepNotice(row);

/** A gate needs a person: it stays where it is and ends the segment before it,
 *  so the last reply before it is kept outside the process block. */
const isGate = (row: Row): boolean => "item" in row && (row.item.t === "approval" || row.item.t === "ask");

/** Whether a non-step item has finished what it was producing. */
function itemSettled(item: Item): boolean {
  switch (item.t) {
    case "say": return item.done;
    case "tool": return !item.running;
    case "compaction": return item.done;
    case "approval": return item.verdict !== undefined;
    case "ask": return item.answered !== undefined || item.answeredElsewhere === true || item.timedOut === true;
    default: return true;
  }
}

function rowSettled(row: Row): boolean {
  if (!("item" in row) || !itemSettled(row.item)) return false;
  return !(row.activity ?? []).some((entry) => entry.t === "tool" && entry.running);
}

function shownSettled(row: Shown): boolean {
  return "steps" in row ? false : rowSettled(row);
}

/** The text of a reply with words, or null for any other row. */
const replyText = (row: Row): string | null =>
  "item" in row && row.item.t === "say" && row.item.text.trim() !== "" ? row.item.text : null;

/** joinsProcess reports whether a row belongs in the process block: pure steps
 *  and process notices always; a reply before the segment's last reply when the
 *  scope and width include it. The last reply (and anything after it) stays. */
function joinsProcess(row: Row, at: number, final: number, scope: FoldScope, width: number): boolean {
  if (joinsSteps(row)) return true;
  if (at >= final) return false;
  const text = replyText(row);
  if (text === null) return false;
  return scope === "all" || (scope === "short" && displayWidth(text) <= width);
}

/** groupTurn lays a turn's rows out: a gate cuts it into segments, each segment
 *  keeps its last reply outside, and the other process-eligible rows gather into
 *  one block. `live` marks a block whose next non-process row is still unsettled
 *  (or absent) in a running turn; `turnLive` marks the running turn itself. */
function groupTurn(rows: Row[], turnLive: boolean, scope: FoldScope, width: number): Shown[] {
  const out: Shown[] = [];
  const emit = (segment: Row[]) => {
    let final = -1;
    for (let i = segment.length - 1; i >= 0; i--) {
      if (replyText(segment[i]) !== null) { final = i; break; }
    }
    for (let i = 0; i < segment.length; i++) {
      if (!joinsProcess(segment[i], i, final, scope, width)) { out.push(segment[i]); continue; }
      const steps: Row[] = [segment[i]];
      let j = i + 1;
      while (j < segment.length && joinsProcess(segment[j], j, final, scope, width)) steps.push(segment[j++]);
      // The block keeps the identity of its first pure-process member: when an
      // earlier short reply joins the front of the block, the reader's choice
      // for the block (keyed by id) must survive instead of remounting under a
      // new id. A block of replies only keeps its first member.
      const anchor = steps.find(joinsSteps) ?? steps[0];
      out.push({ steps, id: rowIds(anchor)[0] ?? `steps-${i}`, live: false, turnLive });
      i = j - 1;
    }
  };
  let segment: Row[] = [];
  for (const row of rows) {
    if (isGate(row)) { emit(segment); segment = []; out.push(row); }
    else segment.push(row);
  }
  emit(segment);
  for (let i = 0; i < out.length; i++) {
    const row = out[i];
    if (!("steps" in row)) continue;
    const next = out[i + 1];
    // Running turn: a block stays open while the row after it is still the
    // last thing the turn has said — its reply may yet be the final one — and
    // folds once more content follows (it is a mid-process block) or the turn
    // ends.
    row.live = turnLive && (next === undefined || !shownSettled(next) || i + 1 === out.length - 1);
  }
  return out;
}

/** rowIds names every item a row draws, work hosted under its sentence included. */
export function rowIds(row: Shown): string[] {
  if ("steps" in row) return row.steps.flatMap(rowIds);
  const own = "item" in row ? [row.item.id] : [];
  return [...own, ...(row.activity ?? []).map((item) => item.id)];
}

/** stepStats is what a process block's header says about its contents. */
export function stepStats(rows: readonly Row[], failed: (item: Item) => number): { calls: number; failures: number; thoughts: number; words: number; notices: number; warns: number } {
  let calls = 0;
  let failures = 0;
  let thoughts = 0;
  let words = 0;
  let notices = 0;
  let warns = 0;
  for (const row of rows) {
    if ("item" in row && row.item.t === "say") {
      if ((row.item.reasoning ?? "").trim() !== "") thoughts++;
      if (row.item.text.trim() !== "") words++;
    }
    if ("item" in row && row.item.t === "notice" && STEP_NOTICES.has(row.item.code ?? "")) {
      notices++;
      if (row.item.level === "warn" || row.item.level === "error") warns++;
    }
    for (const item of row.activity ?? []) {
      calls += item.t === "reads" ? item.tools.length : 1;
      failures += failed(item);
    }
  }
  return { calls, failures, thoughts, words, notices, warns };
}

function nearest(turn: Row[], i: number, fits: (item: Item) => boolean): number | undefined {
  for (let j = i - 1; j >= 0; j--) {
    const row = turn[j];
    if ("item" in row && fits(row.item)) return j;
  }
  // A turn that opens with work has no sentence before it yet, and the one it
  // was for is the first that follows.
  for (let j = i + 1; j < turn.length; j++) {
    const row = turn[j];
    if ("item" in row && fits(row.item)) return j;
  }
  return undefined;
}
