import { describe, expect, it } from "vitest";
import {
  externalFileLink,
  externalFilePath,
  externalKeyFromHref,
  externalRelativePath,
  parseExternalFile,
} from "./externalfiles";

describe("external documents", () => {
  it("maps ~ and drive-absolute text documents to the external key", () => {
    expect(externalFileLink("~/.agent/rules/a.md")).toBe(".external-file/~/.agent/rules/a.md");
    expect(externalFileLink("~\\notes\\b.txt")).toBe(".external-file/~/notes/b.txt");
    expect(externalFileLink("D:\\docs\\guide.md")).toBe(".external-file/D:/docs/guide.md");
    expect(externalFileLink("file:///C:/notes/c.md")).toBe(".external-file/C:/notes/c.md");
  });

  it("keeps an encoded # or ? inside a document filename", () => {
    expect(externalFileLink("~/notes/c%231.md")).toBe(".external-file/~/notes/c#1.md");
    expect(externalFileLink("~/notes/a.md#part")).toBe(".external-file/~/notes/a.md");
    expect(externalRelativePath("D:/docs/guide.md", "a%3Fb.md")).toBe(".external-file/D:/docs/a?b.md");
  });

  it("leaves workspace-relative paths, images and non-text documents alone", () => {
    expect(externalFileLink("docs/a.md")).toBeNull();
    expect(externalFileLink("/docs/a.md")).toBeNull();
    expect(externalFileLink("~/pics/a.png")).toBeNull();
    expect(externalFileLink("D:/data.json")).toBeNull();
    expect(externalFileLink("https://example.com/a.md")).toBeNull();
  });

  it("round-trips a key through link-segment percent-encoding", () => {
    const key = externalFilePath("D:/我的文档/guide note.md");
    const encoded = key.split("/").map(encodeURIComponent).join("/");
    expect(externalKeyFromHref(encoded)).toBe(key);
    expect(parseExternalFile(key)).toEqual({ path: "D:/我的文档/guide note.md" });
  });

  it("resolves relative links beside an external document", () => {
    expect(externalRelativePath("D:/docs/guide.md", "other.md")).toBe(".external-file/D:/docs/other.md");
    expect(externalRelativePath("D:/docs/guide.md", "../up.md")).toBe(".external-file/D:/up.md");
    expect(externalRelativePath("D:/docs/guide.md", "../../above.md")).toBeNull();
    expect(externalRelativePath("~/notes/a.md", "b.md")).toBe(".external-file/~/notes/b.md");
    expect(externalRelativePath("~/a.md", "../escape.md")).toBeNull();
    expect(externalRelativePath("D:/docs/guide.md", "image.png")).toBeNull();
  });
});
