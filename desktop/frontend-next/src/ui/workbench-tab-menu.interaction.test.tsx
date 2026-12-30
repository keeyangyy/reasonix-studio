// @vitest-environment jsdom
import "./testkit";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { EditorView } from "@codemirror/view";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { MockPort } from "../port/mock";
import type { BrowserTab } from "../port/port";
import { WorkbenchPanel } from "./WorkbenchPanel";

afterEach(() => { cleanup(); vi.restoreAllMocks(); });
const pages: BrowserTab[] = [
  { id: "a", target: "ta", title: "Alpha", url: "https://a.example", active: true },
  { id: "b", target: "tb", title: "Beta", url: "https://b.example", active: false },
  { id: "c", target: "tc", title: "Gamma", url: "https://c.example", active: false },
];
function draw(tabs = pages, manual = false) {
  const port = new MockPort();
  const close = vi.spyOn(port, "browserClose");
  const props = { port, tabs, manual, shown: true, scheme: "light" as const, changes: [],
    onCloseManual: vi.fn(), onSurfaces: vi.fn(), onExternal: vi.fn() };
  const view = render(<WorkbenchPanel {...props} />);
  return { ...props, close, update: (next: BrowserTab[]) => view.rerender(<WorkbenchPanel {...props} tabs={next} />) };
}
const pick = (name: string) => within(screen.getByRole("tab", { name })).getByRole("button", { name });
const offer = (name: string) => fireEvent.contextMenu(pick(name), { clientX: 180, clientY: 50 });

it("offers a menu on an inactive browser tab without changing the selected page", async () => {
  const pane = draw();
  offer("Beta");
  expect(screen.getByRole("menu", { name: "标签" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "Alpha" }).getAttribute("aria-selected")).toBe("true");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭" }));
  expect(screen.queryByRole("tab", { name: "Beta" })).toBeNull();
  expect(screen.getByRole("tab", { name: "Alpha" }).getAttribute("aria-selected")).toBe("true");
  expect(pane.close).toHaveBeenCalledExactlyOnceWith("b");
  expect(pane.onCloseManual).not.toHaveBeenCalled();
  expect(pages).toHaveLength(3);
});

it("closes every other tab, asking first about a file with unsaved text", async () => {
  draw();
  await userEvent.click(await screen.findByRole("button", { name: "README.md" }));
  await userEvent.click(screen.getByRole("button", { name: "编辑" }));
  const editor = await waitFor(() => {
    const element = document.querySelector<HTMLElement>(".cm-content");
    if (!element) throw new Error("editor not mounted");
    return element;
  });
  const view = EditorView.findFromDOM(editor)!;
  act(() => view.dispatch({ changes: { from: view.state.doc.length, insert: "\n\n## Unsent edit" } }));
  offer("Beta");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭其他标签" }));
  await userEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: "不保存" }));
  await waitFor(() => expect(screen.queryByRole("tab", { name: "Alpha" })).toBeNull());
  expect(screen.queryByRole("tab", { name: "Gamma" })).toBeNull();
  expect(screen.queryByRole("tab", { name: "README.md" })).toBeNull();
  expect(screen.getByRole("tab", { name: "Beta" })).toBeTruthy();
});

it("closes the tabs to the right, files included, and keeps the current selection", async () => {
  const pane = draw();
  await userEvent.click(await screen.findByRole("button", { name: "README.md" }));
  await userEvent.click(pick("Alpha"));
  offer("Beta");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭右侧标签" }));
  expect(screen.queryByRole("tab", { name: "Gamma" })).toBeNull();
  expect(screen.queryByRole("tab", { name: "README.md" })).toBeNull();
  expect(screen.getByRole("tab", { name: "Alpha" }).getAttribute("aria-selected")).toBe("true");
  expect(screen.getByRole("tab", { name: "Beta" })).toBeTruthy();
  expect(pane.close).toHaveBeenCalledExactlyOnceWith("c");
});

it("retains a refused right-side page and disables close controls while awaiting the controller", async () => {
  let refuse: ((error: Error) => void) | undefined;
  const pane = draw();
  pane.close.mockImplementation(() => new Promise<void>((_resolve, reject) => { refuse = reject; }));
  offer("Beta");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭右侧标签" }));
  expect(pane.close).toHaveBeenCalledExactlyOnceWith("c");
  expect(screen.getByRole("tab", { name: "Gamma" })).toBeTruthy();
  expect((screen.getByRole("button", { name: "关闭 Gamma" }) as HTMLButtonElement).disabled).toBe(true);
  offer("Beta");
  expect(screen.queryByRole("menu")).toBeNull();
  await act(async () => refuse?.(new Error("controller refused close")));
  expect(screen.getByRole("tab", { name: "Gamma" })).toBeTruthy();
  expect(screen.getByRole("alert").textContent).toContain("controller refused close");
  expect((screen.getByRole("button", { name: "关闭 Gamma" }) as HTMLButtonElement).disabled).toBe(false);
});

it("disables empty bulk choices and offers a new tab with its last browser", async () => {
  const pane = draw([pages[0]!]);
  offer("Alpha");
  expect((screen.getByRole("menuitem", { name: "关闭其他标签" }) as HTMLButtonElement).disabled).toBe(true);
  expect((screen.getByRole("menuitem", { name: "关闭右侧标签" }) as HTMLButtonElement).disabled).toBe(true);
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭" }));
  expect(pane.onCloseManual).not.toHaveBeenCalled();
  expect(screen.getByRole("group", { name: "开始" })).toBeTruthy();
  expect(screen.queryByRole("menu")).toBeNull();
});

it("supports keyboard opening and menu navigation, then focuses the remaining tab", async () => {
  draw();
  await userEvent.click(pick("Beta"));
  await userEvent.keyboard("{Shift>}{F10}{/Shift}");
  expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "关闭" }));
  await userEvent.keyboard("{ArrowDown}");
  expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "关闭其他标签" }));
  await userEvent.keyboard("{Home}{Enter}");
  expect(screen.queryByRole("tab", { name: "Beta" })).toBeNull();
  expect(document.activeElement).toBe(pick("Alpha"));
});

it("cancels with Escape without dismissing a tab and restores the trigger's focus", async () => {
  const pane = draw();
  offer("Beta");
  await userEvent.keyboard("{Escape}");
  expect(screen.queryByRole("menu")).toBeNull();
  expect(document.activeElement).toBe(pick("Beta"));
  expect(screen.getAllByRole("tab")).toHaveLength(3);
  expect(pane.onCloseManual).not.toHaveBeenCalled();
});

it("drops a menu whose tab disappears and offers the same menu on file tabs", async () => {
  const pane = draw();
  offer("Beta");
  pane.update([pages[0]!, pages[2]!]);
  expect(screen.queryByRole("menu")).toBeNull();
  await userEvent.click(await screen.findByRole("button", { name: "README.md" }));
  offer("README.md");
  expect(screen.getByRole("menu", { name: "标签" })).toBeTruthy();
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭" }));
  await waitFor(() => expect(screen.queryByRole("tab", { name: "README.md" })).toBeNull());
});

it("offers the same actions on manual browser tabs", async () => {
  const pane = draw([], true);
  for (let n = 0; n < 2; n++) {
    await userEvent.click(screen.getByRole("button", { name: "新建标签" }));
    await userEvent.click(screen.getAllByRole("button", { name: "浏览器" }).at(-1)!);
  }
  const tabs = screen.getAllByRole("tab", { name: "浏览器" });
  fireEvent.contextMenu(within(tabs[1]!).getByRole("button", { name: "浏览器" }));
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭其他标签" }));
  expect(screen.getAllByRole("tab", { name: "浏览器" })).toHaveLength(1);
  expect(pane.onCloseManual).not.toHaveBeenCalled();
  await waitFor(() => expect(pane.onSurfaces).toHaveBeenLastCalledWith(1));
});

it("leaves the native menu available when the tab title has selected text", () => {
  draw();
  const title = pick("Beta").querySelector("span")!;
  const range = document.createRange();
  range.selectNodeContents(title);
  const selection = window.getSelection()!;
  selection.removeAllRanges();
  selection.addRange(range);
  try {
    expect(offer("Beta")).toBe(true);
    expect(screen.queryByRole("menu")).toBeNull();
  } finally { selection.removeAllRanges(); }
});

it("dismisses the menu on an outside press and skips disabled menu items by keyboard", async () => {
  draw([pages[0]!]);
  offer("Alpha");
  await userEvent.keyboard("{End}");
  expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "关闭全部标签" }));
  await userEvent.keyboard("{ArrowUp}");
  expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: "关闭" }));
  fireEvent.pointerDown(document.body);
  expect(screen.queryByRole("menu")).toBeNull();
  expect(document.activeElement).toBe(pick("Alpha"));
  expect(screen.getByRole("tab", { name: "Alpha" })).toBeTruthy();
});

async function editFiles(names: string[]) {
  const port = new MockPort();
  const save = vi.spyOn(port, "saveWorkspaceFile");
  vi.spyOn(port, "workspaceFiles").mockImplementation(async () => ({ files: ["README.md", "notes.md"], directories: [] }));
  const props = { port, tabs: pages, manual: false, shown: true, scheme: "light" as const, changes: [],
    onCloseManual: vi.fn(), onSurfaces: vi.fn(), onExternal: vi.fn() };
  render(<WorkbenchPanel {...props} />);
  for (const name of names) {
    await userEvent.click(await screen.findByRole("button", { name }));
    await userEvent.click(screen.getByRole("button", { name: "编辑" }));
    const editor = await waitFor(() => {
      const el = document.querySelector<HTMLElement>(".cm-content");
      if (!el) throw new Error("editor not mounted");
      return EditorView.findFromDOM(el)!;
    });
    act(() => editor.dispatch({ changes: { from: editor.state.doc.length, insert: `edit ${name}` } }));
  }
  return { save };
}
const closeAll = async () => {
  offer("Beta");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭全部标签" }));
};

it("keeps the second unsaved-file prompt usable after saving the first of two files", async () => {
  const { save } = await editFiles(["README.md", "notes.md"]);
  await closeAll();
  const first = await screen.findByRole("alertdialog", { name: "README.md 还没保存" });
  await userEvent.click(within(first).getByRole("button", { name: "保存" }));
  await waitFor(() => expect(save).toHaveBeenCalled());
  const second = await screen.findByRole("alertdialog", { name: "notes.md 还没保存" });
  const saveBtn = within(second).getByRole("button", { name: "保存" }) as HTMLButtonElement;
  expect(saveBtn.disabled).toBe(false);
  await userEvent.click(within(second).getByRole("button", { name: "取消" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(screen.getByRole("tab", { name: "README.md" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "notes.md" })).toBeTruthy();
});

it("asks again for a file edited after its earlier decision while the batch was still closing", async () => {
  await editFiles(["README.md", "notes.md"]);
  await closeAll();
  const first = await screen.findByRole("alertdialog", { name: "README.md 还没保存" });
  await userEvent.click(within(first).getByRole("button", { name: "不保存" }));
  const second = await screen.findByRole("alertdialog", { name: "notes.md 还没保存" });
  // Edit README again while notes is still asking.
  await userEvent.click(screen.getByRole("tab", { name: "README.md" }).querySelector<HTMLElement>(".workbench-tab-pick")!);
  const edit = screen.queryByRole("button", { name: "编辑" });
  if (edit) await userEvent.click(edit);
  const editor = await waitFor(() => {
    const el = document.querySelector<HTMLElement>(".cm-content");
    if (!el) throw new Error("editor not mounted");
    return EditorView.findFromDOM(el)!;
  });
  act(() => editor.dispatch({ changes: { from: editor.state.doc.length, insert: "edit again" } }));
  await userEvent.click(within(second).getByRole("button", { name: "不保存" }));
  expect(await screen.findByRole("alertdialog", { name: "README.md 还没保存" })).toBeTruthy();
  expect(screen.getByRole("tab", { name: "README.md" })).toBeTruthy();
});

it("keeps the unsaved-file prompt focused when a tab-menu action opens it", async () => {
  await editFiles(["README.md"]);
  offer("Beta");
  await userEvent.click(screen.getByRole("menuitem", { name: "关闭其他标签" }));
  const dialog = await screen.findByRole("alertdialog", { name: "README.md 还没保存" });
  expect(document.activeElement).toBe(within(dialog).getByRole("button", { name: "保存" }));
  await userEvent.keyboard("{Escape}");
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(screen.getByRole("tab", { name: "README.md" })).toBeTruthy();
});
