// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import type { HubPort, RuntimeView } from "../port/hub";
import { rememberPanes, savedPanes, useRestorePanes } from "./openpanes";

afterEach(() => localStorage.clear());

const view = (id: string, sessionPath?: string, host?: string): RuntimeView => ({
  id, base: host ? "" : `/rt/${id}`, root: "/w", name: "w", ...(sessionPath ? { sessionPath } : {}), ...(host ? { host } : {}),
});

describe("remembering the open panes", () => {
  it("keeps only conversations with a session file, and names the active one", () => {
    rememberPanes([view("r1", "/w/a.jsonl"), view("r2"), view("r3", "/w/c.jsonl", "gpu")], "r1");
    expect(savedPanes()).toEqual({
      panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { host: "gpu", root: "/w", sessionPath: "/w/c.jsonl" }],
      active: "\n/w/a.jsonl",
    });
  });

  it("drops malformed stored entries instead of throwing", () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { root: "/w" }, null, { root: 1, sessionPath: "/x" }, { host: 2, root: "/w", sessionPath: "/b" }], active: 5 }));
    expect(savedPanes()).toEqual({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }], active: "" });
    localStorage.setItem("rx-open-panes", "not json");
    expect(savedPanes()).toEqual({ panes: [], active: "" });
  });
});

describe("restoring on a fresh kernel", () => {
  it("reopens the remembered sessions, retires the blank launch pane and restores the active tab", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({
      panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { root: "/w", sessionPath: "/w/b.jsonl" }],
      active: "\n/w/b.jsonl",
    }));
    const reopened = [{ ...view("r9", "/w/a.jsonl") }, { ...view("r8", "/w/b.jsonl") }];
    const hub = {
      open: vi.fn(async () => reopened[0]!),
      openRemote: vi.fn(),
      close: vi.fn(async () => {}),
      runtimes: vi.fn(async () => [reopened[0]!, reopened[1]!]),
    } as unknown as HubPort;
    const setActive = vi.fn();
    const reloadPanes = vi.fn(async () => {});
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, reloadPanes, setActive,
    }));
    await waitFor(() => expect(setActive).toHaveBeenCalledWith("r8"));
    expect(hub.open).toHaveBeenCalledTimes(2);
    expect(hub.open).toHaveBeenCalledWith({ root: "/w", sessionPath: "/w/a.jsonl" });
    expect(hub.open).toHaveBeenCalledWith({ root: "/w", sessionPath: "/w/b.jsonl" });
    expect(hub.close).toHaveBeenCalledWith("blank");
    expect(reloadPanes).toHaveBeenCalled();
  });

  it("leaves a kernel that already holds conversations alone", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }], active: "" }));
    const hub = { open: vi.fn(), openRemote: vi.fn(), close: vi.fn(), runtimes: vi.fn(async () => []) } as unknown as HubPort;
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("r1", "/w/other.jsonl")], active: "r1", panesRead: true, reloadPanes: async () => {}, setActive: vi.fn(),
    }));
    await waitFor(() => expect(savedPanes().panes).toHaveLength(1));
    expect(hub.open).not.toHaveBeenCalled();
    expect(hub.close).not.toHaveBeenCalled();
  });
});
