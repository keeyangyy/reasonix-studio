// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import "./testkit";
import { Folding } from "./Folding";
import {
  FOLD_DEFAULTS,
  FOLD_SCOPE_DEFAULT,
  SHORT_REPLY_WIDTH_DEFAULT,
  foldModes,
  foldScope,
  setFoldModes,
  setFoldScope,
  setShortReplyWidth,
  shortReplyWidth,
} from "../state/prefs";

const reset = () => {
  setFoldModes(FOLD_DEFAULTS);
  setFoldScope(FOLD_SCOPE_DEFAULT);
  setShortReplyWidth(SHORT_REPLY_WIDTH_DEFAULT);
};
beforeEach(reset);
afterEach(() => {
  cleanup();
  reset();
});

const group = (name: string) => within(screen.getByRole("radiogroup", { name }));
const preset = (name: string) => within(screen.getByRole("radiogroup", { name: "折叠预设" })).getByRole("radio", { name });

describe("process folding settings", () => {
  it("starts on the standard preset: short replies, live timing and 160 columns", () => {
    render(<Folding />);
    expect(preset("标准").getAttribute("aria-checked")).toBe("true");
    expect(group("范围").getByRole("radio", { name: "短回复" }).getAttribute("aria-checked")).toBe("true");
    expect(group("时机").getByRole("radio", { name: "进行中展开" }).getAttribute("aria-checked")).toBe("true");
    const slider = screen.getByRole("slider", { name: "短回复阈值" }) as HTMLInputElement;
    expect(slider.value).toBe("160");
    expect(slider.min).toBe("30");
    expect(slider.max).toBe("240");
    expect(screen.getByText("≤ 160 列")).toBeTruthy();
    expect(screen.getByText("汉字 2 列 · 约 80 个汉字")).toBeTruthy();
    expect(screen.queryByText("自定义")).toBeNull();
  });

  it("applies the four presets to scope, timing and the other folds", () => {
    render(<Folding />);
    fireEvent.click(preset("精简"));
    expect(group("范围").getByRole("radio", { name: "全部中间内容" }).getAttribute("aria-checked")).toBe("true");
    expect(group("时机").getByRole("radio", { name: "折叠" }).getAttribute("aria-checked")).toBe("true");
    expect(foldScope()).toBe("all");
    expect(foldModes()).toEqual({ midsteps: "folded", thinking: "folded", activity: "folded", steps: "folded", output: "folded", compaction: "folded" });
    expect(preset("精简").getAttribute("aria-checked")).toBe("true");
    expect(screen.queryByRole("slider", { name: "短回复阈值" })).toBeNull();

    fireEvent.click(preset("只看改动"));
    expect(foldScope()).toBe("steps");
    expect(foldModes()).toEqual({ midsteps: "turn", thinking: "folded", activity: "changed", steps: "changed", output: "folded", compaction: "folded" });
    expect(preset("只看改动").getAttribute("aria-checked")).toBe("true");

    fireEvent.click(preset("详尽"));
    expect(foldScope()).toBe("steps");
    expect(foldModes()).toEqual({ midsteps: "open", thinking: "open", activity: "open", steps: "open", output: "open", compaction: "open" });
    expect(preset("详尽").getAttribute("aria-checked")).toBe("true");
  });

  it("shows the short-reply threshold only for short scope and marks customised settings", () => {
    render(<Folding />);
    expect(screen.getByRole("slider", { name: "短回复阈值" })).toBeTruthy();
    fireEvent.click(group("范围").getByRole("radio", { name: "仅步骤" }));
    expect(foldScope()).toBe("steps");
    expect(screen.queryByRole("slider", { name: "短回复阈值" })).toBeNull();
    expect(screen.getByText("自定义")).toBeTruthy();
    fireEvent.click(group("范围").getByRole("radio", { name: "短回复" }));
    const slider = screen.getByRole("slider", { name: "短回复阈值" }) as HTMLInputElement;
    fireEvent.change(slider, { target: { value: "200" } });
    expect(shortReplyWidth()).toBe(200);
    expect(screen.getByText("≤ 200 列")).toBeTruthy();
    expect(screen.getByText("汉字 2 列 · 约 100 个汉字")).toBeTruthy();
  });

  it("changes timing and other folds separately", () => {
    render(<Folding />);
    fireEvent.click(group("时机").getByRole("radio", { name: "本轮展开" }));
    expect(foldModes().midsteps).toBe("turn");
    fireEvent.click(group("思考过程").getByRole("radio", { name: "展开" }));
    expect(foldModes().thinking).toBe("open");
    expect(screen.getByText("自定义")).toBeTruthy();
  });

  it("preview follows scope and width: which intermediate replies join the process block", () => {
    const { container } = render(<Folding />);
    const outside = () => [...container.querySelectorAll(".fold-prev .fp-reply")].map((el) => el.getAttribute("data-reply"));
    // Standard preset: short scope at 160 columns — the short sample joins, the long one stays outside.
    expect(outside()).toEqual(["long"]);
    fireEvent.click(group("范围").getByRole("radio", { name: "仅步骤" }));
    expect(outside()).toEqual(["short", "long"]);
    fireEvent.click(group("范围").getByRole("radio", { name: "全部中间内容" }));
    expect(outside()).toEqual([]);
    fireEvent.click(group("范围").getByRole("radio", { name: "短回复" }));
    const slider = screen.getByRole("slider", { name: "短回复阈值" }) as HTMLInputElement;
    fireEvent.change(slider, { target: { value: "30" } });
    expect(outside()).toEqual(["short", "long"]);
  });
});
