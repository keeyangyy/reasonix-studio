// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import type { HubPort, RuntimeView } from "../port/hub";
import { rememberPanes, savedPanes, useRestorePanes } from "./openpanes";

afterEach(() => localStorage.clear());

const view = (id: string, sessionPath?: string, host?: string): RuntimeView => ({
  id, base: host ? "" : `/rt/${id}`, root: "/w", name: "w", ...(sessionPath ? { sessionPath } : {}), ...(host ? { host } : {}),
});
const swOk = { mark: () => 1, current: () => true };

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

  it("keeps failed entries and the active key they held beside the live panes", () => {
    rememberPanes([view("r1", "/w/a.jsonl")], "r1", [{ host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }], "gpu\n/w/b.jsonl");
    expect(savedPanes()).toEqual({
      panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }],
      active: "\n/w/a.jsonl",
    });
    rememberPanes([view("blank")], "blank", [{ host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }], "gpu\n/w/b.jsonl");
    expect(savedPanes()).toEqual({ panes: [{ host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }], active: "gpu\n/w/b.jsonl" });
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
      runtimes: vi.fn(async () => [view("blank"), reopened[0]!, reopened[1]!]),
    } as unknown as HubPort;
    const setActive = vi.fn();
    const reloadPanes = vi.fn(async () => {});
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, panesOk: true, reloadPanes, setActive, sw: swOk,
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
      hub, runtimes: [view("r1", "/w/other.jsonl")], active: "r1", panesRead: true, panesOk: true, reloadPanes: async () => {}, setActive: vi.fn(), sw: swOk,
    }));
    await waitFor(() => expect(savedPanes().panes).toHaveLength(1));
    expect(hub.open).not.toHaveBeenCalled();
    expect(hub.close).not.toHaveBeenCalled();
  });

  it("does not restore or overwrite saved tabs when the first pane read failed", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({
      panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { root: "/w", sessionPath: "/w/b.jsonl" }],
      active: "\n/w/b.jsonl",
    }));
    const hub = { open: vi.fn(), openRemote: vi.fn(), close: vi.fn(), runtimes: vi.fn(async () => []) } as unknown as HubPort;
    const reloadPanes = vi.fn(async () => {});
    renderHook(() => useRestorePanes({
      hub, runtimes: [], active: "", panesRead: true, panesOk: false, reloadPanes, setActive: vi.fn(), sw: swOk,
    }));
    await act(async () => { await Promise.resolve(); });
    expect(hub.open).not.toHaveBeenCalled();
    expect(reloadPanes).not.toHaveBeenCalled();
    expect(savedPanes().panes).toHaveLength(2);
  });

  it("keeps the blank launch pane and the saved entries when every restore fails", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }], active: "\n/w/a.jsonl" }));
    const hub = {
      open: vi.fn(async () => { throw new Error("gone"); }),
      openRemote: vi.fn(),
      close: vi.fn(async () => {}),
      runtimes: vi.fn(async () => [view("blank")]),
    } as unknown as HubPort;
    const reloadPanes = vi.fn(async () => {});
    const setActive = vi.fn();
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, panesOk: true, reloadPanes, setActive, sw: swOk,
    }));
    await waitFor(() => expect(reloadPanes).toHaveBeenCalled());
    await waitFor(() => expect(savedPanes().active).toBe("\n/w/a.jsonl"));
    expect(hub.close).not.toHaveBeenCalled();
    expect(savedPanes().panes).toEqual([{ root: "/w", sessionPath: "/w/a.jsonl" }]);
  });

  it("keeps the entries that failed while the ones that opened become live", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({
      panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }, { host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }],
      active: "gpu\n/w/b.jsonl",
    }));
    const reopened = view("r9", "/w/a.jsonl");
    const hub = {
      open: vi.fn(async () => reopened),
      openRemote: vi.fn(async () => { throw new Error("offline"); }),
      close: vi.fn(async () => {}),
      runtimes: vi.fn(async () => [reopened]),
    } as unknown as HubPort;
    const reloadPanes = vi.fn(async () => {});
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, panesOk: true, reloadPanes, setActive: vi.fn(), sw: swOk,
    }));
    await waitFor(() => expect(reloadPanes).toHaveBeenCalled());
    await waitFor(() => expect(savedPanes().panes).toEqual([{ host: "gpu", root: "/w", sessionPath: "/w/b.jsonl" }]));
    expect(savedPanes().active).toBe("gpu\n/w/b.jsonl");
  });

  it("does not close a launch pane the user has started a conversation in", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }], active: "" }));
    const used = { ...view("blank"), sessionPath: "/w/new.jsonl" };
    const hub = {
      open: vi.fn(async () => view("r9", "/w/a.jsonl")),
      openRemote: vi.fn(),
      close: vi.fn(async () => {}),
      runtimes: vi.fn(async () => [used]),
    } as unknown as HubPort;
    const reloadPanes = vi.fn(async () => {});
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, panesOk: true, reloadPanes, setActive: vi.fn(), sw: swOk,
    }));
    await waitFor(() => expect(reloadPanes).toHaveBeenCalled());
    expect(hub.close).not.toHaveBeenCalled();
  });

  it("keeps a pane the user selected while a slow restore was running", async () => {
    localStorage.setItem("rx-open-panes", JSON.stringify({ panes: [{ root: "/w", sessionPath: "/w/a.jsonl" }], active: "\n/w/a.jsonl" }));
    const reopened = view("r9", "/w/a.jsonl");
    const hub = {
      open: vi.fn(async () => reopened),
      openRemote: vi.fn(),
      close: vi.fn(async () => {}),
      runtimes: vi.fn(async () => [reopened]),
    } as unknown as HubPort;
    const reloadPanes = vi.fn(async () => {});
    const setActive = vi.fn();
    renderHook(() => useRestorePanes({
      hub, runtimes: [view("blank")], active: "blank", panesRead: true, panesOk: true, reloadPanes, setActive, sw: { mark: () => 1, current: () => false },
    }));
    await waitFor(() => expect(reloadPanes).toHaveBeenCalled());
    await waitFor(() => expect(savedPanes().panes).toEqual([]));
    expect(setActive).not.toHaveBeenCalled();
  });
});