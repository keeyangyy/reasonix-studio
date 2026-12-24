// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import "./testkit";

const opened = vi.hoisted(() => [] as string[]);
vi.mock("../port/host", () => ({
  host: () => ({
    openExternal: (url: string) => {
      opened.push(url);
      return Promise.resolve();
    },
  }),
}));

import MermaidDiagram, {
  __setMermaidPanZoomFactoryForTest,
  __setMermaidRenderAdapterForTest,
  isOpenableMermaidHref,
  isSafeMermaidHref,
  safelyRunPanZoom,
  safelySyncPanZoom,
  sanitizeMermaidSvg,
} from "./MermaidDiagram";
import { createMermaidPanZoom } from "./mermaidPanZoom";
import { Markdown } from "./Markdown";
import { t } from "../i18n";

const RECT = { x: 0, y: 0, width: 640, height: 360, top: 0, right: 640, bottom: 360, left: 0, toJSON: () => ({}) } as DOMRect;

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  __setMermaidRenderAdapterForTest(null);
  __setMermaidPanZoomFactoryForTest(undefined);
  opened.length = 0;
});

describe("mermaid svg sanitizer", () => {
  it("removes scripts, event handlers and unsafe links while keeping safe ones", () => {
    const dirty = `
      <svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" onload="steal()">
        <script>alert(1)</script>
        <a id="safe" href="https://example.com/diagram"><text>safe</text></a>
        <a id="unsafe" href="javascript:alert(1)"><text>bad</text></a>
        <a id="unsafe-xlink" xlink:href="data:text/html,boom"><text>bad</text></a>
        <a id="fragment" href="#node-1"><text>node</text></a>
        <image id="remote-image" href="https://images.example.com/diagram.png" />
        <use id="external-use" href="https://images.example.com/icons.svg#node" />
        <use id="local-use" href="#arrow" />
        <g onclick="steal()"><text>node</text></g>
      </svg>`;
    const doc = new DOMParser().parseFromString(sanitizeMermaidSvg(dirty), "image/svg+xml");

    expect(doc.documentElement.hasAttribute("onload")).toBe(false);
    expect(doc.querySelector("script")).toBeNull();
    expect(doc.querySelector("#safe")?.getAttribute("href")).toBe("https://example.com/diagram");
    expect(doc.querySelector("#unsafe")?.hasAttribute("href")).toBe(false);
    expect(doc.querySelector("#unsafe-xlink")?.hasAttribute("xlink:href")).toBe(false);
    expect(doc.querySelector("#fragment")?.getAttribute("href")).toBe("#node-1");
    expect(doc.querySelector("#remote-image")?.getAttribute("href")).toBe("https://images.example.com/diagram.png");
    expect(doc.querySelector("#external-use")?.hasAttribute("href")).toBe(false);
    expect(doc.querySelector("#local-use")?.getAttribute("href")).toBe("#arrow");
    expect(doc.querySelector("g")?.hasAttribute("onclick")).toBe(false);
  });

  it("classifies safe and openable links", () => {
    expect(isSafeMermaidHref("https://example.com/a")).toBe(true);
    expect(isSafeMermaidHref("mailto:hello@example.com")).toBe(true);
    expect(isSafeMermaidHref("#node")).toBe(true);
    expect(isSafeMermaidHref("javascript:alert(1)")).toBe(false);
    expect(isSafeMermaidHref("file:///tmp/private")).toBe(false);
    expect(isOpenableMermaidHref("#internal")).toBe(false);
    expect(isOpenableMermaidHref("https://example.com/a")).toBe(true);
  });
});

describe("mermaid pan zoom", () => {
  const svgWithBox = () => {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 160 80");
    const defs = document.createElementNS("http://www.w3.org/2000/svg", "defs");
    const marker = document.createElementNS("http://www.w3.org/2000/svg", "marker");
    marker.setAttribute("id", "arrow");
    defs.appendChild(marker);
    svg.appendChild(defs);
    const content = document.createElementNS("http://www.w3.org/2000/svg", "g");
    content.setAttribute("id", "drawing");
    svg.appendChild(content);
    // 640x360 layout box: the meet mapping fits at scale 4, origin (0, 20).
    Object.defineProperty(svg, "getBoundingClientRect", { configurable: true, value: () => RECT });
    document.body.appendChild(svg);
    return svg;
  };

  it("wraps the drawing in one viewport group and leaves definitions alone", () => {
    const svg = svgWithBox();
    createMermaidPanZoom(svg);
    const viewport = svg.querySelector("g[data-mermaid-pan-zoom-viewport]");
    expect(svg.querySelector("g[data-mermaid-pan-zoom-viewport] g#drawing")).toBeTruthy();
    expect(viewport?.querySelector("defs")).toBeNull();
    expect(svg.parentElement).toBe(document.body);
    expect(svg.querySelector("defs marker#arrow")).toBeTruthy();
  });

  it("zooms around the cursor within 0.3x–8x and resets to the fitted transform", () => {
    const svg = svgWithBox();
    const panZoom = createMermaidPanZoom(svg, { minZoom: 0.3, maxZoom: 8, zoomScaleSensitivity: 0.3 });
    const transform = () => svg.querySelector("g[data-mermaid-pan-zoom-viewport]")?.getAttribute("transform");
    panZoom.fit();
    expect(transform()).toBe("translate(0 0) scale(1)");

    svg.dispatchEvent(new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: -120, bubbles: true, cancelable: true }));
    expect(transform()).toBe("translate(-24 -12) scale(1.3)");

    for (let i = 0; i < 40; i += 1) {
      svg.dispatchEvent(new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: 120, bubbles: true, cancelable: true }));
    }
    expect(transform()?.endsWith("scale(0.3)")).toBe(true);

    panZoom.reset();
    expect(transform()).toBe("translate(0 0) scale(1)");
    for (let i = 0; i < 60; i += 1) {
      svg.dispatchEvent(new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: -120, bubbles: true, cancelable: true }));
    }
    expect(transform()?.endsWith("scale(8)")).toBe(true);
  });

  it("pans by drag in screen pixels and detaches listeners on destroy", () => {
    const svg = svgWithBox();
    const panZoom = createMermaidPanZoom(svg);
    const transform = () => svg.querySelector("g[data-mermaid-pan-zoom-viewport]")?.getAttribute("transform");

    svg.dispatchEvent(new MouseEvent("pointerdown", { button: 0, clientX: 100, clientY: 100, bubbles: true }));
    svg.dispatchEvent(new MouseEvent("pointermove", { clientX: 130, clientY: 110, bubbles: true }));
    expect(transform()).toBe("translate(7.5 2.5) scale(1)");
    svg.dispatchEvent(new MouseEvent("pointerup", { clientX: 130, clientY: 110, bubbles: true }));

    panZoom.destroy();
    svg.dispatchEvent(new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: -120, bubbles: true, cancelable: true }));
    expect(transform()).toBe("translate(7.5 2.5) scale(1)");
  });

  it("leaves the wheel alone when the zoom is already at its limit", () => {
    const svg = svgWithBox();
    createMermaidPanZoom(svg, { maxZoom: 8 });
    for (let i = 0; i < 60; i += 1) {
      svg.dispatchEvent(new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: -120, bubbles: true, cancelable: true }));
    }
    const noop = new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: -120, bubbles: true, cancelable: true });
    svg.dispatchEvent(noop);
    expect(noop.defaultPrevented).toBe(false);
    const zoomOut = new WheelEvent("wheel", { clientX: 320, clientY: 180, deltaY: 120, bubbles: true, cancelable: true });
    svg.dispatchEvent(zoomOut);
    expect(zoomOut.defaultPrevented).toBe(true);
  });

  it("leaves presses on a diagram link to the link click", () => {
    const svg = svgWithBox();
    const link = document.createElementNS("http://www.w3.org/2000/svg", "a");
    link.setAttribute("href", "https://example.com/");
    svg.querySelector("#drawing")?.appendChild(link);
    const panZoom = createMermaidPanZoom(svg);
    panZoom.fit();
    const transform = () => svg.querySelector("g[data-mermaid-pan-zoom-viewport]")?.getAttribute("transform");
    link.dispatchEvent(new MouseEvent("pointerdown", { button: 0, clientX: 100, clientY: 100, bubbles: true }));
    svg.dispatchEvent(new MouseEvent("pointermove", { clientX: 130, clientY: 110, bubbles: true }));
    expect(transform()).toBe("translate(0 0) scale(1)");
  });

  it("contains pan/zoom failures on zero-sized or broken layouts", () => {
    const container = document.createElement("div");
    const throwing = {
      destroy: () => {},
      resize: () => { throw new DOMException("matrix is not invertible", "InvalidStateError"); },
      fit: () => { throw new DOMException("matrix is not invertible", "InvalidStateError"); },
      center: () => {},
      zoomIn: () => { throw new DOMException("matrix is not invertible", "InvalidStateError"); },
      zoomOut: () => {},
      reset: () => {},
      isFitted: () => true,
    };
    expect(safelySyncPanZoom(throwing, container)).toBe(false);
    expect(safelyRunPanZoom(throwing, () => throwing.zoomIn())).toBe(false);
    Object.defineProperty(container, "getBoundingClientRect", { value: () => ({ ...RECT, width: 0, height: 0 }) });
    expect(safelySyncPanZoom(throwing, container)).toBe(false);
  });
});

describe("the mermaid diagram", () => {
  const setup = () => {
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue(RECT);
    const renders: Array<{ definition: string; theme: string }> = [];
    const panZoomCalls: string[] = [];
    __setMermaidRenderAdapterForTest(async (_svgId, definition, theme, signal) => {
      if (signal.aborted) throw new DOMException("Aborted", "AbortError");
      renders.push({ definition, theme });
      return `
        <svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 80" onload="steal()">
          <script>alert(1)</script>
          <a id="safe-link" href="https://example.com/diagram"><text>Open</text></a>
          <a id="unsafe-link" href="vbscript:msgbox(1)"><text>Blocked</text></a>
          <g class="node"><text>Rendered Mermaid</text></g>
        </svg>`;
    });
    __setMermaidPanZoomFactoryForTest(() => ({
      destroy: () => { panZoomCalls.push("destroy"); },
      resize: () => { panZoomCalls.push("resize"); },
      fit: () => { panZoomCalls.push("fit"); },
      center: () => { panZoomCalls.push("center"); },
      zoomIn: () => { panZoomCalls.push("zoomIn"); },
      zoomOut: () => { panZoomCalls.push("zoomOut"); },
      reset: () => { panZoomCalls.push("reset"); },
      isFitted: () => true,
    }));
    return { renders, panZoomCalls };
  };

  it("renders the sanitized svg, wires the toolbar and opens safe links through the shell", async () => {
    const { renders, panZoomCalls } = setup();
    render(<MermaidDiagram definition={"graph TD\nA-->B"} />);

    await waitFor(() => expect(document.querySelector(".mermaid-diagram__preview svg")).toBeTruthy());
    expect(document.querySelector(".mermaid-diagram__toolbar")).toBeTruthy();
    expect(renders).toHaveLength(1);
    expect(renders[0]?.definition).toBe("graph TD\nA-->B");
    expect(document.querySelector("#safe-link")).toBeTruthy();
    expect(document.querySelector("#unsafe-link")?.hasAttribute("href")).toBe(false);
    expect(document.querySelector(".mermaid-diagram__preview svg")?.hasAttribute("onload")).toBe(false);
    expect(document.querySelector(".mermaid-diagram__preview script")).toBeNull();

    await waitFor(() => expect(panZoomCalls).toEqual(expect.arrayContaining(["fit", "center"])));

    fireEvent.click(screen.getByRole("button", { name: t("mermaid.zoom_in") }));
    fireEvent.click(screen.getByRole("button", { name: t("mermaid.zoom_out") }));
    fireEvent.click(screen.getByRole("button", { name: t("mermaid.reset_zoom") }));
    expect(panZoomCalls).toEqual(expect.arrayContaining(["zoomIn", "zoomOut", "reset"]));

    document.querySelector("#safe-link text")?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
    expect(opened).toEqual(["https://example.com/diagram"]);
    document.querySelector("#unsafe-link text")?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
    expect(opened).toHaveLength(1);
  });

  it("shows the diagram source and portals fullscreen into the page until Escape", async () => {
    setup();
    render(<MermaidDiagram definition={"graph TD\nA-->B"} />);
    await waitFor(() => expect(document.querySelector(".mermaid-diagram__preview svg")).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: t("mermaid.show_source") }));
    expect(document.querySelector(".mermaid-diagram__code")?.textContent).toContain("graph TD");

    fireEvent.click(screen.getByRole("button", { name: t("mermaid.preview_diagram") }));
    await waitFor(() => expect(document.querySelector(".mermaid-diagram__preview svg")).toBeTruthy());

    fireEvent.click(screen.getByRole("button", { name: t("mermaid.open_fullscreen") }));
    await waitFor(() => {
      const full = document.querySelector(".mermaid-diagram--fullscreen");
      expect(full).toBeTruthy();
      expect(full?.parentElement).toBe(document.body);
    });
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name: t("mermaid.exit_fullscreen") })));

    fireEvent.keyDown(document, { key: "Escape" });
    await waitFor(() => expect(document.querySelector(".mermaid-diagram--fullscreen")).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(screen.getByRole("button", { name: t("mermaid.open_fullscreen") })));
  });

  it("reports a syntax failure and an empty definition instead of drawing", async () => {
    __setMermaidRenderAdapterForTest(async () => { throw new Error("bad diagram"); });
    render(<MermaidDiagram definition={"graph TD\nA-->B"} />);
    await waitFor(() => expect(document.querySelector(".mermaid-diagram__error")).toBeTruthy());
    expect(document.querySelector(".mermaid-diagram__error-detail-text")?.textContent).toContain("bad diagram");
    cleanup();

    render(<MermaidDiagram definition={""} />);
    await waitFor(() => expect(document.querySelector(".mermaid-diagram__error")).toBeTruthy());
    expect(document.body.textContent).toContain(t("mermaid.empty_definition"));
  });
});

describe("mermaid fences in markdown", () => {
  it("turns a settled mermaid fence into the diagram renderer", async () => {
    const definitions: string[] = [];
    __setMermaidRenderAdapterForTest(async (_svgId, definition) => {
      definitions.push(definition);
      return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 80"><g><text>diagram</text></g></svg>`;
    });
    const { container } = render(<Markdown text={"```mermaid\ngraph TD\nA-->B\n```"} />);
    await waitFor(() => expect(container.querySelector(".mermaid-diagram")).toBeTruthy());
    expect(definitions).toEqual(["graph TD\nA-->B"]);
  });

  it("keeps a mermaid fence as code while its block is still streaming", () => {
    __setMermaidRenderAdapterForTest(async () => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 80" />`);
    const { container } = render(<Markdown text={"```mermaid\ngraph TD\nA-->B\n```"} streaming />);
    expect(container.querySelector(".mermaid-diagram")).toBeNull();
    expect(container.querySelector(".code-wrap")).toBeTruthy();
  });

  it("keeps mermaid fences as code when images are disabled for the text", () => {
    __setMermaidRenderAdapterForTest(async () => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 160 80" />`);
    const { container } = render(<Markdown text={"```mermaid\ngraph TD\nA-->B\n```"} images={false} />);
    expect(container.querySelector(".mermaid-diagram")).toBeNull();
    expect(container.querySelector(".code-wrap")).toBeTruthy();
  });
});
