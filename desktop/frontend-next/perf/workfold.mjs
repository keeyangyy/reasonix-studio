// A finished turn's work under the process block: scope gathers the short replies and
// their calls into `details.steps-fold`, the timing decides when it starts open, the
// answer stays outside, and a failure is marked on the line.
import { chromium } from "playwright";

const BASE = process.env.PERF_URL ?? "http://localhost:4399/perf.html";
const SHOTS = process.env.FOLD_SHOTS;
const fails = [];
const check = (name, ok, detail = "") => {
  console.log(`${ok ? "  ok" : "FAIL"}  ${name}${detail ? "  — " + detail : ""}`);
  if (!ok) fails.push(name);
};

const feedTurn = (page, { fail = false, done = true } = {}) =>
  page.evaluate(async ({ fail, done }) => {
    const frame = () => new Promise((r) => requestAnimationFrame(r));
    window.__feed({ kind: "turn_started", authoredTurn: 1, msgIndex: 0, text: "Please fix the failing test" });
    window.__feed({ kind: "text", text: "I will read the test first." });
    window.__feed({ kind: "message", text: "I will read the test first." });
    for (const [i, name] of ["read_file", "bash", "edit_file"].entries()) {
      const tool = { id: `t${i}`, name, args: JSON.stringify({ path: `pkg/f${i}.go` }) };
      window.__feed({ kind: "tool_dispatch", tool });
      window.__feed({ kind: "tool_result", tool: { ...tool, output: fail && i === 1 ? "exit 1" : "ok", durationMs: 120, ...(fail && i === 1 ? { err: "exit status 1" } : {}) } });
      await frame();
    }
    window.__feed({ kind: "text", text: "The cause was an off-by-one in the loop bound.\n\nI changed it and the test passes." });
    window.__feed({ kind: "message", text: "The cause was an off-by-one in the loop bound.\n\nI changed it and the test passes." });
    if (done) window.__feed({ kind: "turn_done" });
    await frame();
  }, { fail, done });

// rx-transcript-fold is the flat saved fold preference: mode keys plus scope/width.
const withPrefs = (page, prefs) =>
  page.addInitScript((value) => {
    try { localStorage.setItem("rx-transcript-fold", JSON.stringify(value)); } catch {}
  }, prefs);

const browser = await chromium.launch();
{
  for (const scheme of ["light", "dark"]) {
    for (const [label, width] of [["wide", 1280], ["narrow", 420]]) {
      const tag = `${scheme}/${label}`;
      const page = await browser.newPage({ viewport: { width, height: 800 }, colorScheme: scheme, reducedMotion: "reduce" });
      page.setDefaultTimeout(8000);
      page.on("pageerror", (e) => fails.push("page error: " + e.message));
      await page.goto(`${BASE}?pref=en`, { waitUntil: "networkidle" });
      await page.waitForSelector(".app");
      await feedTurn(page, { fail: true });
      await page.waitForTimeout(700);
      const g = await page.evaluate(() => {
        const blocks = [...document.querySelectorAll("details.steps-fold")];
        const fold = blocks[0];
        const final = [...document.querySelectorAll('[data-k="say"]')].at(-1);
        const r = fold?.getBoundingClientRect();
        return {
          folds: blocks.length,
          open: fold?.open,
          failed: fold?.hasAttribute("data-failed"),
          line: fold?.querySelector("summary")?.textContent ?? "",
          answerOutside: !!final && !fold?.contains(final) && final.textContent.includes("off-by-one"),
          inside: !!r && r.left >= 0 && r.right <= innerWidth,
        };
      });
      check(`${tag}: the finished turn folds into one process block`, g.folds === 1 && g.open === false, JSON.stringify(g));
      check(`${tag}: the answer stays outside it`, g.answerOutside);
      check(`${tag}: the line names the process, counts the actions and marks the failure`,
        g.line.includes("Process") && /3 actions/.test(g.line) && /1 failed/.test(g.line) && g.failed === true, g.line);
      check(`${tag}: the block fits the window`, g.inside);
      if (SHOTS) await page.screenshot({ path: `${SHOTS}/${process.env.FOLD_TAG ?? "shot"}-folded-${tag.replace("/", "-")}.png` });
      await page.locator("details.steps-fold > summary").first().click();
      await page.waitForTimeout(500);
      check(`${tag}: a click opens it and the steps show`,
        await page.evaluate(() => {
          const fold = document.querySelector("details.steps-fold");
          return !!fold && fold.open && fold.querySelectorAll("[data-call]").length >= 3;
        }));
      if (SHOTS) await page.screenshot({ path: `${SHOTS}/${process.env.FOLD_TAG ?? "shot"}-open-${tag.replace("/", "-")}.png` });
      await page.close();
    }
  }
}
{
  // Scope steps: a reply with words stays outside the process block, so this turn has none.
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  await withPrefs(page, { scope: "steps" });
  await page.goto(`${BASE}?pref=en`, { waitUntil: "networkidle" });
  await page.waitForSelector(".app");
  await feedTurn(page, { fail: true });
  await page.waitForTimeout(500);
  check("steps scope keeps replies with words outside the process block",
    await page.evaluate(() => document.querySelectorAll("details.steps-fold").length === 0 && document.body.textContent.includes("I will read the test first.")));
  await page.close();
}
{
  // Timing: open starts the block open even after the turn settles.
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  await withPrefs(page, { midsteps: "open" });
  await page.goto(`${BASE}?pref=en`, { waitUntil: "networkidle" });
  await page.waitForSelector(".app");
  await feedTurn(page, { fail: true });
  await page.waitForTimeout(500);
  check("timing open leaves the settled block open", await page.evaluate(() => document.querySelector("details.steps-fold")?.open === true));
  await page.close();
}
{
  // Timing: folded closes the block even while the turn is still running.
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  await withPrefs(page, { midsteps: "folded" });
  await page.goto(`${BASE}?pref=en`, { waitUntil: "networkidle" });
  await page.waitForSelector(".app");
  await feedTurn(page, { fail: true, done: false });
  await page.waitForTimeout(500);
  check("timing folded starts the running block closed",
    await page.evaluate(() => document.querySelector("details.steps-fold")?.open === false));
  await page.close();
}
await browser.close();
if (fails.length) {
  console.log(`\n${fails.length} failed`);
  process.exit(1);
}
console.log("\nall ok");
