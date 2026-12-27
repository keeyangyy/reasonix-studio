import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test } from "node:test";

const verify = fileURLToPath(new URL("verify-studio-artifacts.sh", import.meta.url));
const names = [
  "ReasonixStudio-windows-amd64-installer.exe",
  "ReasonixStudio-windows-amd64-portable.zip",
];

function fixture(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "studio-artifacts-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  for (const name of names) fs.writeFileSync(path.join(dir, name), "package fixture");
  return dir;
}

const run = (dir) => spawnSync("bash", [verify, dir], { encoding: "utf8" });

test("both Windows packages are required before publication", (t) => {
  assert.equal(run(fixture(t)).status, 0);
});

for (const name of names) {
  test(`missing ${name} cannot be concealed by signatures or extra files`, (t) => {
    const dir = fixture(t);
    fs.unlinkSync(path.join(dir, name));
    for (const present of names) fs.writeFileSync(path.join(dir, present + ".minisig"), "signature");
    fs.writeFileSync(path.join(dir, "ReasonixStudio-linux-aarch64.rpm"), "wrong name");
    const result = run(dir);
    assert.notEqual(result.status, 0);
    assert.ok(result.stderr.includes(name));
  });
}

test("an empty installer is a failed publication", (t) => {
  const dir = fixture(t);
  fs.truncateSync(path.join(dir, "ReasonixStudio-windows-amd64-installer.exe"));
  const result = run(dir);
  assert.notEqual(result.status, 0);
  assert.ok(result.stderr.includes("ReasonixStudio-windows-amd64-installer.exe"));
});
