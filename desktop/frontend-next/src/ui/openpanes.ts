import { useEffect, useRef, useState } from "react";
import type { HubPort, RuntimeView } from "../port/hub";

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

export function rememberPanes(runtimes: RuntimeView[], active: string): void {
  const panes: RememberedPane[] = [];
  let activeKey = "";
  for (const rt of runtimes) {
    if (!rt.sessionPath) continue;
    panes.push(rt.host ? { host: rt.host, root: rt.root, sessionPath: rt.sessionPath } : { root: rt.root, sessionPath: rt.sessionPath });
    if (rt.id === active) activeKey = paneKey(rt);
  }
  try {
    localStorage.setItem(KEY, JSON.stringify({ panes, active: activeKey } satisfies Saved));
  } catch {
    // Storage refused: the tabs just won't survive the next launch.
  }
}

// Restores the remembered tabs only when the kernel starts fresh (no
// conversation open yet); a reload of a running window already has its panes.
export function useRestorePanes({ hub, runtimes, active, panesRead, reloadPanes, setActive }: {
  hub: HubPort;
  runtimes: RuntimeView[];
  active: string;
  panesRead: boolean;
  reloadPanes: () => Promise<void>;
  setActive: (id: string) => void;
}): void {
  const [ready, setReady] = useState(false);
  const started = useRef(false);
  useEffect(() => {
    if (!panesRead || started.current) return;
    started.current = true;
    void (async () => {
      try {
        const saved = savedPanes();
        const fresh = runtimes.length === 0 || runtimes.every((rt) => !rt.host && !rt.sessionPath);
        if (!fresh || saved.panes.length === 0) return;
        for (const pane of saved.panes) {
          try {
            if (pane.host) await hub.openRemote({ host: pane.host, workspace: pane.root, sessionPath: pane.sessionPath });
            else await hub.open({ root: pane.root, sessionPath: pane.sessionPath });
          } catch {
            // The session was deleted, or its machine is offline: leave it out.
          }
        }
        for (const rt of runtimes) {
          if (rt.host || rt.sessionPath) continue;
          try {
            await hub.close(rt.id);
          } catch {
            // Already gone.
          }
        }
        await reloadPanes();
        const list = await hub.runtimes();
        const want = list.find((rt) => paneKey(rt) === saved.active);
        if (want) setActive(want.id);
      } finally {
        setReady(true);
      }
    })();
  }, [panesRead]);
  useEffect(() => {
    if (ready) rememberPanes(runtimes, active);
  }, [ready, runtimes, active]);
}