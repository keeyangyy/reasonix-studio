// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import "./testkit";
import { Compaction } from "./Compaction";
import { MockPort } from "../port/mock";
import type { AgentPort, CompactionSettings } from "../port/port";

afterEach(cleanup);

const port = (over: Partial<CompactionSettings> = {}) => {
  const p = new MockPort() as unknown as AgentPort;
  const base = {
    ratio: 0.85, context_window: 1_000_000, trigger: 850000, path: "~/.reasonix/config.toml",
    ...over,
  };
  p.compaction = async () => ({ ...base });
  p.saveCompactionRatio = vi.fn(async (ratio: number) => {
    base.ratio = ratio;
    base.trigger = Math.round(base.context_window * ratio);
    return { ...base };
  });
  return p;
};

describe("context maintenance follows the window share and nothing else", () => {
  it("shows where the session folds and the share it comes from", async () => {
    render(<Compaction port={port()} />);
    await screen.findByText("下次整理");
    expect(screen.getAllByText("850k").length).toBeGreaterThan(0);
    expect(screen.getByText(/本会话预计在 850k tokens 左右自动整理上下文/)).toBeTruthy();
    expect(screen.getByText(/模型窗口的 85% 自动整理/)).toBeTruthy();
  });

  it("offers the four presets and a custom threshold in the 30–90 range", async () => {
    render(<Compaction port={port()} />);
    await screen.findByText("下次整理");
    expect(screen.getByRole("radiogroup", { name: "自动整理阈值" })).toBeTruthy();
    for (const name of [/主动/, /推荐/, /较晚/, /最晚/]) {
      expect(screen.getByRole("radio", { name })).toBeTruthy();
    }
    expect(screen.getByLabelText("自定义压缩阈值百分比")).toBeTruthy();
    expect(screen.getByRole("button", { name: "应用" })).toBeTruthy();
    expect(screen.getByText("调低会更早压缩，可能降低缓存复用。")).toBeTruthy();
  });

  it("saves a preset and the bounds follow it", async () => {
    const p = port();
    render(<Compaction port={p} />);
    await screen.findByText("下次整理");
    await userEvent.click(screen.getByRole("radio", { name: /主动/ }));
    expect(p.saveCompactionRatio).toHaveBeenCalledWith(0.7);
    await screen.findByText(/本会话预计在 700k tokens 左右自动整理上下文/);
    expect(screen.getByText(/模型窗口的 70% 自动整理/)).toBeTruthy();
  });

  it("refuses a percentage outside the range and applies a valid custom one", async () => {
    const p = port();
    render(<Compaction port={p} />);
    await screen.findByText("下次整理");
    const input = screen.getByLabelText("自定义压缩阈值百分比");
    await userEvent.clear(input);
    await userEvent.type(input, "95");
    await userEvent.click(screen.getByRole("button", { name: "应用" }));
    expect(screen.getByText("请输入 30 到 90 之间的百分比。")).toBeTruthy();
    expect(p.saveCompactionRatio).not.toHaveBeenCalled();
    await userEvent.clear(input);
    await userEvent.type(input, "75");
    await userEvent.click(screen.getByRole("button", { name: "应用" }));
    expect(p.saveCompactionRatio).toHaveBeenCalledWith(0.75);
    await screen.findByText(/本会话预计在 750k tokens 左右自动整理上下文/);
  });

  it("says nothing folds when no window was declared", async () => {
    render(<Compaction port={port({ context_window: 0, trigger: 0 })} />);
    await screen.findByText(/未声明上下文窗口/);
  });

  it("reports an unreadable configuration", async () => {
    const p = port();
    p.compaction = async () => {
      throw new Error("down");
    };
    render(<Compaction port={p} />);
    await screen.findByText("无法读取压缩配置。");
  });
});
