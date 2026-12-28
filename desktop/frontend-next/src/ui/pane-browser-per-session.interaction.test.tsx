// @vitest-environment jsdom
import { cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import "./testkit";
import { App } from "./App";
import { MockHub } from "../port/mock_hub";
import { boot, STORAGE } from "../i18n";
import { refresh } from "./viewport";

beforeEach(() => {
  sessionStorage.clear();
  localStorage.clear();
  localStorage.setItem("rx-nav-rail", "on");
  localStorage.setItem(STORAGE, "zh");
  boot();
  vi.spyOn(document.body, "clientWidth", "get").mockReturnValue(1440);
  vi.spyOn(document.body, "clientHeight", "get").mockReturnValue(900);
  vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
  refresh();
});
afterEach(() => { cleanup(); vi.restoreAllMocks(); localStorage.clear(); sessionStorage.clear(); });

async function mountTwo() {
  const hub = new MockHub(2);
  const ports = (await hub.runtimes()).map((rt) => hub.portFor(rt));
  for (const port of ports) {
    port.providerSetup = async () => null;
    port.welcomeSeen = async () => true;
  }
  const view = render(<App hub={hub} />);
  await waitFor(() => expect(document.querySelectorAll(".pane").length).toBe(2));
  return view;
}

const browserOn = () => document.querySelector(".app")!.getAttribute("data-browser") === "on";
const row = (title: string) => [...document.querySelectorAll<HTMLElement>(".sessrow")].find((r) => r.textContent?.includes(title))!;
const openBrowser = () => fireEvent.keyDown(window, { key: "3", ctrlKey: true });

it("keeps the workbench dock per session: opening it in one does not open it in the other", async () => {
  await mountTwo();
  await userEvent.click(row("并行会话 1"));
  await waitFor(() => expect(browserOn()).toBe(false));
  openBrowser();
  await waitFor(() => expect(browserOn()).toBe(true));

  await userEvent.click(row("并行会话 2"));
  await waitFor(() => expect(browserOn()).toBe(false));

  await userEvent.click(row("并行会话 1"));
  await waitFor(() => expect(browserOn()).toBe(true));
});

it("closing the dock in one session leaves the other session's dock alone", async () => {
  await mountTwo();
  await userEvent.click(row("并行会话 1"));
  openBrowser();
  await waitFor(() => expect(browserOn()).toBe(true));

  await userEvent.click(row("并行会话 2"));
  openBrowser();
  await waitFor(() => expect(browserOn()).toBe(true));
  fireEvent.keyDown(window, { key: "Escape" });
  await waitFor(() => expect(browserOn()).toBe(false));

  await userEvent.click(row("并行会话 1"));
  await waitFor(() => expect(browserOn()).toBe(true));
});
