import { useRef } from "react";

// Stable identities for rows that can grow at either end — a prepend adds
// members to a process block's head, streaming adds to its tail. A member
// seen before owns the key, so re-hosting or extending a block does not
// remount it and the reader's manual open state (keyed by id) survives.
//
// `taken` is the set of owners already handed to a sibling in the same list:
// when one process group splits into two, only the first keeps the old owner
// and the other gets a fresh one, so two sibling groups never share a key.
export function useOwnerKeys(): (prefix: string, ids: readonly string[], taken?: Set<string>) => string {
  const held = useRef<{ books: Map<string, Map<string, string>>; next: number } | null>(null);
  held.current ??= { books: new Map(), next: 0 };
  const book = held.current;
  return (prefix, ids, taken) => {
    let owners = book.books.get(prefix);
    if (!owners) { owners = new Map(); book.books.set(prefix, owners); }
    let key: string | undefined;
    for (const id of ids) {
      const prior = owners.get(id);
      if (prior !== undefined && !taken?.has(prior)) { key = prior; break; }
    }
    if (key === undefined) key = `${prefix}:${++book.next}`;
    taken?.add(key);
    for (const id of ids) owners.set(id, key);
    return key;
  };
}
