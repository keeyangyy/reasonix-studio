"use strict";

const DOT_RADIUS = 4.5;
const DOT_RING = 5.75;
// A count needs room for a glyph, so it uses a disc that fills most of the
// 16px overlay while one unread session keeps the small dot.
const DISC_RADIUS = 7.25;
const DISC_RING = 7.9;

// 3x5 dot-matrix glyphs doubled to 6x10, so digits read clearly on the taskbar.
const DIGITS = {
  "2": ["111", "001", "111", "100", "111"],
  "3": ["111", "001", "111", "001", "111"],
  "4": ["101", "101", "111", "001", "001"],
  "5": ["111", "100", "111", "001", "111"],
  "6": ["111", "100", "111", "101", "111"],
  "7": ["111", "001", "010", "010", "010"],
  "8": ["111", "101", "111", "101", "111"],
  "9": ["111", "101", "111", "001", "111"],
};
// Counts past 9 show a narrow 9 and a plus: the 16px canvas cannot hold two
// full-width digits legibly.
const NINE = ["11", "10", "11", "01", "11"];
const PLUS = ["000", "010", "111", "010", "000"];

function glyphFor(count) {
  if (count > 9) return { rows: NINE.map((row, i) => row + "0" + PLUS[i]), x: 2 };
  return { rows: DIGITS[String(count)], x: 5 };
}

function isGlyphPixel(glyph, x, y) {
  const gx = Math.floor((x - glyph.x) / 2);
  const gy = Math.floor((y - 3) / 2);
  if (gx < 0 || gy < 0 || gy >= glyph.rows.length) return false;
  const row = glyph.rows[gy];
  return gx < row.length && row[gx] === "1";
}

function paintCount(pixels, count) {
  const glyph = count > 1 ? glyphFor(count) : null;
  const radius = count > 1 ? DISC_RADIUS : DOT_RADIUS;
  const ring = count > 1 ? DISC_RING : DOT_RING;
  for (let y = 0; y < 16; y++) {
    for (let x = 0; x < 16; x++) {
      const d = Math.hypot(x + 0.5 - 8, y + 0.5 - 8);
      // A red disc inside a thin white ring, edges smoothed by coverage, so it
      // reads on any taskbar colour and over any icon.
      const outer = Math.min(Math.max(ring + 0.5 - d, 0), 1);
      if (outer === 0) continue;
      if (glyph && isGlyphPixel(glyph, x, y)) {
        pixels.set([255, 255, 255, 255], (y * 16 + x) * 4);
        continue;
      }
      // Native bitmaps are premultiplied BGRA, including on Windows ARM.
      const inner = Math.min(Math.max(radius + 0.5 - d, 0), 1);
      const mix = (red) => Math.round((255 + (red - 255) * inner) * outer);
      pixels.set([mix(64), mix(64), mix(224), Math.round(255 * outer)], (y * 16 + x) * 4);
    }
  }
}

function setUnreadBadge(count, win, electron = require("electron"), platform = process.platform) {
  const n = Number.isFinite(count) ? Math.max(0, Math.floor(count)) : 0;
  if (platform === "darwin") {
    electron.app.dock.setBadge(n === 0 ? "" : n === 1 ? "•" : n > 9 ? "9+" : String(n));
  } else if (platform === "win32") {
    let image = null;
    if (n > 0) {
      const pixels = Buffer.alloc(16 * 16 * 4);
      paintCount(pixels, n);
      image = electron.nativeImage.createFromBitmap(pixels, { width: 16, height: 16 });
    }
    win.setOverlayIcon(image, n > 0 ? "Reasonix Studio" : "");
  } else {
    electron.app.setBadgeCount(n);
  }
}

module.exports = { setUnreadBadge };
