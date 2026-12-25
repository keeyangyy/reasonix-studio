import { describe, expect, it } from "vitest";

const CSS = Object.values(
  import.meta.glob("./memory.css", { query: "?raw", import: "default", eager: true }) as Record<string, string>,
)[0];

function declarations(selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const m = CSS.match(new RegExp(String.raw`(?:^|\n)\s*${escaped}\s*\{([^}]*)\}`));
  return m?.[1] ?? "";
}

describe("a memory row stays inside its container", () => {
  const name = declarations(".memrow .nm");

  it("lets the title shrink and wrap instead of pushing the row wider", () => {
    expect(name, "no .memrow .nm rule found").not.toBe("");
    expect(name).not.toMatch(/flex:\s*none/);
    expect(name).toMatch(/overflow-wrap:\s*anywhere/);
    expect(name).toMatch(/max-width:/);
  });

  it("keeps the trailing controls whole", () => {
    expect(declarations(".memrow .act, .memrow .memchip")).toMatch(/white-space:\s*nowrap/);
  });
});

describe("the new memory view keeps a column for the detail", () => {
  it("only uses two columns while no detail is open", () => {
    const twoCols = declarations('.mem[data-view="new"] .memgrid:not(:has(> .memdetail))');
    expect(twoCols, "no guarded two-column rule found").toMatch(/grid-template-columns:\s*190px minmax\(0, 1fr\)/);
    expect(declarations('.mem[data-view="new"] .memgrid'), "the new view must not force two columns when a detail is open").toBe("");
  });

  it("keeps the narrow breakpoints guarded the same way", () => {
    for (const width of ["900px", "620px"]) {
      expect(CSS).toMatch(new RegExp(String.raw`@container \(max-width: ${width}\) \{\s*\.memgrid, \.mem\[data-view="new"\] \.memgrid:not\(:has\(> \.memdetail\)\)`));
    }
  });
});
