import { useRef } from "react";

// Stable identities for rows that can grow at either end — a prepend adds
// members to a process block's head, streaming adds to its tail. A member
// seen before owns the key, so re-hosting or extending a block does not
// remount it and the reader's manual open state (keyed by id) survives.
export function useOwnerKeys(): (prefix: string, ids: readonly string[]) => string {
  const held = useRef<{ books: Map<string, Map<string, string>>; next: number } | null>(null);
  held.current ??= { books: new Map(), next: 0 };
  const book = held.current;
  return (prefix, ids) => {
    let owners = book.books.get(prefix);
    if (!owners) { owners = new Map(); book.books.set(prefix, owners); }
    let key: string | undefined;
    for (const id of ids) {
      const prior = owners.get(id);
      if (prior !== undefined) { key = prior; break; }
    }
    if (key === undefined) key = `${prefix}:${++book.next}`;
    for (const id of ids) owners.set(id, key);
    return key;
  };
}
