import type { RuntimeView } from "../port/hub";

/** What one read of the pane list produced: the list, and whether it answered. */
export interface PaneRead {
  list: RuntimeView[] | null;
  ok: boolean;
}

/**
 * Reads the pane list so that a failed read is never mistaken for an empty one.
 * Once a read has answered, a later failure returns a null list and the caller
 * keeps what it holds; before that, a failure reads as an empty list so a
 * window never stays blank waiting for a list that is not coming, with `ok`
 * telling that read apart from a list that really came back empty.
 */
export function paneReader(read: () => Promise<RuntimeView[]>): () => Promise<PaneRead> {
  let answered = false;
  return async () => {
    try {
      const list = await read();
      answered = true;
      return { list, ok: true };
    } catch {
      return { list: answered ? null : [], ok: false };
    }
  };
}