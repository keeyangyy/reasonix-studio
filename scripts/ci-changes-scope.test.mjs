import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const scope = (...files) =>
  spawnSync("bash", ["scripts/ci-changes-scope.sh"], { cwd: root, input: files.map((f) => f + "\0").join(""), encoding: "utf8" }).stdout.trim();
const parse = (out) => Object.fromEntries(out.split("\n").filter(Boolean).map((l) => l.split("=")));
const NONE = { code: "false", desktop: "false", sdk: "false", scripts: "false" };

test("docs-like changes skip every source lane", () => {
  assert.deepEqual(parse(scope("README.md")), NONE);
  assert.deepEqual(parse(scope(".agents/rules/workflow.md")), NONE);
  assert.deepEqual(parse(scope(".agents/rules/note.txt")), NONE);
  assert.deepEqual(parse(scope("docs/guide/a.md", "release-notes/a.md")), NONE);
  assert.deepEqual(parse(scope("desktop/README.md", "sdk/go/README.md")), NONE);
  assert.deepEqual(parse(scope("desktop/frontend-next/src/styles/LAYOUT.md")), NONE);
  assert.deepEqual(parse(scope("internal/ext/extension/README.md")), NONE);
});

test("release-notes studio notes only run the scripts lane", () => {
  assert.deepEqual(parse(scope("release-notes/studio/1.md")), { ...NONE, scripts: "true" });
  assert.deepEqual(parse(scope("release-notes/studio/tool.sh")), { ...NONE, code: "true", desktop: "true", scripts: "true" });
});

test("embedded content, example inputs and test fixtures stay in source lanes", () => {
  assert.deepEqual(parse(scope("internal/ext/skill/builtincontent/reasonix-guide/SKILL.md")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("internal/runtime/guardian/guardian_policy.md")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("internal/assembly/boot/testdata/golden/system_prompt.txt")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("examples/api-notes-kit/skills/api-notes/SKILL.md")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("desktop/frontend-next/tools/ui-census/golden/fx-b0.txt")), { ...NONE, desktop: "true" });
});

test("source changes keep the existing lane scope", () => {
  assert.deepEqual(parse(scope("desktop/src/a.ts")), { ...NONE, desktop: "true" });
  assert.deepEqual(parse(scope("sdk/go/a.go")), { ...NONE, code: "true", desktop: "true", sdk: "true" });
  assert.deepEqual(parse(scope("internal/ext/extension/a.go")), { ...NONE, code: "true", desktop: "true", sdk: "true" });
  assert.deepEqual(parse(scope("scripts/ci-changes-scope.sh")), { ...NONE, code: "true", desktop: "true", scripts: "true" });
  assert.deepEqual(parse(scope("npm/publish.mjs")), { ...NONE, code: "true", scripts: "true" });
  assert.deepEqual(parse(scope(".github/workflows/build-release-windows.yml")), { ...NONE, code: "true", desktop: "true", scripts: "true" });
  assert.deepEqual(parse(scope("internal/foo/a.go")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("benchmarks/README.md")), { ...NONE, code: "true" });
});

test("unknown extensions under docs still fail closed", () => {
  assert.deepEqual(parse(scope("docs/embed.go")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope(".agents/rules/tool.sh")), { ...NONE, code: "true", desktop: "true" });
  assert.deepEqual(parse(scope("unknown-file.bin")), { ...NONE, code: "true", desktop: "true" });
});

test("an empty diff fails toward running everything", () => {
  assert.deepEqual(parse(scope()), { code: "true", desktop: "true", sdk: "true", scripts: "true" });
});
