// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { App } from "./App";
import { RecentSessions } from "./RecentSessions";
import { RailSearch } from "./railsearch";
import { MockHub } from "../port/mock_hub";
import type { TreeWindow, TreeWorkspace } from "../port/hub";
import type { WireEvent } from "../port/wire";
import { setHidesLegacySessions, setLiveGraceMinutes } from "../state/prefs";

afterEach(() => { cleanup(); setHidesLegacySessions(false); setLiveGraceMinutes(0); localStorage.clear(); });

function setup() {
  const hub = new MockHub();
  const portFor = hub.portFor.bind(hub);
  hub.portFor = (runtime) => {
    const port = portFor(runtime);
    port.providerSetup = async () => null;
    port.welcomeSeen = async () => true;
    return port;
  };
  hub.remoteHosts = async () => [];
  return hub;
}

const tab = (value: string) => document.querySelector<HTMLButtonElement>(`[data-action="session.filter"][data-value="${value}"]`)!;

it("pages the complete recent history, returning to the previous page and retrying a failed read", async () => {
  const hub = setup();
  const asked: TreeWindow[] = [];
  let fail = false;
  hub.tree = async (window) => {
    asked.push(window!);
    if (fail) { fail = false; throw new Error("offline"); }
    const offset = window?.offset ?? 0;
    return [{ root: "/w", name: "w", recentOffset: offset, remaining: Math.max(0, 351 - offset - 50), sessions: Array.from({ length: Math.min(50, 351 - offset) }, (_, i) => ({
      path: `/w/${offset + i}.jsonl`, name: `finished ${offset + i}`, lastActiveAt: 1000 - offset - i,
    })) }];
  };
  render(<RecentSessions hub={hub} hosts={[]} onPick={async () => {}} />);
  expect(await screen.findByRole("button", { name: /finished 0 · w/ })).toBeTruthy();
  for (let page = 1; page <= 6; page++) await userEvent.click(screen.getByRole("button", { name: "下一页" }));
  expect(await screen.findByRole("button", { name: /finished 300 · w/ })).toBeTruthy();
  fail = true;
  await userEvent.click(screen.getByRole("button", { name: "下一页" }));
  expect(await screen.findByRole("alert")).toHaveProperty("textContent", "offline");
  await userEvent.click(screen.getByRole("button", { name: "重试" }));
  expect(await screen.findByRole("button", { name: /finished 350 · w/ })).toBeTruthy();
  expect(screen.getByRole("button", { name: "下一页" })).toHaveProperty("disabled", true);
  await userEvent.click(screen.getByRole("button", { name: "上一页" }));
  expect(await screen.findByRole("button", { name: /finished 300 · w/ })).toBeTruthy();
  expect(asked.at(-1)).toMatchObject({ order: "recent", scope: "active", limit: 50, offset: 300 });
});

it("discovers a finished conversation outside All's loaded window and opens it while staying on the Recent tab", async () => {
  const hub = setup();
  const ordinary = hub.tree.bind(hub);
  const open = vi.spyOn(hub, "open");
  const root = "~/projects/my-website";
  const path = "/sessions/finished.jsonl";
  hub.tree = async (window) => {
    if (window?.order === "recent") return [{ root, name: "my-website", recentOffset: window.offset ?? 0, remaining: 0, sessions: [{ path, name: "finished", title: "Finished release", lastActiveAt: 2000 }] }];
    const tree = await ordinary(window);
    const held = (await hub.runtimes()).find((rt) => rt.sessionPath === path);
    return tree.map((ws) => ws.root !== root || !held ? ws : { ...ws, sessions: [...ws.sessions, { path, name: "finished", title: "Finished release", runtimeId: held.id }] });
  };
  render(<App hub={hub} />);
  await screen.findByRole("treeitem", { name: /my-website/ });
  await userEvent.click(tab("recent"));
  await userEvent.click(await screen.findByRole("button", { name: "Finished release · my-website" }));
  await waitFor(() => expect(open).toHaveBeenCalledWith(expect.objectContaining({ root, sessionPath: path })));
  // B: the rail stays on 「最近」 instead of switching back to the project list.
  expect(tab("recent").getAttribute("aria-pressed")).toBe("true");
  expect(document.querySelector(".rail .recent-panel")).toBeTruthy();
  expect(screen.queryByRole("treeitem", { name: "Finished release" })).toBeNull();
});

it("focuses an already-open session without opening it again, and keeps the rail on Recent", async () => {
  const hub = setup();
  const ordinary = hub.tree.bind(hub);
  hub.tree = async (window) => window?.order === "recent" ? [{ root: "~/projects/DeepSeek-Reasonix", name: "DeepSeek-Reasonix", recentOffset: window.offset ?? 0, remaining: 0, sessions: [{
    path: "/sessions/mock.jsonl", name: "mock", title: "Recent finished", runtimeId: "r1", lastActiveAt: 2000,
  }] }] : ordinary(window);
  const open = vi.spyOn(hub, "open");
  render(<App hub={hub} />);
  await screen.findByRole("treeitem", { name: "并行会话演示" });
  await userEvent.click(tab("live"));
  await userEvent.type(screen.getByRole("searchbox", { name: "搜索会话 / 项目" }), "unrelated");
  await userEvent.click(tab("recent"));
  await userEvent.click(await screen.findByRole("button", { name: "Recent finished · DeepSeek-Reasonix" }));
  expect(open).not.toHaveBeenCalled();
  expect(tab("recent").getAttribute("aria-pressed")).toBe("true");
  expect(document.querySelector(".rail .recent-panel")).toBeTruthy();
});

it("reads remote recent pages only after selecting that machine, retaining host-qualified identity", async () => {
  const hub = setup();
  const remote = vi.spyOn(hub, "remoteTree").mockResolvedValue([{ root: "/same", name: "remote project", recentOffset: 0, remaining: 0, sessions: [{ path: "/same/session.jsonl", name: "Remote finished", workspaceRoot: "/same/worktree", lastActiveAt: 5000 }] }]);
  const picked = vi.fn(async () => {});
  render(<RecentSessions hub={hub} hosts={[{ name: "gpu-box", target: "mock", status: "stopped" }, { name: "disabled", target: "mock", status: "idle", disabled: true }]} onPick={picked} />);
  expect(remote).not.toHaveBeenCalled();
  expect(screen.queryByRole("option", { name: "disabled" })).toBeNull();
  await userEvent.selectOptions(screen.getByRole("combobox", { name: "运行环境" }), "gpu-box");
  await userEvent.click(await screen.findByRole("button", { name: "Remote finished · remote project" }));
  expect(remote).toHaveBeenCalledWith("gpu-box", expect.objectContaining({ order: "recent", offset: 0 }));
  expect(picked).toHaveBeenCalledWith("gpu-box", expect.objectContaining({ root: "/same" }), expect.objectContaining({ workspaceRoot: "/same/worktree" }));
});

it("keeps a just-completed session discoverable after it leaves Running", async () => {
  const hub = setup();
  const port = hub.portFor((await hub.runtimes())[0]);
  const snapshot = await port.status();
  let running = true;
  vi.spyOn(port, "status").mockImplementation(async () => ({ ...snapshot, running }));
  let deliver: ((event: WireEvent) => void) | undefined;
  vi.spyOn(port, "subscribe").mockImplementation((listener) => { deliver = listener; return () => {}; });
  setLiveGraceMinutes(0);
  render(<App hub={hub} />);
  await screen.findByRole("treeitem", { name: "并行会话演示" });
  await waitFor(() => expect(document.querySelector(".studio-runstate[data-running]")).not.toBeNull());
  await userEvent.click(tab("live"));
  expect(screen.getByRole("treeitem", { name: "并行会话演示" })).toBeTruthy();
  running = false;
  act(() => deliver?.({ kind: "turn_done" }));
  await waitFor(() => expect(screen.queryByRole("treeitem", { name: "并行会话演示" })).toBeNull());
  await userEvent.click(tab("recent"));
  expect(await screen.findByRole("button", { name: "并行会话演示 · DeepSeek-Reasonix" })).toBeTruthy();
});

it("uses activity rather than unread or pin state, and applies search before paging with the saved legacy preference", async () => {
  const fixture: TreeWorkspace[] = [{ root: "/w", name: "w", sessions: [
    { path: "/w/unread", name: "Unread older", unread: true, lastActiveAt: 100 },
    { path: "/w/pinned", name: "Pinned oldest", pinned: true, lastActiveAt: 50 },
    { path: "/w/recent", name: "Finished newest", lastActiveAt: 500 },
    { path: "/w/archive", name: "Archived hidden", archived: true, lastActiveAt: 1000 },
    { path: "/w/legacy", name: "Legacy history", legacy: true, lastActiveAt: 700 },
  ] }];
  class FixtureHub extends MockHub {
    tree(window?: TreeWindow) { return Promise.resolve(this.recentTree(fixture, window)); }
  }
  const hub = new FixtureHub();
  const asked = vi.spyOn(hub, "tree");
  setHidesLegacySessions(true);
  const view = render(<RailSearch><RecentSessions hub={hub} hosts={[]} onPick={async () => {}} /></RailSearch>);
  await screen.findByRole("button", { name: "Finished newest · w" });
  expect([...document.querySelectorAll(".recent-session")].map((row) => row.getAttribute("aria-label"))).toEqual(["Finished newest · w", "Unread older · w", "Pinned oldest · w"]);
  await userEvent.type(screen.getByRole("searchbox", { name: "搜索会话 / 项目" }), "Legacy");
  expect(await screen.findByRole("button", { name: "Legacy history · w" })).toBeTruthy();
  await waitFor(() => expect(asked).toHaveBeenLastCalledWith(expect.objectContaining({ q: "legacy", hideLegacy: true, offset: 0 })));
  view.unmount();
  render(<RailSearch><RecentSessions hub={hub} hosts={[]} onPick={async () => {}} /></RailSearch>);
  expect(await screen.findByRole("button", { name: "Finished newest · w" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: /Legacy history/ })).toBeNull();
});

it("does not mistake an older remote kernel's partial tree for complete recent history", async () => {
  const hub = setup();
  hub.remoteTree = async () => [{ root: "/w", name: "w", remaining: 100, sessions: [{ path: "/w/old", name: "Not a recent page" }] }];
  render(<RecentSessions hub={hub} hosts={[{ name: "old-host", target: "mock", status: "idle" }]} onPick={async () => {}} />);
  await userEvent.selectOptions(screen.getByRole("combobox", { name: "运行环境" }), "old-host");
  expect(await screen.findByRole("alert")).toHaveProperty("textContent", "此运行环境不支持最近会话，请更新 Reasonix");
  expect(screen.queryByRole("button", { name: /Not a recent page/ })).toBeNull();
});

it("keeps failed opens in the list and reconciles a removed session on retry", async () => {
  const hub = setup();
  let removed = false;
  hub.tree = async () => [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: removed ? [] : [{ path: "/w/gone", name: "Removed elsewhere" }] }];
  const pick = vi.fn(async () => { removed = true; throw new Error("No longer available"); });
  render(<RecentSessions hub={hub} hosts={[]} onPick={pick} />);
  await userEvent.click(await screen.findByRole("button", { name: "Removed elsewhere · w" }));
  expect(await screen.findByRole("alert")).toHaveProperty("textContent", "No longer available");
  await userEvent.click(screen.getByRole("button", { name: "重试" }));
  expect(await screen.findByText("没有匹配的会话")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Removed elsewhere · w" })).toBeNull();
});

it("sets today's conversations apart from earlier ones under two headings", async () => {
  const hub = setup();
  const now = Date.now();
  hub.tree = async () => [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: [
    { path: "/w/a.jsonl", name: "a", title: "right now", lastActiveAt: now },
    { path: "/w/b.jsonl", name: "b", title: "last week", lastActiveAt: now - 7 * 86_400_000 },
    { path: "/w/c.jsonl", name: "c", title: "never stamped" },
  ] }];
  render(<RecentSessions hub={hub} hosts={[]} onPick={async () => {}} />);
  await screen.findByRole("button", { name: /right now/ });
  const heads = [...document.querySelectorAll(".recent-group")];
  expect(heads.map((h) => h.textContent)).toEqual(["今天", "更早"]);
  const order = [...document.querySelectorAll(".recent-list .recent-group, .recent-list .recent-session")].map((e) => e.classList.contains("recent-group") ? e.textContent : (e.querySelector("b")?.textContent ?? ""));
  expect(order).toEqual(["今天", "right now", "更早", "last week", "never stamped"]);
});

it("names the environment choice by its accessible name alone", async () => {
  const hub = setup();
  hub.remoteHosts = async () => [{ name: "gpu-box", host: "x", user: "u" } as never];
  hub.tree = async () => [];
  render(<RecentSessions hub={hub} hosts={[{ name: "gpu-box" } as never]} onPick={async () => {}} />);
  await screen.findByRole("combobox", { name: "运行环境" });
  expect(document.querySelector(".recent-machine")?.textContent).not.toContain("运行环境");
});

it("reads 运行中 beside a conversation a pane is running, instead of its time", async () => {
  const hub = setup();
  hub.tree = async () => [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: [
    { path: "/w/a.jsonl", name: "a", title: "running one", lastActiveAt: Date.now(), runtimeId: "r1" },
    { path: "/w/b.jsonl", name: "b", title: "idle one", lastActiveAt: Date.now() },
  ] }];
  render(<RecentSessions hub={hub} hosts={[]} runs={{ r1: { run: "running" } }} onPick={async () => {}} />);
  const row = await screen.findByRole("button", { name: /running one/ });
  expect(row.querySelector(".sessword")?.textContent).toBe("运行中");
  expect(screen.queryByRole("button", { name: /idle one/ })?.querySelector(".sessword")).toBeNull();
});

it("returns to the first page when the search changes", async () => {
  const hub = setup();
  const asked: TreeWindow[] = [];
  hub.tree = async (window) => {
    asked.push(window!);
    const offset = window?.offset ?? 0;
    if (window?.q) return [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: [{ path: "/w/match.jsonl", name: "match", title: "Found one", lastActiveAt: 1000 }] }];
    return [{ root: "/w", name: "w", recentOffset: offset, remaining: Math.max(0, 100 - offset - 50), sessions: Array.from({ length: 50 }, (_, i) => ({
      path: `/w/${offset + i}.jsonl`, name: `row ${offset + i}`, lastActiveAt: 1000 - offset - i,
    })) }];
  };
  render(<RailSearch><RecentSessions hub={hub} hosts={[]} onPick={async () => {}} /></RailSearch>);
  await screen.findByRole("button", { name: /row 0 · w/ });
  await userEvent.click(screen.getByRole("button", { name: "下一页" }));
  await screen.findByRole("button", { name: /row 50 · w/ });
  await userEvent.type(screen.getByRole("searchbox", { name: "搜索会话 / 项目" }), "Found");
  expect(await screen.findByRole("button", { name: "Found one · w" })).toBeTruthy();
  expect(asked.at(-1)).toMatchObject({ q: "found", offset: 0 });
});

it("moves between sessions with the up and down arrows", async () => {
  const hub = setup();
  hub.tree = async () => [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: [
    { path: "/w/a.jsonl", name: "a", title: "first one", lastActiveAt: 3000 },
    { path: "/w/b.jsonl", name: "b", title: "second one", lastActiveAt: 2000 },
  ] }];
  render(<RecentSessions hub={hub} hosts={[]} onPick={async () => {}} />);
  const first = await screen.findByRole("button", { name: "first one · w" });
  const second = screen.getByRole("button", { name: "second one · w" });
  first.focus();
  await userEvent.keyboard("{ArrowDown}");
  expect(document.activeElement).toBe(second);
  await userEvent.keyboard("{ArrowUp}");
  expect(document.activeElement).toBe(first);
});

it("hides rows from the previous environment until the newly chosen one answers", async () => {
  const hub = setup();
  hub.tree = async () => [{ root: "/w", name: "local", recentOffset: 0, remaining: 0, sessions: [
    { path: "/w/local.jsonl", name: "local row", title: "Local row", lastActiveAt: 1000 },
  ] }];
  let release: (rows: TreeWorkspace[]) => void = () => {};
  const remote = vi.spyOn(hub, "remoteTree").mockImplementation(() => new Promise<TreeWorkspace[]>((resolve) => { release = resolve; }));
  const picked = vi.fn(async () => {});
  render(<RecentSessions hub={hub} hosts={[{ name: "gpu-box", target: "mock", status: "idle" }]} onPick={picked} />);
  await screen.findByRole("button", { name: "Local row · local" });
  await userEvent.selectOptions(screen.getByRole("combobox", { name: "运行环境" }), "gpu-box");
  expect(screen.queryByRole("button", { name: "Local row · local" })).toBeNull();
  expect(screen.getByRole("status").textContent).toBe("正在读取会话…");
  expect(screen.queryByText("没有匹配的会话")).toBeNull();
  release([{ root: "/r", name: "remote", recentOffset: 0, remaining: 0, sessions: [
    { path: "/r/a.jsonl", name: "remote row", title: "Remote row", lastActiveAt: 2000 },
  ] }]);
  const row = await screen.findByRole("button", { name: "Remote row · remote" });
  await userEvent.click(row);
  expect(picked).toHaveBeenCalledWith("gpu-box", expect.objectContaining({ root: "/r" }), expect.objectContaining({ path: "/r/a.jsonl" }));
  expect(remote).toHaveBeenCalledWith("gpu-box", expect.objectContaining({ order: "recent", offset: 0 }));
});

it("shows the reading note on retry after a failed first read instead of an empty list", async () => {
  const hub = setup();
  let hold: (() => void) | null = null;
  let first = true;
  hub.tree = async () => {
    if (first) { first = false; throw new Error("offline"); }
    await new Promise<void>((resolve) => { hold = resolve; });
    return [{ root: "/w", name: "w", recentOffset: 0, remaining: 0, sessions: [
      { path: "/w/a.jsonl", name: "a", title: "Loaded row", lastActiveAt: 1000 },
    ] }];
  };
  render(<RecentSessions hub={hub} hosts={[]} onPick={async () => {}} />);
  expect(await screen.findByRole("alert")).toHaveProperty("textContent", "offline");
  await userEvent.click(screen.getByRole("button", { name: "重试" }));
  expect(await screen.findByRole("status")).toHaveProperty("textContent", "正在读取会话…");
  expect(screen.queryByText("没有匹配的会话")).toBeNull();
  await act(async () => hold?.());
  expect(await screen.findByRole("button", { name: "Loaded row · w" })).toBeTruthy();
});

it("keeps the pager disabled while the next page loads, so a double click advances only one page", async () => {
  const hub = setup();
  const asked: number[] = [];
  let hold: (() => void) | null = null;
  let holds = false;
  hub.tree = async (window) => {
    const offset = window?.offset ?? 0;
    asked.push(offset);
    if (holds) await new Promise<void>((resolve) => { hold = resolve; });
    return [{ root: "/w", name: "w", recentOffset: offset, remaining: Math.max(0, 150 - offset - 50), sessions: Array.from({ length: 50 }, (_, i) => ({
      path: `/w/${offset + i}.jsonl`, name: `row ${offset + i}`, lastActiveAt: 1000 - offset - i,
    })) }];
  };
  render(<RecentSessions hub={hub} hosts={[]} onPick={async () => {}} />);
  await screen.findByRole("button", { name: /row 0 · w/ });
  holds = true;
  const next = screen.getByRole("button", { name: "下一页" });
  await userEvent.click(next);
  await userEvent.click(next);
  expect((screen.getByRole("button", { name: "下一页" }) as HTMLButtonElement).disabled).toBe(true);
  await waitFor(() => expect(hold).not.toBeNull());
  await act(async () => hold?.());
  expect(await screen.findByRole("button", { name: /row 50 · w/ })).toBeTruthy();
  expect(asked).toEqual([0, 50]);
});
