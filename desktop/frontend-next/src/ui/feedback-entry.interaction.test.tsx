// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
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
  it("opens the repository issue form from the rail", async () => {
    const open = vi.spyOn(window, "open").mockImplementation(() => null);
    render(<App hub={hub()} />);
    const entry = await screen.findByRole("button", { name: "发送反馈" });
    await userEvent.click(entry);
    expect(open).toHaveBeenCalledWith("https://github.com/keeyangyy/reasonix-studio/issues/new/choose", "_blank", "noopener,noreferrer");
  });

  it("opens the issue form from the command palette", async () => {
    const open = vi.spyOn(window, "open").mockImplementation(() => null);
    render(<App hub={hub()} />);
    await screen.findByRole("button", { name: "发送反馈" });
    await userEvent.keyboard("{Control>}k{/Control}");
    await userEvent.keyboard("feedback");
    await userEvent.keyboard("{Enter}");
    expect(open).toHaveBeenCalledWith("https://github.com/keeyangyy/reasonix-studio/issues/new/choose", "_blank", "noopener,noreferrer");
  });
});
