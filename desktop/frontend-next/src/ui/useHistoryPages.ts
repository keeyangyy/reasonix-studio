import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { HttpError, type AgentPort } from "../port/port";
import type { HistoryPage, HistoryToolContext, LatestCompaction } from "../port/session";
import { fromHistory, type SessionEvent } from "../state/session";
import { startLatestCompaction, within } from "../state/history_compaction";

// One more() may continue into the next older page when the server's turn
// alignment left the boundary inside a turn (a turn longer than its budget);
// the loop stops at this many pages so a huge turn cannot load the whole log.
const CONTINUED_PAGES = 2;

export interface HistoryPaging {
  snapshot: string;
  revision: number;
  hasMore: boolean;
  busy: boolean;
  failed: boolean;
  /** How many raw messages sit before the loaded window. The rail draws only
   *  what is mounted, so without this a paged conversation looks shorter than
   *  it is until someone scrolls up. */
  earlier: number;
  more: () => Promise<void>;
  reload: () => Promise<void>;
}

export function useHistorySearch(paging: HistoryPaging, open: boolean, query: string) {
  useEffect(() => {
    if (open && query.trim() && paging.hasMore && !paging.busy && !paging.failed) void paging.more().catch(() => {});
  }, [open, query, paging.revision, paging.hasMore, paging.busy, paging.failed, paging.more]);
}

const projection = (page: HistoryPage, compaction?: LatestCompaction | null) => fromHistory(Array.isArray(page.messages) ? page.messages : [], {
  snapshot: page.snapshot, toolContext: Array.isArray(page.toolContext) ? page.toolContext : [], turnStartedAt: page.turnStartedAt, compaction,
});

// Older pages come newest first; a continued fetch hands them to one
// fromHistory so turn boundaries, tool pairing and the compaction anchor still
// span the merged run (the server's turn alignment can leave a boundary page
// before a turn start).
const projectionOf = (pages: HistoryPage[], compaction?: LatestCompaction | null) => {
  const ordered = [...pages].reverse();
  const messages = ordered.flatMap((page) => (Array.isArray(page.messages) ? page.messages : []));
  // A call already present in the merged messages brings its own item; the
  // context copy exists for calls outside the window and would duplicate it.
  const carried = new Set<string>();
  for (const message of messages) for (const call of message.toolCalls ?? []) if (call.id) carried.add(call.id);
  const seen = new Map<string, HistoryToolContext>();
  for (const page of pages) {
    for (const ref of Array.isArray(page.toolContext) ? page.toolContext : []) {
      if (carried.has(ref.call.id)) continue;
      const key = `${ref.messageIndex}:${ref.ordinal}`;
      if (!seen.has(key)) seen.set(key, ref);
    }
  }
  const toolContext = [...seen.values()].sort((a, b) => a.messageIndex - b.messageIndex || a.ordinal - b.ordinal);
  const oldest = pages[pages.length - 1];
  return fromHistory(messages, { snapshot: pages[0].snapshot, toolContext, turnStartedAt: oldest?.turnStartedAt, compaction });
};

function checkedPage(page: HistoryPage): HistoryPage {
  if (!page || !Array.isArray(page.messages) || typeof page.snapshot !== "string" ||
      !Number.isSafeInteger(page.start) || !Number.isSafeInteger(page.end) || !Number.isSafeInteger(page.total) ||
      page.start < 0 || page.end < page.start || page.total < page.end ||
      page.hasMoreBefore !== (page.start > 0) || page.hasMoreBefore && !page.nextCursor) throw new Error("invalid history page");
  return page;
}

function unsupported(error: unknown): boolean {
  if (!(error instanceof HttpError)) return false;
  const code = error.reason?.code;
  return code === "history.pagination_unsupported" || !code && [404, 405, 501].includes(error.status);
}

export function useHistoryPages(port: Pick<AgentPort, "history" | "historyPage" | "latestCompaction">, dispatch: (event: SessionEvent) => void) {
  const owner = useMemo(() => ({ epoch: 0, cursor: "", snapshot: "", before: 0, total: 0, paging: !!port.historyPage, more: null as Promise<void> | null, compaction: null as LatestCompaction | null }), [port]);
  const current = useRef(owner);
  current.current = owner;
  const [state, setState] = useState({ snapshot: "", revision: 0, hasMore: false, busy: false, failed: false, earlier: 0 });
  useEffect(() => () => { owner.epoch++; }, [owner]);

  const load = useCallback(async (applies: () => boolean = () => true) => {
    const epoch = ++owner.epoch;
    const valid = () => current.current === owner && epoch === owner.epoch && applies();
    const started = performance.now();
    owner.cursor = "";
    owner.more = null;
    setState((old) => ({ ...old, hasMore: false, busy: true, failed: false }));
    try {
      let page: HistoryPage | undefined;
      const pageRead = owner.paging && port.historyPage ? port.historyPage() : undefined;
      // The compaction read runs beside the page request; its wait budget
      // starts at within() below, so a slow page request does not spend it.
      const compactionRead = startLatestCompaction(port);
      if (pageRead) {
        try { page = checkedPage(await pageRead); }
        catch (error) {
          if (!unsupported(error)) throw error;
          owner.paging = false;
        }
      }
      const sent = performance.now();
      const messages = page ? null : await port.history();
      const fetched = performance.now();
      const compaction = await within(compactionRead, 1500);
      const compacted = performance.now();
      if (!valid()) return;
      const restored = page ? projection(page, compaction) : fromHistory(messages ?? [], { compaction });
      if (import.meta.env.DEV) {
        const projected = performance.now();
        console.debug("history: load timing", {
          pageMs: Math.round(sent - started),
          historyMs: Math.round(fetched - sent),
          compactionMs: Math.round(compacted - fetched),
          projectMs: Math.round(projected - compacted),
          totalMs: Math.round(projected - started),
          items: restored.items.length,
        });
      }
      owner.cursor = page?.nextCursor ?? "";
      owner.snapshot = page?.snapshot ?? "";
      owner.before = page?.start ?? 0;
      owner.total = page?.total ?? 0;
      owner.compaction = compaction;
      dispatch({ kind: "__restore", ...restored });
      setState((old) => ({ snapshot: owner.snapshot, revision: old.revision + 1, hasMore: !!owner.cursor, busy: false, failed: false, earlier: owner.before }));
    } catch (error) {
      if (valid()) setState((old) => ({ ...old, busy: false, failed: true }));
      throw error;
    }
  }, [owner, port, dispatch]);

  const more = useCallback((): Promise<void> => {
    if (owner.more) return owner.more;
    if (!owner.cursor || !port.historyPage) return Promise.resolve();
    const epoch = owner.epoch;
    const cursor = owner.cursor;
    const valid = () => current.current === owner && epoch === owner.epoch;
    setState((old) => ({ ...old, busy: true, failed: false }));
    const pending = (async () => {
      const pages: HistoryPage[] = [];
      for (;;) {
        const at = pages[pages.length - 1]?.nextCursor ?? cursor;
        const page = checkedPage(await port.historyPage!(at));
        if (!valid()) return;
        if (page.snapshot !== owner.snapshot) { await load(); return; }
        const first = pages[0];
        if (first) {
          if (page.total !== first.total || page.end !== first.start || page.start >= page.end) throw new Error("history page did not advance");
        } else if (page.end !== owner.before || page.total !== owner.total || page.start >= page.end) {
          throw new Error("history page did not advance");
        }
        pages.push(page);
        if (page.startsTurn === false && page.nextCursor && pages.length < CONTINUED_PAGES) continue;
        break;
      }
      const oldest = pages[pages.length - 1];
      owner.cursor = oldest.nextCursor ?? "";
      owner.before = oldest.start;
      owner.more = null;
      dispatch({ kind: "__history_prepend", ...projectionOf(pages, owner.compaction) });
      setState((old) => ({ ...old, revision: old.revision + 1, hasMore: !!owner.cursor, busy: false, failed: false, earlier: owner.before }));
    })().catch(async (error) => {
      if (!valid()) return;
      if (error instanceof HttpError && error.reason?.code === "history.snapshot_changed") { await load(); return; }
      setState((old) => ({ ...old, busy: false, failed: true }));
      throw error;
    }).finally(() => { if (owner.more === pending) owner.more = null; });
    owner.more = pending;
    return pending;
  }, [owner, port, dispatch, load]);

  const reload = useCallback(() => load(), [load]);
  return { load, paging: { ...state, more, reload } satisfies HistoryPaging };
}
