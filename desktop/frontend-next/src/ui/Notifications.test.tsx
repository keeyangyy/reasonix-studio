// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import "./testkit";
import { Notifications } from "./Notifications";
import type { AgentPort, NotifyPrefs } from "../port/port";

afterEach(cleanup);

const OWED: NotifyPrefs = { enabled: false, turnDone: true, approval: true, ask: true, diskLow: true, sound: false, soundStyle: "system" };

function fakePort(answer: NotifyPrefs | null) {
  let held = answer;
  const set = vi.fn(async (next: NotifyPrefs) => {
    held = next;
    return held;
  });
  const preview = vi.fn(async (_style: NotifyPrefs["soundStyle"]) => undefined);
  return { port: { notifyPrefs: async () => held, setNotifyPrefs: set, previewSound: preview } as unknown as AgentPort, set, preview };
}

const box = async (answer: NotifyPrefs | null) => {
  const { port, set, preview } = fakePort(answer);
  const view = render(<Notifications port={port} />);
  await waitFor(() => expect(view.container.querySelector("section, .none")).toBeDefined());
  return { view, set, preview };
};

describe("the notifications block", () => {
  it("draws nothing where the kernel has no window to notify from", async () => {
    const { view } = await box(null);
    await waitFor(() => expect(view.container.querySelector('[data-setting="notify"]')).toBeNull());
  });

  it("keeps the four occasions as branches of the one switch", async () => {
    const { view } = await box(OWED);
    await waitFor(() => expect(view.container.querySelector('[data-setting="notify"]')).not.toBeNull());
    const branches = [...view.container.querySelectorAll(".lrow.subrow")];
    expect(branches.length).toBe(4);
    // Off, so the branches are drawn as not currently doing anything rather
    // than removed — a control that vanishes is one nobody knows exists.
    expect(branches.every((b) => b.hasAttribute("data-off"))).toBe(true);
  });

  it("writes what the person asked for and keeps what the host answered", async () => {
    const { view, set } = await box(OWED);
    await waitFor(() => expect(view.container.querySelector('[data-action="notify.enabled"]')).not.toBeNull());
    (view.container.querySelector('[data-action="notify.enabled"]') as HTMLElement).click();
    await waitFor(() => expect(set).toHaveBeenCalledWith({ ...OWED, enabled: true }));
    await waitFor(() => expect(view.container.querySelector(".lrow.subrow")?.hasAttribute("data-off")).toBe(false));
  });

  it("writes the disk-space switch without touching the others", async () => {
    const { view, set } = await box({ ...OWED, enabled: true });
    await waitFor(() => expect(view.container.querySelector('[data-action="notify.disk-low"]')).not.toBeNull());
    expect(view.container.querySelector('[data-action="notify.disk-low"]')?.getAttribute("aria-checked")).toBe("true");
    (view.container.querySelector('[data-action="notify.disk-low"]') as HTMLElement).click();
    await waitFor(() => expect(set).toHaveBeenCalledWith({ ...OWED, enabled: true, diskLow: false }));
  });

  it("offers the chime as a switch of its own, off by default, that wakes the branches without the toast", async () => {
    const { view, set } = await box(OWED);
    await waitFor(() => expect(view.container.querySelector('[data-action="notify.sound"]')).not.toBeNull());
    expect(view.container.querySelector('[data-action="notify.sound"]')?.getAttribute("aria-checked")).toBe("false");
    (view.container.querySelector('[data-action="notify.sound"]') as HTMLElement).click();
    await waitFor(() => expect(set).toHaveBeenCalledWith({ ...OWED, sound: true }));
    await waitFor(() => expect(view.container.querySelector(".lrow.subrow")?.hasAttribute("data-off")).toBe(false));
    expect(view.container.querySelector('[data-action="notify.enabled"]')?.getAttribute("aria-checked")).toBe("false");
  });

  it("offers a chime style and previews it through the kernel once the sound is on", async () => {
    const { view, set, preview } = await box({ ...OWED, sound: true });
    await waitFor(() => expect(view.container.querySelector('[data-action-change="notify.sound-style"]')).not.toBeNull());
    const style = view.container.querySelector('[data-action-change="notify.sound-style"]') as HTMLSelectElement;
    expect(style.value).toBe("system");
    fireEvent.change(style, { target: { value: "correct" } });
    await waitFor(() => expect(set).toHaveBeenCalledWith({ ...OWED, sound: true, soundStyle: "correct" }));
    await waitFor(() => expect(view.container.querySelector('[data-action="notify.preview"]')).not.toBeNull());
    (view.container.querySelector('[data-action="notify.preview"]') as HTMLElement).click();
    expect(preview).toHaveBeenCalledWith("correct");
  });

  it("disables the chime style and preview while the sound is off", async () => {
    const { view } = await box(OWED);
    await waitFor(() => expect(view.container.querySelector('[data-action-change="notify.sound-style"]')).not.toBeNull());
    expect((view.container.querySelector('[data-action-change="notify.sound-style"]') as HTMLSelectElement).disabled).toBe(true);
    expect((view.container.querySelector('[data-action="notify.preview"]') as HTMLElement).hasAttribute("disabled")).toBe(true);
  });
});
