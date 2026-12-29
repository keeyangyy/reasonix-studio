// The session tab's dot is the only at-a-glance sign of a working session: it
// breathes while the run is live, blinks while it waits on a person, and stays
// still in every other state, and a person who asked for reduced motion gets
// it still. Only the browser computes it.
import { chromium } from "playwright";

const BASE = process.env.PERF_URL ?? "http://localhost:4399/perf.html";
const fails = [];
const check = (name, ok, detail = "") => {
  console.log(`${ok ? "  ok" : "FAIL"}  ${name}${detail ? "  — " + detail : ""}`);
  if (!ok) fails.push(name);
};

const browser = await chromium.launch();
try {
  for (const [label, reduced] of [["normal", "no-preference"], ["reduced motion", "reduce"]]) {
    const ctx = await browser.newContext({ viewport: { width: 1200, height: 760 }, reducedMotion: reduced });
    const page = await ctx.newPage();
    await page.goto(`${BASE}?pack=photo`, { waitUntil: "networkidle" });
    await page.waitForSelector(".app");
    const names = await page.evaluate(() => {
      const bar = document.createElement("div");
      bar.className = "panetabs";
      bar.style.cssText = "position:fixed;left:0;top:0;opacity:0;pointer-events:none";
      bar.innerHTML = ["waiting", "running", "unread", "recent", "read"]
        .map((s) => `<div class="ptab" data-s="${s}"><i class="dot" data-s="${s}"></i></div>`)
        .join("");
      document.body.appendChild(bar);
      const out = {};
      for (const s of ["waiting", "running", "unread", "recent", "read"]) {
        out[s] = getComputedStyle(bar.querySelector(`.ptab[data-s="${s}"] .dot`)).animationName;
      }
      const read = getComputedStyle(bar.querySelector('.ptab[data-s="read"] .dot'));
      const unread = getComputedStyle(bar.querySelector('.ptab[data-s="unread"] .dot'));
      out.unreadDiffers = unread.backgroundColor !== read.backgroundColor && unread.backgroundColor !== "rgba(0, 0, 0, 0)";
      return out;
    });
    const still = (s) => names[s] === "none";
    check(`${label}: a running session's dot ${reduced === "reduce" ? "does not move" : "breathes"}`, reduced === "reduce" ? names.running === "none" : names.running === "dot-ring", names.running);
    check(`${label}: a waiting session's dot ${reduced === "reduce" ? "does not move" : "blinks"}`, reduced === "reduce" ? names.waiting === "none" : names.waiting === "dot-blink", names.waiting);
    check(`${label}: unread, recent and read dots stay still`, still("unread") && still("recent") && still("read"), JSON.stringify(names));
    check(`${label}: an unread finished session is told apart by its own dot, not an extra one`, names.unreadDiffers === true);
    await ctx.close();
  }
} finally {
  await browser.close();
}
if (fails.length) {
  console.error(`\n${fails.length} failed: ${fails.join("; ")}`);
  process.exit(1);
}
console.log("\nall passed");
