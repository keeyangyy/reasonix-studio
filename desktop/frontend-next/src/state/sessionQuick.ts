const KEY = "rx-session-quick-actions";
const listeners = new Set<() => void>();
// When storage refuses writes, the explicit choice still holds for this window.
let remembered: boolean | null = null;

export function showsSessionQuickActions(): boolean {
  if (remembered !== null) return remembered;
  try {
    return localStorage.getItem(KEY) !== "off";
  } catch {
    return true;
  }
}

export function setShowsSessionQuickActions(on: boolean): void {
  remembered = on;
  try {
    localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    /* the choice holds for this window and is forgotten on the next */
  }
  listeners.forEach((fn) => fn());
}

export function onSessionQuickActionsChange(fn: () => void): () => void {
  listeners.add(fn);
  const storage = (event: StorageEvent) => {
    if (event.key === KEY || event.key === null) { remembered = null; fn(); }
  };
  window.addEventListener("storage", storage);
  return () => {
    listeners.delete(fn);
    window.removeEventListener("storage", storage);
  };
}
