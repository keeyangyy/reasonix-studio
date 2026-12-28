// How a version row marks a prerelease. A version's own name usually says what
// it is (2.63.0-beta.3); a second "beta" pill glued to that name reads as one
// word, so the pill is kept for a prerelease whose name carries no word of its
// own. The catalog's channel can still call such a row beta.

/** The prerelease part of a version: what follows the hyphen that starts it,
 *  with build metadata (+...) left out. */
function prereleaseOf(version: string): string {
  return version.trim().split("+")[0].split("-").slice(1).join("-");
}

/** Whether this version is a prerelease at all, pill or no pill. */
export function isPrerelease(version: string, channel?: string): boolean {
  return channel === "beta" || prereleaseOf(version) !== "";
}

/** Whether the row adds a "beta" pill after the version name. */
export function showsBetaTag(version: string, channel?: string): boolean {
  const name = version.trim();
  if (!name || /beta/i.test(name)) return false;
  const pre = prereleaseOf(name);
  // A named prerelease such as rc or alpha is not a beta, even when the
  // catalog tags the row beta.
  if (/^[a-z]/i.test(pre)) return false;
  return channel === "beta" || /^\d/.test(pre);
}
