// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import "./testkit";
import { clearToasts, pushToast } from "../state/toasts";
import { ToastStack } from "./ToastStack";

afterEach(() => {
  cleanup();
  clearToasts();
  vi.useRealTimers();
  sessionStorage.clear();
});

describe("the corner notices", () => {
  it("stay until dismissed, however long they wait", () => {
    vi.useFakeTimers();
    render(<ToastStack />);
    act(() => pushToast("模型切换失败"));
    act(() => { vi.advanceTimersByTime(10 * 60_000); });
    expect(screen.getByText("模型切换失败")).toBeTruthy();
  });

  it("show at most three, each dismissed by itself", async () => {
    render(<ToastStack />);
    act(() => { for (const text of ["一", "二", "三", "四"]) pushToast(text); });
    expect(screen.queryByText("一")).toBeNull();
    expect(screen.getAllByRole("alert")).toHaveLength(3);
    await userEvent.click(screen.getAllByRole("button", { name: "知道了" })[1]);
    expect(screen.queryByText("三")).toBeNull();
    expect(screen.getByText("二")).toBeTruthy();
    expect(screen.getByText("四")).toBeTruthy();
  });

});
