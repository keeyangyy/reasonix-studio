// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { App } from "./App";
import { MockHub } from "../port/mock_hub";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

function hub() {
  const hub = new MockHub();
  const build = hub.portFor.bind(hub);
  hub.portFor = (rt) => {
    const port = build(rt);
    port.providerSetup = async () => null;
    port.welcomeSeen = async () => true;
    return port;
  };
  return hub;
}

describe("reaching feedback", () => {
  it("opens the repository issue form from Settings → Version and diagnostics", async () => {
    const open = vi.spyOn(window, "open").mockImplementation(() => null);
    render(<App hub={hub()} />);
    await screen.findByRole("combobox", { name: "任务输入" });
    await userEvent.click(document.querySelector<HTMLElement>('[data-action="chrome.settings"]')!);
    await userEvent.click(await screen.findByRole("tab", { name: /版本与诊断/ }));
    const entry = await waitFor(() => {
      const el = document.querySelector<HTMLButtonElement>('[data-action="feedback.open"]');
      if (!el) throw new Error("feedback entry not rendered yet");
      return el;
    });
    await userEvent.click(entry);
    expect(open).toHaveBeenCalledWith("https://github.com/keeyangyy/reasonix-studio/issues/new/choose", "_blank", "noopener,noreferrer");
  });

  it("opens the issue form from the command palette", async () => {
    const open = vi.spyOn(window, "open").mockImplementation(() => null);
    render(<App hub={hub()} />);
    await screen.findByRole("combobox", { name: "任务输入" });
    await userEvent.keyboard("{Control>}k{/Control}");
    await userEvent.keyboard("feedback");
    // "feedback" also matches the Settings entry that jumps to the feedback block,
    // so pick the action command itself rather than relying on the best match.
    await userEvent.click(await waitFor(() => {
      const el = document.querySelector<HTMLButtonElement>('[data-action="palette.pick"][data-target="c:feedback"]');
      if (!el) throw new Error("feedback command not rendered yet");
      return el;
    }));
    expect(open).toHaveBeenCalledWith("https://github.com/keeyangyy/reasonix-studio/issues/new/choose", "_blank", "noopener,noreferrer");
  });
});
