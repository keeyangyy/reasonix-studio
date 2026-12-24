import { memo, type RefObject, useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { t } from "../i18n";
import { reason } from "../i18n/kernel";
import { host } from "../port/host";
import { CopyButton } from "./CopyButton";
import { StudioIcon } from "./StudioIcon";
import { createMermaidPanZoom, type MermaidPanZoomInstance, type MermaidPanZoomOptions } from "./mermaidPanZoom";
import { listenAction } from "./listen";
import { useModalFocus } from "./useModalFocus";
import "./mermaid.css";

interface MermaidDiagramProps {
  definition: string;
}

type DiagramState =
  | { status: "loading" }
  | { status: "rendered"; svg: string }
  | { status: "error"; message: string };

type DiagramTab = "preview" | "code";
type MermaidThemeName = "dark" | "light";
type MermaidModule = typeof import("mermaid");
type MermaidApi = MermaidModule["default"];
type MermaidRenderAdapter = (
  svgId: string,
  definition: string,
  theme: MermaidThemeName,
  signal: AbortSignal,
) => Promise<string>;

type PanZoomInstance = MermaidPanZoomInstance;

type PanZoomFactory = (svg: SVGSVGElement, options?: MermaidPanZoomOptions) => PanZoomInstance;

const MAX_TEXT_SIZE = 100000;
const MIN_ZOOM = 0.3;
const MAX_ZOOM = 8;
const SAFE_LINK_PROTOCOLS = new Set(["http:", "https:", "mailto:"]);
const XLINK_NS = "http://www.w3.org/1999/xlink";
const FONT_FAMILY = "ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', sans-serif";

let mermaidApi: MermaidApi | null = null;
let initPromise: Promise<MermaidApi> | null = null;
let renderQueue: Promise<void> = Promise.resolve();
let renderAdapterForTest: MermaidRenderAdapter | null = null;
let panZoomFactoryForTest: PanZoomFactory | null | undefined;

export function __setMermaidRenderAdapterForTest(adapter: MermaidRenderAdapter | null): void {
  renderAdapterForTest = adapter;
  renderQueue = Promise.resolve();
}

export function __setMermaidPanZoomFactoryForTest(factory: PanZoomFactory | null | undefined): void {
  panZoomFactoryForTest = factory;
}

// The diagram's own palette follows the Studio theme tokens (page/surface/raised/border).
function mermaidThemeVariables(theme: MermaidThemeName): Record<string, string | number | boolean> {
  if (theme === "dark") {
    return {
      darkMode: true,
      background: "#181918",
      fontSize: "13px",
      fontFamily: FONT_FAMILY,
      primaryColor: "#1d1e1c",
      primaryTextColor: "#e7e8e3",
      primaryBorderColor: "#30322e",
      mainBkg: "#1d1e1c",
      nodeBkg: "#1d1e1c",
      nodeBorder: "#30322e",
      nodeTextColor: "#e7e8e3",
      stateBkg: "#1d1e1c",
      stateBorder: "#30322e",
      stateLabelColor: "#e7e8e3",
      labelColor: "#b4b7b0",
      lineColor: "#8e9289",
      textColor: "#b4b7b0",
      defaultLinkColor: "#8e9289",
      edgeLabelBackground: "#181918",
      clusterBkg: "#151615",
      clusterBorder: "#30322e",
      actorBkg: "#1d1e1c",
      actorBorder: "#30322e",
      actorTextColor: "#e7e8e3",
      actorLineColor: "#30322e",
      signalColor: "#b4b7b0",
      signalTextColor: "#e7e8e3",
      labelBoxBkgColor: "#1d1e1c",
      labelBoxBorderColor: "#30322e",
      labelTextColor: "#e7e8e3",
      loopTextColor: "#e7e8e3",
      noteBkgColor: "#151615",
      noteBorderColor: "#30322e",
      noteTextColor: "#b4b7b0",
      classText: "#e7e8e3",
      classBorder: "#30322e",
      classBkg: "#1d1e1c",
      secondaryColor: "#151615",
      tertiaryColor: "#1d1e1c",
    };
  }
  return {
    darkMode: false,
    background: "#fafaf8",
    fontSize: "13px",
    fontFamily: FONT_FAMILY,
    primaryColor: "#ffffff",
    primaryTextColor: "#292b29",
    primaryBorderColor: "#d6d7d1",
    mainBkg: "#ffffff",
    nodeBkg: "#ffffff",
    nodeBorder: "#d6d7d1",
    nodeTextColor: "#292b29",
    stateBkg: "#ffffff",
    stateBorder: "#d6d7d1",
    stateLabelColor: "#292b29",
    labelColor: "#5e625c",
    lineColor: "#666a63",
    textColor: "#5e625c",
    defaultLinkColor: "#666a63",
    edgeLabelBackground: "#fafaf8",
    clusterBkg: "#f0f0ed",
    clusterBorder: "#e2e3de",
    actorBkg: "#ffffff",
    actorBorder: "#d6d7d1",
    actorTextColor: "#292b29",
    actorLineColor: "#d6d7d1",
    signalColor: "#5e625c",
    signalTextColor: "#292b29",
    labelBoxBkgColor: "#ffffff",
    labelBoxBorderColor: "#d6d7d1",
    labelTextColor: "#292b29",
    loopTextColor: "#292b29",
    noteBkgColor: "#f0f0ed",
    noteBorderColor: "#e2e3de",
    noteTextColor: "#5e625c",
    classText: "#292b29",
    classBorder: "#d6d7d1",
    classBkg: "#ffffff",
    secondaryColor: "#f0f0ed",
    tertiaryColor: "#fafaf8",
  };
}

function mermaidConfigForTheme(theme: MermaidThemeName) {
  return {
    startOnLoad: false,
    theme: "base" as const,
    securityLevel: "antiscript" as const,
    suppressErrorRendering: true,
    maxTextSize: MAX_TEXT_SIZE,
    fontFamily: FONT_FAMILY,
    flowchart: { htmlLabels: false },
    themeVariables: mermaidThemeVariables(theme),
  };
}

async function ensureMermaid(theme: MermaidThemeName): Promise<MermaidApi> {
  if (mermaidApi) {
    mermaidApi.initialize(mermaidConfigForTheme(theme));
    return mermaidApi;
  }
  if (!initPromise) {
    initPromise = import("mermaid").then((mod) => {
      mermaidApi = mod.default;
      mermaidApi.initialize(mermaidConfigForTheme(theme));
      return mermaidApi;
    }).catch((err) => {
      initPromise = null;
      mermaidApi = null;
      throw err;
    });
  }
  const api = await initPromise;
  api.initialize(mermaidConfigForTheme(theme));
  return api;
}

function queuedRender(
  svgId: string,
  definition: string,
  theme: MermaidThemeName,
  signal: AbortSignal,
): Promise<string> {
  const promise = renderQueue.then(async () => {
    if (signal.aborted) throw new DOMException("Aborted", "AbortError");
    const api = await ensureMermaid(theme);
    if (signal.aborted) throw new DOMException("Aborted", "AbortError");
    const { svg } = await api.render(svgId, definition);
    if (signal.aborted) throw new DOMException("Aborted", "AbortError");
    return svg;
  });
  renderQueue = promise.then(() => {}, () => {});
  return promise;
}

async function renderMermaid(
  svgId: string,
  definition: string,
  theme: MermaidThemeName,
  signal: AbortSignal,
): Promise<string> {
  if (renderAdapterForTest) return renderAdapterForTest(svgId, definition, theme, signal);
  return queuedRender(svgId, definition, theme, signal);
}

async function ensurePanZoomFactory(): Promise<PanZoomFactory | null> {
  if (panZoomFactoryForTest !== undefined) return panZoomFactoryForTest;
  return createMermaidPanZoom;
}

export function isSafeMermaidHref(href: string | null | undefined): boolean {
  const value = href?.trim();
  if (!value) return false;
  if (value.startsWith("#")) return true;
  try {
    return SAFE_LINK_PROTOCOLS.has(new URL(value).protocol);
  } catch {
    return false;
  }
}

export function isOpenableMermaidHref(href: string | null | undefined): boolean {
  const value = href?.trim();
  return Boolean(value && !value.startsWith("#") && isSafeMermaidHref(value));
}

export function getMermaidAnchorHref(anchor: Element): string | null {
  return anchor.getAttribute("href")
    ?? anchor.getAttribute("xlink:href")
    ?? anchor.getAttributeNS(XLINK_NS, "href");
}

export function sanitizeMermaidSvg(svg: string): string {
  if (typeof DOMParser === "undefined" || typeof XMLSerializer === "undefined") return svg;
  const doc = new DOMParser().parseFromString(svg, "image/svg+xml");
  const svgEl = doc.documentElement;
  if (svgEl.localName.toLowerCase() !== "svg") return svg;

  const elements = [svgEl, ...Array.from(svgEl.querySelectorAll("*"))];
  const toRemove: Element[] = [];

  for (const element of elements) {
    const name = element.localName.toLowerCase();
    if (name === "script" || name === "iframe" || name === "object" || name === "embed") {
      toRemove.push(element);
      continue;
    }
    for (const attr of Array.from(element.attributes)) {
      const attrName = attr.name;
      const localName = attr.localName.toLowerCase();
      if (/^on/i.test(attrName)) {
        element.removeAttribute(attrName);
        continue;
      }
      if (localName === "href") {
        if (!isSafeMermaidHref(attr.value)) {
          element.removeAttribute(attrName);
          continue;
        }
        if (name === "use" && !attr.value.trim().startsWith("#")) {
          // External <use> references can load arbitrary SVG documents. Mermaid
          // only needs local fragment references, so keep those and drop the rest.
          element.removeAttribute(attrName);
        }
      }
    }
  }

  for (const element of toRemove) element.parentNode?.removeChild(element);
  return new XMLSerializer().serializeToString(svgEl);
}

export function resolveMermaidTheme(): MermaidThemeName {
  if (typeof document === "undefined") return "dark";
  const forced = document.documentElement.getAttribute("data-theme");
  if (forced === "light" || forced === "dark") return forced;
  return window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
}

function useMermaidTheme(): MermaidThemeName {
  const [theme, setTheme] = useState<MermaidThemeName>(resolveMermaidTheme);

  useEffect(() => {
    const html = document.documentElement;
    const updateTheme = () => setTheme(resolveMermaidTheme());
    const observer = new MutationObserver(updateTheme);
    observer.observe(html, { attributeFilter: ["data-theme", "data-theme-mode"] });

    const mq = window.matchMedia("(prefers-color-scheme: light)");
    mq.addEventListener("change", updateTheme);
    return () => {
      observer.disconnect();
      mq.removeEventListener("change", updateTheme);
    };
  }, []);

  return theme;
}

function destroyPanZoom(instance: PanZoomInstance | null): void {
  if (!instance) return;
  try {
    instance.destroy();
  } catch {
    /* pan/zoom listener cleanup is best-effort across browser and test DOMs. */
  }
}

function panZoomLayoutReady(container: HTMLElement): boolean {
  const rect = container.getBoundingClientRect();
  return Number.isFinite(rect.width) && Number.isFinite(rect.height) && rect.width > 0 && rect.height > 0;
}

export function safelyRunPanZoom(instance: PanZoomInstance | null, action: () => void): boolean {
  if (!instance) return false;
  try {
    action();
    return true;
  } catch {
    // Pan/zoom math reads live layout (getBoundingClientRect); a detached or
    // zero-sized surface must never reach the global crash surface (#8068).
    return false;
  }
}

export function safelySyncPanZoom(instance: PanZoomInstance | null, container: HTMLElement | null): boolean {
  if (!instance || !container || !panZoomLayoutReady(container)) return false;
  return safelyRunPanZoom(instance, () => {
    instance.resize();
    // A container resize keeps the view the reader chose; only the fitted
    // state (first measurable layout included) re-centers itself.
    if (instance.isFitted()) {
      instance.fit();
      instance.center();
    }
  });
}

const MermaidDiagram = memo(function MermaidDiagram({ definition }: MermaidDiagramProps) {
  const [state, setState] = useState<DiagramState>({ status: "loading" });
  const [tab, setTab] = useState<DiagramTab>("preview");
  const [fullscreen, setFullscreen] = useState(false);
  const [portalTarget, setPortalTarget] = useState<Element | null>(null);
  const theme = useMermaidTheme();
  const instanceId = useId().replace(/[^a-zA-Z0-9_-]/g, "-");
  const svgId = `mermaid-${instanceId}`;
  const previewRef = useRef<HTMLDivElement>(null);
  const panZoomRef = useRef<PanZoomInstance | null>(null);
  const mountedRef = useRef(true);
  const sheetRef = useRef<HTMLDivElement>(null);
  const fullscreenButton = useRef<HTMLButtonElement>(null);
  const wasFullscreen = useRef(false);
  const source = useMemo(() => definition.replace(/\n$/, ""), [definition]);
  useModalFocus(sheetRef, fullscreen);

  useEffect(() => {
    mountedRef.current = true;
    const controller = new AbortController();
    setState({ status: "loading" });

    (async () => {
      try {
        const trimmed = source.trim();
        if (!trimmed) {
          setState({ status: "error", message: t("mermaid.empty_definition") });
          return;
        }
        const rendered = await renderMermaid(svgId, trimmed, theme, controller.signal);
        if (controller.signal.aborted || !mountedRef.current) return;
        setState({ status: "rendered", svg: sanitizeMermaidSvg(rendered) });
      } catch (err) {
        if (err instanceof DOMException && err.name === "AbortError") return;
        if (controller.signal.aborted || !mountedRef.current) return;
        const message = reason(err);
        setState({ status: "error", message });
      }
    })();

    return () => {
      controller.abort();
      mountedRef.current = false;
    };
  }, [source, svgId, theme]);

  useLayoutEffect(() => {
    if (tab !== "preview" || state.status !== "rendered") return;
    const container = previewRef.current;
    if (!container) return;

    let cancelled = false;
    let raf = 0;
    let syncRaf = 0;
    let resizeObserver: ResizeObserver | null = null;
    let instance: PanZoomInstance | null = null;

    const queueSync = () => {
      if (syncRaf) window.cancelAnimationFrame(syncRaf);
      let attempts = 0;
      const sync = () => {
        syncRaf = 0;
        if (cancelled || panZoomRef.current !== instance) return;
        attempts += 1;
        if (!safelySyncPanZoom(instance, container) && attempts < 4) {
          syncRaf = window.requestAnimationFrame(sync);
        }
      };
      syncRaf = window.requestAnimationFrame(sync);
    };

    void ensurePanZoomFactory().then((factory) => {
      if (cancelled || !factory) return;
      raf = window.requestAnimationFrame(() => {
        const svg = container.querySelector("svg") as SVGSVGElement | null;
        if (cancelled || !svg) return;
        svg.removeAttribute("width");
        svg.removeAttribute("height");
        svg.style.width = "100%";
        svg.style.height = "100%";
        svg.style.maxWidth = "none";

        destroyPanZoom(panZoomRef.current);
        try {
          instance = factory(svg, {
            minZoom: MIN_ZOOM,
            maxZoom: MAX_ZOOM,
            zoomScaleSensitivity: 0.3,
          });
          panZoomRef.current = instance;
          queueSync();
          if (typeof ResizeObserver !== "undefined") {
            resizeObserver = new ResizeObserver(queueSync);
            resizeObserver.observe(container);
          }
        } catch {
          instance = null;
          panZoomRef.current = null;
        }
      });
    });

    return () => {
      cancelled = true;
      if (raf) window.cancelAnimationFrame(raf);
      if (syncRaf) window.cancelAnimationFrame(syncRaf);
      resizeObserver?.disconnect();
      if (panZoomRef.current === instance) panZoomRef.current = null;
      destroyPanZoom(instance);
    };
  }, [state, tab, fullscreen]);

  useEffect(() => {
    if (!fullscreen) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setFullscreen(false);
        setPortalTarget(null);
      }
    };
    return listenAction(document, "keydown", { action: "layer.dismiss", listener: onKeyDown as EventListener });
  }, [fullscreen]);

  useEffect(() => {
    if (!fullscreen) {
      if (wasFullscreen.current) fullscreenButton.current?.focus();
      wasFullscreen.current = false;
      return;
    }
    wasFullscreen.current = true;
    const raf = window.requestAnimationFrame(() => fullscreenButton.current?.focus());
    return () => window.cancelAnimationFrame(raf);
  }, [fullscreen]);

  useEffect(() => {
    if (!fullscreen || !panZoomRef.current) return;
    const raf = window.requestAnimationFrame(() => {
      safelySyncPanZoom(panZoomRef.current, previewRef.current);
    });
    return () => window.cancelAnimationFrame(raf);
  }, [fullscreen]);

  const toggleFullscreen = useCallback(() => {
    setFullscreen((current) => {
      const next = !current;
      setPortalTarget(next ? document.body : null);
      return next;
    });
  }, []);

  const zoomIn = useCallback(() => {
    const instance = panZoomRef.current;
    safelyRunPanZoom(instance, () => instance?.zoomIn());
  }, []);

  const zoomOut = useCallback(() => {
    const instance = panZoomRef.current;
    safelyRunPanZoom(instance, () => instance?.zoomOut());
  }, []);

  const resetZoom = useCallback(() => {
    const instance = panZoomRef.current;
    if (!instance) return;
    safelyRunPanZoom(instance, () => instance.reset());
    safelySyncPanZoom(instance, previewRef.current);
  }, []);

  const body = (
    <MermaidBody
      state={state}
      source={source}
      tab={tab}
      previewRef={previewRef}
    />
  );

  const content = (
    <div ref={sheetRef} className={[
      "mermaid-diagram",
      state.status === "error" ? "mermaid-diagram--error" : "",
      fullscreen ? "mermaid-diagram--fullscreen" : "",
    ].filter(Boolean).join(" ")}>
      <div className="mermaid-diagram__toolbar">
        <div className="mermaid-diagram__title" aria-hidden="true">Mermaid</div>
        <div className="mermaid-diagram__actions">
          <button
            type="button"
            className={`mermaid-diagram__icon-btn${tab === "preview" ? " mermaid-diagram__icon-btn--active" : ""}`}
            onClick={() => setTab("preview")}
            aria-label={t("mermaid.preview_diagram")}
            title={t("mermaid.preview_diagram")}
            data-action="mermaid.tab" data-value="preview"
          >
            <StudioIcon name="play" />
          </button>
          <button
            type="button"
            className={`mermaid-diagram__icon-btn${tab === "code" ? " mermaid-diagram__icon-btn--active" : ""}`}
            onClick={() => setTab("code")}
            aria-label={t("mermaid.show_source")}
            title={t("mermaid.show_source")}
            data-action="mermaid.tab" data-value="code"
          >
            <StudioIcon name="code" />
          </button>
          <button
            type="button"
            className="mermaid-diagram__icon-btn mermaid-diagram__zoom-action"
            onClick={zoomOut}
            aria-label={t("mermaid.zoom_out")}
            title={t("mermaid.zoom_out")}
            data-action="mermaid.zoom" data-value="out"
          >
            <StudioIcon name="zoomOut" />
          </button>
          <button
            type="button"
            className="mermaid-diagram__icon-btn mermaid-diagram__zoom-action"
            onClick={zoomIn}
            aria-label={t("mermaid.zoom_in")}
            title={t("mermaid.zoom_in")}
            data-action="mermaid.zoom" data-value="in"
          >
            <StudioIcon name="zoomIn" />
          </button>
          <button
            type="button"
            className="mermaid-diagram__icon-btn mermaid-diagram__zoom-action"
            onClick={resetZoom}
            aria-label={t("mermaid.reset_zoom")}
            title={t("mermaid.reset_zoom")}
            data-action="mermaid.zoom" data-value="reset"
          >
            <StudioIcon name="rewind" />
          </button>
          <CopyButton text={source} iconOnly className="mermaid-diagram__copy-btn" label={t("mermaid.copy_source")} />
          <button
            ref={fullscreenButton}
            type="button"
            className="mermaid-diagram__icon-btn"
            onClick={toggleFullscreen}
            aria-label={fullscreen ? t("mermaid.exit_fullscreen") : t("mermaid.open_fullscreen")}
            title={fullscreen ? t("mermaid.exit_fullscreen") : t("mermaid.open_fullscreen")}
            data-action="mermaid.fullscreen"
          >
            <StudioIcon name={fullscreen ? "collapseAll" : "expand"} />
          </button>
        </div>
      </div>
      {body}
    </div>
  );

  if (fullscreen && portalTarget) {
    return (
      <>
        <div className="mermaid-diagram mermaid-diagram--placeholder" aria-hidden="true" />
        {createPortal(content, portalTarget)}
      </>
    );
  }

  return content;
});

function MermaidBody({
  state,
  source,
  tab,
  previewRef,
}: {
  state: DiagramState;
  source: string;
  tab: DiagramTab;
  previewRef: RefObject<HTMLDivElement | null>;
}) {
  if (tab === "code") {
    return (
      <pre className="mermaid-diagram__code" data-lang="mermaid">
        <code>{source}</code>
      </pre>
    );
  }

  if (state.status === "loading") {
    return (
      <div className="mermaid-diagram__loading">
        <span className="mermaid-diagram__spinner" />
        <span>{t("mermaid.rendering")}</span>
      </div>
    );
  }

  if (state.status === "error") {
    return (
      <div className="mermaid-diagram__error">
        <div className="mermaid-diagram__error-bar">
          <StudioIcon name="warning" className="mermaid-diagram__error-icon" />
          <span>{t("mermaid.syntax_error")}</span>
        </div>
        <pre className="mermaid-diagram__error-source" data-lang="mermaid">
          <code>{source}</code>
        </pre>
        <details className="mermaid-diagram__error-details">
          <summary>{t("mermaid.error_details")}</summary>
          <pre className="mermaid-diagram__error-detail-text">{state.message}</pre>
        </details>
      </div>
    );
  }

  return <SvgPreview refEl={previewRef} svg={state.svg} />;
}

function SvgPreview({ refEl, svg }: { refEl: RefObject<HTMLDivElement | null>; svg: string }) {
  const followAnchor = useCallback((event: React.MouseEvent<HTMLDivElement>) => {
    const target = event.target;
    if (!(target instanceof Element)) return;
    const anchor = target.closest("a");
    const href = anchor ? getMermaidAnchorHref(anchor) : null;
    if (!href) return;
    event.preventDefault();
    if (!isOpenableMermaidHref(href)) return;
    try {
      void Promise.resolve(host().openExternal(href)).catch(() => {});
    } catch {
      /* the shell is not available in a detached window or a test DOM */
    }
  }, []);

  return (
    <div className="mermaid-diagram__preview-wrap">
      <div
        className="mermaid-diagram__preview"
        ref={refEl}
        dangerouslySetInnerHTML={{ __html: svg }}
        data-action-click="mermaid.open-link"
        data-action-auxclick="mermaid.open-link"
        onClick={followAnchor}
        onAuxClick={followAnchor}
      />
    </div>
  );
}

export default MermaidDiagram;
