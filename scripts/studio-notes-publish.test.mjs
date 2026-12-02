import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const dir = path.dirname(fileURLToPath(import.meta.url));
const indexScript = path.join(dir, "update-versions-index.sh");

function index(existing, ...args) {
  const run = spawnSync("bash", [indexScript, existing, ...args], { encoding: "utf8" });
  return { status: run.status, stderr: run.stderr, json: run.status === 0 ? JSON.parse(run.stdout) : null };
}

const NOTES = "https://github.com/keeyangyy/reasonix-studio/releases/download/studio-v2.32.0/notes.md";

test("an entry carries notes only when a notes address is given", () => {
  const withNotes = index("-", "v2.32.0", "studio-v2.32.0", "studio", "2026-10-09T00:00:00Z", "20", NOTES);
  assert.equal(withNotes.json.versions[0].notes, NOTES);
  const without = index("-", "v2.32.0", "studio-v2.32.0", "studio", "2026-10-09T00:00:00Z");
  assert.equal("notes" in without.json.versions[0], false);
});

test("a notes address outside the notes prefix is refused", () => {
  for (const bad of ["https://example.com/2.32.0.md", "https://dl.reasonix.io/studio/notes/2.32.0.md"]) {
    const run = index("-", "v2.32.0", "studio-v2.32.0", "studio", "2026-10-09T00:00:00Z", "20", bad);
    assert.notEqual(run.status, 0);
  }
});

test("a rerun never rewrites an existing entry, notes included", () => {
  const first = index("-", "v2.32.0", "studio-v2.32.0", "studio", "2026-10-09T00:00:00Z");
  const dirPath = mkdtempSync(path.join(tmpdir(), "idx-"));
  const file = path.join(dirPath, "c.json");
  writeFileSync(file, JSON.stringify(first.json));
  const again = index(file, "v2.32.0", "studio-v2.32.0", "studio", "2026-10-10T00:00:00Z", "20", NOTES);
  assert.equal(again.json.versions.length, 1);
  assert.equal("notes" in again.json.versions[0], false);
});

test("the entry's manifest points at the version's GitHub release", () => {
  const run = index("-", "v2.32.0", "studio-v2.32.0", "studio", "2026-10-09T00:00:00Z");
  assert.equal(
    run.json.versions[0].manifest,
    "https://github.com/keeyangyy/reasonix-studio/releases/download/studio-v2.32.0/latest.json",
  );
});