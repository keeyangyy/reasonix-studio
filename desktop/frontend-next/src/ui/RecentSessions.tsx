import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { t } from "../i18n";
import { reason } from "../i18n/kernel";
import type { HubPort, TreeSession, TreeWorkspace } from "../port/hub";
import type { RemoteHost } from "../port/remote";
import { hidesLegacySessions, onHidesLegacySessionsChange } from "../state/prefs";
import { SessionAge } from "./SessionAge";
import { StudioIcon } from "./StudioIcon";
import { TREE_PAGE } from "./treewindow";
import { useRailQuery } from "./railsearch";

// What one successful read showed, together with the query that produced it:
// rows belong to the environment and page they were read for, and stay on
// screen only while the current query is still that same one.
interface Loaded {
  hub: HubPort;
  host: string;
  offset: number;
  asked: string;
  hideLegacy: boolean;
  rows: TreeWorkspace[];
}

// The rail's 「最近」 view: one flat list across every project, ordered by last
// activity, paged TREE_PAGE at a time. It used to be a modal; it is now the
// second of the rail's five tabs, so it renders inside the sidebar's scroll
// column and shares the rail's own search box (`useRailQuery`) instead of
// carrying a second one of its own.
export function RecentSessions({ hub, hosts, runs = {}, onPick }: {
  hub: HubPort;
  hosts: RemoteHost[];
  runs?: Record<string, { run: string }>;
  onPick: (host: string, workspace: TreeWorkspace, session: TreeSession) => Promise<void>;
}) {
  const hideLegacy = useSyncExternalStore(onHidesLegacySessionsChange, hidesLegacySessions, hidesLegacySessions);
  const needle = useRailQuery();
  const [view, setView] = useState({ host: "", offset: 0 });
  const [asked, setAsked] = useState(needle);
  useEffect(() => {
    const apply = () => {
      setAsked(needle);
      setView((v) => (v.offset === 0 ? v : { ...v, offset: 0 }));
    };
    if (!needle) { apply(); return; }
    const wait = setTimeout(apply, 250);
    return () => clearTimeout(wait);
  }, [needle]);
  const [tree, setTree] = useState<Loaded | null>(null);
  const [busy, setBusy] = useState(true);
  const [opening, setOpening] = useState(false);
  const [error, setError] = useState("");
  const [retry, setRetry] = useState(0);
  const pending = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  // Tree changes come in bursts while a session opens (runtime + tree writes).
  // Coalesce them, and keep the rows already on screen while the same query
  // refreshes: clearing to the placeholder on every event is what made the
  // list flicker. A changed query (another environment, page, search) does
  // show the reading note, and its rows are not shown until they arrive.
  useEffect(() => {
    const stop = hub.onTreeChanged(() => {
      clearTimeout(pending.current);
      pending.current = setTimeout(() => setRetry((n) => n + 1), 150);
    });
    return () => {
      clearTimeout(pending.current);
      stop?.();
    };
  }, [hub]);
  const same = !!tree && tree.hub === hub && tree.host === view.host && tree.offset === view.offset && tree.asked === asked && tree.hideLegacy === hideLegacy;
  useEffect(() => {
    let stale = false;
    if (tree === null || !same) setBusy(true);
    setError("");
    const window = { order: "recent" as const, scope: "active" as const, limit: TREE_PAGE, offset: view.offset, q: asked, hideLegacy };
    const read = view.host ? hub.remoteTree(view.host, window) : hub.tree(window);
    void read.then((next) => {
      if (stale) return;
      if (next?.some((ws) => ws.recentOffset !== view.offset)) throw new Error(t("session.this_environment_does_not_support"));
      setTree({ hub, host: view.host, offset: view.offset, asked, hideLegacy, rows: next ?? [] });
    }).catch((e: unknown) => { if (!stale) setError(reason(e)); })
      .finally(() => { if (!stale) setBusy(false); });
    return () => { stale = true; };
    // The tree is read from the query alone: re-running on the answer would
    // just read it again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hub, view, asked, hideLegacy, retry]);
  const loading = busy || !same;
  const shown = same && tree ? tree : null;
  const rows = (shown?.rows ?? []).flatMap((ws) => ws.sessions.map((session) => ({ ws, session })))
    .sort((a, b) => (b.session.lastActiveAt ?? 0) - (a.session.lastActiveAt ?? 0) || (a.session.path < b.session.path ? -1 : a.session.path > b.session.path ? 1 : 0));
  const startOfToday = new Date().setHours(0, 0, 0, 0);
  const isToday = (at?: number) => !!at && at >= startOfToday;
  const remaining = (shown?.rows ?? []).reduce((n, ws) => n + (ws.remaining ?? 0), 0);
  const pick = async (host: string, ws: TreeWorkspace, session: TreeSession) => {
    setOpening(true);
    setError("");
    try {
      await onPick(host, ws, session);
    } catch (e) {
      setError(reason(e));
    } finally {
      setOpening(false);
    }
  };
  const walkRows = (event: React.KeyboardEvent<HTMLDivElement>) => {
    if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
    const all = [...event.currentTarget.querySelectorAll<HTMLElement>(".recent-session:not(:disabled)")];
    const at = all.indexOf(document.activeElement as HTMLElement);
    if (at < 0) return;
    event.preventDefault();
    if (event.key === "ArrowDown") all[Math.min(at + 1, all.length - 1)].focus();
    else all[Math.max(at - 1, 0)].focus();
  };
  return (
    <div className="recent-panel" aria-label={t("session.recent_sessions")}>
      {hosts.some((host) => !host.disabled) && (
        <div className="recent-filters">
          <select className="recent-machine" data-action="session.recent-environment" aria-label={t("session.where_it_runs")} value={view.host} disabled={opening}
            onChange={(event) => setView({ host: event.target.value, offset: 0 })}>
            <option value="">{t("session.this_machine")}</option>
            {hosts.filter((host) => !host.disabled).map((host) => <option key={host.name} value={host.name}>{host.name}</option>)}
          </select>
        </div>
      )}
      <div className="recent-list" aria-busy={loading} data-busy={loading ? "" : undefined} onKeyDown={walkRows}>
        {error && <><p className="picknote" role="alert">{error}</p><button className="pickgo" data-action="session.recent-retry" onClick={() => setRetry((n) => n + 1)}>{t("common.retry")}</button></>}
        {!error && loading && <p className="picknote" role="status">{t("session.reading_sessions")}</p>}
        {!error && !loading && !rows.length && <p className="pickempty">{t("common.nothing_matches")}</p>}
        {!error && !loading && shown && rows.map(({ ws, session }, i) => [
          (i === 0 || isToday(rows[i - 1].session.lastActiveAt) !== isToday(session.lastActiveAt)) && <p key={`g${session.path}`} className="recent-group">{t(isToday(session.lastActiveAt) ? "common.today" : "session.earlier")}</p>,
          <button key={session.path} className="recent-session" disabled={opening}
            data-action="session.open" data-target={session.path} aria-label={`${session.title || session.name} · ${ws.name}`}
            title={`${session.workspaceRoot || ws.root}\n${session.path}`} onClick={() => void pick(shown.host, ws, session)}>
            <StudioIcon name="chat" />
            <span className="recent-session-text"><b>{session.title || session.name}</b><small>{ws.name} · {session.workspaceRoot || ws.root}</small></span>
            {session.runtimeId && (runs[session.runtimeId]?.run === "running" || runs[session.runtimeId]?.run === "halt")
              ? <span className="sessword" data-run={runs[session.runtimeId].run}>{t(runs[session.runtimeId].run === "running" ? "common.running" : "session.needs_you")}</span>
              : <SessionAge at={session.lastActiveAt} />}
          </button>,
        ])}
      </div>
      <div className="recent-pager">
        <button data-action="session.recent-page" data-value="previous" disabled={loading || opening || view.offset === 0} onClick={() => setView({ ...view, offset: Math.max(0, view.offset - TREE_PAGE) })}>{t("common.previous_page")}</button>
        <span className="recent-page">{t("session.page_n", { n: view.offset / TREE_PAGE + 1 })}</span>
        <button data-action="session.recent-page" data-value="next" disabled={loading || opening || !!error || remaining === 0} onClick={() => setView({ ...view, offset: view.offset + TREE_PAGE })}>{t("common.next_page")}</button>
      </div>
    </div>
  );
}