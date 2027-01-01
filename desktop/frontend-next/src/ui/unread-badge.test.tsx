// @vitest-environment jsdom
import { cleanup, renderHook } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { host } from "../port/host";
import type { TreeWorkspace } from "../port/hub";
import { unreadCount, useUnreadBadge } from "./unread";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });
const book = (unread: boolean, archived = false): TreeWorkspace[] => [{ root: "/work", name: "work", sessions: [{ path: "/session", name: "task", unread, archived }] }];

it("includes remote unread completions and excludes archived sessions", () => {
  const badge = vi.spyOn(host(), "setUnreadBadge").mockResolvedValue();
  const { rerender } = renderHook(({ remote }) => useUnreadBadge(book(true, true), { server: remote }), { initialProps: { remote: book(true) } });
  expect(badge).toHaveBeenLastCalledWith(1);
  rerender({ remote: book(false) });
  expect(badge).toHaveBeenLastCalledWith(0);
});

it("counts every unread session across hosts, once per host and path", () => {
  const local: TreeWorkspace[] = [{
    root: "/work", name: "work",
    sessions: [
      { path: "/a", name: "a", unread: true },
      { path: "/b", name: "b", unread: true },
      { path: "/c", name: "c", unread: true, archived: true },
      { path: "/d", name: "d" },
    ],
  }];
  const remote: TreeWorkspace[] = [{ root: "/w", name: "w", sessions: [{ path: "/a", name: "a", unread: true }] }];
  expect(unreadCount(local, { gpu: remote, other: [remote[0], { ...remote[0] }] })).toBe(4);
  expect(unreadCount([local[0], local[0]], {})).toBe(2);
});

it("counts waiting sessions with unread ones, once per session", () => {
  const waiting = ["\n/session", "\n/other"];
  expect(unreadCount(book(false), {}, waiting)).toBe(2);
  expect(unreadCount(book(true), {}, waiting)).toBe(2);
  expect(unreadCount(book(true), {})).toBe(1);
  const badge = vi.spyOn(host(), "setUnreadBadge").mockResolvedValue();
  renderHook(() => useUnreadBadge(book(false), {}, waiting));
  expect(badge).toHaveBeenLastCalledWith(2);
});

it("does not reissue an unchanged badge or break the app when a host refuses", async () => {
  const badge = vi.spyOn(host(), "setUnreadBadge").mockRejectedValue(new Error("unavailable"));
  const { rerender } = renderHook(() => useUnreadBadge(book(true), {}));
  await Promise.resolve();
  rerender();
  expect(badge).toHaveBeenCalledExactlyOnceWith(1);
});
