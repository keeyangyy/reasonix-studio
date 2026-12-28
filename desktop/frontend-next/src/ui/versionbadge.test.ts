import { describe, expect, it } from "vitest";
import { isPrerelease, showsBetaTag } from "./versionbadge";

describe("the beta pill on a version row", () => {
  it("does not repeat a beta the version name already carries", () => {
    for (const v of ["2.63.0-beta", "2.63.0-beta.1", "2.63.0-beta.3", "2.63.0-Beta.1"]) {
      expect(showsBetaTag(v, "beta"), v).toBe(false);
      expect(isPrerelease(v, "beta"), v).toBe(true);
    }
  });

  it("marks a prerelease whose name has no word of its own", () => {
    expect(showsBetaTag("2.63.0-1", "beta")).toBe(true);
    expect(showsBetaTag("2.63.0-1")).toBe(true);
    expect(showsBetaTag("2.63.0", "beta")).toBe(true);
  });

  it("leaves rc, alpha and build metadata without a beta pill", () => {
    expect(showsBetaTag("2.63.0-rc.1", "beta")).toBe(false);
    expect(showsBetaTag("2.63.0-alpha.1", "beta")).toBe(false);
    expect(showsBetaTag("2.63.0+build-1")).toBe(false);
    expect(showsBetaTag("2.63.0+build-1", "studio")).toBe(false);
    expect(showsBetaTag("2.62.0", "studio")).toBe(false);
  });

  it("knows which rows are prereleases even when the pill stays hidden", () => {
    expect(isPrerelease("2.63.0-beta.3", "beta")).toBe(true);
    expect(isPrerelease("2.63.0-rc.1")).toBe(true);
    expect(isPrerelease("2.62.0", "studio")).toBe(false);
    expect(isPrerelease("2.62.0")).toBe(false);
  });
});
