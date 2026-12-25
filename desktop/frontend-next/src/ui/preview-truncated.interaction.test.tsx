// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { AddPlugin, Candidate, PreviewCut } from "./AddPlugin";
import { MockPort } from "../port/mock";
import type { AgentPort, PluginAction, PluginPlan } from "../port/port";

afterEach(cleanup);

const action: PluginAction = { kind: "plugin", name: "notes", action: "install_plugin_package", status: "planned", riskLevel: "high" };
it("a cut step is marked on its own row", () => {
  const { container } = render(<Candidate a={{ ...action, previewTruncated: true }} />);
  expect(container.textContent).toContain("已截断");
  expect(container.textContent).not.toContain("预览没有显示全部");
  cleanup();
  const { container: whole } = render(<Candidate a={action} />);
  expect(whole.textContent).not.toContain("已截断");
});

it("a cut says what is not shown and never claims the plan is complete", () => {
  const { container } = render(<Candidate a={{ ...action, previewTruncated: true }} />);
  expect(container.textContent).not.toContain("完整");
});

it("the add-plugin confirmation shows the plan-level cut", async () => {
  const port = new MockPort() as unknown as AgentPort;
  const cut: PluginPlan = { ok: true, status: "planned", applied: false, planId: "p", actions: [action], previewTruncated: true, hiddenActions: 3 };
  vi.spyOn(port, "planPlugin").mockResolvedValue(cut);
  render(<AddPlugin port={port} source="https://github.com/demo/kit" onClose={() => {}} onInstalled={() => {}} />);
  await userEvent.click(await screen.findByRole("button", { name: "查看内容" }));
  expect((await screen.findByTestId("preview-cut")).textContent).toContain("另有 3 项未显示");
});

it("hidden steps alone do not claim any text was cut", () => {
  render(<PreviewCut hidden={30} />);
  const text = screen.getByTestId("preview-cut").textContent ?? "";
  expect(text).toContain("另有 30 项未显示");
  expect(text).not.toContain("不可见字符");
});

it("cut text alone does not claim steps are missing", () => {
  render(<PreviewCut shown />);
  const text = screen.getByTestId("preview-cut").textContent ?? "";
  expect(text).toContain("不可见字符");
  expect(text).not.toContain("另有");
});

it("both are said when both happened", () => {
  render(<PreviewCut shown hidden={2} />);
  const text = screen.getByTestId("preview-cut").textContent ?? "";
  expect(text).toContain("另有 2 项未显示");
  expect(text).toContain("不可见字符");
});
