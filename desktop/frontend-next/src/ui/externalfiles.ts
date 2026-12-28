export const EXTERNAL_FILE = ".external-file";

const TEXT_DOCUMENT = /\.(md|markdown|mdx|txt|log)$/i;

/** Whether path names a document Studio previews read-only from outside the workspace.
 *  Callers strip query/fragment from the raw href before decoding: a '#' or '?'
 *  that was percent-encoded in the href is part of the filename. */
export function isExternalDocument(path: string): boolean {
  return TEXT_DOCUMENT.test(path);
}

/** The workbench key for one outside document. Path segments stay raw here; link
 *  rendering percent-encodes each segment and externalKeyFromHref decodes it. */
export function externalFilePath(raw: string): string {
  const normalized = raw.trim().replace(/\\/g, "/");
  return `${EXTERNAL_FILE}/${normalized}`;
}

export function parseExternalFile(key: string): { path: string } | null {
  const prefix = `${EXTERNAL_FILE}/`;
  if (!key.startsWith(prefix)) return null;
  const path = key.slice(prefix.length);
  return path ? { path } : null;
}

/** The outside-file key an href spells (already percent-encoded by a link renderer), or null. */
export function externalKeyFromHref(href: string): string | null {
  let decoded = href.trim();
  try { decoded = decodeURIComponent(decoded); } catch { return null; }
  return parseExternalFile(decoded) ? decoded : null;
}

/** The external key an href names, or null when it is not a ~/ or drive-absolute text document. */
export function externalFileLink(href: string): string | null {
  let raw = href.trim();
  if (!raw) return null;
  if (/^file:/i.test(raw)) {
    try {
      const url = new URL(raw);
      if (url.hostname && url.hostname !== "localhost") return null;
      raw = url.pathname;
      if (/^\/[a-z]:\//i.test(raw)) raw = raw.slice(1);
    } catch { return null; }
  } else if (/^[a-z][a-z0-9+.-]*:/i.test(raw) && !/^[a-z]:[\\/]/i.test(raw)) {
    return null;
  }
  raw = raw.replace(/[?#].*$/, "");
  try { raw = decodeURIComponent(raw); } catch { return null; }
  if (raw.startsWith("//")) return null;
  const tilde = raw === "~" || raw.startsWith("~/") || raw.startsWith("~\\");
  const drive = /^[a-z]:[\\/]/i.test(raw);
  if (!tilde && !drive) return null;
  if (!isExternalDocument(raw)) return null;
  return externalFilePath(raw);
}

/** Resolve one relative link beside an external document, staying in the same file system. */
export function externalRelativePath(docPath: string, href: string): string | null {
  let raw = href.trim();
  if (!raw || /^[a-z][a-z0-9+.-]*:/i.test(raw) || raw.startsWith("//")) return null;
  raw = raw.replace(/[?#].*$/, "");
  try { raw = decodeURIComponent(raw); } catch { return null; }
  if (!raw || raw.startsWith("/")) return null;
  const normalized = docPath.replace(/\\/g, "/");
  const parts = normalized.split("/");
  parts.pop();
  const floor = parts.length > 0 && (/^[a-z]:$/i.test(parts[0]) || parts[0] === "~") ? 1 : 0;
  for (const part of raw.replace(/\\/g, "/").split("/")) {
    if (!part || part === ".") continue;
    if (part === "..") {
      if (parts.length <= floor) return null;
      parts.pop();
    } else {
      parts.push(part);
    }
  }
  if (!parts.length) return null;
  const joined = parts.join("/");
  return isExternalDocument(joined) ? externalFilePath(joined) : null;
}
