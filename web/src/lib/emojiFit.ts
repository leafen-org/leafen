import { isPackagedClient } from "./packagedOrigins";

/**
 * Fits the page icons' emoji to their boxes (typography.css, the
 * `--emoji-fit`, `--emoji-lead` and `--emoji-tail` of `[data-emoji-glyph]`,
 * and the share of a small box an emoji icon takes, `--emoji-share`).
 * Notion draws an emoji icon as a picture the size of its box where the
 * system's emoji are not Apple's — a page's a 78px picture in an Android
 * phone's Chrome and in Notion's Android app alike, its 🌿 69.3 by 73.9 dp in
 * both (seen 2026-12-02 on the Galaxy A90 at 411, a page's, a database page's
 * and, 36px, a full-page database's head), and in Notion's Windows app a
 * page's 👋 78 by 78 from its 78px box's start (seen 2026-12-08). Leafen draws
 * the system's emoji font: Apple's draws an emoji one em wide, its box's size;
 * the A90's draws it 1.174 em, so a head's emoji stood about a sixth larger
 * than Notion's and pushed the title down. Windows' Segoe UI Emoji draws its
 * picture one em wide but steps 1.373 em, the picture in the middle of the
 * step. So the emoji's drawn square is the narrower of the font's step and its
 * picture (a bitmap font's picture runs a little past its step, Apple's 1.03
 * em, the A90's 1.18): where that is wider than one em, the emoji's size is
 * cut by that much, its drawn square its box again; and where the step leaves
 * room before and after the picture, the glyph gives that room back, standing
 * where its picture is, as Apple's and the A90's do. Where neither is so,
 * nothing changes.
 */
export function fitEmojiToTheirBoxes(root: HTMLElement = document.documentElement) {
  chooseEmojiIconShare(root);
  const context = document.createElement("canvas").getContext("2d");
  if (!context) return;
  context.font = "100px sans-serif";
  const glyph = context.measureText("😀");
  const step = glyph.width / 100;
  const start = -glyph.actualBoundingBoxLeft / 100;
  const end = glyph.actualBoundingBoxRight / 100;
  const picture = end > start ? end - start : step;
  const drawn = Math.min(step, picture);
  if (drawn > 1.02 && drawn < 2) root.style.setProperty("--emoji-fit", (1 / drawn).toFixed(4));
  const tail = step - end;
  if (start > 0.02 && tail > 0.02 && start + tail < step) {
    root.style.setProperty("--emoji-lead", start.toFixed(4));
    root.style.setProperty("--emoji-tail", tail.toFixed(4));
  }
}

/**
 * How much of its box a page's emoji icon takes where the box is under 28px
 * (typography.css `--emoji-share`, which the places' rules multiply their
 * box by), as Notion's record icon decides it: 0.7, or 0.9 on a screen of
 * 1.5 device pixels to a pixel or more in a Chromium browser — seen
 * 2026-12-08 in Chrome on a 1x and a 2x Mac screen (a breadcrumb's 12.6 and
 * 16.2 in 18, a page block's 15.4 and 19.8 in 22, a callout's 16.8 and 21.6
 * in 24) and in an Android phone's Chrome at 1, 1.25, 1.5, 1.75, 2 and 2.625
 * (0.9 from 1.5 on). Notion's own app on a computer keeps 0.7 at any density
 * (seen the same day in its Windows app at 100%, 125%, 150% and 200%: a page
 * block's 15.4 in 22, a table row's 14 in 20), so Leafen's own app on a
 * computer, which stands for it, does too. A larger box (a page's head)
 * holds its emoji at its size.
 */
function chooseEmojiIconShare(root: HTMLElement) {
  const agent = navigator.userAgent;
  const chromium = !/Windows.*Edge|Yandex/iu.test(agent) && /Chrome|CriOS/iu.test(agent);
  const computerApp = isPackagedClient() && !/Android|iPhone|iPad/u.test(agent);
  const dense = window.matchMedia?.("(min-resolution: 1.5dppx)").matches ?? false;
  if (dense && chromium && !computerApp) root.style.setProperty("--emoji-share", "0.9");
}
