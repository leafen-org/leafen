import { isPackagedClient } from "./packagedOrigins";

/**
 * Fits the page icons' emoji to their boxes (typography.css, the
 * `--emoji-fit`, `--emoji-lead` and `--emoji-tail` of `[data-emoji-glyph]`,
 * and the share of a small box an emoji icon takes, `--emoji-share`).
 * An emoji icon should fill its box as a picture would, whatever the
 * system's emoji font. Leafen draws the system's emoji font: Apple's draws an
 * emoji one em wide, its box's size; the A90's draws it 1.174 em, so a head's
 * emoji stood about a sixth larger than its box and pushed the title down.
 * Windows' Segoe UI Emoji draws its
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
 * box by): 0.7, or 0.9 on a screen of 1.5 device pixels to a pixel or more
 * in a Chromium browser, where a dense screen draws the emoji's fine lines
 * well at that size (a breadcrumb's, a page block's, a callout's, on a Mac
 * and an Android phone alike). Leafen's own app on a computer keeps 0.7 at
 * any density. A larger box (a page's head)
 * holds its emoji at its size.
 */
function chooseEmojiIconShare(root: HTMLElement) {
  const agent = navigator.userAgent;
  const chromium = !/Windows.*Edge|Yandex/iu.test(agent) && /Chrome|CriOS/iu.test(agent);
  const computerApp = isPackagedClient() && !/Android|iPhone|iPad/u.test(agent);
  const dense = window.matchMedia?.("(min-resolution: 1.5dppx)").matches ?? false;
  if (dense && chromium && !computerApp) root.style.setProperty("--emoji-share", "0.9");
}
