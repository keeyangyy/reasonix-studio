// @vitest-environment jsdom
import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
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
