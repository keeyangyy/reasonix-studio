// @vitest-environment jsdom
import { afterEach, expect, it } from "vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { App } from "./App";
import { MockHub } from "../port/mock_hub";

afterEach(cleanup);

function hub() {
  const h = new MockHub();
  const build = h.portFor.bind(h);
  h.portFor = (rt) => {
    const port = build(rt);
    port.providerSetup = async () => null;
    port.welcomeSeen = async () => true;
    return port;
  };
  return h;
}

const tabs = () => [...document.querySelectorAll<HTMLButtonElement>(".rail .session-tabs .vtab")];
const tab = (value: string) => document.querySelector<HTMLButtonElement>(`.rail [data-action="session.filter"][data-value="${value}"]`)!;

it("the rail's five tabs are the whole session view switch: no drop-down, no counts, one name search", async () => {
  render(<App hub={hub()} />);
  await waitFor(() => expect(tabs().length).toBe(5));
  expect(tabs().map((b) => b.dataset.value)).toEqual(["all", "pinned", "live", "recent", "archived"]);
  expect(tabs().map((b) => b.textContent)).toEqual(["项目", "置顶", "进行中", "最近", "归档"]);
  // 不带数字计数
  expect(tabs().every((b) => !/\d/.test(b.textContent ?? ""))).toBe(true);
  // 旧的「全部 ▾」下拉不在了
  expect(screen.queryByRole("button", { name: "会话范围" })).toBeNull();
  expect(screen.queryByRole("button", { name: "按名称筛选会话" })).toBeNull();
  expect(screen.getAllByRole("searchbox", { name: "搜索会话 / 项目" })).toHaveLength(1);
  // 发送反馈已移到设置：侧栏底部只剩设置入口
  expect(document.querySelector(".rail .studio-feedback")).toBeNull();
});

it("pressing a tab marks it as the one in view, and choosing Recent swaps the tree for the recent panel", async () => {
  render(<App hub={hub()} />);
  await waitFor(() => expect(tabs().length).toBe(5));
  expect(tab("all").getAttribute("aria-pressed")).toBe("true");
  await userEvent.click(tab("pinned"));
  expect(tab("pinned").getAttribute("aria-pressed")).toBe("true");
  expect(tab("all").getAttribute("aria-pressed")).toBe("false");
  await userEvent.click(tab("recent"));
  expect(tab("recent").getAttribute("aria-pressed")).toBe("true");
  await waitFor(() => expect(document.querySelector(".rail .recent-panel")).toBeTruthy());
  expect(document.querySelector(".rail .wsnode")).toBeNull();
  await userEvent.click(tab("all"));
  await waitFor(() => expect(document.querySelector(".rail .wsnode")).toBeTruthy());
  expect(document.querySelector(".rail .recent-panel")).toBeNull();
});
