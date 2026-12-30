import { useEffect, useRef, useState } from "react";
import type { HubPort, RuntimeView } from "../port/hub";
import type { SessionSwitch } from "./sessionswitch";

// Open panes live only in the kernel's memory, so a full restart comes up on
// the one blank pane the host launches with. Remember the conversations that
// were on the tab bar and put them back on the next launch, the way the active
// pane is already remembered across a reload.
const KEY = "rx-open-panes";

export interface RememberedPane {
  host?: string;
  root: string;
  sessionPath: string;
}

interface Saved {
  panes: RememberedPane[];
  active: string;
}

const paneKey = (pane: { host?: string; sessionPath?: string }) => `${pane.host ?? ""}\n${pane.sessionPath ?? ""}`;

export function savedPanes(): Saved {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? "null");
    if (!raw || typeof raw !== "object") return { panes: [], active: "" };
    const { panes, active } = raw as { panes?: unknown; active?: unknown };
    if (!Array.isArray(panes)) return { panes: [], active: "" };
    return {
      panes: panes.filter(
        (p): p is RememberedPane =>
          !!p && typeof p === "object" &&
          typeof (p as RememberedPane).root === "string" &&
          typeof (p as RememberedPane).sessionPath === "string" &&
          (p as RememberedPane).sessionPath !== "" &&
          ((p as RememberedPane).host === undefined || typeof (p as RememberedPane).host === "string"),
      ),
      active: typeof active === "string" ? active : "",
    };
  } catch {
    return { panes: [], active: "" };
  }
}

// `keep` carries saved entries whose restore failed (a machine offline, say)
// so they stay beside the live panes for the next launch to try again.
export function rememberPanes(runtimes: RuntimeView[], active: string, keep: RememberedPane[] = [], keepActive = ""): void {
  const panes: RememberedPane[] = [];
  let activeKey = "";
  for (const rt of runtimes) {
    if (!rt.sessionPath) continue;
    panes.push(rt.host ? { host: rt.host, root: rt.root, sessionPath: rt.sessionPath } : { root: rt.root, sessionPath: rt.sessionPath });
    if (rt.id === active) activeKey = paneKey(rt);
  }
  const seen = new Set(panes.map(paneKey));
  for (const pane of keep) {
    const key = paneKey(pane);
    if (seen.has(key)) continue;
    seen.add(key);
    panes.push(pane);
  }
  if (!activeKey && keepActive && seen.has(keepActive)) activeKey = keepActive;
  try {
    localStorage.setItem(KEY, JSON.stringify({ panes, active: activeKey } satisfies Saved));
  } catch {
    // Storage refused: the tabs just won't survive the next launch.
  }
}

// Restores the remembered tabs only when the kernel starts fresh (no
// conversation open yet); a reload of a running window already has its panes.
// `panesRead` says a list was attempted and `panesOk` that one answered: a
// failed startup read neither restores nor overwrites what was saved, and a
// later answer still decides restoration. A successful read with no panes
// stays untouched, as before.
export function useRestorePanes({ hub, runtimes, active, panesRead, panesOk, reloadPanes, setActive, sw }: {
  hub: HubPort;
  runtimes: RuntimeView[];
  active: string;
  panesRead: boolean;
  panesOk: boolean;
  reloadPanes: () => Promise<void>;
  setActive: (id: string) => void;
  sw: Pick<SessionSwitch, "mark" | "current">;
}): void {
  const [ready, setReady] = useState(false);
  const started = useRef(false);
  const activeRef = useRef(active);
  activeRef.current = active;
  const swRef = useRef(sw);
  swRef.current = sw;
  const kept = useRef<RememberedPane[]>([]);
  const keptActive = useRef("");
  useEffect(() => {
    if (!panesRead || !panesOk || started.current) return;
    started.current = true;
    void (async () => {
      try {
        const saved = savedPanes();
        const fresh = runtimes.length > 0 && runtimes.every((rt) => !rt.host && !rt.sessionPath);
        if (!fresh || saved.panes.length === 0) return;
        const gen = swRef.current.mark?.() ?? 0;
        const startActive = activeRef.current;
        const failed: RememberedPane[] = [];
        let opened = 0;
        for (const pane of saved.panes) {
          try {
            if (pane.host) await hub.openRemote({ host: pane.host, workspace: pane.root, sessionPath: pane.sessionPath });
            else await hub.open({ root: pane.root, sessionPath: pane.sessionPath });
            opened += 1;
          } catch {
            // The session was deleted, or its machine is offline: keep it for later.
            failed.push(pane);
          }
        }
        kept.current = failed;
        if (failed.some((pane) => paneKey(pane) === saved.active)) keptActive.current = saved.active;
        if (opened > 0) {
          // Only retire launch panes that are still blank right now: a slow
          // remote restore gives the user time to start a conversation in one.
          let live: RuntimeView[] = [];
          try { live = await hub.runtimes(); } catch { live = []; }
          for (const rt of live) {
            if (rt.host || rt.sessionPath) continue;
            if (!runtimes.some((blank) => blank.id === rt.id)) continue;
            try {
              await hub.close(rt.id);
            } catch {
              // Already gone.
            }
          }
        }
        // A pane the user opened or picked while this ran outranks the saved selection.
        const moved = !swRef.current.current(gen) || activeRef.current !== startActive;
        await reloadPanes();
        if (moved) return;
        const list = await hub.runtimes().catch(() => [] as RuntimeView[]);
        const want = list.find((rt) => paneKey(rt) === saved.active);
        if (want) setActive(want.id);
      } finally {
        setReady(true);
      }
    })();
  }, [panesRead, panesOk]);
  useEffect(() => {
    if (!ready) return;
    const live = new Set(runtimes.map(paneKey));
    kept.current = kept.current.filter((pane) => !live.has(paneKey(pane)));
    if (kept.current.length === 0 || !kept.current.some((pane) => paneKey(pane) === keptActive.current)) keptActive.current = "";
    rememberPanes(runtimes, active, kept.current, keptActive.current);
  }, [ready, runtimes, active]);
}