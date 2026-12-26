// @vitest-environment jsdom
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import "./testkit";
import { MockPort } from "../port/mock";
import type { AgentPort } from "../port/port";
import { AboutSettings } from "./AboutSettings";

afterEach(cleanup);

function draw() {
  const port = new MockPort() as unknown as AgentPort;
  render(<AboutSettings port={port} homePort={port} />);
}

it("is version and diagnostics: one row per setting", () => {
  draw();
  expect([...document.querySelectorAll(".prefs-card > header h3")].map((h) => h.textContent)).toEqual(["版本与诊断"]);
  for (const id of ["versions", "logs"]) expect(document.querySelector(`[data-setting="${id}"]`), id).toBeTruthy();
});

it("shows versions and diagnostics inline", async () => {
  draw();
  await waitFor(() => expect(document.querySelector("#set-versions .vnow")).toBeTruthy());
  expect(document.querySelector("#set-logs .grp-items")).toBeTruthy();
});

it("carries the send-feedback entry once the window hands one in", async () => {
  const port = new MockPort() as unknown as AgentPort;
  const onFeedback = vi.fn();
  const { rerender } = render(<AboutSettings port={port} homePort={port} onFeedback={onFeedback} />);
  const button = screen.getByRole("button", { name: "发送反馈" });
  await userEvent.click(button);
  expect(onFeedback).toHaveBeenCalledTimes(1);
  rerender(<AboutSettings port={port} homePort={port} />);
  expect(screen.queryByRole("button", { name: "发送反馈" })).toBeNull();
});

it("shows the failure beside the send-feedback entry when opening fails", async () => {
  const port = new MockPort() as unknown as AgentPort;
  const onFeedback = vi.fn().mockRejectedValue(new Error("blocked"));
  render(<AboutSettings port={port} homePort={port} onFeedback={onFeedback} />);
  await userEvent.click(screen.getByRole("button", { name: "发送反馈" }));
  expect(await screen.findByRole("alert")).toHaveProperty("textContent", "blocked");
});
